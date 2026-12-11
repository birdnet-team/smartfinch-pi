# Smartfinch Pi – Architecture

As of: 2026-11-14. This document describes the implemented current state. Planned extensions are in `features.md`.

## 1. System overview

Smartfinch Pi consists of **two processes** that run as systemd services on the Pi:

```
[USB microphone]
      │ arecord (ALSA)
      ▼
┌──────────────────────────────────────────────┐     ┌─────────────────────────────┐
│ smartfinch.service (Go, one binary)          │     │ birdnet-server.service       │
│                                              │     │ (Python sidecar)             │
│  Capture worker ──► FIFO queue ──► Runner ───┼────►│  TFLite BirdNET v2.4         │
│        │                             │       │ HTTP│  /analyze /spectrogram       │
│        │                             │       │     │  /species (range model)      │
│        ▼                             ▼       │     │  127.0.0.1:7667              │
│  Clip storage (WAV)         SQLite (WAL,     │     └─────────────────────────────┘
│  /var/lib/smartfinch/clips  batch writes)    │
│                                              │
│  HTTP server: web UI, JSON API, SSE,         │
│  captive portal, PWA assets                  │
└──────────────────────────────────────────────┘
      ▲
      │ HTTP :80, :8080
[Browser / PWA]
```

The Go process is a **modular monolith**: web UI, API, configuration, OS integration and the BirdNET capture worker run in one binary. The compute-intensive inference is deliberately moved out into the Python sidecar (fault isolation: an inference crash cannot take the UI down with it; systemd restarts the sidecar, the Go worker retries with backoff).

## 2. Design principles (binding)

1. **The UI always stays responsive.** Inference runs in the sidecar (Nice=10), the UI only polls JSON. No feature may block the HTTP server.
2. **Protect the SD card.** Recordings land in tmpfs (`/run/smartfinch`), DB writes run asynchronously through a channel (WAL; whatever is pending at the same time shares one transaction), rare commits thanks to the repeat cooldown, spectrograms are cached.
3. **Decoupling through a queue.** Capture and analysis are separated by a bounded FIFO queue (depth 1). Under overload, captures are discarded (`droppedJobs`), never piled up.
4. **Encapsulate the OS boundary.** All OS mutations (NetworkManager, hostnamectl, time, restart/shutdown) and ALSA (device discovery, recording with `arecord`) run exclusively through `internal/system` or `internal/audio`; only these two packages start programs. The single exception: the external analysis command (`SMARTFINCH_BIRDNET_CMD`) in `internal/birdnet/io.go`. It is an analysis backend like the sidecar, not an OS action. `TestProcessesStartOnlyBehindTheOSBoundary` (`architecture_test.go`) checks this. Safe mode (default outside Linux) simulates the OS mutations – development and tests work without hardware.
5. **Config first.** The persistent JSON configuration is the source of truth for settings; detections are kept separately in SQLite.
6. **No heavy dependencies.** Pure-Go SQLite (no cgo), frontend without a build step and without a framework, sidecar only with numpy + tflite-runtime.
7. **Measurability.** CPU/RAM/temperature/worker status are available through the API so that devices and configurations stay comparable.

## 3. Backend (Go)

### 3.1 Packages and responsibilities

| Package | Responsibility |
|---|---|
| `main.go` | Bootstrap: logger, config store, system adapter, defaults of new devices (`SeedNewDevice`), audio manager, BirdNET manager (incl. runner selection, ALSA recorder from `internal/audio` and SQLite store), i18n, HTTP server with one listener per address from `SMARTFINCH_ADDR` (port 80 preferred for displayed addresses), web name announcement, hotspot bootstrap, start of the hotspot supervisor, updater (F-39). Subcommand `smartfinch apply-update` for `smartfinch-update.service`: swaps the binary and restarts the service without starting the rest of the app. Subcommand `smartfinch reset-protection` for `smartfinch-reset.service` (F-72): consumes the reset file on the boot partition and switches the settings protection off |
| `internal/config` | Persistent config schema, defaults, validation, hostname normalization, defaults of new devices (`device.go`), protection levels and areas (`protection.go`, F-72), species lists and their normalization (`specieslists.go`, F-26), Wi-Fi profile rules, password hashing, atomic saving (temp file replace) |
| `internal/system` | OS boundary: Wi-Fi scan, NetworkManager profiles, hotspot and its supervisor (start without Wi-Fi, return to Wi-Fi; `hotspot_return.go`), fixed hotspot address and hotspot password for the Wi-Fi QR code (`hotspot_access.go`), web name via `avahi-publish` (`webname.go`), name in the router's DNS (`routername.go`), hostname, serial number (`identity.go`), activity LED (`identify.go`), time, restart/shutdown, triggering the update unit and restarting the service (`update.go`, F-39), reset file on the boot partition (`protectionreset.go`, F-72), device notices (`notices.go`, `noticelog.go`, `devicemonitor.go` with `get_throttled`, `devicereport.go`, `mediumreport.go` for the SD card or drive, `runmarker.go`; F-83), device status. Implementations: `real` (Linux) and `safe` (simulation) |
| `internal/audio` | USB microphone discovery via `/proc/asound`, active source, microphone status; a background monitor rescans every few seconds. Recording with `arecord` (`recorder.go`, `ALSARecorder`); the capture worker gets it as a `birdnet.Recorder` |
| `internal/birdnet` | Duty-cycle worker, queue, runner abstraction, detection persistence (SQLite), audio retention/janitor, animal groups (`taxa.go`), range filter and hiding (`rangefilter.go`, `rangeview.go`), species list filter, statistics of discarded species and hiding (`specieslists.go`, F-26), species search and import parser over the labels (`catalog.go`), species names (`names.go`), weather store (`weather.go`), sun times (`sun.go`), microphone level test (`leveltest.go`), types |
| `internal/web` | HTTP routes, request validation, access protection and sessions (`auth.go`), state assembly with the open part (`state.go`, F-72), analysis values as their own endpoint (`analysis_settings.go`), species lists (`species_lists.go`, F-26), SSE, static assets, both UI shells, reachability (`discovery.go`: device addresses, web name, Wi-Fi QR data, captive portal middleware, "Unlock the normal browser" clients in memory) |
| `internal/update` | Software update (F-39): release query at GitHub (`release.go`, only stable releases), version comparison (`version.go`), download with SHA-256 check into the staging directory and triggering the update unit (`manager.go`), swap with rollback via `/healthz` (`apply.go`, runs in `smartfinch-update.service`), handover files (`files.go`). Does not know systemd: triggering and restart come as an interface or function from `internal/system` |
| `internal/i18n` | Translator based on locale files (`de.json`, `en.json`) for UI/API texts |

### 3.2 Data flow

```
Browser ──GET /api/*──► HTTP server ──► Validation ──► Config store (JSON)
                                   └──► System adapter (nmcli/hostnamectl)
                                   └──► SQLite store (detections, aggregations)
Browser ◄──SSE /events── Status stream (every 5 s)

BirdNET worker: arecord ──► tmpfs ──► Queue ──► Runner (sidecar HTTP) ──► SQLite + ring buffer
```

The public UI state is merged from three sources: config data, Wi-Fi profiles discovered by the OS and live runtime status.

### 3.3 Runner selection (inference backend)

The selection happens at startup in `main.go`, controllable via environment variables; a configured runner is never silently replaced:

1. `SMARTFINCH_BIRDNET_CMD` set → external CLI runner (placeholders `{input}`, `{output}`, `{min_conf}`; must write BirdNET CSV).
2. Otherwise → **HTTP sidecar** at `SMARTFINCH_BIRDNET_URL` (default `http://127.0.0.1:7667`). **Production default.**
3. cgo builds with an available model → in-process TFLite runner (linux+cgo only, isolated via build tags, unused in production because `CGO_ENABLED=0`).

### 3.4 Error handling and logging

- Runner errors: exponential backoff in the worker; last error visible via `/api/birdnet/status` and `/api/birdnet/logs`.
- Sidecar crash: systemd restart; the worker recovers on its own.
- API errors: validated requests with clear error messages; unknown API paths through a central handler.
- Logging: structured logger of the Go process (journalctl), the sidecar logs analyses and model load time. Keep the persistent log volume deliberately small (SD protection).
- Shutdown: `main.go` catches SIGINT/SIGTERM (systemd stop/restart, deploy), first stops the HTTP server (SSE streams via the cancelled base context, max. 5 s) and then the BirdNET manager. Its `Stop` closes the SQLite store and thereby writes still buffered detections; all pauses in the worker react immediately to the stop.

### 3.5 Background processes

| Process | Interval | Task |
|---|---|---|
| BirdNET worker | Duty cycle (`record_seconds` + `pause_seconds`) | Capture → queue → inference → persistence |
| SQLite commit | Immediately, max. 64 entries per transaction | `synchronous=FULL`: a detection survives a crash and power failure |
| Retention janitor | Startup, every 5 min, after every new clip | Enforce age/count caps and the storage reserve for clips (eviction, never blocks new recordings); then clean up the spectrogram cache |
| Range hiding (F-32) | 20 s after startup, every 30 min, after every save of the settings | Hide stored birds not expected in their week; only with `range_filter_hide_stored` |
| Hotspot supervisor (F-02) | First check 15 s after the start; every minute while a Wi-Fi or nothing is connected; with an active hotspot every 5 min (`SMARTFINCH_HOTSPOT_RETURN_MIN`), after a failed switch twice as long up to 60 min; a trigger (setup completed, Wi-Fi saved after the setup) runs a round 10 s later; real mode only | Starts the hotspot (NetworkManager never does) when the Wi-Fi interface stays without a connection, or a Wi-Fi not ranked above the hotspot is connected; with an active hotspot, scans through NetworkManager (works with the hotspot up) and joins the best stored Wi-Fi with a higher priority in range; hidden networks, and all of them after a failed scan, without a scan while no device uses the hotspot |
| Router name check (F-55) | When a status is assembled and the last check is older than 5 min or names another hostname, address or domain; in the background, one at a time; not in the hotspot | Look up `<hostname>.<domain>` for each `search`/`domain` entry of `/etc/resolv.conf` through the router and keep the first name that points at the primary IPv4 |
| Web name announcement (F-55) | 15 s check; after an error 15 s to 5 min, after a name conflict 5 min; real mode with a web name only | Keep `avahi-publish` running for `<webname>.local`, restart it on IP change and Avahi restart |
| Audio monitor | A few seconds | Rescan USB microphones |
| Status poller (client) | 5 s | Header status of the UI |

## 4. Frontend

### 4.1 Two shells

`internal/web/server.go` serves, depending on `setup_completed`:

- **Setup wizard** (`setupShellHTML` + ES module `static/app/setup.js`, as of 2026-10-22): **only** onboarding – language, device name, location, hotspot, Wi-Fi profiles, completion (summary, short microphone test, switch "Start bird detection", default on). Device name, hotspot and Wi-Fi are the same panels as in the settings (`pages/settings-network.js`, onboarding mode), the location the same map (`location-picker.js`); "Next" saves a changed location. The location comes before the network steps because joining the Wi-Fi can cut the visitor's hotspot connection. No inline script, all texts through i18n. As long as setup is not completed, the captive portal in the hotspot (F-02) leads here via `/`; in Wi-Fi, the portal paths redirect to `/setup`. After completion, `/setup` redirects to `/`; the former second dashboard in the wizard has been removed (as of 2026-10-20).
- **App shell** (`appShellHTML`): navigation-based SPA for normal operation – the only UI after setup, including device name, Wi-Fi and emergency hotspot (settings). "Restart initial setup" resets `setup_completed` and opens the wizard.

### 4.2 Module structure (`internal/web/static/app/`, native ES modules, no build step)

| Module | Role | Rule |
|---|---|---|
| `api.js` | The **only** place with `fetch`; holds the CSRF token after login | Every API access goes through it |
| `auth.js` | Login dialog on 401 for write access (F-41), auth state and protection level for pages (`can(area)`, `fullAccess()`, F-72), sign-in status in the header (`renderAuthIndicator`), re-rendering the page after sign-in/sign-out and an expired session (`setRerenderHandler`, session check every minute), warning about easily guessed passwords | Session only as an HttpOnly cookie; `api.js` holds the CSRF token. Locked areas are neither built nor queried; protection still happens only on the server |
| `i18n.js` | Client translation layer: loads the bundle from `/api/i18n`, exports `t(key)` and `tf(key, vars)` (placeholder `{name}`) as well as the format region (`formatRegion()`, F-49) | No hard-coded UI strings in new modules; tests enforce identical keys in `de`/`en` and that every key used in the app JS exists |
| `app.js` | Bootstrap (i18n + state first) + hash router with **visibility gating**, shared status poller; an address without a page opens the device's start page (`startPage()` from `home-layout.js`, F-69), if the preset shows it. The router understands a path part after the page (`#/species/Turdus%20merula`, F-66): decoded and passed as `render(container, { path })` | Routes only through the route table; hidden pages are blocked even via a direct URL, also with a path part. The first page is set via `history.replaceState`, not via `location.hash`: that triggered a `hashchange` and rendered the page twice |
| `nav.js` | Data-driven route table (`buildRoutes(visiblePages)`; `initRoutes` remembers the visible pages for `routeVisible(id)`) + navigation chrome (sidebar and bottom bar from the same model; from 1024 px the sidebar is styled as text tabs under the header, F-81); `speciesPath(key)` and `speciesHref(sp, range)` as the only target of a species name (F-66): species page, otherwise "Detections" with species filter, otherwise `null`; `renderShortcut` fills the icon link in the app bar when the preset hides the settings from the menu (F-45) | Navigation independent of page logic. Order of the route table = `knownPages` in `internal/config/preset.go` (`TestKnownPagesMatchNavRoutes`). Species names are only linked through `speciesHref` |
| `detection.js` | Reusable detection row with an expandable spectrogram player (F-81); the species name links via `speciesHref` (not on the species page itself, `speciesLink: false`); `open: true` creates it expanded. A trash button deletes the recording or detection or blocks the species (F-26); `onRemoved` or `onBlocked` make the page reload afterwards, errors appear below the actions | Use everywhere detections appear – never duplicate |
| `pages/{home,detections,species,statistics,settings}.js` | One module per page | Page logic stays in the page module |
| `home-layout.js` | Layout of the overview: `defaultLayout(presetName)` → `{id, start, widgets: [{id, visible, options}]}` is the default layout per preset (F-68). A device's customization (F-69) lives in `localStorage` under `sf.home`: `loadLayout(presetName)` (stored layout as long as `base` matches the default, otherwise the default with `replaced`), `saveLayout(layout)`, `resetLayout()`, `normalize(stored, standard, registry)`, `startPage()` | The only source of the default layout and the **only** module with `localStorage` access (`TestOnlyHomeLayoutUsesLocalStorage`); every access in `try/catch`, without storage the default applies. Whatever comes from storage goes through `normalize` |
| `home-edit.js` | Edit mode of the overview (F-69): `openEditor(host, layout, registry, {pages, onChange, onReset, onDone})` – rows with handle, title, options, ↑ / ↓ and switch, one list in page order with a size indication per row and a bar for compact widgets that share a row (F-81), switched-off widgets dimmed in their place, start page; drag & drop with pointer events | Does not save itself: every change goes to `onChange`. Moving must always also work via ↑ / ↓; the handle is `aria-hidden`. While moving, the moved row stays in the document (focus, pointer capture); the layout stays a flat list |
| `home-widgets.js` | Widgets of the overview (F-68): registry (`WIDGETS`), `createHomeContext(state)` (data sets at most once per page view via `load`/`reload`/`onRefresh`, among them `dailyStats` for the calendar and `firstSongToday` for the dawn chorus; live detections via `onDetection`), `mountWidgets(grid, layout, ctx)` (puts the widgets in layout order into a wrapping flex container: wide ones across the full width, consecutive compact ones – `size: "compact"` – side by side, F-81; renders a widget only when it is close to the visible area), `usableWidgets()` (flags on and available; the editor only shows these) | New cards of the overview are a registry entry, not code in `pages/home.js`. Widgets fetch data only through the context and open no `/events` connection of their own; `title` and the `label`/`text` of the options are functions with a literal `t("…")` |
| `pages/settings-network.js` | Device name, Wi-Fi list/order/scan, emergency hotspot – for settings **and** wizard (`opts.onboarding`); web name and QR codes (F-55) only in the settings | Panels render from the state their save returns; write access through `withLogin` |
| `pages/settings-notices.js` | Panel "Notices" in Settings → Device (F-83): list of device notices with a link to the "Feedback" tab; exports the text helpers `noticeText`, `noticeLevelText`, `timesByDay` for the report | List as a background request, only while the "Device" tab is open |
| `pages/settings-feedback.js` | "Feedback" tab in the settings (F-84): link to the GitHub issues (`ISSUES_URL`, issue form `.github/ISSUE_TEMPLATE/problem-report.yml`), optional tester survey (`SURVEY_URLS` per language, empty = not shown) and report for feedback with description, options (rounded latitude, most frequent species, browser and UI errors), preview, copy and save as `.txt` | Report on first opening of the tab and via "Refresh", never in the poller; the description stays in the tab's memory; copying through `copyText` (`dom.js`) |
| `errors.js` | Last 20 script errors of this tab (`error`, `unhandledrejection`) for the report (F-84); `app.js` calls `installErrorLog()` once | Only in memory, nothing is sent; address and hostname of the page are removed from every entry |
| `pages/settings-species.js` | Panel "Species lists" in Settings → Analysis (F-26): mode, species list with search, suggestions, import and export, blocked species, deleting hidden detections | Changes through `withLogin`; confirmations only through `choiceDialog`, errors in one line in the panel; the scaffolding (search fields, collapsed sections) stays in place when the lists reload |
| `pages/settings-update.js` | Panel "Software update" in Settings → Device (F-39): version, last result, check, install, progress until after the restart | Check and install through `withLogin`; contacts GitHub only through the server and only at the push of a button |
| `setup.js` | Onboarding wizard (loaded only in setup mode); if a settings password is set, it shows only a lock tile until sign-in (F-72) | Uses the same modules as the app; no network logic of its own |
| `qr.js` | QR encoder (ISO/IEC 18004, byte mode, error correction M, versions 1–40): `encodeQR(text)` → module matrix | Local, no CDN (offline requirement); drawn only through `qrCode` in `widgets.js` |
| `portal.js` | Notice "Connected to the hotspot" with "Unlock the normal browser" (F-02) above the wizard and every app page, only for hotspot clients | `app.js` puts it back on top after every page change, `setup.js` above every step |
| `identify.js` | Button "Identify device" (F-74) for the wizard **and** Settings → Device | The caller passes the request (settings through `withLogin`) |
| `location-picker.js` + `map-data.js` | Location picker on an offline map (F-32) for settings **and** wizard: tap, place search, coordinates by hand; map data (Natural Earth, GeoNames, ~160 KB) loads only on first opening | `map-data.js` is generated (`tools/mapdata/build_map_data.py`), never change it by hand; no tile servers (offline requirement, P-1) |
| `runtime.js` | `saveRuntimePatch`: save individual runtime fields (read state, overlay patch); `saveAnalysisPatch`: only analysis values through `/api/settings/analysis` (F-72) | For settings and wizard; never send the complete runtime object from an old page state. Forms of the Analysis tab use `saveAnalysisPatch` so that they also work without sign-in when the protection level opens the area |
| `preset.js` | Active preset flags in the client (`flag(name)`, `FLAGS`), sets `body[data-preset]` | Pages query flags here; missing flags count as "on" |
| `weather.js` | Weather entry (F-47; `weatherPanel` is the input form and takes over an already loaded entry for today) and weather filter of the overviews (F-48) for statistics and detections | Input only with the preset flag `allow_weather_input`; `weatherEnabled` off hides everything; no free text (`privacy.md`) |
| `theme.js` | Light/dark choice of this browser (F-57): `currentTheme()`, `setTheme()` – cookie `sf_theme` and `media` of the scheme elements in the `<head>` | Same table as `themeHead` in `ui.go` (`TestThemeJSMatchesThemeHead`) |
| `fonts.js` | Font choice of this browser (F-82): `currentFont(kind)`, `setFont(kind, value)` for `heading`/`body` – cookies `sf_heading_font`/`sf_body_font` and `data-heading-font`/`data-body-font` on `<html>` | Same lists as `headingFonts`/`bodyFonts` in `ui.go` (`TestFontsJSMatchesServer`) |
| `dom.js`, `widgets.js` | Element and format helpers (date/time/number/temperature by format region, words such as month names and relative time in the UI language, ISO week, °C↔°F, local midnight), shared widgets (panel with heading level, tab bar `tabBar` for the settings, filter bar `filterBar` with `filterField`, `chipGroup` and `toggleChip` (F-65; the page holds the state, the bar shows the important fields in one row, the rest behind "More filters", active filters as chips and "reset"), pager, spinner, empty state, QR code as SVG, lock tile `lockedPanel` for locked areas, F-72; choice dialog `choiceDialog` (modal `<dialog>` with large answer buttons, e.g. whether the trash button of a detection deletes it or blocks the species, F-81, F-26); charts `sparkline`, `activityRow` (row as a link or without), `heatmap` (species names via `opts.speciesHref`), `hourBars`, `calendarGrid` (F-77) and `firstSongList` with `morningWindow` (F-76), the tiles `statTile` and `recordTiles` (F-78) as well as the live counting `countLiveDetection`/`noteFirstSong` for statistics and overview) | Before building something new, check whether a widget exists; no `toLocale*` calls with a fixed locale; temperatures only through `fmtTemp`/`fromDisplayTemp` (°C is stored) |

### 4.3 State management

- **The server is the truth** for all data and settings of the station; pages load them through `api.js`.
- Only what concerns a single device and what the Pi does not need to know is kept permanently in the browser: the light/dark choice (cookie `sf_theme`, F-57) and the own overview with start page (`localStorage` `sf.home`, F-69, only through `home-layout.js`). Both are presentation, not data of the station: if it is missing or unreadable, the default applies, and none of it goes into an API request. New permanent state in the browser needs an entry in `privacy.md` §2.
- Transient: the wizard steps are persistent DOM panels (inputs survive back/next); page state (pagination, filters) lives in the page module; views a link should point to are in the hash query (settings tab, statistics view with its parameter, F-67, F-77; species and period of the detections; period, sorting and search of the species list and the species in the path, F-66); in the tab's `sessionStorage`, only the weather filter (F-48) and "Unlock the normal browser" in the hotspot notice survive a page change.
- Live: header status through a shared poller (5 s); SSE (`/events`) for status streaming and live detections (one connection per page; the overview distributes it through its widget context, F-68). Background requests (poller, live panels, session check) set the header `X-Smartfinch-Poll: 1` through `api.js` and thus do not extend a session (F-72).

### 4.4 Routing and pages

Hash routing through the route table in `nav.js`:

- **Overview** (route `home`): status banner only when action is needed (paused → "Start now", no microphone, error, test mode) and a cleanup notice fixed at the top; below that the widgets in layout order, wide ones across the full width, consecutive compact ones side by side (at least 320 px per widget, F-81): the preset's default layout (F-68) or this device's customization (F-69). "Customize" in the page header replaces the widgets with the editor (`home-edit.js`), "Done" shows them again; in the `display` preset there is no button. Default layouts: `full`/`research`: Today in numbers (detections and species since local midnight compared with yesterday up to the same time of day, most frequent species; `GET /api/summary`), Activity today (F-79) and Weather today side by side, Latest detections (5 detection rows + link "All detections"), Through the day (heatmap of today). `display`: Last heard, Today in numbers, Latest detections. Hidden by default and to be shown via "Customize": Last heard or Activity today, Most active species, Calendar (last 12 weeks, F-77), Who sings first today? (F-76), Records and streaks (F-78; `GET /api/statistics/records`, loaded once per page view, no reload after live detections). The widgets share data and one `/events` connection through `createHomeContext`; a widget without data, with a switched-off flag (`show_charts`) or with switched-off weather is left out without a gap.
- **All detections** (F-65): history, paginated, selectable page size, with a filter bar (`filterBar` in `widgets.js`): period, species, confidence, "only with recording", sorting and the weather filter. The state is in the URL: `#/detections?species=…&name=…&range=today|yesterday|7d|30d&from=…&to=…&conf=high|medium&audio=1&sort=oldest|confidence&group=1&size=…&offset=…` (`from`/`to` in Unix seconds take precedence over `range`; this is how the heatmap and the overview link a species and/or a time window, F-58). Every change writes a history entry with `pushState` and reloads only the list; the back button triggers a `hashchange`, and the router rebuilds the page from the address. The weather filter stays in `sessionStorage` and is not in the URL. The list has a subheading per day; "Group the same species" (`group=1`) folds consecutive cards of one species into an expandable row.
- **Species** (F-66, route `species`): without a path part, the species list with a filter bar (`filterBar`): period (Today / 7 days / 30 days / Year / All), search in the browser, sorting (most frequent / last heard / A–Z / first discovered) and weather filter; state in the URL `#/species?range=today|7d|30d|year&sort=recent|name|first&q=…` (period and sorting with `pushState`, the search with `replaceState`). One row per species with a placeholder avatar, names, count in the period and "last … ago" → species page `#/species/{key}` (`key` = scientific name, otherwise common name, URL-encoded): header with names, placeholder image and info link (F-50), weather filter, key figures (total, first seen, last seen, days with a record; `GET /api/species/{key}`), time of day over the last 30 days as a sparkline (not without `show_charts`), up to three best recordings, the five newest detections and "All detections of this species". "← All species" leads back to the last shown list with its filters (remembered in the module as long as the app is open).
- **Statistics** (F-67): at the top the weather filter (applies to all sections), below it three sections one below the other, one panel each: **Day overview** (heatmap species × hour, F-58; below it "Who sings first?", the species of the morning by their first detection, F-76), **Calendar** (one cell per day, color by detections or species, F-77; a day appears in the day overview, the page scrolls there), **Trend** (counts by local day/week/month/year with the browser's UTC offset as bars with values + table). Each section's parameter (day back/forward with date picker, detections/species, period) is below its heading. State in the URL: `#/statistics?day=YYYY-MM-DD&metric=detections|species&period=daily|weekly|monthly|yearly`; without a query, today/`detections`/`daily` applies, invalid values fall back to the default, a day in the future to today. A parameter change rewrites the address with `replaceState` (no history entry, no re-render). `view=day|calendar|trend` in the query (links from the overview) scrolls to the section. With the preset flag `show_charts` = off, there is only "Trend" as a table. Species names in the heatmap and "Who sings first?" lead to the species page (`speciesHref`).
- **Settings** (five tabs, one visible at a time, tab bar `tabBar`; tab in the URL `#/settings?tab=…`): **General** (appearance, language and formats, preset, location, time & date) · **Device** (system status, notices (F-83), microphone test, storing recordings, restart & shut down) · **Network** (name & address, Wi-Fi, emergency hotspot) · **Security** (settings protection and protection level) · **Analysis** (start/pause bird detection, animal groups, fine-tuning with minimum confidence in % and listening time display, species filter, error log). With active protection and without sign-in, every tab shows the sections outside the open areas as one lock tile without content; light/dark always stays usable (F-72). A tab change only rewrites the URL (`replaceState`), the page is not re-rendered. System status and notices are polled only in the Device tab, detection status and logs only in the Analysis tab. Runtime forms save as a patch on the freshly read state.

### 4.5 UI guidelines

- Mobile first, responsive breakpoints in `static/styles/components/app-shell.css`: `<1024px` top bar + navigation bar at the bottom (Material 3 style, active page as a pill behind the icon; no additional hamburger menu; below 400 px labels in 11 px so that five entries fit unabbreviated at 360 px); `>=1024px` text tabs under the header (sticky, active page underlined, F-81). Header and content are limited to 1160 px and centered. If only one page is visible (projector preset), the navigation is dropped (`body.single-page`). Whenever the settings are not in the menu, the app bar shows a gear icon to them (`#appShortcut`); on the settings page of a single-page preset it leads back to that page. On every page change, the window scrolls to the top.
- Styles in `static/styles/`: `themes/theme-light.css` (color palettes of both schemes) → `tokens/color-semantic.css` (roles of the light scheme: accent, text, status incl. text on status containers, surfaces, disabled, shadows) → `tokens/color-component-aliases.css` (card, spectrogram, highlight and playback position, select arrow) → `tokens/font-faces.css` (`@font-face` of the embedded web fonts) → `tokens/foundation.css` (font tokens `--font-system`, `--font-sans`, `--font-logo`, `--font-display`, `--font-mono` including switching via `data-heading-font`/`data-body-font`, radii, elevation, motion) → `components/`; plus `themes/theme-dark.css` (dark scheme, not in `main.css`, see below). Components use only role tokens: no color values, no palette steps like `--color-yellow-900` and no inline styles (`TestComponentStylesUseRoleTokensOnly`). `color_tokens.go` mirrors the app bar color of both schemes for `theme-color` and the light one for the manifest.
- Dark scheme (F-81 "Moss Fern"): `theme-dark.css` overrides only role and alias tokens with steps of the shared palettes and transfers the roles instead of inverting them – warm dark neutrals in a beige hue (palette `night`), light fern accent for numbers, bars and active elements, tonal surfaces as a muted dark tone with a 1 px ring (`--color-accent-soft-border`) and light text, muted sun yellow, light status tones on dark status containers, night map with a dark sea; `color-scheme: dark` also colors native elements (scrollbars, date picker, audio player), the light scheme sets `color-scheme: light`. Every text role reaches ≥ 4.5:1 in both schemes on all surfaces it appears on; outlines, switch thumbs and status dots ≥ 3:1 (`color_contrast_test.go`). New roles get a value in both files.
- Scheme choice (F-57): the shells link `theme-dark.css` after `main.css` (same specificity `:root`, the later one wins) with a `media` attribute; the same applies to the two `theme-color` metas (one per scheme, `colorThemeBar`/`colorThemeBarDark`) and `<meta name="color-scheme">`. Default "System": `media="(prefers-color-scheme: …)"`, the browser switches by itself. If a device chooses "Light" or "Dark" in the settings, that is stored in the cookie `sf_theme`; `handleApp` reads it and renders the attributes as `all`/`not all` (`themeHead` in `ui.go`), so that even the first frame is right. When switching, `static/app/theme.js` sets the same attributes (elements with `data-theme-scheme`) without reloading; `TestThemeJSMatchesThemeHead` keeps both tables equal. The font choice (F-82) follows the same pattern: `appearanceFrom` also reads `sf_heading_font`/`sf_body_font`, `shellHTML` replaces the placeholder `data-font-choice` on `<html>` with `fontAttrs` (only known values, otherwise the default), `fonts.js` switches live.
- Toggles (F-81): tab bars, view parameters, light/dark and `chipGroup()` share `.segmented`/`.segment` (border like the panels, selection filled in the accent color).
- Visual style (F-81, palette "Moss Fern", divider style): panels, rows and the bottom navigation bar lie directly on the page background without a surface and without rounding (`--color-background-surface`/`-subtle` = page color, opaque for popovers); one 1 px line in `--color-border-subtle` above every panel and every row (key figure tiles instead with a 3 px accent bar on the left), sections separated by the heading (21 px) and the space above it. Only avatars, active chips, the active nav pill, bars, heatmap and day/night cells carry color; `--color-background-surface-strong` is the track of progress bars and switches. Fern green accent color with a light container tone for selection, sun yellow for "New"; numbers and times in the device's monospace font (segmented buttons, filter chips, tonal buttons); buttons as pills; boolean settings as switches (`.check-row`, native checkbox element styled with CSS). Fonts (F-82): logo in Comfortaa, headings in Fraunces (default) or Comfortaa, text in Lexend (default), system font, Atkinson Hyperlegible Next, Andika or Noto Sans, per browser. Web fonts (SIL OFL 1.1, licenses `static/styles/fonts/OFL-*.txt`) as variable woff2 files per script under `static/styles/fonts/` (about 1.1 MB in total, a device usually loads less than 100 KB of it), embedded in the binary, no CDN; via `unicode-range` the browser loads only files whose characters the selected text contains. `fontHeaders` (`ui.go`) sets `Content-Type: font/woff2` (missing from Go's MIME table on some systems) and one week of `Cache-Control`, because embedded files carry no modification date (`fonts_test.go`).
- Card/panel layout, clear headings, short help texts, unambiguous primary actions. Setup and normal mode stay clearly separate experiences.
- Keep rendering cost low (older tablets, Pi browser): no `backdrop-filter`, no large-area gradients, shadows with a small blur; long detection lists use `content-visibility: auto`; the scroll state of the app bar is a scroll-driven opacity animation (compositor, no JS). `prefers-reduced-motion` switches animations off.
- Resource discipline: create the audio element only on the first play; load spectrograms lazily through a shared IntersectionObserver, max. 2 at a time (protects the Pi from render floods).
- Accessibility: label-input association (`for`/`id`), visible focus styles, status messages through live regions, no color-only cues, full keyboard support. (Existing code has debt here – new UI follows the rules.)
- Texts through i18n resources, no hard-coded strings in new code (see `features.md` F-30).

## 5. Database (SQLite)

Pure-Go driver `modernc.org/sqlite` (no cgo, cross-compiles cleanly). Path: `data/smartfinch.db` (development) or `/var/lib/smartfinch/smartfinch.db` (Pi), overridable via `SMARTFINCH_DB`.

### 5.1 Schema

```sql
CREATE TABLE detections (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp       INTEGER NOT NULL,          -- Unix, window start
    common_name     TEXT    NOT NULL,
    scientific_name TEXT    NOT NULL DEFAULT '',
    confidence      REAL    NOT NULL,
    source_id       TEXT    NOT NULL DEFAULT '',
    audio_path      TEXT,                      -- NULL if no clip was kept
    is_favorite     INTEGER NOT NULL DEFAULT 0,-- reserved for favorites (F-23)
    window_seconds  REAL    NOT NULL DEFAULT 3.0,
    overlap_used    REAL    NOT NULL DEFAULT 0,
    audio_evicted   INTEGER NOT NULL DEFAULT 0     -- 1 = clip deleted by the janitor (storage limit)
);
CREATE INDEX idx_detections_timestamp  ON detections(timestamp);
CREATE INDEX idx_detections_scientific ON detections(scientific_name);
CREATE INDEX idx_detections_common     ON detections(common_name);

CREATE TABLE weather_days (                    -- F-47, internal/birdnet/weather.go
    date          TEXT    PRIMARY KEY,         -- local calendar day YYYY-MM-DD
    condition     TEXT    NOT NULL,            -- sunny|partly_cloudy|cloudy|rain|snow|fog|storm
    temperature_c REAL,                        -- optional, always °C
    updated_at    INTEGER NOT NULL
);
```

`audio_evicted` is not in the `CREATE TABLE` but is always added through `sqliteMigrations`; `window_seconds` and `overlap_used` only for older databases (§5.3).

### 5.2 Access patterns

- **Writing:** buffered channel → writer goroutine commits immediately (WAL, `synchronous=FULL`; pending entries, max. 64, share one transaction). Clips are written with `fsync` before the commit. A direct synchronous INSERT from the worker is forbidden.
- **Reading:** aggregation queries (newest detections, top species per time window, time buckets, species totals) behind the `DetectionPersister` interface; statistics results cached for 60 s.
- **Hiding instead of deleting:** the range filter (F-32, option) and the species lists (F-26) hide stored detections without a schema change: `SQLiteStore.visible()` adds a condition via `json_each` to the read queries; `SetHidden` and `SetSpeciesView` each set their part, a generation in the cache key discards cached results.
- **Audio↔detection relationship:** clips are files in the clips directory; `audio_path` references them. A detection without audio is valid; audio without a detection is orphaned and is removed by the janitor. Species detected in the same analysis window share **one** clip. Deleting a detection (or only its audio) deletes its cached spectrogram PNG; the clip file only if no other detection references it any more (checked in the same transaction, `SQLiteStore.detachAudio`).

### 5.3 Migration strategy

Schema creation is idempotent (`CREATE TABLE IF NOT EXISTS`); columns are added through the `sqliteMigrations` list (`ALTER TABLE ADD COLUMN`, errors for an existing column are ignored). **Rule:** always add new columns with a `DEFAULT` and as new migration entries, never change existing entries. Destructive migrations are not planned; if necessary, new table + data copy.

### 5.4 Backup concept

- The DB is limited to metadata (small); clips are reproducible bulk storage.
- Backup = copy of `smartfinch.db` (WAL: run `wal_checkpoint` first or stop the service briefly) plus optionally `clips/` and the JSON config.
- The planned export (CSV/JSON, F-24) additionally serves as a logical backup format.

## 6. Configuration model

Persistent JSON file (`SMARTFINCH_CONFIG`), written atomically. Structure:

- **Device:** `hostname`, `web_name` (second `.local` name, empty = hostname only, F-55), `web_password_hash`, `access_point_password_hash`, `settings_password_enabled`, `ui_language` (`de`|`en`, F-30), `species_language` (`""`|`de`|`en`, language of the species names, F-31), `format_region` (`""`|`de`|`us`, units and formats, F-49), `protection_level` (`view_only`|`standard`|`research`|`custom`, F-72; missing or unknown → `standard`), `custom_open_areas` (areas of the `custom` level). `""` follows the UI language (English → USA); additive fields without a migration, so older devices behave as before, only with °F and US formats as soon as the UI is English.
- **Network:** preferred SSID, hotspot config, Wi-Fi profiles (with unique priorities), test/apply results, last IP. Wi-Fi/hotspot passwords are **not** stored – only "configured" flags; secrets go directly to the OS layer.
- **Runtime:** `analysis_enabled`, `record_seconds`, `pause_seconds`, `confidence_threshold`, `retain_audio`, `audio_retention_days` (0 = off), `audio_max_clips` (0 = off), `audio_min_free_percent` (storage reserve, default 10 %, at least 1 GB, F-38), `audio_cleanup_strategy` (`oldest`|`lowest_confidence`), `overlap_seconds` (0.0–2.5), `location`, `include_mammals`/`include_insects`/`include_amphibians` (animal groups, default off, F-56), `repeat_cooldown_seconds` (repeat interval, default 0 = off, e.g. 60, F-44), `species_lists` (`{mode: "all"|"allowlist", allow, block}`, entries `{scientific_name, added_at, source}`, F-26; additive, missing → `{mode: "all", allow: [], block: []}`, `allowlist` without entries falls back to `all`). The species lists can only be changed through `/api/species-lists`, not through `/api/settings/runtime`/`analysis`, and are not in the state.

**Runtime defaults (one set, as of 2026-12-11):** the `Default*` constants in `internal/config/config.go` are the only source – for new devices (`DefaultConfig`), missing values of older configs (`ApplyDefaults`) and the worker fallback (`birdnet.DefaultRuntimeConfig`). Values: recording 15 s, pause 5 s (75 % listening time), confidence 0.7, overlap 0.0, retention without age or count cap / 10 % storage reserve / `oldest` (migration v5→v6 converts the old default of 500 clips, v12→v13 the old default of 14 days); `analysis_enabled` stays off until the wizard is completed. Migration v3→v4 replaces the old, unchanged default triple 30 s / 0 s / 0.2 (which §8 names as a swap thrashing risk); values changed by the operator stay.

**Device name = hostname:** `device.hostname` is set via `hostnamectl` when the wizard is completed (`ApplyOnboarding`) or immediately when saving in the settings; plus `/etc/hosts` (line `127.0.1.1`) and a restart of `avahi-daemon` so that `<name>.local` is announced immediately (`internal/system/hostname.go`; safe mode simulates); a web name is announced again afterwards. `NormalizeHostname` spells out umlauts (ü → ue, ß → ss).

**Schema migrations (as of 2026-07-02):** the config carries a `version` field (`CurrentVersion` in `internal/config`). Older files are transformed step by step on load through the versioned, idempotent migration list in `internal/config/migrations.go` (pattern analogous to `sqliteMigrations`), **before** `ApplyDefaults` runs. Rules: never change steps afterwards, fix errors with a new step; configs from newer versions are not touched (downgrades are not supported). A test enforces that the list reaches `CurrentVersion` without gaps.

**Access protection (F-41, F-72):** `internal/web/auth.go` enforces the password flags: lightweight in-memory cookie sessions (HttpOnly, SameSite=Lax, deliberately do not survive a restart) that end after 30 min without activity, at the latest after 12 h, and are valid only from the IP address of the sign-in (`clientIP` = TCP peer; forwarding headers are not evaluated, clarification point 16). The middleware `trackActivity` counts every request with a cookie as activity, except background requests (`X-Smartfinch-Poll`) and `/events`. CSRF token per session (header `X-CSRF-Token` for non-GET). Login: rate limit per client IP (10 failed attempts/5 min → 429) plus a shared throttle for all addresses (1 s·2^(n−1), at most 60 s, forgotten after 10 min of quiet; addresses with a successful sign-in in the last 12 h exempt). Protection is active as soon as a password is set and switched on (`DeviceConfig.ProtectionEnabled`), also in setup mode. The route table in `server.go` classifies every route: open, `requireArea(handler, areas…)` (open if the protection level opens one of the areas, otherwise as protected) or `requireSettingsAuth` (always protected, also for reading); both run through `guard`. Without a session → 401, also for GET. `accessFor` returns per request what the caller may do; `stateFor` then returns the full state or the open part (`state.go`), `/api/birdnet/status|health` without the areas "Check the device" and "Analysis" only the rough state, `/events` without full rights no system status. Reset for a forgotten password: `smartfinch-reset.service` (`deployment.md`). Independently of that, `http.CrossOriginProtection` (around the whole mux, inside the captive portal middleware) rejects write browser requests marked as cross-origin with 403 – protection against CSRF even with the password switched off (as of 2026-10-20). No TLS in V1 → plain-text password in the LAN is a documented limit.

## 7. Operating modes

| Mode | Activation | Behavior |
|---|---|---|
| Safe | Default (outside Linux or without `SMARTFINCH_SYSTEM_MODE=real`) | Network/OS actions are simulated; ideal for development and tests |
| Real | `SMARTFINCH_SYSTEM_MODE=real`, Linux only | Real hostname/NetworkManager changes |

## 8. Performance budgets (Pi Zero 2 W, 512 MB)

| Quantity | Budget / measured value (2026-06-11) |
|---|---|
| Inference per 3 s window | ~1.3 s (faster than real time) |
| Sidecar RSS | < 280 MB (systemd MemoryMax) |
| Model load time | ~10 s at sidecar start |
| CPU temperature | ~45–55 °C in operation |
| Home page | < 2–3 s |
| Backend RAM | < 100 MB |

**Known limit:** continuous operation with `pause_seconds=0`, low confidence (~0.3), active retention and simultaneous first renders of spectrograms can drive the device into swap thrashing. Operating recommendation: `pause_seconds > 0`, confidence ~0.7, overlap ≤ 1.0 s. Spectrogram rendering is capped at 12 s of audio and cached.

## 9. Known structural weaknesses

These points are documented technical debt; new work must not grow them:

1. **Validation/use-case logic partly in HTTP handlers** instead of an application layer.
2. **Server error messages in English only:** the UI is fully translated (tests enforce it), but error texts from the API are shown raw. Client-side checks catch the common cases beforehand; stable error codes with translation in the client are still missing (rest of F-30).
3. **Accessibility debt** in the existing code (focus traps in dialogs, native `confirm()`/`alert()`, e.g. in `loadExcluded` and other places in `pages/settings.js` as well as `settings-update.js`). The detection card and the "Species lists" panel no longer use native dialogs (F-26).
4. **Wizard progress only client-side** – a refresh can lose the step context (stored values are kept).
