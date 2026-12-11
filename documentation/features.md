# Feature backlog

As of: 2026-12-01. This file is the **complete feature backlog** of Smartfinch Pi and replaces the earlier user stories. It is the binding basis for what exists, what gets built next and when a feature counts as done. Part C (F-45…F-54) adds the preset, weather and note features from the clarification of 2026-07-02; part D (F-58…F-64, F-76…F-80) the visualizations from the comparison with BirdNET-Pi and BirdNET-Go of 2026-10-28, four of our own from 2026-11-13 and F-80 from 2026-11-16; part E (F-65…F-70) the reorganization of the pages and the customizable overview of 2026-10-30, F-81 the new design of 2026-11-17; the *why* context is in `vision.md`.

**Format:** every feature has a stable ID (`F-xx`), a status and four mandatory sections: technical requirements, dependencies, acceptance criteria, extension options. Affected components refer to the packages/modules from `architecture.md`. Implemented features (✅) describe the current state: the implementation replaces the original technical requirements; deviations and limits stay. Dates, previous states and the implementation history belong in `changelog.md`, not here.

**Status:** ✅ Implemented · 🔶 Partial · ⬜ Open

**Rules:** new features get the next free ID (last assigned: F-84; F-12…F-19 were never assigned). IDs are never reused. Whoever implements a feature sets the status (heading **and** status list), adds deviations and records the change in `changelog.md`.

**Reading:** this file is large. Read the status list first, then only the `### F-xx` section (e.g. by searching for `### F-32`).

## Status list

| ID | Status | Feature |
|---|---|---|
| F-01 | ✅ | Onboarding wizard (setup mode) |
| F-02 | 🔶 | Hotspot fallback and captive portal |
| F-03 | ✅ | Wi-Fi profile management |
| F-04 | ✅ | BirdNET detection pipeline |
| F-05 | ✅ | Audio retention with janitor |
| F-06 | ✅ | Spectrograms (on demand, cached) |
| F-07 | ✅ | Detection views (home + all detections) |
| F-08 | ✅ | Statistics page (basic) |
| F-09 | ✅ | Settings page and analysis control |
| F-10 | ✅ | PWA basics |
| F-11 | ✅ | Status, health and audio endpoints |
| F-20 | 🔶 | Statistics overview with activity sparklines |
| F-21 | ⬜ | Annual profile of individual species |
| F-22 | ⬜ | Species profiles |
| F-23 | ⬜ | Favorites |
| F-24 | ⬜ | Data export (CSV/JSON) |
| F-25 | ⬜ | PDF export of statistics views |
| F-26 | ✅ | Species lists: allowed and blocked species |
| F-27 | ⬜ | Thresholds per species |
| F-28 | ⬜ | Species rules for audio storage |
| F-29 | 🔶 | Human detection (privacy filter) |
| F-30 | ✅ | Internationalization (German / US English) |
| F-31 | ✅ | Switch the language of species names |
| F-32 | ✅ | Location with coordinates, species filter by place and season |
| F-33 | ✅ | Live updates for detections |
| F-34 | ⬜ | Extended performance metrics and realtime/backlog status |
| F-35 | ✅ | Microphone level test in the UI |
| F-36 | ⬜ | Actively select the audio source |
| F-37 | 🔶 | Time and date configuration |
| F-38 | ✅ | Storage limit by free disk space |
| F-39 | 🔶 | Software update through the UI |
| F-40 | ✅ | Restart and shutdown through the UI |
| F-41 | ✅ | Access protection for settings |
| F-42 | ⬜ | External platform connection (e.g. BirdWeather) |
| F-43 | 🔶 | Extended log view |
| F-44 | ✅ | Detection deduplication (repeat interval) |
| F-45 | ✅ | Presets (visibility/feature flags) |
| F-46 | ⬜ | Preset export/import via code/QR (deferred) |
| F-47 | ✅ | Weather entry (structured, per day/Pi) |
| F-48 | ✅ | Weather filter in the overviews |
| F-49 | ✅ | Units & formats (DE/US) |
| F-50 | 🔶 | Research mode (bird info can be shown/hidden) |
| F-51 | ⬜ | Private notes in the PWA |
| F-52 | ⬜ | Weather automatically from an internet weather service |
| F-53 | ⬜ | Additional sensors on the Pi |
| F-54 | ⬜ | Load test with several simultaneous clients |
| F-55 | 🔶 | Device discovery and reachability (without Bluetooth) |
| F-56 | ✅ | Animal group filter |
| F-57 | ✅ | Light/dark toggle per device |
| F-58 | ✅ | Day heatmap species × hour |
| F-59 | ⬜ | "Newly discovered" markers and weekly review |
| F-60 | ⬜ | Species accumulation curve |
| F-61 | ⬜ | Calendar heatmap per species |
| F-62 | ⬜ | 24-hour bird clock |
| F-63 | ⬜ | Weather comparison view |
| F-64 | ⬜ | Live spectrogram (in the browser) |
| F-65 | 🔶 | Filter bar and filters for "All detections" |
| F-66 | 🔶 | Page "Species" with a species page |
| F-67 | ✅ | Statistics with sections one below the other (trend analysis) |
| F-68 | 🔶 | Overview made of widgets |
| F-69 | 🔶 | Customize the overview per device |
| F-70 | ⬜ | Default overview of the station in the preset |
| F-71 | 🔶 | Installation via one-liner or SD image |
| F-72 | 🔶 | Protection levels and protected settings areas |
| F-73 | 🔶 | Setup via the hotspot with restart and reachability notice |
| F-74 | ✅ | Identify device (LED blinks) |
| F-75 | ⬜ | Update of BirdNET model, sidecar and system files through the UI |
| F-76 | ✅ | Morning chorus "Who sings first?" |
| F-77 | 🔶 | Station calendar (days of the year) |
| F-78 | 🔶 | Records and streaks |
| F-79 | ✅ | Activity curve today |
| F-80 | ✅ | Day heatmap: total row and sum column |
| F-81 | 🔶 | New design: colors "Moss Fern", divider style, text navigation, compact detection rows with spectrogram player |
| F-82 | 🔶 | Fonts: logo in Comfortaa, heading and text font selectable per device |
| F-83 | 🔶 | Device notices for feedback from testers |
| F-84 | 🔶 | Feedback page (GitHub issues and report) |

---

## Part A – Implemented features

### F-01 ✅ Onboarding wizard (setup mode)

Guided setup without a terminal, onboarding only. Until `setup_completed=true`, `/` delivers the wizard; captive portal paths lead there, and after completion `/setup` redirects to the app.

- **Flow:** language choice; device name (saved when leaving the field); location (F-32); Wi-Fi and hotspot as the same panels as in the settings (no duplicate network logic, warning on an unsaved password); completion with a summary, a short microphone test (F-35) and "Start bird detection after completion" (default on; `POST /api/setup/complete {startAnalysis}`). The hotspot priority cannot be changed in the wizard (stays 0 = emergency).
- **Device name:** applied as the OS hostname on completion (`hostnamectl`, `/etc/hosts`, Avahi restart). If the wizard was opened via the old `.local` name, it then jumps to the new address.
- **Components:** `static/app/setup.js` (texts via i18n), `internal/web` (`ui.go`, setup endpoints), `internal/config`, `internal/system`.
- **Acceptance (met):** wizard in a few clear steps; configuration persistent; after completion the app shell appears; `POST /api/setup/reset` resets.
- **Extensions:** server-side step state (survives a refresh); audio source selection as a setup step (F-36); unique default names, web name, password step and completion with restart (F-73).

### F-02 🔶 Hotspot fallback and captive portal

Access point as a permanent rescue path with a lower priority than known Wi-Fi networks. Hotspot and captive portal are implemented; whether the portal opens by itself on iOS and Android is not verified on hardware (see "Open").

- **Hotspot supervisor (changed 2026-12-03):** NetworkManager never starts the hotspot itself, its profile has `autoconnect=false`. NetworkManager may autoconnect an access point at any moment, but a saved Wi-Fi only once a scan has seen it: with autoconnect on, the hotspot won at every boot (and an open hotspot again at every start of the app, which recreates it), and a Pi Zero 2 W with a reachable, saved Wi-Fi stayed in the hotspot. NetworkManager still joins reachable saved Wi-Fi networks on its own; the supervisor in `internal/system/hotspot_return.go` (real mode only) does the rest:
  - **Start:** if `wlan0` is found without a connection twice in a row, 20 s apart (first check 15 s after the start of the app, then every minute), it starts the hotspot. Also when the connected Wi-Fi does not rank above a hotspot priority above 0 (the order the settings promise).
  - **Return:** while the hotspot is active, every 5 min (`SMARTFINCH_HOTSPOT_RETURN_MIN`; `0` = only on a trigger) it tries the saved Wi-Fi networks with a priority above that of the hotspot (hotspot priority 0, the default, ranks below every saved Wi-Fi, also an Imager profile with priority 0; hotspot priority 10 = never switch), best first. It asks NetworkManager for a scan (`nmcli device wifi list --rescan auto`, the same scan as the settings' search), which runs with the hotspot up: on a Pi Zero 2 W the search in the settings lists current networks while the phone is in the hotspot (checked 2026-12-03). It joins only networks in range with a signal from 25 % (NetworkManager's scale, about −85 dBm), also with devices in the hotspot; they may lose the hotspot for a moment during the scan, as the settings' search warns. Hidden networks never appear in a scan, and a failed scan says nothing: then it joins without a scan (`nmcli connection up`, up to 60 s per network without hotspot), and only while no device is connected to the hotspot (`iw dev wlan0 station dump`). During the initial setup there is no switch as long as a device is connected to the hotspot (the wizard is probably running there). If all candidates fail (wrong password, network gone again), the hotspot restarts and the next try waits twice as long (up to 60 min). Before, the check scanned with `iw … scan ap-force`, which needs a driver feature (AP scan) that the Broadcom chips of the Raspberry Pis (brcmfmac) do not announce.
  - **Trigger:** completing the setup and saving a Wi-Fi after the setup (`POST /api/setup/complete`, `POST /api/setup/network`) start a round 10 s after the response, also with devices in the hotspot and with returning disabled, and reset the backoff. The settings message after saving says so ("If the emergency hotspot is on, Smartfinch tries the Wi-Fi within a few seconds …").
  - **Profile:** `ConfigureHotspot` restarts a hotspot that was active before the rewrite (the wizard saving the hotspot password is connected through it). Older profiles get `autoconnect` switched off when the supervisor starts.
  - Switches, failures and scan errors (once) are in the journal.
- **Open hotspot (fixed 2026-11-03):** the profile has no `[802-11-wireless-security]` section. Until then it contained `key-mgmt=none`; in NetworkManager that is WEP and requires a key that nobody supplies on a device without a logged-in user. The open hotspot, i.e. also the one at first boot, therefore never started. The fix is not verified on hardware.
- **Captive portal (implemented 2026-11-04):**
  - **Fixed hotspot address:** the hotspot profile sets `address1=10.42.0.1/24` (`system.HotspotAddress`); previously NetworkManager chose the address itself, usually the same one.
  - **DNS only in the hotspot:** the drop-in `/etc/NetworkManager/dnsmasq-shared.d/smartfinch-captive.conf` (`address=/#/10.42.0.1`) answers every name with the hotspot address. NetworkManager reads the directory only for the dnsmasq of shared connections, i.e. only in the hotspot; the Wi-Fi client stays untouched. It takes effect from the next hotspot start. This way the check requests of iOS, Android and Windows (`captive.apple.com`, `connectivitycheck.gstatic.com`, `www.msftconnecttest.com`) reach the Pi.
  - **Port 80 (decided 2026-11-04: always):** the app always listens on ports 80 and 8080 (`SMARTFINCH_ADDR=:80,:8080`, F-55), in the Wi-Fi as in the hotspot. Only DNS redirection and portal forwarding are limited to the hotspot.
  - **Redirect:** a middleware in `internal/web` (`captivePortal`, `discovery.go`) checks the local address of the connection. If the request came via `10.42.0.1` and is a portal path (`/generate_204`, `/hotspot-detect.html`, `/ncsi.txt` and others) or its host names a foreign site (a name with a dot, not `.local`, no IP), it answers with 302 to `http://10.42.0.1/` (`no-store`). The system then opens its sign-in window with the app: before the initial setup the wizard, afterwards the overview (decided 2026-11-02). Own names (`smartfinch-pi.local`, web name, IP) go through normally in the hotspot.
  - **"Unlock the normal browser" (added 2026-11-04 as a primary "Done", secondary and renamed 2026-12-07 because, above every wizard step, it read as finishing the setup):** as long as the Pi answers the check with the portal, the hotspot counts as "no internet": iOS lets other apps into the Wi-Fi only after "Use Without Internet", Android sends the traffic over cellular when mobile data is switched on. The normal browser therefore often did not reach the app. Above the wizard and every app page, hotspot clients see the notice "Connected to the hotspot" with the secondary button "Unlock the normal browser" (`static/app/portal.js`, `GET /api/portal`, `POST /api/portal/accept`). After that, the Pi answers this client's checks the way the system expects with internet (`writeOnline`: 204 for Android, the success page for Apple, `Microsoft Connect Test`/`Microsoft NCSI` for Windows, `success` for Firefox), and the page reloads so that the sign-in window checks again. Foreign pages and `/redirect` still lead to the app. The client's IP is remembered only in memory, until one hour after its last request via the hotspot (about one DHCP lease) and until the service restarts; at most 1024 entries. Usable without sign-in, it only changes the responses for this client.
  - **Limits of "Unlock the normal browser":** the phone then considers the hotspot a Wi-Fi with internet; as long as it is connected, other apps and web pages do not work, not even over cellular. Android additionally checks via HTTPS (`https://www.google.com/generate_204`), which the Pi cannot answer: instead of "connected", Android probably reports "limited connectivity" and asks whether it should stay connected (with "Yes" it uses the hotspot). Whether the iOS sign-in window shows "Done" after reloading is not verified on hardware.
  - **Unchanged in the Wi-Fi:** before setup is complete, portal paths redirect to `/setup`, afterwards they report "online" (since 2026-11-04 with the same system-appropriate responses as after "Unlock the normal browser"; previously the text "Smartfinch Pi is online", which Apple does not recognize as success).
  - **Limit:** iOS and Android open the page in a mini browser with its own cookies that closes when left. That is enough for the wizard and a quick look; for continuous use, open the address in the normal browser. Whoever chooses "Cancel" instead of "Done" in the mini browser must confirm "Use Without Internet", depending on the system, otherwise the phone disconnects from the hotspot. Because all names point to the Pi in the hotspot, hotspot clients have no internet even if the Pi is online via a LAN cable (previously NetworkManager forwarded their traffic in that case).
- **Components:** `internal/system` (`hotspot_return.go` supervisor with `TriggerHotspotReturn`, `hotspot_access.go`, hotspot profile in `adapter.go`), `internal/web` (`discovery.go`, portal paths in `ui.go`, trigger in `handleSetupComplete`/`handleSetupNetwork` in `server.go`), `static/app/portal.js` (notice with "Unlock the normal browser" in `app.js` and `setup.js`), `components/network.css`, `main.go` (several listeners, hotspot bootstrap, start of the return check), `deploy/networkmanager/smartfinch-captive.conf`.
- **Tests:** `discovery_test.go` (redirect only via the hotspot address, portal paths and foreign hosts, own names and Wi-Fi unchanged; "Unlock the normal browser": responses per system, other clients and foreign pages still in the portal, status per client, 409 from the Wi-Fi, expiry after one hour without a request, upper limit), `ui_test.go` (notice in both shells), `hotspot_access_test.go` (drop-in points to `HotspotAddress`, unit listens on port 80), `adapter_test.go` (profile with a fixed address and `autoconnect=false`), `hotspot_return_test.go` (start without connection after the grace, priority below the hotspot, return after a scan only to a network in range and from 25 % signal, join without a scan when the scan fails or the network is hidden, waiting for hotspot clients, trigger despite clients, backoff, disabled return, run loop with trigger), `server_test.go` (`TestWiFiSwitchTriggeredOnCompletionAndLaterSaves`), `main_test.go` (listener list, preferred port).
- **Acceptance:** the hotspot starts without a reachable Wi-Fi; open and password-protected AP configuration; the AP cannot be deleted by accident; with a reachable saved Wi-Fi, the Pi joins it at boot and after the setup; if a saved Wi-Fi is reachable again, the Pi leaves the hotspot without a restart. Met in software (tests with faked NetworkManager). On hardware (Pi Zero 2 W, 2026-12-07) the join after the setup and after a reboot are checked; the hotspot start by the supervisor and the return are open (see "Open").

**Open: check the hotspot supervisor on hardware**

- **Acceptance criteria:** on a Pi Zero 2 W with the SD image: (1) without a saved Wi-Fi the hotspot appears within about a minute after the app starts; (2) after the wizard with a saved Wi-Fi, the Pi joins it about 10 s after "Complete setup"; (3) after a reboot with the Wi-Fi in range it joins the Wi-Fi, not the hotspot; (4) with the router off it opens the hotspot within two minutes, and returns within about 5 min after the router is back, also with a phone in the hotspot.
- **Checked 2026-12-07** (maintainer; Pi Zero 2 W, SD image `v0.1.0` flashed without an Imager Wi-Fi, the supervisor deployed over the hotspot before the wizard): (2) the Pi left the hotspot for the Wi-Fi after "Complete setup" (time not measured); (3) met. Open: (1), because the hotspot of that first boot was still started by `v0.1.0`; (4), with and without a phone in the hotspot.
- **To check:** `journalctl -u smartfinch | grep -i -E "hotspot|WLAN"` (`hotspot started`, `saved WLAN … in range … switching`, `left the hotspot`; for failures `joining WLAN … failed` with the nmcli message), `nmcli -g connection.autoconnect connection show hotspot` (`no`).

**Open: check the captive portal on hardware**

- **Acceptance criteria:** an iOS and an Android phone automatically open the wizard (before setup) or the overview (afterwards) when connecting to the hotspot; nothing changes in the Wi-Fi (automatic opening confirmed on one phone on 2026-11-04, not on both systems). After "Unlock the normal browser", the normal browser opens `http://10.42.0.1`, on Android also with mobile data switched on (after confirming the limited connectivity).
- **To check:** resolution via the drop-in (`nslookup captive.apple.com 10.42.0.1` from a hotspot client), the service listens on port 80 (`ss -ltnp`), behavior of the mini browsers (iOS, Android, Windows), "Unlock the normal browser" on iOS and Android.

- **Extensions:** configurable fallback timeout; UI notice in AP mode that no internet is available.

### F-03 ✅ Wi-Fi profile management

Several profiles with unique priorities; merge of system-known (NetworkManager) and app-managed profiles; scan with signal strength; test before applying; hidden networks manually.

- **In the app:** Settings → Network → "Wi-Fi": saved profiles in connection order (every NetworkManager client profile, also one without a file in `/etc/NetworkManager/system-connections`, such as the netplan profile `netplan-wlan0-<SSID>` that Raspberry Pi Imager creates through cloud-init on Trixie; the hotspot supervisor of F-02 uses the same list) (↑/↓ instead of drag & drop, keyboard-operable), badges connected/password/hidden, "Change password", "Add Wi-Fi" with a network search; "Emergency hotspot" with name/password (a protected hotspot is never saved as open by accident – the password must be entered again). Write access via the `/api/setup/*` endpoints, protected after setup (F-41). Saving changes **every** NetworkManager client profile with this SSID, whatever it is called (Raspberry Pi Imager creates `preconfigured`), by UUID; only an unknown Wi-Fi gets a new profile, the hotspot (`mode=ap`) is never changed. A new password takes effect from the next connection (no connection switch on saving). "Save order" writes the priorities 10, 9, … first as `connection.autoconnect-priority` into every client profile of the SSID and only then into the config; if NetworkManager refuses, the config keeps the order in which the Pi actually connects. In real mode, `connectedSsid` reports only the real connection; in hotspot operation the UI shows "Emergency hotspot active".
- **Components:** `internal/system`, `internal/config`, `internal/web`, wizard UI and settings (`pages/settings-network.js`).
- **Acceptance (met):** create, change, prioritize, test; secrets go only to the OS layer (only "configured" flags in the config); `/api/state` shows SSID/IP/mode.
- **Extensions:** deleting profiles through the UI (endpoint still missing; confirmation + settings protection); display of the connection quality during operation.

### F-04 ✅ BirdNET detection pipeline

Duty-cycle capture → FIFO queue (depth 1) → runner (HTTP sidecar/CLI/TFLite) → batched SQLite persistence + in-memory ring. Full description: `birdnet-pipeline.md`.

- **Components:** `internal/birdnet`, `internal/audio`, `deploy/birdnet/`.
- **Acceptance (met):** a reference recording (blackbird) is detected with confidence > 0.9; the UI stays responsive during analysis; backoff on runner errors; `droppedJobs` instead of a backlog.
- **Extensions:** F-26 (species lists, implemented), F-27 (species thresholds), F-29 (human detection), F-44 (window dedup).

### F-05 ✅ Audio retention with janitor

3 s clips exactly matching the inference window; optional caps by age (`audio_retention_days`) and count (`audio_max_clips`), both 0 = off by default, plus a reserve of free storage (F-38) that bounds the recordings on its own; eviction strategy `oldest`/`lowest_confidence`; grace period until the DB flush; orphaned files are removed.

- **Rare species:** with the count limit, the newest recording of each species is deleted last, so that a frequent class does not displace the only recording of a rare species (`AudioClips` returns the species per clip for this).
- **Deleted recordings:** clips deleted by the janitor set `audio_evicted = 1`; the card then says "Recording deleted automatically – the storage limit was reached" instead of "No recording saved". Filtered and merged detections (F-56, F-44) create no clip.
- **Components:** `internal/birdnet` (`retention.go`, `persistence.go`), settings UI.
- **Acceptance (met):** new recordings are never blocked; caps are enforced; the detection is kept after the audio is deleted.
- **Extensions:** exclude favorites from purging (F-23); species-specific retention rules (F-28).

### F-06 ✅ Spectrograms (on demand, cached)

The sidecar renders STFT PNGs in dB (contrast from the noise floor to the 99.5 % percentile, gamma 0.65 for quiet calls, color scale "Fern & Sun") without Matplotlib/PIL; cache under `SMARTFINCH_SPECTROGRAM_DIR`; display from 250 Hz; rendering capped at 12 s; the frontend loads lazily (IntersectionObserver, max. 2 in parallel). `PruneSpectrogramCache` removes images without a recording after every eviction of the janitor and at startup.

- **Components:** `deploy/birdnet/birdnet_server.py` (`/spectrogram`), `internal/web` (endpoint + cache), `detection.js`.
- **Acceptance (met):** first render ~0.5 s, cached ~0.05 s; no bottom-edge artifact; fast scrolling does not flood the Pi.
- **Extensions:** zoom/detail view; adjustable color palette.

### F-07 ✅ Detection views (home + all detections)

The overview (home) shows the status and below it blocks such as the "Today" numbers and the latest detections (F-68); "All detections" shows the paginated history with a selectable page size. Both use the reusable detection card.

- **Row (since F-81):** play button, species name, scientific name, small spectrogram preview, confidence as three bars + percent (word for screen readers and in the tooltip: "Very likely" from 90 %, "Likely" from 75 %, otherwise "Possible"), time (older days with the date) and an expand button. Expanded: spectrogram player, technical details (confidence, date, analysis window, overlap, microphone, location) in one line, link "More about this species ↗" (preset flag `show_species_info`) and a trash button; it opens a dialog "What should be deleted?" with "Delete recording only" (only if a recording exists), "Delete detection" (red, "for good") and "Cancel" (focused). The choice in the dialog is the confirmation. The button is dropped with the preset flag `allow_inputs` = off and without the area `detection_delete` (F-72). Details in F-81.
- **Block species (F-26):** with the area `analysis`, the dialog additionally offers "Block {species}" (only for detections with a scientific name), in the order "Delete recording only", "Block {species}", "Delete detection" (red); the title is then "What should happen?", the `aria-label` of the button "Delete or block: {species}" (or "Block: {species}" if only blocking is allowed). The trash button appears as soon as deleting (`detection_delete`) or blocking (`analysis`) is allowed, and the dialog shows only the allowed choices. After blocking, the card disappears; the page reloads (overview: all blocks). Errors when deleting or blocking appear below the card's actions instead of in an `alert()`.
- **Overview:** banner only when action is needed (paused with "Start now", no microphone, error, test mode); numbers, charts and cards are widgets (F-68).
- **Components:** `pages/home.js`, `home-widgets.js`, `pages/detections.js`, `detection.js`, `api.js`, detections API.
- **Acceptance (met):** pagination via `{items,total,limit,offset}`; audio streaming with Range; cards identical everywhere.
- **Extensions:** filters (species, period, confidence) in the history (worked out as F-65); favorites toggle on the card (F-23).

### F-08 ✅ Statistics page (basic)

Time buckets (daily/weekly/monthly/yearly) as bars + table. Cached server-side for 60 s. The species list with totals and "last … ago" and the former species drilldown have been the page "Species" with a species page (F-66) since 2026-11-16; the same species queries (`AllSpecies`, `DetectionsBySpecies`) supply them.

- **Time:** bucket boundaries in the viewer's local time (`utcOffset`). Bars with number values, date/month labels in the UI language, weeks by format region (F-49).
- **Operation:** bars and table are the "Trend" section of the statistics (F-67), the period is in the address (`#/statistics?…&period=weekly`). The preset flag `show_charts` = off hides the bars (the table stays).
- **Components:** `pages/statistics.js`, statistics API, SQLite aggregations; species list and species page in `pages/species.js` (F-66).
- **Acceptance (met):** responsive on the Pi Zero 2 W.
- **Extensions:** F-20 (overview statistics with sparklines), F-21 (annual profile per species), F-25 (PDF export), part D (F-58…F-64); days without a detection as empty bars (fill in zero values server-side; today they are missing).

### F-09 ✅ Settings page and analysis control

System status (BirdNET, audio, CPU/RAM/temperature, "Running for"), one start/pause button with a live indicator, analysis & storage settings (minimum confidence as a % slider, record/pause with the display "The microphone listens 75 % of the time", overlap with a warning > 1.5 s, retention, location), error log panel.

- **Structure:** five tabs General · Device · Network · Security · Analysis. The tab is in the URL (`#/settings?tab=network`); notices on the start page jump directly to the matching tab. Location, analysis and storage are separate forms that each change only their own fields (patch on a fresh state).
- **Defaults:** one set of defaults in `internal/config` (15 s recording / 5 s pause / 0.7 / overlap 0); the form has no fallback numbers of its own.
- **Components:** `pages/settings.js`, `/api/settings/runtime`, `/api/analysis/*`, `/api/birdnet/logs`.
- **Acceptance (met):** changes take effect without a restart (the worker reads the config per cycle); stored persistently.
- **Extensions:** time/date (F-37).

### F-10 ✅ PWA basics

Manifest, icon, service worker, installable shell; the app works locally without internet.

- **Components:** `internal/web` (manifest/SW/icon handlers), `static/`.
- **Acceptance (met):** "Add to Home Screen" possible; starts in full screen.
- **Known limit:** the service worker registers only in a secure context (HTTPS/localhost) – **not** via `http://<host>.local` on real devices. Offline caching is therefore not guaranteed in V1; "installable icon" remains the honest claim (no HTTPS in V1).
- **Extensions:** offline display of the last known data with a clear offline marker (only useful once the secure context question is solved).

### F-11 ✅ Status, health and audio endpoints

`/healthz`, `/api/birdnet/status|health|logs`, `/api/audio/sources|status`, SSE `/events`. USB microphone discovery via `/proc/asound` with a background monitor.

- **Components:** `internal/web`, `internal/audio`, `internal/birdnet`.
- **Acceptance (met):** `lastCaptureRms` allows diagnosing a silent microphone; health distinguishes runner and microphone readiness.
- **Extensions:** F-34 (extended metrics + realtime/backlog display).

### F-56 ✅ Animal group filter (birds only, never noises and humans)

Besides birds, BirdNET v2.4 also knows some mammals, insects and amphibians (almost all North American, in Europe mostly false alarms such as "Green Frog"), plus human sounds and technical noises (Siren, Engine, Gun, Fireworks, Power tools, Noise, Environmental). Without a filter they flood the list, the statistics and the recording limit.

- **Assignment:** `internal/birdnet/taxa.go` assigns every class to a group (`ClassifyTaxon`: bird, mammal, insect, amphibian, human, noise). The tables are derived from the BirdNET label files; a test checks them against `de.txt`/`en_us.txt` if the model is available locally.
- **Config:** `include_mammals`, `include_insects`, `include_amphibians` (default off). Humans and noises are never stored.
- **Effect:** the filter applies in the worker **before** storing (no DB entry, no clip); the counter "Filtered out" is in the system status.
- **UI:** Settings → Analysis → "Detected animal groups" with switches. Detections already stored that are now excluded are listed there and can be deleted (`GET`/`DELETE /api/detections/excluded`); the overview points this out once. Cards of non-bird species carry a group badge. The hint below the switches calls them "rather for trying out": the v2.4 range model has no data for non-birds (F-32); they only become useful with BirdNET+ V3.0, which is still too heavy for the Pi Zero 2 W (as of 2026-11-17).

**Affected components:** `internal/birdnet` (taxa, manager, SQLite `DeleteSpecies`), `internal/config`, `internal/web`, `pages/settings.js`, `pages/home.js`, `detection.js`.

**Dependencies:** F-04; related to F-26 (species lists), F-29 (humans) and F-32 (location/season filter).

**Acceptance criteria (met):**
- By default only birds are stored.
- Mammals, insects and amphibians can be switched on individually; sirens and humans never.
- Old data is visible and can be deleted with one click; clips still used by other detections stay.

**Extension options:** none planned.

---

## Part B – Open backlog

### F-20 🔶 Statistics overview with activity sparklines

Overview modeled on the Cornell BirdNET AMI platform: most active species of a selectable period, per species a preview image, common + scientific name, absolute detection count, horizontal frequency bar (most frequent species = 100 %, the rest proportional), sorted in descending order.

**Status 2026-11-20:** the statistics page no longer has its own view for this (the "Time of day" tab was removed on 2026-11-20, F-67). The activity rows (`activityRow()` in `widgets.js`: frequency bar + sparkline) are shown by the overview block "Most active species" (F-68, today or 7 days), the sparkline alone by the species page (F-66, last 30 days). Endpoint `GET /api/statistics/species-activity` (`SpeciesActivityRange` in `internal/birdnet`, cached for 60 s, the weather filter F-48 applies; also feeds the heatmap F-58 and "Who sings first?" F-76), sun times calculated locally via the NOAA equations (`internal/birdnet/sun.go`) for the middle day of the period, sparkline widget `sparkline()` in `widgets.js` (24 hour cells, night bluish, day light beige (`--color-spark-*`), bar centered on the cell, ☼/☽ as markers above). Row → species page (F-66, via `speciesHref`). **Open:** freely selectable period (Today / 7 days / 30 days / 1 year) with all species, no longer available since the tab was dropped; species images (placeholder = initial, F-22); response time with 100,000 detections on the Pi Zero 2 W not measured; hours and sun times use the viewer's *current* UTC offset – across a daylight saving time change, parts of the period are off by one hour.

**Technical requirements**

- One sparkline per species: 24 bars for the hours 0–23, height = detections per hour, normalization **per species** (highest hourly activity = max. bar); no axes/grid/numbers; height ~40–60 px; own SVG solution, no chart library.
- Sunrise/sunset: ☼ at the sunrise time, ☽ at the sunset time on the sparkline, calculated from the location (`location`, F-32 for lat/long) and the chosen date/period; calculated locally (e.g. NOAA algorithm in Go), no external service.
- New aggregation query: detections per species per hour in the period (index `idx_detections_timestamp` is sufficient); cache the result like the statistics (60 s).
- Subtle colors: light day-phase backgrounds, a dark accent color for activity, consistent across all species (tokens from `static/styles/tokens/`).
- Species images: placeholders at first (source open, see clarification points), displayed via the F-22 infrastructure.

**Affected components:** `pages/statistics.js` (or a new page + route in `nav.js`), `api.js`, `internal/web` (new endpoint, e.g. `GET /api/statistics/species-activity?from=&to=`), `internal/birdnet` (aggregation), `widgets.js` (sparkline widget, reusable).

**Dependencies:** F-08 (exists); location with coordinates (F-32) for sun times; F-22 for real images (placeholders allow starting without).

**Acceptance criteria**

- Period selectable; species sorted in descending order by detections; bars scaled relative to the most frequent species.
- The sparkline shows the hourly pattern per species; sun/moon at the correctly calculated position (±10 min).
- Response time of the endpoint < 1 s on the Pi Zero 2 W with 100,000 detections; the UI stays responsive.
- Answers at a glance: most frequent species, time-of-day activity, diurnal/crepuscular/nocturnal, pattern differences between species.

**Extension options:** comparison view of two periods; profile on the species page (F-22); the species page (F-66) shows the same sparkline for the last 30 days; export of the view as PDF (F-25). The same data (`hours[24]`, `sun`) feeds the day heatmap (F-58) and the bird clock (F-62).

### F-21 ⬜ Annual profile of individual species (weekly bars + eBird reference)

Seasonal activity of a species over a year: a combination of bars (weekly BirdNET detections) and a dashed line (regional eBird checklist frequency as the seasonal expectation).

**Technical requirements**

- X axis: 48–52 calendar weeks, equally wide, labels only at intervals (e.g. every 4 weeks); no Y axis, no exact values, minimalist.
- Bars scaled relative to the species' most active week in the period; dark accent color.
- eBird line scaled to the same relative height; data source: locally stored frequency data (define the import format, e.g. JSON per species/region) – **no online requirement at runtime**.
- Vertical red "today" line at the current calendar week, labeled above.
- New query: detections per species per ISO calendar week.

**Affected components:** species page in `pages/species.js` (F-66), new endpoint (e.g. `GET /api/species/{key}/yearly`), `internal/birdnet` (aggregation), `widgets.js`, optionally `data/` (eBird frequency files).

**Dependencies:** F-08; the eBird reference is optional – the chart must work without reference data (leave out the line); region from the location (F-32).

**Acceptance criteria**

- The chart shows weekly bars + the today line; with reference data available, also the dashed line.
- Answers: when is the species active? Does the activity match the seasonal expectation? Are migrant/breeding/resident patterns recognizable? Is the local vs. regional deviation visible?
- Understandable without studying a legend; readable on mobile devices.

**Extension options:** multi-year comparison; time-of-day dimension via the calendar heatmap (F-61); automatic eBird data retrieval as an optional online feature (F-42 pattern: deliberate activation).

### F-22 ⬜ Species profiles

Image and short description per species on the species page from F-66 (route `#/species/{key}`; F-66 supplies names, key figures and detections).

**Technical requirements**

- Profile data as a local, maintained resource (e.g. `data/species/{key}.json` + image); images and texts are placeholders at first (sources open, see clarification points; mind the license).
- The image replaces the placeholder in the header of the species page, the description stands below it; both are dropped with `show_species_info` = off (F-50). The F-21 annual profile is a separate section of the same page.

**Affected components:** `pages/species.js` (from F-66), `api.js`, new endpoint for profile data, `data/`.

**Dependencies:** F-66; F-21 optional.

**Acceptance criteria:** missing profile data degrades cleanly to placeholders; with `show_species_info` = off neither image nor description appears, the species page itself stays.

**Extension options:** audio sample calls; distribution maps; links to external portals (optional, F-42 principle).

### F-23 ⬜ Favorites

Mark detections as favorites; favorites survive automatic purging; own view/filter.

**Technical requirements**

- The DB column `is_favorite` already exists; add an endpoint (e.g. `POST /api/detections/{id}/favorite` with body `{favorite: bool}`); persister method + ring buffer update.
- The janitor (F-05) must exclude favorite clips from age and count eviction; the count cap counts favorites separately or excludes them (document it!).
- UI: star toggle on the detection card (`detection.js`, so it works everywhere); filter "favorites only" in "All detections".

**Affected components:** `internal/birdnet` (`sqlite.go`, `retention.go`), `internal/web`, `detection.js`, `pages/detections.js`.

**Dependencies:** F-05, F-07 (both exist).

**Acceptance criteria**

- Marking/unmarking without a reload; state persistent; clearly marked.
- Favorite audio is never evicted by the janitor (test: set the cap to 1, the favorite stays).
- The favorites list can be sorted and searched.

**Extension options:** favorites export (F-24); note field per favorite.

### F-24 ⬜ Data export (CSV/JSON)

Export detections locally, without a cloud.

**Technical requirements**

- Endpoint `GET /api/export?format=csv|json&from=&to=&species=` – streams directly from SQLite (no full load into RAM); CSV with stable column names (document the schema).
- UI: export area (settings or statistics) with a period/species filter; download via the browser.

**Affected components:** `internal/web`, `internal/birdnet` (query with filters), `pages/settings.js` or `pages/statistics.js`.

**Dependencies:** none open.

**Acceptance criteria:** the export respects the date range and species filter; exporting 100,000 rows without blocking the UI and without a RAM peak; the file is downloaded locally.

**Extension options:** include audio clips as a ZIP; scheduled automatic export to USB/network drive.

### F-25 ⬜ PDF export of statistics views

Create reports (day/week/month/year) locally as PDF and download them.

**Technical requirements**

- Generated **client-side in the browser** (spare the Pi's CPU; no cloud); configuration overlay: statistics type + period selection, species selection (all / selected / top N).
- The PDF contains at least: a meaningful heading, the report period, the chosen filters, the statistical key figures/charts.
- Document the library decision (lightweight; bundled locally, no CDN – offline requirement).

**Affected components:** `pages/statistics.js`, new export module in the frontend; backend only the existing statistics APIs.

**Dependencies:** F-08 exists; useful only after F-20/F-21, because the scope and presentation of the statistics define the report content.

**Acceptance criteria:** export reachable via a button; the selection of statistics, period and species takes effect correctly; the PDF is created without external services; the Pi stays responsive.

**Extension options:** recurring reports; templates/branding.

### F-26 ✅ Species lists: allowed and blocked species

Two lists per station determine which species are stored: the **species list** (allowed species, e.g. the garden birds of a project) and the **blocked species** (e.g. when a squeaking door is always detected as a tawny owl). In code and API they are called `allow` and `block`, never "whitelist"/"blacklist".

**Technical requirements**

- **Config:** `runtime.species_lists` = `{mode, allow, block}`; entries `{scientific_name, added_at, source}` with `source` ∈ `manual`, `import`, `detection`, no free text. Additive (no config version, no migration); a missing field becomes `{mode: "all", allow: [], block: []}`. Changeable only via `/api/species-lists`, not via `/api/settings/runtime` or `/api/settings/analysis`; `/api/state` does not output the lists.
- **Modes:** `all` (default): all species except blocked ones. `allowlist`: only species on the species list, minus the blocked ones; needs at least one entry (otherwise 400 `allowlist_empty`; a config changed by hand falls back to `all`). In mode `all` the species list is prepared but has no effect.
- **Rules:** a block wins over the species list (the lists are not cleaned against each other). Filter in the worker after the animal group filter (F-56) and before the range filter (F-32); the lists only restrict and never release anything. Dropped detections: no DB row, no clip, no live push, not in the cooldown; counter `speciesListFilteredDetections` and statistics of the dropped species (in memory only, since the start, at most 512 species). Stored detections of affected species are **hidden, not deleted** in all list, statistics and species queries (without a switch); single access by ID stays. Old rows without a scientific name are never hit by a block; in mode `allowlist` they are hidden. Human voices and noises cannot be listed (`never_stored`). At most 1000 entries per list, names up to 100 characters, import up to 64 KiB. Changes take effect without a restart. Not part of presets (F-45).
- **Panel "Species lists"** (Settings → Analysis, after "Detected animal groups", `pages/settings-species.js`): mode with a confirmation when switching to "Only species on the list" (names how many detections would be hidden); species list with a search (German, English, scientific; from the BirdNET labels, without humans, noises and switched-off animal groups; matches show "blocked" before "on the list", because the block wins), entries with date, source, number stored and badges ("blocked", "animal group off", "not expected here now" from the range model, "unknown to the model"), suggestions "Heard, but not on the list" (stored or dropped species, at most 200), import and export; blocked species with a search, "Unblock", counters (dropped since the start, hidden), suggestions "Heard, but not blocked" (stored, also hidden, or dropped species except blocked ones, species on the species list with the badge "on the species list"; "Block selected" without "Select all" and without a confirmation, because blocking only hides and can be undone individually), import and export; the suggestions show "dropped" only if something was dropped; "Delete hidden detections" with confirmation (area `detection_delete`). Errors appear in one line at the top of the panel. Status card "Species lists" (Settings → Device): "None", "{n} blocked" or "Only {n} species", below it "Dropped since start: {n}".
- **Delete dialog of the detection (F-07):** "Block {species}" as an additional choice on the trash button; source `detection`. There is no separate "Wrongly detected?" button.
- **Species page (F-66):** button "Block species" in the header (with the same choice as in the delete dialog). If a species is invisible only because of the lists, the page explains this ("This species is blocked" with "Unblock", or "This species is not on the species list" with "Add to the species list") instead of "not stored". Buttons only with the preset flag `allow_inputs` and the area `analysis`.
- **Import/export:** BirdNET format (`Scientific name_Common name`, one species per line). The import for both lists (text field or text file, UTF-8) recognizes scientific, German and English names; the preview names the recognized species (of which new to the species list or not blocked yet), lines not found and skipped (duplicate, never stored, animal group off) and offers "Add to the list" or "Block these species", or "Replace the list" (with a confirmation if species drop out or blocks are lifted). Without label files the search is off and the import takes syntactically valid names unchecked. Export as a text file with English names, sorted.
- **Protection (F-72):** reading and editing, search, import and export: area `analysis`; deleting hidden detections: `detection_delete`.

**Affected components:** `internal/config` (`specieslists.go`), `internal/birdnet` (`specieslists.go`, `catalog.go`, manager, SQLite `visible()`/`SetSpeciesView`), `internal/web` (`species_lists.go`, `detections.go`), `pages/settings-species.js`, `pages/settings.js`, `detection.js`, `home-widgets.js`, `pages/species.js`, `api.js`, `styles/components/species-lists.css`. API: `api.md` → "Species lists (F-26)".

**Dependencies:** F-56, F-32, F-72 (exist).

**Acceptance criteria (met):**
- [x] A blocked species never appears in new detections.
- [x] Mode "Only species on the list" → only these species are stored.
- [x] Changes take effect without a restart.
- [x] The UI makes the effect understandable (confirmation with a count, hints, counters, badges).
- [x] Stored detections are hidden instead of deleted and reappear after unblocking.
- [x] Deleting hidden detections only with the area `detection_delete` and a confirmation.

**Extension options:** suggestion of an annual species list from the range model or species list suggestions per region (F-32); undo message on the card after blocking; permanent statistics of the dropped detections; integration into presets after clarification point 14 / F-46; F-27 (threshold per species), F-28 (separate audio rules).

### F-27 ⬜ Thresholds per species (advanced)

Optional own confidence threshold per species; otherwise the global value applies.

**Technical requirements:** map `species_thresholds: {scientific_name: float}` in the runtime config; applied in the worker when deciding on persistence; UI marked as an advanced setting.

**Affected components:** `internal/config`, `internal/birdnet`, `pages/settings.js`.

**Dependencies:** builds on F-26; planned as a further choice "strict" in the delete dialog (shared species selection UI).

**Acceptance criteria:** a species with its own threshold uses it, all others the global one; without an entry the behavior is identical to today.

**Extension options:** automatic threshold suggestions from false-positive markings.

### F-28 ⬜ Species rules for audio storage

Determine, independently of the detection, for which species audio is kept.

**Technical requirements:** `audio_species_include`/`audio_species_exclude` in the runtime config; applied in the retention path (F-05) when deciding on the clip; the detection is stored independently of this.

**Affected components:** `internal/config`, `internal/birdnet` (retention), `pages/settings.js`.

**Dependencies:** F-05 (exists), species selection UI from F-26.

**Acceptance criteria:** rules affect only audio, never detections; the effect is described understandably in the UI; windows with several species: the clip is kept if at least one species is eligible for storage (document the rule).

**Extension options:** confidence-dependent audio rules (e.g. keep only clips > 0.9).

### F-29 🔶 Human detection (privacy filter)

Do not store recordings with human speech.

**Partial scope (2026-10-21):** the BirdNET classes `Human vocal`, `Human non-vocal` and `Human whistle` are never stored (F-56). In a window with a detected voice, even a bird detected at the same time keeps **no** recording; the detection itself stays (`Detection.NoAudio`, `selectDetections`). Limit: the minimum confidence of the analysis applies; the Go service does not see quiet voices below this threshold. **Open:** an own, lower human threshold (the sidecar would always have to supply the human score) and a notice about it in the UI.

**Technical requirements**

- BirdNET provides a `Human` class: windows with a human score above a configurable threshold → **the clip is not persisted** (decided: not stored at all instead of only hidden, clarification point 3); the window's associated bird detections stay without audio.
- Config: `human_filter_enabled`, `human_filter_threshold`; explain function and limits in the UI (no perfect protection).

**Affected components:** `deploy/birdnet/birdnet_server.py` (supply the human score), `internal/birdnet` (filter logic), `internal/config`, `pages/settings.js`.

**Dependencies:** F-04, F-05 (exist).

**Acceptance criteria:** with the filter active, no audio artifact is created on disk for windows above the threshold; behavior documented and explained in the UI; threshold configurable.

**Extension options:** deletion run for old data.

### F-30 ✅ Internationalization (German / US English)

The UI can be switched completely between `de` and `en`: Settings → General → "Language and formats"; applies device-wide, the page reloads after switching.

- **Implementation:** locales only in `internal/i18n/locales`; `ui_language` in the config (`POST /api/settings/language`); `GET /api/i18n` delivers the bundle; `i18n.js` with `t()`/`tf()` (placeholders) in all app modules and in the wizard. Date, time, numbers and relative times follow the UI language or the format region (F-49). The language of the species names is a separate setting (F-31).
- **Tests:** `TestLocalesDefineTheSameKeys` (same keys in `de`/`en`), `TestAppI18nKeysExist` (every key used exists, incl. dynamically composed ones), `TestAppHasNoHardcodedUIText` (no hard-coded texts in `text`/`title`/`placeholder`/`aria-label`/`confirm`/`alert`).
- **Limit:** the server's error messages are in English; stable error codes are missing (`architecture.md` §9).

**Affected components:** all frontend modules, `internal/web`, `internal/i18n`, `internal/config`.

**Dependencies:** none.

**Acceptance criteria (met):** switching the language in the settings affects all pages without a code change; no hard-coded strings in new modules; de and en complete.

**Extension options:** stable error codes from the server, localized in the client; further languages; RTL-capable layouts.

### F-31 ✅ Switch the language of species names

Display language of the bird species independent of the UI language: Settings → General → "Language and formats" → "Species names": "Same as the interface" (default, `species_language` = `""`), German or English.

- **Mapping in the Go process** (no sidecar restart, applies retroactively): `internal/birdnet/names.go` reads the sidecar's BirdNET label files (`de.txt`, `en_us.txt`, fallback `en_uk.txt`; directory `SMARTFINCH_SPECIES_LABELS_DIR`) when a language is first used (~6500 entries, under 1 MB per language). Every API response with `commonName` resolves the name via the scientific name (`internal/web/speciesnames.go`): detection lists, species list, drilldown, overview, live events (SSE), species list of the range model, excluded species.
- **Data:** the database stays unchanged; the stored `common_name` is the fallback if the file or the species is missing. A species stored under two names (sidecar language changed) appears once with the detections added up; statistics and overview count species by scientific name.
- **Missing file:** the settings panel warns; the app looks for the file again after a minute, without a restart. The Wikipedia link still follows the UI language.
- **Tests:** `internal/birdnet/names_test.go`, `internal/web/speciesnames_test.go`.

**Affected components:** `internal/birdnet/names.go`, `internal/web/speciesnames.go`, `internal/config`, `pages/settings.js`.

**Dependencies:** F-30 (settings UI for languages).

**Acceptance criteria (met):** switching changes the display names also for historical detections (mapping via `scientific_name`); no data loss; fallback to the stored `common_name` if the mapping is missing.

**Extension options:** user-defined alias names.

### F-32 ✅ Location with coordinates and its use

Record the location as a name + lat/long and use it system-wide, with a BirdNET species filter by place and season.

- **Coordinates:** `latitude`/`longitude` in the runtime config, only as a valid pair, rounded to two decimal places (~1 km) – enough for the range model and sun times, no exact address on the device. 0/0 counts as "not set". Browser geolocation is ruled out (needs HTTPS).
- **Map selection:** Settings → General → Location and a separate wizard step "Location". Offline map (`location-picker.js`) from bundled data (`map-data.js`, ~160 KB, loaded only when opened): country borders worldwide, states/cantons in DACH, rivers and lakes in Europe, ~1800 places (DACH from 15,000 inhabitants, otherwise large cities) with German and English names. Tapping sets the location; dragging/pinching/plus-minus/Ctrl+mouse wheel zoom; arrow keys and Enter operate the map by keyboard. The place search ignores case, accents and spelled-out umlauts ("koeln") and prefers larger places. The status line names the nearest place ("near Munich"), a circle (~12 km) shows the required accuracy (10–25 km are enough). Coordinates can be entered by hand or pasted as "52.52, 13.40". No tile servers: works in the hotspot without internet, the station's location is not sent to any map service. Map data: Natural Earth (public domain), GeoNames (CC BY 4.0, attribution in the map); regenerate with `tools/mapdata/build_map_data.py`.
- **Range filter:** the sidecar runs the BirdNET meta model (`meta-model.tflite`, input lat/lon/week 1–48, output 6522 probabilities) offline (`POST /species`). It loads it only when needed and releases it again after 60 s without a request (512 MB RAM); raw values are cached per place and week. The worker fetches the list about once a week and, before storing, discards **birds** that are not expected there at this time of year (`range_filter_enabled`, default on; `range_filter_threshold`, default 0.03 as in BirdNET-Analyzer, 0.01–0.99). It does not filter mammals, insects and amphibians (no eBird data; own switches, F-56). The switch affects only new detections.
- **Hiding stored ones:** the option "Also hide detections of such species stored before" (`range_filter_hide_stored`, default off, only with the filter active) hides stored birds that are not expected there in the week of their detection – lists, species pages, statistics, overview. Nothing is deleted; switching off or another location shows them again. The location panel and system status name the number ("5 older detections of 4 species are hidden").
- **Fail-safe:** without coordinates, without the meta model or with an unreachable sidecar, nothing is discarded. Failed attempts are cached for 2 min; saving in the settings retries immediately.
- **Visibility:** status in the location panel ("active: N species expected (2nd week of October)", "needs coordinates", "not available" with the cause) and as the card "Species filter" in the system status incl. the counter `rangeFilteredDetections`. "Show expected species" lists the species of this week with their probability, marks those already heard and names stored birds that are not expected now.
- **Deviation:** the field `location` stays the station name (no conversion to `location_name`). Sun times (F-20/F-49) and regional expectations (F-21) can use the coordinates but do not belong to this feature.

**Affected components:** `internal/config`, `pages/settings.js`, `setup.js`, `location-picker.js`, `map-data.js` (+ `tools/mapdata/`), `deploy/birdnet/birdnet_server.py` (meta model).

**Dependencies:** none.

**Acceptance criteria (met):** coordinates can be set and changed manually and on the map, during setup and in the settings; the UI explains the benefit and the required accuracy; functions that need the location degrade cleanly without it (feature off, notice on).

**Extension options:** automatic species list suggestions per region (→ F-26).

### F-33 ✅ Live updates for detections

New detections appear on home without a reload.

- **Server:** manager hook `SetDetectionListener` (fires after the ring insert + persister handover, outside the lock); broadcast hub in `internal/web/events.go` (`PublishDetection`, drop on slow consumer – never blocks the worker); `/events` sends `event: detection`.
- **Client:** `subscribeDetections` in `api.js` (EventSource, auto-reconnect by the browser). The overview keeps exactly one connection in the context of its widgets (F-68): "Latest detections" inserts "live" cards at the top (without actions/media, because the DB `id` is created only at the batch flush) and limits the list to its count; the activity curve (F-79) and "Through the day" count the detection immediately. About 12 s later, numbers and list reload so that the cards get audio/spectrogram/actions.
- **Tests:** `events_test.go` (SSE end to end), `manager_test.go` (listener hook, deadlock-free).

**Affected components:** `internal/web` (SSE), `internal/birdnet` (event hook), `api.js`, `home-widgets.js`.

**Dependencies:** F-04, F-07.

**Acceptance criteria (met):** a detection appears < 5 s after persistence without a reload; a connection loss is healed automatically; no measurable extra load on the Pi.

**Extension options:** browser notifications (opt-in); live badge in the navigation.

### F-34 ⬜ Extended performance metrics and realtime/backlog status

Recognize whether the analysis runs in real time, and compare devices/configurations.

**Technical requirements**

- Collect metrics: inference time per window, recording vs. processing rate (realtime factor), `droppedJobs` rate, CPU, RAM, swap, SD IO, temperature; output via an extended status endpoint (e.g. `GET /api/metrics`).
- UI: status display "realtime"/"backlog" with the metric analysis vs. recording speed; hint at the bottleneck source (inference vs. IO).
- Comparability: version the metrics schema and keep it stable, so that several Pis can be displayed consistently; export as JSON.

**Affected components:** `internal/birdnet` (timing), `internal/system` (system metrics), `internal/web`, `pages/settings.js` (or a separate page).

**Dependencies:** F-04, F-11 (exist).

**Acceptance criteria:** realtime factor correct (inference duration/window duration); the backlog warning appears when processing lags behind (`droppedJobs` rises); metrics machine-readable via the API; CPU/RAM/swap/responsiveness can thus be compared easily between devices.

**Extension options:** history charts; comparison view of several devices; benchmark mode with a defined test file.

### F-35 ✅ Microphone level test in the UI

Make the input level visible, without a restart.

- **Measurement:** `internal/birdnet/leveltest.go` – `Manager.TestCapture`: while the analysis is running, the last cycle measurement is reused (device exclusive; "busy" if no fresh measurement is available), otherwise a 2 s short recording in tmpfs, which is discarded immediately. Safe mode returns simulated values. Thresholds: silent < 0.0003 RMS, too low < 0.003, otherwise ok (`LevelVerdict`).
- **API/UI:** `POST /api/audio/test` (protected, F-41). Settings → Device → panel "Microphone level test" with a verdict chip, a log-scaled level bar and an alsamixer/amixer hint for a muted input; short test in the wizard's completion step (the analysis is still off there, hence a direct recording without conflict).
- **Tests:** `leveltest_test.go`, `audiotest_test.go` (endpoint, 503 without a manager), 401 test.

**Affected components:** `internal/audio`, `internal/birdnet`, `internal/web`, `pages/settings.js`, setup wizard.

**Dependencies:** F-11.

**Acceptance criteria (met):** the display clearly distinguishes "no signal" / "Level too low" / "ok"; test without a restart; hint at the `amixer` fix for a muted level.

**Extension options:** live VU meter; automatic gain recommendation.

### F-36 ⬜ Actively select the audio source

With several microphones, choose the source explicitly and persist it.

**Technical requirements:** config field `audio_source`; `internal/audio` respects the choice instead of auto-picking, falls back to auto if the device disappears; UI selection in the settings from `/api/audio/sources`.

**Affected components:** `internal/audio`, `internal/config`, `pages/settings.js`.

**Dependencies:** F-11 (exists).

**Acceptance criteria:** the selection is persistent and effective after a reboot; a disappearing device produces a clear error message + fallback; switching without a service restart.

**Extension options:** per-source gain setting.

### F-37 🔶 Time and date configuration

Ensure correct timestamps.

**Partial scope implemented (2026-07-02, V1 core):** `internal/system/time.go` (`TimeStatus`/`SetSystemTime`; real: `date -u -s` + `fake-hwclock save`, NTP precedence with `ErrNTPActive`; safe: simulated offset, testable). Endpoints `GET/POST /api/system/time` (POST protected, plausibility window, 409 with active NTP). The setup wizard automatically takes over the client time with > 2 min drift and no NTP sync; the settings panel "Time & date" shows Pi/device time + deviation and offers "Take the time from this device". The install script enables `fake-hwclock` and `timedatectl set-ntp true`. Tests in `internal/web/time_test.go`. **Open:** time zone UI, NTP switch, sync status display.

**Technical requirements:** display of the sync status (`timedatectl` via `internal/system`); NTP on/off; manually setting time/date (real mode only); choose the time zone. The time zone also determines the day boundary of the weather entries (F-47) – keep it consistent.

**Affected components:** `internal/system`, `internal/web`, `pages/settings.js`.

**Dependencies:** none.

**Acceptance criteria:** default: automatic synchronization with an internet connection; can be deactivated; can be set manually; status visible.

**Extension options:** warning in the UI for an obviously wrong system time (e.g. before the build date).

### F-38 ✅ Storage limit by free disk space

Additionally base purging on free storage, not only on age and count (F-05).

- **Reserve:** `audio_min_free_percent` (default 10 %, adjustable 5–50 %), at least 1 GB, at most half the card. The janitor queries the free space of the clip file system (`statfs`). If the reserve is undercut, it deletes in the F-05 order until reserve + 64 MB are free.
- **Protection:** the janitor never sacrifices the newest recording of each species for the reserve, even if other data fills the card.
- **Count optional:** `audio_max_clips` is 0 (off) by default; a self-chosen count stays effective.
- **System status:** free space, reserve and space used by recordings; red as soon as less than the reserve is free.
- **Not implemented:** minimum retention (`audio_retention_min_hours`); the grace period until the DB flush and the protection of the newest recording per species largely cover the immediate deletion case. The favorites exception waits for F-23.

**Affected components:** `internal/birdnet` (`retention.go`), `internal/config`, `pages/settings.js`.

**Dependencies:** F-05; F-23 for the favorites exception.

**Acceptance criteria (met):** the SD card never fills up with clips (the limit is held); detections are kept; rules described understandably in the UI.

**Extension options:** warning level in the UI when storage is low.

### F-39 🔶 Software update through the UI

Install updates without a terminal as soon as the Pi has internet. Mandatory for devices from the SD image (F-71), applies to both installation paths. Implemented 2026-11-05, not verified on hardware. The first stable release is `v0.1.0` (December 2026, the first release in `birdnet-team/smartfinch-pi`; the pre-releases `v0.1.0-rc1` … `rc3` stayed in the old repository `rajsei/smartfinch-pi`, see `deployment.md`); the button offers an update once a release newer than the installed one exists (see "Open").

- **Only via button (decided 2026-11-02):** Settings → Device → panel "Software update" shows the installed version (`main.version`; "development build" for builds without a release tag), the result of the last update and the button "Check for updates". No automatic check, no update prompt when opening the app. F-73 adds the pointer to the button on the completion page of the setup.
- **Source, stable releases only (decided 2026-11-05):** the release artifacts from F-71. `GET https://api.github.com/repos/<repo>/releases/latest` returns the newest stable release, never pre-releases or drafts. The files come from the same URLs as for the one-liner (`…/releases/download/<tag>/smartfinch-linux-arm64` or `-armv7` and `SHA256SUMS`). `package.sh` pins the repo in the binary like the version (`-X main.releaseRepo`, default `birdnet-team/smartfinch-pi`). Newer means: a higher version according to Semantic Versioning (`v0.1.0` beats `v0.1.0-rc3`). A development build (`dev`, output of `git describe`) is offered every release.
- **Understandable errors:** the API returns stable codes, the UI translates them: `offline` (no connection, also Wi-Fi with a sign-in page), `clock` (TLS rejects the certificate as "not yet valid", the Pi's clock is wrong), `no_release`, `no_binary` (release without a binary for this architecture or without `SHA256SUMS`), `unavailable` (GitHub answers with an error, e.g. rate limit), `checksum`, `start_failed`.
- **Checksum instead of a signature:** SHA-256 against the release's `SHA256SUMS`, loaded via HTTPS as with the one-liner. Protects against damaged downloads, not against a compromised GitHub account (like the one-liner).
- **Download (service):** "Install version x" (after a `confirm()` that mentions the restart and a one to two minute detection pause) loads only the version that the last check offered. The service downloads the binary to `/var/lib/smartfinch/update/smartfinch.download` (progress in the UI), checks the checksum, renames it to `smartfinch.new`, writes `pending.json` (version, previous version, SHA-256) and starts `smartfinch-update.service` (`systemctl start --no-block`). Staging in `/var/lib/smartfinch/update` instead of `/opt` (decided 2026-11-05), because the service may not write to `/opt` (`ProtectSystem=strict`). Safe mode downloads and checks, does not start the unit and reports "test mode".
- **Swap (own unit):** `smartfinch-update.service` (oneshot, root, without `[Install]`, writable only `/opt/smartfinch` and `/var/lib/smartfinch`) runs the installed binary as `smartfinch apply-update`. It reads `pending.json` and deletes it immediately (one attempt per download, also after a power failure), checks the checksum again while copying to `/opt/smartfinch/smartfinch.new`, keeps the previous binary as `smartfinch.old` (hard link, one generation), renames the new one over `smartfinch` via `rename` (atomic) and restarts `smartfinch.service`.
- **Rollback:** if `http://127.0.0.1:8080/healthz` does not report the new version within 90 s and again 15 s later (catches crashes shortly after the start), the unit copies `smartfinch.old` back and restarts the service (with `reset-failed` before, in case the start limit was reached); then any answer from `/healthz` is enough. Result in `status.json` (`applying`, `installed`, `rolled_back`, `failed`; an `applying` older than 10 min counts as `interrupted`) and in the journal (`journalctl -u smartfinch-update`). The UI waits for the restart (abort after 5 min with a notice), reports the result and reloads after a successful update so that the new interface loads.
- **Only the app binary (decided 2026-11-05):** units, scripts, sidecar and model stay as they are. A release that changes them still needs the one-liner, i.e. SSH for a device from the image (expansion: F-75). The same applies once to devices installed before F-39 (without `smartfinch-update.service`; the UI then reports `start_failed`).
- **Protection:** `POST /api/system/update/check` and `POST /api/system/update/install` are protected (F-41) and have the cross-origin protection; since F-72 `GET /api/system/update` is protected as well.
- **Privacy:** the Pi connects to GitHub only at the push of a button. The requests contain only the URL and the fixed user agent `smartfinch-pi`, no version and no device ID (exception to P-1 in `privacy.md`).
- **Tests:** `internal/update`: `version_test.go` (version comparison, development builds, file names), `manager_test.go` (no connection without a button press, anonymous request, all error codes including a wrong clock, download with checksum, wrong checksum, safe mode, missing unit, lock during the swap, aborted swap), `apply_test.go` (swap with `.old`, rollback on failure to start, on a crash after the start and on a wrong version, changed staging file, failed rollback); `internal/system/update_test.go` (safe mode, both units match); `internal/web/update_test.go` (sequence via the API in safe mode, 503 without an updater, cross-origin); 401 list in `auth_test.go`.

**Affected components:** `internal/update` (`manager.go`, `release.go`, `apply.go`, `files.go`, `version.go`), `internal/system` (`update.go`), `internal/web` (`update.go`, `server.go`), `main.go` (`apply-update`, `releaseRepo`), `api.js`, `pages/settings-update.js`, `pages/settings.js`, `deploy/systemd/smartfinch-update.service`, `smartfinch.service`, `install-smartfinch.sh`, `release/package.sh`, `Makefile`, `deploy-pi.ps1`.

**Dependencies:** F-41 (protection); F-71 (release artifacts).

**Acceptance criteria:** with an internet connection the UI finds a newer version and installs it (open, see below); a failed update does not make the device unusable (rollback reproduced in tests, not verified on hardware); version visible in the UI (met); without a button press the Pi does not connect to the release server (met, `TestNoConnectionWithoutCheckAndAnonymousRequest`).

**Open: check on hardware**

- A second stable release after `v0.1.0`: update from `v0.1.0` through the UI on Pi Zero 2 W and Pi 4 (arm64), once on 32-bit Raspberry Pi OS (armv7).
- Reproduce the rollback on the device (procedure in `deployment.md`, "Update through the UI").

**Extension options:** upload an update file or use a USB stick for Pis without internet; automatic update check (opt-in); updates for units, scripts, sidecar and model (F-75); a signature (e.g. ed25519) in addition to the checksum; pre-releases for test devices.

### F-75 ⬜ Update of BirdNET model, sidecar and system files through the UI

F-39 only swaps the app binary. Everything else from the release (BirdNET model and species names, sidecar, units, `tune-host.sh`, Avahi and NetworkManager files) currently needs the one-liner, i.e. SSH on devices from the image. Goal: one button press brings the whole device to the state of a release. **Timing (decided 2026-11-06):** after V1; in V1, devices from the image are flashed with SSH and such releases are installed via the one-liner.

**Technical requirements**

- Source as in F-39: the same stable release, additionally `smartfinch-deploy.tar.gz` (sidecar, units, scripts) and `birdnet-model-v2.4.tar.gz` (audio and range model, `labels/*.txt`, `NOTICE`), every file checked against `SHA256SUMS`. One button for everything; the app and the rest always come from the same release, so that model, species names and app match.
- Only download and swap what has changed: the device remembers the SHA-256 of the installed archives or files (manifest under `/opt/smartfinch`) and compares with `SHA256SUMS`. The model is large and rarely changes; before the download, the UI shows which parts change and how much is downloaded. Check the free space beforehand (staging, `.old` copies, Pi Zero 2 W with a small card).
- Swap and rollback in `smartfinch-update.service`, for every part with a previous version: keep the model folder and sidecar as `.old`, swap via `rename`. Health check additionally for the sidecar (`http://127.0.0.1:7667/healthz`: labels loaded, range model present) and then for the app (detection reachable). If one part fails, roll all parts back to the previous version, not only the broken one.
- Python dependencies: `pip install` only if the requirements have changed. It needs PyPI, takes several minutes on the Zero 2 W and needs swap; the old venv stays until the health check succeeds (build the new venv next to it). Alternative to examine: ship wheels in the release so that PyPI is not needed.
- Units and system files: `systemctl daemon-reload` after the swap. For this the update unit must be allowed to write `/etc/systemd/system`, `/etc/avahi/services` and `/etc/NetworkManager/dnsmasq-shared.d`; redefine the unit's hardening deliberately, the app service gets no further write permissions. If the update unit itself changes, install the new unit first and use it only on the next update (a running unit does not replace itself).
- Host tuning (`tune-host.sh`) only if it has changed, and respect the same variables as the one-liner.
- UI: in the settings, the installed versions of app, sidecar and model; announcement of the longer detection pause (sidecar restart, possibly `pip`); progress per part; result per part in `status.json`.
- Privacy as in F-39: only at the push of a button, no device data; with `pip`, PyPI comes in as a further server (extend `privacy.md` P-1).
- Safe mode: download and check, swap nothing.

**Affected components:** `internal/update` (manifest, several parts, apply with rollback per part), `internal/system`, `internal/web`, `pages/settings-update.js`, `deploy/systemd/smartfinch-update.service`, `deploy/birdnet/install-birdnet.sh`, `deploy/install-smartfinch.sh`, `deploy/release/package.sh` (manifest or versions of the parts).

**Dependencies:** F-39 (update sequence, unit, protection); F-71 (release artifacts).

**Acceptance criteria:** a release that changes the sidecar, the model or a unit can be installed through the UI on a device from the image without SSH; unchanged parts are not downloaded; a sidecar that does not start after the update leads to a rollback of all parts, and detection runs again afterwards; the settings show the versions of app, sidecar and model.

**Extension options:** update the model separately from the app (newer BirdNET version, as soon as the app supports it); model or update via USB stick for Pis without internet; package updates of Raspberry Pi OS (`apt`) through the UI.

### F-71 🔶 Installation via one-liner or SD image

Install a Pi without a development machine. Every Pi runs at its site and is looked after there; there is no remote access (E-5). Replaces the earlier V1 requirement "ready to use in < 5 min without a terminal".

**Status 2026-11-02:** implemented, not verified on hardware. A tag `v*` builds the release via `.github/workflows/release.yml`: `install.sh` (pinned to version and repo), binaries `smartfinch-linux-arm64` and `smartfinch-linux-armv7`, `smartfinch-deploy.tar.gz` (installation scripts, units, sidecar), `birdnet-model-v2.4.tar.gz` (audio and range model, species names de/en_us, `NOTICE`; downloaded from Zenodo and checked against `deploy/release/birdnet-model.sha256`), the SD image and `SHA256SUMS` over all files. The one-liner (`curl -fsSL …/releases/latest/download/install.sh | sudo sh`) chooses the binary according to `dpkg --print-architecture`, installs missing packages, checks every file against `SHA256SUMS` and calls `tune-host.sh`, `install-smartfinch.sh` and `install-birdnet.sh` from the release; running it again updates, `/var/lib/smartfinch` stays untouched. The image (`deploy/image/build-image.sh`) is Raspberry Pi OS Lite 64-bit (Trixie, pinned in `base-image.env`) with the same installation, applied in a chroot environment (`SMARTFINCH_IMAGE_BUILD=1`), with Wi-Fi country `DE`, NetworkManager's Wi-Fi switch on and the hostname `smartfinch-pi` (reachable at `http://smartfinch-pi.local` from the first boot, also in the hotspot; a hostname set in the Imager is taken over as the device name, the hotspot SSID is unique per device, see F-73); `smartfinch-firstboot.service` lifts Raspberry Pi OS's rfkill block at first boot and does the host tuning. SSH stays off, without a default user and password; SSH host keys, machine-id, config and DB are created only on the device. Procedure and release files: `deployment.md`. **Open:** verify both paths on Pi Zero 2 W and Pi 4, above all that the image boots into the hotspot without Imager settings (rc1 did not do this on the Zero 2 W, see `changelog.md`); first release run in CI with `v0.1.0` (until then the image build is only checked with a synthetic base image); the update through the UI (F-39) only swaps the app binary; releases that change units, scripts or the sidecar still need SSH access from the Imager settings on devices from the image (until F-75); the one-liner needs publicly accessible release files, so the repository must stay public (it is since December 2026); an image only for 64-bit; the one-liner on a 32-bit system only with Bookworm: for 32-bit with Python ≥ 3.12 (Trixie) there is no TFLite runtime on PyPI, so `install.sh` and `install-birdnet.sh` stop there before installing anything (since 2026-12-02).

**Technical requirements**

- **One-liner:** on a fresh Raspberry Pi OS, a single command via SSH installs everything (e.g. `curl -fsSL <release URL>/install.sh | sudo sh`): app binary matching the architecture (arm64/armv7), BirdNET sidecar with model and species name labels, host tuning (`tune-host.sh`), both systemd services. Needs internet during the installation. Running it again updates without touching config, DB or clips.
- **SD image:** a ready-made Raspberry Pi OS with the same installation, to be flashed with the Raspberry Pi Imager. The first boot opens the hotspot with the wizard (F-01/F-02) without keyboard, screen and SSH; no internet is needed on site. Every release has a Raspberry Pi Imager repository file (`smartfinch-imager.json`, own OS list): loaded in Imager 2, it lists Smartfinch and offers OS customisation (hostname, user, SSH, Wi-Fi, locale), which Imager does not offer for an image chosen with "Use custom". Device-specific data (SSH host keys, `machine-id`, config, DB) is created only at the first boot, not in the image. SSH is off in the image and has no default password.
- **Release:** per version, CI publishes binaries, installation script, sidecar files and image as release artifacts with checksums. The BirdNET model is not in Git; it is shipped with attribution according to `NOTICE` (CC BY-NC-SA).

**Affected components:** `deploy/` (installation script, image build), `.github/workflows/` (release), `documentation/deployment.md`.

**Dependencies:** F-01/F-02 (exist). F-39 builds on the release artifacts.

**Acceptance criteria**

- On a fresh Raspberry Pi OS, a single command via SSH installs a working system; afterwards the wizard appears. Running it again updates without data loss.
- An image flashed with the Raspberry Pi Imager boots into the hotspot with the wizard without keyboard, screen and SSH.
- With an internet connection, devices from the image offer an update through the UI (F-39).
- Both paths verified on Pi Zero 2 W and Pi 4.

**Extension options:** own entry in Raspberry Pi's official Imager list, so that no custom repository has to be added.

### F-73 🔶 Setup via the hotspot with restart and reachability notice

A new device is set up via its hotspot, also by groups that set up their own device themselves. Afterwards it restarts and says beforehand how it can be reached. Builds on the wizard from F-01; its steps stay, content and completion change.

**Technical requirements**

- **Unique default names (changed 2026-11-04, SSID implemented):** the hotspot SSID of a new device is `Smartfinch-<last four hex characters of the serial number>` (e.g. `Smartfinch-a1b2`, safe mode simulates `Smartfinch-0000`), until the wizard changes it or the hotspot is applied (`config.SeedNewDevice` on every start before setup). Devices already set up keep their SSID. The hostname, on the other hand, is `smartfinch-pi` on all new devices (decided 2026-11-04, instead of `smartfinch-a1b2`): in the hotspot it is unique, because every hotspot is its own network with only one Pi, and every new device has the same address `http://smartfinch-pi.local`. A hostname set in the Imager is taken over as the device name. The hostname becomes unique only through the name from the wizard; in the same LAN, avahi appends `-2` until then. The SSID does not say which case is meant: switch devices on one after the other, use stickers or "Identify device" (green LED blinks, F-74).
- **Name and address (decided 2026-11-02: fixed hostname plus web name):** the wizard asks only for the web name (`http://<webname>.local`). The web name itself exists since 2026-11-04 (F-55), so far settable only in the settings; the wizard step stays open here. The hostname can be changed under the collapsed "Advanced" section, with an explicit warning: the old `<hostname>.local` address and bookmarks or home screen icons using it stop working, the name in the router changes, SSH asks for the host key again under the new name, and on a name conflict Avahi appends `-2`. **Open since 2026-11-04:** a fixed hostname assumed unique default hostnames. Since all new devices are called `smartfinch-pi`, either the wizard keeps setting the hostname (today) or F-73 assigns a unique hostname on completion.
- **Wi-Fi and hotspot:** add Wi-Fi networks as today (F-03). Hotspot name prefilled and changeable; password optional (clarification point 4) with a notice: without a password anyone in range can connect and read the traffic, including the sign-in.
- **Settings password:** optional step with the choice of the protection level (F-72). If a password is already set, the step is dropped, and the remaining steps follow the protection level. On group devices the group may set the password itself (clarification point 15).
- **Completion page before the restart:** after the restart the hotspot is gone and the browser shows nothing any more; that is why everything is shown beforehand, with the hint to take a photo:
  - with a saved Wi-Fi: "Reconnect your device to <Wi-Fi> and open `http://<webname>.local`" plus a URL QR (F-55, `qrCode` in `widgets.js`); if the Wi-Fi is not reachable, the Pi starts the hotspot again;
  - without Wi-Fi: hotspot name, Wi-Fi QR (with a password) and URL QR for the hotspot address; when connecting, the overview opens by itself (F-02);
  - notice that updates are searched for in the settings via a button (F-39).
  The short microphone test and "Start bird detection after completion" stay. "Done – restart" completes the setup and restarts the device via F-40.
- **New setup only in an emergency:** everything from the wizard can be changed individually in the settings. "Restart initial setup" stays there as an emergency path, protected; a protection that is set stays active during it (F-72). After the initial setup, the captive portal always leads to the overview, never into the wizard.
- **Several devices in one room:** all hotspots broadcast on 2.4 GHz (`band=bg`) without a fixed channel. Whether NetworkManager distributes them across different channels is unchecked; otherwise every device gets a channel from 1, 6 and 11 (e.g. from the serial number). Checked in F-54.
- **Groups set up themselves:** short, simple texts. Groups should not learn the password of the local Wi-Fi; the Wi-Fi step is then done by whoever prepares the devices, or the devices run only in the hotspot (clarification point 15).

**Affected components:** `internal/system` (serial number, hostname, restart), `internal/config` (web name, default names), `internal/web` (setup endpoints), `static/app/setup.js`, `pages/settings-network.js`, QR generation (F-55).

**Dependencies:** F-01, F-03, F-40 (exist); F-02 (captive portal), F-55 (web name, port 80, QR), F-72 (password step, setup gap).

**Acceptance criteria**

- Two fresh devices have different hotspot SSIDs (implemented 2026-11-04, not verified on hardware); different hostnames only after the wizard.
- The web name can be set in the wizard; the hostname only under "Advanced" and only after the warning.
- A hotspot without a password is possible, the notice is visible.
- Before the restart, the completion page shows the address and QR codes for both cases; afterwards the Pi restarts and is reachable in the Wi-Fi at `http://<webname>.local` or via its hotspot.
- After the initial setup, the captive portal opens the overview; a new setup is possible only via the settings and requires sign-in when protection is active.

**Extension options:** preset Wi-Fi via the Imager settings (F-71; the device name is already taken over); prepare several devices at once via a file on the boot partition with password, protection level and Wi-Fi, which the Pi reads and deletes at first boot (password in plaintext on the card until then).

### F-74 ✅ Identify device (LED blinks)

During setup, several devices often stand side by side. A button makes the green LED of the device blink that the open page is connected to; this makes clear which case has which hotspot or name (complements the unique hotspot SSID from F-73).

- **Backend:** `Adapter.Identify` (`internal/system/identify.go`) switches the activity LED (`/sys/class/leds/ACT`, older kernels `led0`) to the trigger `none` and lets it go on and off every 250 ms for 30 s. Afterwards the previous trigger (`mmc0`, on the Zero 2 W `actpwr`) and, with `none`, the previous brightness are restored, also when the service stops. A second call during blinking extends the time instead of starting a second blinker. Device without an activity LED → `ErrNoActivityLED`. Safe mode only logs. Prerequisite: the service runs as root, `/sys` stays writable despite `ProtectSystem=strict`.
- **API:** `POST /api/system/identify` (protected by F-41, additionally cross-origin protection) → 200 `{seconds: 30, simulated}`; 501 without an activity LED (`api.md`).
- **UI:** button "Blink the LED" in the last wizard step ("Done", below the microphone level test) and under Settings → Device in the panel "Identify device". Shared module `static/app/identify.js`; the settings send via `withLogin`. Feedback: "The green LED now blinks for 30 seconds.", in test mode "nothing blinks on the device".
- **Tests:** `internal/system/identify_test.go` (blinking, extending, restoring trigger and brightness, `led0`, missing LED, end of the blink loop, safe mode), `internal/web/power_test.go` (`TestSystemIdentifySafeModeIsSimulated`), 401 list in `auth_test.go`.

**Affected components:** `internal/system` (`identify.go`, `adapter.go`), `internal/web` (`server.go`), `api.js`, `identify.js`, `setup.js`, `pages/settings.js`, `components/setup.css`.

**Dependencies:** F-41 (protection), F-01 (wizard).

**Acceptance criteria (met, not verified on hardware):** a button at the end of the wizard and in the settings under "Device" makes the green LED blink visibly; afterwards the LED behaves as before; in safe mode nothing happens on the host.

**Extension options:** button also on the page "Name & address"; selectable duration; on the Pi 4/5 additionally the red PWR LED.

### F-40 ✅ Restart and shutdown through the UI

Restart the station without a terminal or shut it down cleanly before unplugging (spares the SD card).

- **Backend:** `Adapter.SchedulePower` (`internal/system/power.go`) starts `systemctl reboot` or `systemctl poweroff` 2 s after the request, so that the response still reaches the browser. systemd first stops the service via SIGTERM, so the regular shutdown in `main.go` runs (HTTP, recording, DB writer). A second call while an action is running is rejected; if `systemctl` fails, a new attempt is possible. Safe mode only logs.
- **API:** `POST /api/system/reboot`, `POST /api/system/shutdown` (protected by F-41, additionally cross-origin protection) → 202 `{action, simulated}`; 409 if an action is already running (`api.md`).
- **UI:** Settings → Device → panel "Restart & shut down". Every action only after a `confirm()` mentioning the connection loss and the recording pause. Afterwards the panel polls `/healthz` every 2 s: restart → "Connection lost", the page reloads as soon as the station answers again (abort after 5 min with a notice); shutdown → notice to disconnect the power only after the green LED has gone out. If the station stays reachable for 60 s, the panel reports that the action was not carried out. In test mode (safe mode) it reports that nothing happened. Polling ends when the page is left.
- **Limit:** if the device is connected via the emergency hotspot, the hotspot also goes away with the restart; whether the browser reloads automatically afterwards depends on whether the device reconnects to the hotspot.
- **Tests:** `internal/system/power_test.go` (safe mode simulated, unknown action, lock during a running action, systemctl verbs), `internal/web/power_test.go` (202 + `simulated`, cross-origin → 403), 401 list in `auth_test.go`.

**Affected components:** `internal/system` (`power.go`), `internal/web` (`server.go`), `api.js`, `pages/settings.js`.

**Dependencies:** F-41.

**Acceptance criteria (met):** actions only after confirmation; the UI communicates the connection loss; no real action in safe mode.

**Extension options:** scheduled daily restart.

### F-41 ✅ Enforce access protection for settings

Optional password protection for all writing setup, settings and system endpoints; display pages and browsing detections stay open. Threat model: other users in the same network.

- **Backend:** `internal/web/auth.go` – session auth (cookie, HttpOnly, SameSite=Lax, 12 h), CSRF token (`X-CSRF-Token` for non-GET), login rate limit (10 failed attempts/5 min/IP → 429). `requireSettingsAuth` protects `/api/setup/*`, `/api/settings/*`, `/api/analysis/*`, `/api/audio/test`, `/api/system/time`, `/api/system/reboot|shutdown|identify`, `POST /api/system/update/check|install` (F-39) as well as `DELETE /api/detections/{id}` and `…/audio` (details in `api.md`). Since F-72 the protection also applies to reading, and analysis, microphone test, weather and deleting are areas that a protection level can release (session duration, throttle and routes: F-72). Endpoints `POST /api/auth/login|logout`, `GET /api/auth/status` (returns the CSRF token with a valid session, for recovery after a reload), `POST /api/settings/password`. `POST /api/setup/device` does not change the protection.
- **CSRF without a password:** `http.CrossOriginProtection` around the entire handler rejects cross-origin writing browser requests, even with the password switched off (default).
- **Frontend:** `static/app/auth.js` – login dialog on every 401 for a writing request (global handler in `api.js`); `withLogin` repeats the action after the login; CSRF recovery at bootstrap via `authStatus`; Settings → Security: activate protection, change password, deactivate, sign out.
- **Limit:** without TLS the password goes over the local network in plaintext (deliberately accepted V1 limit).
- **Sign-in after activating:** whoever switches on the protection gets a session immediately, so as not to lock themselves out. Since F-72 the UI says this directly and shows the sign-in status in the header.
- **Fixed by F-72 (2026-11-06):** reading was open (settings pages and `/api/state` with Wi-Fi names, hotspot, location, analysis values); "Restart initial setup" switched the protection off entirely until the wizard was completed. Sessions now end after 30 min without activity and are valid only from the IP of the sign-in; plus a shared login throttle.
- **Tests:** `auth_test.go` (401 list), `TestCrossOriginWritesAreRejected`, `TestSetupDeviceKeepsSettingsProtection`.

**Affected components:** `internal/web` (middleware), `internal/config`, `api.js`, `auth.js`, `pages/settings.js`, `components/auth.css`.

**Dependencies:** none.

**Acceptance criteria (met):** with protection active, writing settings endpoints require authentication (API test without a session → 401); activate/deactivate/change via the UI; no plaintext password in config or logs.

**Extension options:** protection levels, protected reading, sign-in status and closing the setup gap are implemented with F-72.

### F-72 🔶 Protection levels and protected settings areas

With a password set, define what may be changed without signing in, and let nothing else be shown or changed without the password. Extends F-41. Threat model: users in the same network who, with the help of an AI, try out developer tools, direct API calls, eavesdropping and password guessing (`vision.md` E-8). The UI names no roles and says neutrally "Signed in". Implemented 2026-11-06; the reset file is not verified on hardware (see "Open").

- **Areas** (`internal/config/protection.go`) that a protection level can release without sign-in:
  - **Enter the weather** (`weather`): `PUT`/`DELETE /api/weather/{date}`. The preset flag `allow_weather_input` applies in addition (clarification point 14).
  - **Check the device** (`device_check`): microphone test, microphone endpoints, system status in the Device tab (uptime, storage, temperature, version, detailed analysis status) – without device name, networks and addresses.
  - **Try out the analysis** (`analysis`): start/pause, animal groups, fine tuning (minimum confidence, recording/pause, overlap, repeat interval) and species filter via the separate endpoint `POST /api/settings/analysis`, plus the list of expected species and the display of the excluded detections; also the species lists (F-26: `/api/species-lists*` except deleting hidden detections, "Block {species}" in the delete dialog, "Block species" on the species page).
  - **Delete detections** (`detection_delete`): `DELETE /api/detections/*`, single ones and the excluded ones, as well as `DELETE /api/species-lists/hidden` (hidden by the species lists, F-26).
- **Levels:** "View only" (`view_only`, no area released: without sign-in nothing can be changed and nothing deleted, not even recordings; for a publicly reachable device), "Standard" (`standard`, weather + check the device; default when switching on and for configs without a level), "Research" (`research`, all four), "Custom" (`custom`, one switch per area). Config additive: `device.protection_level`, `device.custom_open_areas`; unknown values are normalized on load.
- **Always protected**, cannot be released, also for reading: network (Wi-Fi, scan, hotspot, name and address, Wi-Fi QR), security, restart and shutdown, identify device, update (F-39, also `GET /api/system/update`), initial setup, storage and recordings, time (also `GET /api/system/time`), coordinates, preset (also `GET /api/presets`), language and formats, "Use weather", error log.
- **Always open:** display pages (overview, detections, statistics; the preset controls visibility), playback and spectrogram of the recordings, light/dark (applies only in the own browser), the station name and the rough state of the detection (running, paused, starting, error; without error text).
- **Enforced on the server** (`internal/web/auth.go`): the route table classifies every route (open, `requireArea` with areas or `requireSettingsAuth`); without a session a protected endpoint answers 401, also for GET (test over the routes). `/api/state` has an open part (`state.go`): setup mode, language, formats, preset, visible pages, station name, `hasCoordinates`, whether the analysis is running and whether weather is on; released areas add their own values. Never included without sign-in: Wi-Fi profiles, hotspot, device and web name, addresses and URLs, coordinates, storage settings, config path. Without "Check the device" and "Analysis", `/api/birdnet/status|health` return only the rough state, `/events` without full rights no system status.
- **UI:** locked sections appear per tab as one tile with a lock, the list of locked sections and "Sign in to open", without content; they are neither built nor requested. The Network tab is locked entirely. Delete buttons, weather entry and "Start now" appear only with the matching area. With protection active, the header shows "Sign in" or "Signed in · Sign out" on all pages and in the wizard. Signing in and out and an expired session redraw the page.
- **Marked as not finished (since 2026-12-02):** above the level cards, a note (`previewNote()` in `pages/settings.js`, `settings.preview.*`) says that the levels may still change and asks for feedback, with a link to the Feedback tab. The levels, their names and the areas they open are not final; collect feedback from pilot groups before the stable release.
- **Notice after switching on:** whoever switches on the protection stays signed in (F-41); the UI says: "You are signed in on this device. Other devices need the password from now on. Sign out to check." Level and password can then be changed separately (Settings → Security).
- **Sessions:** sign-out after 30 min without activity, at the latest after 12 h. A session is valid only for the IP address it was signed in from; a different address gets 401, the owner's session stays. Background requests of the UI (`X-Smartfinch-Poll: 1`) and `/events` do not count as activity. The UI checks every minute whether the session is still valid. A password change ends all other sessions; a level change does not.
- **Slowing down guessing:** in addition to the limit per IP (10 failed attempts/5 min) there is a shared throttle for all addresses: after n failed attempts the next attempt waits 1 s·2^(n−1), at most 60 s; after 10 min without a failed attempt it is forgotten. No complete lockout. Answer 429 with `code: "login_wait"` and the waiting time, which the login dialog shows. When setting a password, the UI warns about easily guessed passwords (digits only, sequences, repeated characters, device name, web name or hotspot name, common words); the warning can be confirmed, the minimum length of 8 characters stays.
- **Setup gap closed:** the protection now depends only on the password and the switch (`DeviceConfig.ProtectionEnabled`), not on `setup_completed`. "Restart initial setup" leaves it active; until sign-in the wizard shows only a lock tile with a pointer to the reset file.
- **Forgotten password:** if `smartfinch-reset` (or `smartfinch-reset.txt`) is on the boot partition (`/boot/firmware` or `/boot`) at startup, `smartfinch-reset.service` deletes the file before the service starts and then switches off the protection (switch off, hash deleted; level and the rest of the config stay), logged in the journal. If the file cannot be deleted, the protection stays on. A separate unit, because the service may not write to `/boot` (`ProtectSystem=strict`); procedure and check in `deployment.md`.
- **Deviations from the requirement (decided 2026-11-06):** station name open, coordinates protected (instead of the whole location protected); playback and spectrogram stay open; the rough status stays open. The analysis values go through a separate endpoint instead of fields of `/api/settings/runtime`, which stays fully protected. The open state contains no network mode (no open page needs it). Found and closed in addition: `/events` sent the full system status (device name, SSIDs, addresses) to everyone. Additionally: addresses with a successful sign-in in the last 12 h are exempt from the shared throttle, so that someone guessing every minute does not lock out the regular users.
- **Limits:**
  - Without TLS the session cookie can be read on the network; in the open hotspot by anyone in range, in a hotspot with a password by anyone who knows the password and captures the connection setup. The IP binding helps against other devices, not against someone who takes over the address.
  - If all clients come via the same address (NAT, proxy, tunnel), IP binding and the limit per IP have no effect; forwarding headers are deliberately not evaluated (clarification point 16).
  - Whoever keeps guessing steadily holds up new devices by up to 60 s per attempt; addresses already signed in are not affected.
  - An open settings tab without input expires after 30 min; the UI then shows the locked view, unsaved input is lost.
  - Devices updated to this version only through the UI (F-39) do not have `smartfinch-reset.service`; the reset file works there only after running the one-liner or a deploy once.
  - Whoever can pull the SD card has full access (config, hash, Wi-Fi passwords, `privacy.md` P-6); the reset file does not extend this.
- **Tests:** `internal/web/protection_test.go` (every level opens exactly its areas over all affected routes, open state without protected data, rough status, `/events` without status, setup reset keeps the protection, IP binding, 30 min inactivity, 12 h maximum duration, shared throttle and 429 with `Retry-After`, level endpoints, analysis endpoint changes only analysis values), `auth_test.go` (401 list also for GET, login, CSRF, rate limit), `internal/config/protection_test.go` (areas per level, normalization, protection independent of setup mode), `internal/system/protectionreset_test.go` (reset files), `ui_test.go` (i18n keys).

**Affected components:** `internal/config` (`protection.go`, `config.go`), `internal/web` (`auth.go`, `state.go`, `analysis_settings.go`, `server.go`, `detections.go`, `discovery.go`), `internal/system` (`protectionreset.go`), `main.go` (`reset-protection`), `deploy/systemd/smartfinch-reset.service`, `install-smartfinch.sh`, `release/package.sh`, `Makefile`, `deploy-pi.ps1`, `auth.js`, `api.js`, `app.js`, `setup.js`, `runtime.js`, `widgets.js`, `detection.js`, `pages/home.js`, `pages/settings.js`, `ui.go`, `components/auth.css`.

**Dependencies:** F-41 (exists). Overlaps with the preset flags `allow_inputs` and `allow_weather_input` (F-45): merge them when the presets are reworked – preset = what you see, protection level = what you may change without a password (clarification point 14). The password step in the wizard belongs to F-73.

**Acceptance criteria**

- With protection active, every endpoint of an area that is not released returns 401 without a session, also for reading (test over the routes); without a session `/api/state` contains no Wi-Fi, hotspot or coordinate data (met; the station name is deliberately open).
- Every level releases exactly its areas (test per level); "Custom" works per area (met).
- Sign-in status and sign-out are visible on every page; after switching on the protection, the notice that this device is signed in appears; after 30 min of inactivity the session has ended; a session is not valid from another IP address (met, sessions by test, UI not checked on hardware).
- "Restart initial setup" leaves a set protection active (met, `TestSetupResetKeepsProtection`).
- The reset file switches off the protection at the next start and is deleted (reproduced in tests, open on hardware).

**Open**

- Check the reset file on hardware: Bookworm (`/boot/firmware`), file created under Windows (`smartfinch-reset.txt`), procedure in `deployment.md`.
- How a publicly reachable Pi is connected (clarification point 16). Until then, "View only" is the level for such a device.

**Extension options:** login without a plaintext password on the network (challenge-response; protects the password, not the cookie); HTTPS for the sign-in as soon as there is a viable way for local devices; trusted proxy addresses for forwarding headers (after clarification point 16).

### F-42 ⬜ External platform connection (e.g. BirdWeather)

Optional, deliberately activated sharing of detections.

**Technical requirements:** integration abstraction (interface `DetectionPublisher`), first implementation BirdWeather (station token); sending asynchronous with queue + retry, must never block the pipeline; clearly visible which data is transmitted; default off.

**Affected components:** new `internal/integrations`, `internal/config`, `internal/birdnet` (publish hook), `pages/settings.js`.

**Dependencies:** F-04 (exists); stable detection metadata incl. location (F-32).

**Acceptance criteria:** without activation not a single byte leaves the device; an outage of the platform does not affect the local function; transmission status visible.

**Extension options:** further platforms; MQTT/Home Assistant publishing.

### F-43 🔶 Extended log view

`/api/birdnet/logs` + error panel exist; categories/filters and system logs are missing.

**Technical requirements:** log ring buffer in the Go process with categories (worker, web, system, retention); endpoint with filter parameters; UI view with a category filter; limited size (RAM/SD conservation).

**Affected components:** logger setup in `main.go`, `internal/web`, `pages/settings.js`.

**Dependencies:** none.

**Acceptance criteria:** logs can be filtered by category; the function does not overload the system; technical details shown only optionally (error texts stay understandable for users).

**Extension options:** download of the log bundle for support.

### F-44 ✅ Detection deduplication

A long song or a continuous noise produces one detection per 3 s window: with 15 s recording and 5 s pause up to 15 per minute or ~900 per hour.

- **Storage rule "Repeat interval"** (`repeat_cooldown_seconds`, default 0 = off; adjustable under Advanced → Analysis):
  1. Per recording, only the **most confident window** is kept per species; its clip is stored.
  2. If the same species was already stored within the interval, nothing is stored.
- **Effect:** the rule applies before storing (`Manager.selectDetections`); no clips are created for discarded windows. Settings → Device → System status shows the number of merged detections ("Merged"). With the rule active, statistics numbers mean "moments with this species, at most once per interval" instead of "analysis windows"; with 0 every window is stored.
- **Deviation:** storage dedup instead of display dedup; with the rule active, raw data of discarded windows does not exist.

**Affected components:** `internal/birdnet` (`Manager.selectDetections`), `internal/config`, `pages/settings.js`.

**Dependencies:** F-04.

**Acceptance criteria (met):** with the rule active only one entry per interval and species, guaranteed to be the one with the highest confidence; audio consistent with the displayed detections.

**Extension options:** grouping by acoustic similarity; grouping as a pure display aggregation.

---

## Part C – Presets, weather and notes (clarification 2026-07-02)

These features result from the product decisions in `vision.md` (E-1…E-7).

### F-45 ✅ Presets (project configurations as visibility/feature flags)

A "project" is a **versioned preset**: a named set of switches that controls which pages, charts, info texts and input options are visible – plus some content switches (e.g. research mode F-50). Presets are **not** a separate data model and **not** a plugin architecture (see `vision.md` E-1).

- **Config:** `internal/config/preset.go` – `PresetConfig` (`preset_schema_version` = 1, `name`, `visible_pages`, `flags`), top-level `preset` in the config (default "full"). Normalization: unknown flags/pages are discarded, missing flags → true, `home` is guaranteed.
- **Flags** (client: `static/app/preset.js`): `show_species_info` = off hides the species link on every card (F-50); `show_charts` = off hides the statistics charts; `allow_inputs` = off removes delete actions and the "Start now" button; `allow_weather_input` controls the weather input (F-47).
- **Built-in presets** (clarification point 10): `full` (everything visible), `research` (`show_species_info` off), `display` (projector: `allow_inputs` off, only the overview without navigation in a large font, `body[data-preset="display"]`; a gear icon in the app bar leads to the settings and, there, an overview icon leads back). Display names localized in the client.
- **API/UI:** `GET /api/presets`, `POST /api/settings/preset` (protected; newer `schemaVersion` → 400 `preset_too_new`, no silent partial import). Settings → General → preset panel (radio cards); applying reloads the shell, navigation/gating/flags take effect immediately.
- **Marked as not finished (since 2026-12-02):** above the preset cards, the same note as above the protection levels (F-72) says that the presets may still change and asks for feedback, with a link to the Feedback tab. The set of presets and their flags are not final.
- **Lockout protection (deviation):** the settings page always stays reachable, even if the preset removes it from the menu – otherwise the "display" preset would be a trap; its protection is the password (F-41). Without settings in the menu, the app bar shows a gear icon to them (`renderShortcut` in `nav.js`, host `#appShortcut`); on the settings page of a preset with a single page it becomes the way back to that page. All other hidden pages are blocked via direct URL as well.
- **Deliberate decision:** the flags are enforced **on the client** (navigation + router). The APIs still deliver full data; this is accepted as an educational hurdle – presets are not a security feature (security = F-41).
- **Tests:** `internal/config/preset_test.go`, `internal/web/preset_test.go`, `TestAppShellKeepsSettingsInReach` (`internal/web/ui_test.go`).

**Affected components:** `internal/config`, `internal/web` (state construction, `/api/settings/*`), `nav.js`, `preset.js`, `pages/*`, `pages/settings.js`.

**Dependencies:** F-41 (protection); basis for F-46, F-50.

**Acceptance criteria (met, with the deviation for the settings page)**

- A preset change affects all pages without a restart; deactivated pages are not reachable (not even via direct URL).
- `preset_schema_version` present; a preset from an older version loads cleanly (defaults), a newer one produces a clear, localized message.
- Standard presets are usable without manual configuration.

**Extension options:** presets specific to species groups (birds/insects/…); preset preview.

### F-46 ⬜ Preset export/import via code/QR

Transfer presets between devices without a terminal – and make a new Pi ready for use quickly.

**Deferred (2026-10-30):** first the preset concept (F-45) is reworked (clarification point 14); otherwise the code format would depend on a preset schema that is still changing. No longer part of the V1 core. The Wi-Fi `WIFI:` QR does not depend on presets and has moved to F-55.

**Technical requirements**

- Serialize the preset to a compact, versioned string (e.g. Base64 of a compressed JSON, `preset_schema_version` embedded); display as a **string and QR image**.
- **Import without an in-app scanner** (2026-07-02): camera access in the browser requires a secure context (HTTPS), which `http://<host>.local` does not offer. The QR therefore encodes a **URL** (e.g. `http://<host>.local/setup?preset=<code>`) that the **native camera app** opens; wizard/settings read the code from the parameter. Alternatively: type/paste the code as text. QR image generation bundled locally (no CDN – offline requirement).
- Import in the setup wizard (F-01) **and** in the settings. Invalid/too new code → clear message, no silent partial import.
- **In V1, code/QR is the primary storage and transfer medium** (printed or as a file). The in-app preset library is dropped together with the companion app (see `vision.md` E-4 clarification).

**Affected components:** `internal/web` (serialization, setup endpoint, URL parameter import), `pages/settings.js`, setup wizard, QR rendering in the frontend (bundled locally, shared with F-55).

**Dependencies:** F-45 (rework, clarification point 14); F-01 (exists); reuse the QR generation from F-55.

**Acceptance criteria**

- A new device is ready for use via QR/code in < 5 min.
- An exported code reproduces the same configuration on a second device; a version mismatch is reported understandably.

**Extension options:** signed/short-lived codes; preset library with categories in the app.

### F-47 ✅ Weather entry (structured, shared, per day/Pi)

Simple, structured daily weather recording as shared, **non-personal** Pi data (basis for filters and comparisons).

- **Data:** table `weather_days` (`date` TEXT PK = local calendar day, `condition`, `temperature_c` REAL NULL, `updated_at`) in the same SQLite DB as the detections (`internal/birdnet/weather.go`), so that F-48 can filter via a join. Conditions: `sunny`, `partly_cloudy`, `cloudy`, `rain`, `snow`, `fog`, `storm`. Temperature optional, canonical in °C (clarification point 12), −40…50 °C, rounded to 0.01 °C. **No free text, no name** (`privacy.md`).
- **Edit semantics:** one entry per day per Pi, "last one wins"; `updated_at` is shown (without a person, no history; clarification point 8).
- **API:** `GET /api/weather?from=&to=`, `PUT /api/weather/{date}`, `DELETE /api/weather/{date}` for wrong entries (P-7). Writing without a password, but bound to `allow_weather_input` on the server (403).
- **UI:** widget on the home page (day selection, default today); without the flag the home page only shows today's entry. Display and input in °C or °F depending on the format region (F-49).
- **Weather switch:** Settings → General → "Use weather" (`runtime.weather_enabled`, default on). Off hides the weather everywhere: no entry widget and no display on the home page, no weather filter (F-48), no weather row in the day heatmap (F-58). A saved filter is then not sent, but kept for switching back on. `PUT`/`DELETE /api/weather/{date}` answer with 403 `weather_disabled`; reading stays open, saved entries are kept. Unlike the preset flag `allow_weather_input` (input only), the switch toggles the whole feature.

**Affected components:** `internal/birdnet` (`weather.go`), `internal/web`, `internal/config`, `weather.js`, `home-widgets.js` (block "Weather today", F-68).

**Dependencies:** F-45 (visibility); F-49 (unit). Prerequisite for F-48.

**Acceptance criteria (met)**

- Weather can be set and changed per day; "last one wins" is traceable; no names/free texts in the schema (privacy checklist).
- Values stored in a structured way and queryable for filters (F-48).

**Extension options:** change trail (timestamps); automatic filling (F-52); sensors (F-53).

### F-48 ✅ Weather filter in the overviews

Filter detection/statistics views by weather ("only sunny/warm days").

- **Filter:** on statistics (all views), "Species" (list and species page, F-66) and "All detections": condition chips (multiple selection = OR) plus temperature from/to (two number fields instead of a slider – more precise to operate on a phone; unit according to F-49). The filter applies across pages for the browser tab (`sessionStorage`).
- **Days without weather data:** hidden with an active filter, with temperature limits also days without a temperature; the filter bar says so explicitly and, without a filter, shows on how many days weather has been entered.
- **Query:** the date join uses the viewer's UTC offset (like the statistics buckets), as an `IN` subquery on the small weather table. Filtered aggregations are cached for 60 s; weather changes clear the cache.

**Affected components:** `internal/birdnet` (query), `internal/web`, `pages/statistics.js`, `pages/detections.js`, `widgets.js`.

**Dependencies:** F-47.

**Acceptance criteria (met):** the filter "only sunny" / "> X °C" returns the correct subset; days without weather data are handled unambiguously (documented); performance on the Pi stays responsive.

**Extension options:** combined filters (weather + species + time, worked out as F-65); correlation view activity vs. weather (worked out as F-63).

### F-49 ✅ Units & formats (localization for DE/US)

Localized units and formats as a **release-critical** addition to i18n (F-30) for the US market. Settings → General → "Language and formats" → "Units and formats": "Match the interface language" (default, `format_region` = `""`: Deutsch → Germany, English → USA), Germany or USA. `/api/i18n` returns the effective region (`formatRegion`), `dom.js` formats accordingly:

| | Germany | USA |
|---|---|---|
| Temperature | °C | °F |
| Date | 07.09.2026 | 9/7/2026 |
| Time | 09:05 | 9:05 AM |
| Numbers | 1,5 | 1.5 |
| Weeks (statistics) | from Monday, ISO calendar week ("Week 43") | from Sunday, named after the first day ("Week of 10/18/2026") |

- **Language vs. region:** words (month names, "5 min ago") follow the UI language, numbers and units the region; an English interface with German formats is possible without formats mixing on one page.
- **Temperature:** °C stays stored (clarification point 12). Weather input, weather filter and CPU temperature convert only in the display; inputs in °F are converted to °C before saving, limits −40…122 °F. The server rounds to 0.01 °C so that a °F value comes back unchanged. The client widens the filter limits by half a display digit (0.05°), so that a day shown as "70 °F" also passes "from 70 °F".
- **Weeks:** `GET /api/statistics` takes `weekStart=monday|sunday`; week buckets are named after their first day (`2026-10-19`).
- **Limits:** the native date field in the weather widget (`<input type="date">`) shows the format of the browser language, not of the region. Sun times use `fmtTime`. Input fields accept a decimal comma and a decimal point in both regions.

**Affected components:** `internal/i18n`, `internal/web`, `internal/config`, `dom.js`, all frontend modules with numbers/dates.

**Dependencies:** F-30; works with F-47 (temperature), F-20 (sun times).

**Acceptance criteria (met)**

- The US locale shows °F, the US date format, the correct start of the week; the DE locale correspondingly metric/ISO.
- No mixed units/formats on one page.

**Extension options:** further locales; user-side override of individual formats.

### F-50 🔶 Research mode (bird info can be shown/hidden)

Preset-controlled switch whether the Pi shows information about common species – or whether users look it up themselves.

**Partial scope (2026-10-21):** as long as there are no species profiles (F-22), the species info is a link "More about this species ↗" to the Wikipedia article of the scientific name in the UI language (the user opens it in their own browser, the Pi transmits nothing – `privacy.md`). In the preset "Research yourself" (`show_species_info` off) the link is dropped everywhere; species names stay visible.

**Technical requirements**

- Preset flag `show_species_info` (F-45). With "off", profile/info content (F-22) is hidden; the detection itself stays visible.
- **Scope decided (2026-07-02, clarification point 7):** **only image and description** are hidden; the **species name stays visible** (German + scientific name). Users know what was detected and look the content up themselves. A graded mode (also hiding the name) stays an extension option.

**Affected components:** `internal/web` (state), `pages/species.js`/`detection.js`, `nav.js`.

**Dependencies:** F-45; linked in content with F-22.

**Acceptance criteria:** with research mode active, the defined info content is hidden consistently on all pages; switching without a restart.

**Extension options:** graded modes (name only / name+image / full).

### F-51 ⬜ Private notes in the PWA (local, active export)

**Dropped from V1 (2026-07-02):** belongs to the companion app (own repo, after V1). In V1, **paper** is the way. An additional reason besides the scope: notes in PWA storage are tied to the browser origin of *one* Pi, and iOS can delete the browser storage of non-installed web apps after inactivity – a "private diary" would be an unreliable promise on this basis.

Free-text diary of a user exclusively local on their own device; handing in only by active export.

**Technical requirements**

- Notes in PWA storage (IndexedDB), assigned to days/weeks; **no transmission to the Pi** (no endpoint for it – `privacy.md`).
- Export as a file/PDF, triggered by the user. Notice about the volatility of browser storage (recommend a backup).
- Works offline.

**Affected components:** PWA (new note store + UI), export module in the frontend. **No** backend.

**Dependencies:** PWA basics (F-10, exists).

**Acceptance criteria:** notes stay local; no network request contains note content (verified); the export produces a readable file; paper stays the guaranteed fallback for users without a smartphone.

**Extension options:** encrypted local storage; export incl. selected detections/weather.

### F-52 ⬜ Weather automatically from an internet weather service (optional, when online)

Fill in the daily weather automatically when the Pi has internet.

**Technical requirements:** optional query of a free weather service (e.g. Open-Meteo) based on the location (F-32); writes into `weather_days` (F-47) only where no manual entry exists (manual takes precedence); default off; outage/offline degrades cleanly.

**Affected components:** new `internal/weather` (fetcher), `internal/config`, `internal/web`.

**Dependencies:** F-47, F-32; deliberately after V1.

**Acceptance criteria:** with the feature active + online, days without a manual entry are filled in; manual entries are never overwritten; no errors without internet.

**Extension options:** historical weather backfill.

### F-53 ⬜ Additional sensors on the Pi (temperature/humidity)

Record measurements of local sensors and treat/filter them like weather.

**Technical requirements:** generic measurement schema (type, value, unit, time), extensible; sensor adapter behind the `internal/system` boundary; values can be integrated into overviews/filters (F-48); feature optional, invisible without the hardware.

**Affected components:** `internal/system` (sensor adapter), new/extended `internal/weather`, `internal/web`, frontend filters.

**Dependencies:** F-47/F-48 (shared display/filters); deliberately after V1.

**Acceptance criteria:** a connected sensor delivers values into the overview; without a sensor no empty/broken displays; filterable by measured quantity.

**Extension options:** calibration; further measured quantities (loudness, light).

### F-54 ⬜ Load test with several simultaneous clients

Verify that a reference device carries the planned number of clients. Planned before the first release; still open at `v0.1.0`.

**Technical requirements**

- Reproducible test scenario: 5–10 simulated clients poll overviews/API in parallel while the analysis runs; measurement of response times, CPU/RAM/swap, `droppedJobs`, temperature (uses F-34).
- Run on **both** reference devices (Zero 2 W and Pi 4/5); the result shows from how many simultaneous clients a Pi 4/5 is recommended instead of the Zero 2 W (clarification point 9).
- Additional scenario: several devices in the same room, each with its own hotspot and its own group (F-73). Measure whether the hotspots interfere with each other (channel selection, response times, connection drops).
- Document the results (comparison table).

**Affected components:** test/benchmark script (`deploy/` or `tools/`), `internal/web` (measurement only), F-34 metrics.

**Dependencies:** F-34 (metrics); reference hardware decision (clarification point 9).

**Acceptance criteria:** for the recommended device, response times stay below a defined limit at the target number of clients without UI blocking; results documented per device; approval decision made.

**Extension options:** automated endurance/stress run; regression threshold in CI.

### F-55 🔶 Device discovery and reachability (without Bluetooth)

Find and reach the Pi reliably without knowing its IP and regardless of whether it is in the Wi-Fi or in hotspot mode. Solves the question for which Bluetooth was originally considered – deliberately **without BLE** (reason: a PWA on iOS cannot use Web Bluetooth, and BLE would force a native app). Web name, port 80, Avahi service and both QR codes are implemented (2026-11-04), not verified on hardware; open are the fallback without mDNS and the check on phones (see "Open").

**Implemented**

- **Port 80 (decided 2026-11-04: always):** `SMARTFINCH_ADDR` takes a list (`:80,:8080` in the systemd unit). The app listens on every address; one that does not work (port in use, port 80 without permissions in a dev run) is logged and skipped. Displayed addresses, QR codes and the portal redirect use port 80 as soon as it is open, i.e. `http://amsel.local` without a port (`Server.SetURLPort`, `device.httpPort`); otherwise the first open port. 8080 stays for old links and bookmarks.
- **Avahi service:** `deploy/avahi/smartfinch-http.service` (to `/etc/avahi/services/`) announces `_http._tcp` on port 80 with `path=/` as "Smartfinch Pi <hostname>"; service browsers list the device. `avahi-daemon` announces `<hostname>.local` as before.
- **Web name (decided 2026-11-02, UI 2026-11-04):** `device.web_name` in the config, same rules as the device name; empty or equal to the hostname means "only the device name". It is set under Settings → Network → "Name & address" (`POST /api/setup/web-name`, protected by F-41); the wizard does not ask for it (stays F-73).
  - **Announcement:** `internal/system/webname.go` starts `avahi-publish --address --no-reverse <webname>.local <IPv4>` (package `avahi-utils`) and keeps it running as long as the name applies. The address is the IPv4 of the Wi-Fi interface, otherwise the first local IPv4 except link-local. It is checked every 15 s; on an IP change (Wi-Fi ↔ hotspot) and after a restart of `avahi-daemon` (hostname change) the announcement restarts.
  - **Name conflict:** if another device holds the name, `avahi-publish` would fall back to `name-2.local`. The app ends it instead, reports "conflict" and tries again after 5 min, because links and QR codes name the chosen name. Other errors are retried with a growing interval (15 s to 5 min).
  - **Status:** `status.webName` with `state` (`off`, `starting`, `published`, `conflict`, `no-address`, `unavailable`, `error`), name and address. The UI shows the state below the field and polls a few seconds after saving. Safe mode announces nothing and reports `simulated`.
  - **Addresses:** `device.localUrl` names the web name as soon as it is announced or currently being checked, otherwise the hostname; `device.hostnameUrl` always the hostname, `device.hotspotUrl` the hotspot address, `device.ipUrl` the primary IPv4 address (`status.primaryIp`: the Wi-Fi interface's, else the first private LAN address, else the first other one that is not link-local; the same address the web name points at), `device.routerUrl` the name in the router's DNS. The address list shows web name, device name, router name and IPs.
  - **Router name (2026-12-09):** many routers enter the hostname from the DHCP request into their DNS under the local domain they hand out (`smartfinch-pi.fritz.box`, `smartfinch-pi.lan`). That name needs no mDNS, so it opens on Android, and it survives a new DHCP lease. `internal/system/routername.go` reads the domains from `/etc/resolv.conf` (`search`, `domain`; NetworkManager writes the DHCP domain there; `local` skipped, because phones resolve it via mDNS; every other domain, `localdomain` included, is checked by the lookup), looks up `<hostname>.<domain>.` through the system resolver and reports the first name that returns the primary IPv4 as `status.routerName`; a name that resolves elsewhere (resolvers answering unknown names with their own address) or not at all is not shown. The check runs in the background when a status is assembled and the last one is older than 5 min or names another hostname, address or domain, so status requests never wait for DNS; not in the hotspot. Safe mode simulates `<hostname>.lan`. Limit: a phone that bypasses the router's DNS (Android "Private DNS" with a provider name, a browser's own secure DNS with a fixed provider) cannot resolve it; the check runs on the Pi, not on the phone.
- **QR codes:** panel "QR codes for connecting" in Settings → Network (not in the wizard), for printing or for the projector. Step 1 names the network a phone must be in, after `status.connectedSsid` (2026-12-09): in the hotspot "Join the hotspot" with the hotspot SSID; in a Wi-Fi "Join the station's Wi-Fi" with that Wi-Fi's name (no code for it), plus the hotspot and `device.hotspotUrl` as the fallback when the station cannot reach the Wi-Fi; without a known connection (Ethernet, no Wi-Fi) both cases in one hint. The hotspot code stays available in every case. Generated locally by `static/app/qr.js` (ISO/IEC 18004, byte mode, error correction M, version 1–40), drawn as SVG via `qrCode` in `widgets.js`, dark on white in both schemes.
  - **Wi-Fi QR** (moved here from F-46, 2026-10-30): `WIFI:T:WPA;S:<SSID>;P:<password>;;`, for the open hotspot `WIFI:T:nopass;S:<SSID>;;`; `\ ; , : "` are escaped. Only for the Pi hotspot, never for any other Wi-Fi – otherwise the Pi would pass on its password to anyone who sees the QR. The hotspot password is only in the NetworkManager profile: `GET /api/setup/hotspot/credentials` (protected by F-41, `Cache-Control: no-store`) reads it only at the push of a button ("Show hotspot code") via `nmcli --show-secrets` and never logs it. Safe mode returns a marked placeholder. Limit: the password is in plaintext in the QR and next to it; the UI points this out.
  - **URL QR:** in the hotspot `http://10.42.0.1`; in a Wi-Fi `device.ipUrl` by default (decided 2026-12-01), with a switch "IP address" / "Router name" (only with `device.routerUrl`) / ".local name" to `device.localUrl`, which follows a newly saved web name immediately. The IP stays the default, because it opens on every phone, also with a phone-side DNS service. Without an IP address only `device.localUrl` is shown. Reason: `.local` needs mDNS, which Android supports only from version 12 or 13 depending on the manufacturer, and which guest and organization Wi-Fis, some routers and mesh systems block (multicast filtering); a code that does not open on half of the phones defeats its purpose. Trade-off: the IP can change on a new DHCP lease, so the hint recommends a DHCP reservation for printed codes. A collapsible "Why not the .local name?" explains this in the UI.
- **Components:** `internal/system` (`webname.go`, `hotspot_access.go`, status), `internal/config` (`DeviceConfig.WebName`), `internal/web` (`discovery.go`: addresses, endpoints, portal), `main.go` (listeners, web name at startup), `deploy/avahi/`, `deploy/systemd/smartfinch.service`, `api.js`, `qr.js`, `widgets.js`, `pages/settings-network.js`, `components/network.css`.
- **Tests:** `webname_test.go` (announcement until confirmation, name equal to hostname, IP change, no address, conflict, missing `avahi-publish`, retry after an error, clearing and stopping, safe mode, choice of the primary IPv4) against a simulated publisher, `hotspot_access_test.go` (`WIFI:` escaping, hotspot address, safe-mode password), `discovery_test.go` (addresses with/without port and web name, IP URL with/without port and without an address, web name endpoint, credentials open/protected), `device_test.go`, `main_test.go`, 401 list in `auth_test.go`, contrast of the QR colors in `color_contrast_test.go`. There is no automatic test for `qr.js` (no JS test run in the repo); it was checked once with Node during implementation (reference code "HELLO WORLD" 1-M, format bits according to the standard, round trip with an own decoder over all masks), not with a phone camera.

- **Hotspot SSID unique per device** (implemented 2026-11-04, F-73): new devices have `Smartfinch-<last four hex characters of the serial number>`, changeable in the wizard; devices set up earlier keep `Smartfinch-Pi-Hotspot` (up to config schema v9 `SmartFinch-Pi-Hotspot`); hotspot mode stays recognizable in the Wi-Fi list. Hotspots already applied keep their SSID. Captive portal as the guaranteed emergency exit (F-02).
- **Catch the loss of broadcast reception in the Wi-Fi** (exists: Wi-Fi watchdog from `deploy/tune-host.sh`, see `deployment.md`). Without it, some Pi/router pairs lose ARP and mDNS after some time, and the Pi is reachable neither via `.local` nor via IP until a reboot.

**Open**

- **Check on hardware:** `avahi-publish` from within the service on Pi Zero 2 W and Pi 4; router name with a FRITZ!Box and another router (domain in `/etc/resolv.conf`, name found, opens on Android); resolution of `<webname>.local` on iOS, Android and Windows in the Wi-Fi and in the hotspot; conflict message with a second device of the same name; Wi-Fi QR with the camera app of iOS and Android (open and with a password); the URL QR then opens the app.
- **Fallback for environments without mDNS** (older Android clients, restrictive guest or organization Wi-Fis): the address list already shows the IPs and, where the router knows the device, the router name, and the URL QR names the IP by default; open are the manual entry of name/IP and "prefer the last working address". **Caution:** Wi-Fis with client isolation block *any* phone→Pi traffic, not only mDNS – then the hotspot is the only way (to be checked in a real network with client isolation; `deployment.md`).
- **URL QR on the completion page of the setup** (F-73) and for F-46: `qrCode` from `widgets.js` is prepared for this.
- ~~**PWA remembers known Pis**~~ **Dropped from V1 (2026-07-02):** a cross-device Pi list requires the companion app (every Pi is its own browser origin; a UI served by the Pi cannot provide a meaningful multi-Pi management). Moves to the companion app after V1.

**Affected components:** see "Implemented".

**Dependencies:** F-02 (hotspot and captive portal, exists); F-41 (exists) for the web name and Wi-Fi QR; F-73 (unique default names, web name in the wizard). The hotspot password stays optional (clarification point 4); with an open hotspot the SSID is enough for the Wi-Fi QR.

**Acceptance criteria**

- In the same network the Pi is reachable via `<webname>.local` and `<hostname>.local`, without knowing the IP and without `:8080` (implemented; not yet verified on iOS and modern Android).
- If no Wi-Fi is available, the hotspot can be recognized by its device-specific SSID and the portal is reachable.
- Manual name/IP entry works as a documented fallback; the setup docs describe the hotspot path for Wi-Fis with client isolation.
- The Wi-Fi QR connects an iOS and an Android phone to the hotspot without entering a password; the URL QR then opens the app (implemented, not verified with phones).

**Extension options:** cheap status display/LED on the field device (mode + IP readable directly); **Pi search via Bluetooth with the own app** after V1: the Pi sends device name, hotspot name and link, never passwords.

### F-57 ✅ Light/dark toggle per device

The app has a light and a dark scheme (Material 3). The default is "System": the scheme follows the light/dark setting of the tablet or phone. In the settings (General → "Appearance") every device can instead choose "Light" or "Dark" permanently.

- **Operation:** toggle System / Light / Dark (design according to F-81), in the same section as the font choice (F-82); the choice takes effect immediately, without a save button and without the settings password (it only affects this browser, not the Pi).
- **Storage:** cookie `sf_theme` (`light`/`dark`, one year; "System" deletes it, invalid values count as System) – only in the browser, the Pi stores nothing.
- **No flash:** the server reads the cookie when serving the shell and sets the `media` attributes of `theme-dark.css` and of the two `theme-color` metas as well as `color-scheme` accordingly (`themeHead` in `ui.go`), so that the very first frame appears in the chosen scheme. When toggling, `static/app/theme.js` changes the same attributes.
- **Contrast:** both schemes meet WCAG AA for all text roles (`color_contrast_test.go`).

**Affected components:** `internal/web` (`ui.go`, `server.go`), `static/app/theme.js`, `static/app/pages/settings.js`, `static/styles/themes/theme-dark.css`, `internal/i18n/locales`.

**Dependencies:** none; the settings page must be reachable (F-45 always allows it via direct URL).

**Acceptance criteria (met)**

- Without a choice the app follows the device setting, also when it changes while the app is open.
- After choosing Light or Dark, the scheme stays on this device also after reloading and restarting the browser; other devices are not affected.
- Everyone can toggle, even when the settings protection (F-41) is active.

**Extension options:** set the scheme for all devices via the Pi config (e.g. projector always light); high contrast as a third scheme.

---

## Part D – Visualizations (comparison with BirdNET-Pi and BirdNET-Go, 2026-10-28)

Derived from a comparison with [BirdNET-Pi (Nachtzuster)](https://github.com/Nachtzuster/BirdNET-Pi) (`daily_plot.py`, `plotly_streamlit.py`, `weekly_report.php`) and [BirdNET-Go](https://github.com/tphakala/birdnet-go) (dashboard "Daily Summary", analytics pages with d3). Only what is understandable without prior knowledge and runs on the Pi Zero 2 W without a chart library was adopted. Deliberately not adopted: ridgeline, acoustic succession and diversity index charts (too abstract for the target group), year-over-year (needs data over several years), Flickr images (requires being online, license), OBS overlay.

F-76 to F-79 (2026-11-13) do not come from the comparison. They use existing data and need no new table; all four are also blocks of the overview (F-68). F-80 (2026-11-16) extends the heatmap from F-58.

Shared rules for Part D: own SVG widgets in `widgets.js`, colors only via tokens (`static/styles/tokens/`, both schemes WCAG AA), time boundaries in the viewer's local time (`utcOffset` as in F-08), the weather filter (F-48) applies, aggregations cached for 60 s, hidden with the preset flag `show_charts` = off.

### F-58 ✅ Day heatmap species × hour

Compact day overview modeled on the BirdNET-Go "Daily Summary" and the BirdNET-Pi "Daily Charts": one row per species (descending by count), one column per hour, cell color = number of detections. Answers at a glance which species were active when on a day.

- **Place:** section "Day overview" of the statistics, the first on the page (F-67). The day is in the address (`#/statistics?day=2026-10-28&…`), "Back" from a cell lands on the same day. Day forward/back + date picker directly below the section heading; a day in the future becomes today. With the preset flag `show_charts` = off the section does not exist.
- **Data:** `GET /api/statistics/species-activity` (F-20) for `[local midnight, next midnight)` with the UTC offset of *this* day (summer/winter time is correct also in retrospect).
- **Widget:** `heatmap()` in `widgets.js` chooses 24 / 12 / 4 columns according to its own width (≥ 620 px / ≥ 400 px / below, `ResizeObserver`). Color scale with 6 levels, logarithmic, shared for all species of the respective column split (tokens `--color-heat-1…6`, `--color-on-heat-low/high`; text contrast ≥ 4.5:1 light and dark); legend "few … many".
- **Header rows:** daylight row night / twilight (column partly light, split diagonally: at sunrise night on the left, day on the right, at sunset the other way round) / day with ☼ and ☽ in the column of sunrise and sunset; weather row with the day's entry; current hour as a frame.
- **Interaction:** cell → "All detections" with `species`/`from`/`to` (`GET /api/detections`, `DetectionsInRange`), chip "Filtered: …" with "Show all"; species name → species page (F-66). Live detections (F-33) increase today's cell without reloading (not with an active weather filter).
- **Overview:** today's heatmap is the block "Through the day" there (F-68).
- **Total row and sum column:** in the day overview since F-80.
- **Not implemented:** novelty badges (F-59).

**Affected components:** `pages/statistics.js`, `widgets.js` (`heatmap()`), `api.js`, `pages/detections.js` (filter species + time range), `internal/birdnet` (`DetectionsInRange`), `internal/i18n/locales`, tokens for the color levels.

**Dependencies:** F-20 (endpoint, sun times), F-32 (coordinates for `sun`), F-47 (weather row, optional), F-33 (live, optional).

**Acceptance criteria (met)**

- For a chosen day the heatmap shows all species in descending order by count; cell values match the detection list.
- Readable at 360 px width without horizontal scrolling (six-hour mode).
- Without a location only the daylight row is dropped, without a weather entry only the weather row.
- Color levels distinguishable in light and dark (contrast test).

**Extension options:** time range instead of a day (sum over 7/30 days); limit to the top N species; export as image/PDF (F-25).

### F-59 ⬜ "Newly discovered" markers and weekly review

Highlights new species (BirdNET-Go: badges "first time / this year / this season / back"; BirdNET-Pi: weekly report with "Species Detected for the First Time"). A strong motivational anchor: "This week we discovered 2 new species."

**Technical requirements**

- Novelty status per species, calculated from the first visible detection: *first time ever*, *first time this year*, *first time this season* (meteorological seasons), *back again* (after ≥ 30 days without a detection; threshold configurable).
- Query: `MIN(timestamp)` per species overall / in the year / in the season as well as the last detection before the current period; result cached and invalidated on new detections.
- Display: small badge (icon + text, not only color) on the detection card, in the species list and in the heatmap (F-58); card "Newly discovered" on home.
- Weekly review (statistics or own card): week Mon–Sun, total number of detections and species with the change compared to the previous week (±, in %), top 10 species with change, list of the new species of the week. Week according to the format region (F-49).
- New endpoint, e.g. `GET /api/statistics/week?start=&utcOffset=` and novelty fields in existing responses (`novelty`).

**Affected components:** `internal/birdnet` (queries), `internal/web` (endpoint, fields), `detection.js`, `pages/home.js`, `pages/statistics.js`, `widgets.js`, `internal/i18n/locales`.

**Dependencies:** F-08; F-49 (start of week); F-58 optional.

**Acceptance criteria**

- A species detected for the first time carries the badge "New" on the card and in the species list; deleted or hidden detections (F-56) do not count.
- The weekly review matches the statistics totals; without a previous week (first week) no percentage is shown, but "new".
- Badges are recognizable without color perception (icon + text).

**Extension options:** timeline of all first records; weekly review as a printable page (F-25); notice via live update "New species!" (F-33).

### F-60 ⬜ Species accumulation curve

Cumulative number of different species over time (BirdNET-Go: `SpeciesAccumulationChart`). Valuable for teaching: the curve flattens when the local species community has largely been recorded.

**Technical requirements**

- Query: first detection per species in the chosen period, summed up per day (or week for > 90 days).
- Line chart as SVG with steps; dots on days with new species, tapping one shows the new species of the day.
- Period: 30 days / year / all time; Y axis with few integer ticks, X axis with dates in the format region (F-49).
- Endpoint e.g. `GET /api/statistics/accumulation?from=&to=&utcOffset=`.

**Affected components:** `internal/birdnet`, `internal/web`, `pages/statistics.js`, `widgets.js` (widget `lineChart()`), `internal/i18n/locales`.

**Dependencies:** F-08; shares the first-record query with F-59.

**Acceptance criteria**

- Final value of the curve = number of species in the period according to the species list.
- Understandable without a legend; readable on mobile devices.

**Extension options:** comparison of two periods or locations (companion app); weather coloring of the days (F-63).

### F-61 ⬜ Calendar heatmap per species (date × time of day)

On the species page (F-66): days on the X axis, time of day on the Y axis, color = detections per time window; plus lines for sunrise and sunset per day (BirdNET-Pi: Plotly heatmap, BirdNET-Go: `SeasonalHeatmap`). Makes the morning chorus, the shift with the length of the day and seasonal presence visible.

**Technical requirements**

- Query: detections of one species per local day and 30/60-minute window in the period (max. 1 year); an index on the timestamp is enough.
- Sun lines from `birdnet.SunTimes` per day (exists); leave out without a location.
- SVG grid, color levels normalized per species; axis labels only at intervals (months, 0/6/12/18 h).
- Endpoint e.g. `GET /api/species/{key}/calendar?from=&to=&utcOffset=`.

**Affected components:** `internal/birdnet`, `internal/web`, species page in `pages/species.js`, `widgets.js` (reuse the heatmap widget from F-58).

**Dependencies:** F-66 (species page), F-32 (sun times), F-58 (widget). Complements F-21 (weekly bars without time of day).

**Acceptance criteria**

- For a species with ≥ 30 days of data the pattern over the day is recognizable; sun lines are correct within ±10 min.
- Response time < 1 s on the Pi Zero 2 W for one year of data of a common species.
- The change between summer and winter time does not shift the cells by one hour (offset per day, not the current offset).

**Extension options:** compare several species side by side; switchable resolution.

### F-62 ⬜ 24-hour bird clock (polar chart)

Activity of one species (or of all species) as a clock with 24 segments, midnight at the top (BirdNET-Pi: polar bar in the Streamlit statistics, BirdNET-Go: `NocturnalClock`). More intuitive than an axis: "The blackbird sings mainly in the morning and in the evening."

**Technical requirements**

- Data source: `hours[24]` from `species-activity` (F-20) or the sum of all species; no new endpoint.
- SVG with 24 circle segments, radius = count (normalized per species); background ring day/night from `sun`; numerals 0/6/12/18.
- Place: species page (F-66) and optionally a home card for the day.

**Affected components:** `widgets.js` (widget `dayClock()`), `pages/statistics.js`, `internal/i18n/locales`.

**Dependencies:** F-20; F-32 for the day/night ring.

**Acceptance criteria**

- Segments match the sparkline of the same species; the time orientation (0 h at the top, clockwise) is labeled.
- Readable from 160 px diameter.

**Extension options:** classification as diurnal/crepuscular/nocturnal as text; comparison of two species in one clock.

### F-63 ⬜ Weather comparison view

Connects the weather entries (F-47) with the activity (BirdNET-Go: `WeatherPage`; noted in F-48 as "correlation view"). Example question: "Do birds sing less when it rains?"

**Technical requirements**

- Daily bars (detections and species per day) with a weather icon above each bar; days without a weather entry marked neutrally.
- Group comparison: average detections and species per weather condition (only conditions with ≥ 3 days, number of days stated), optionally by temperature ranges.
- Deliberately simple statistics (averages, no correlation coefficients); notice "few days = uncertain".
- Endpoint e.g. `GET /api/statistics/weather?from=&to=&utcOffset=` (join with `weather_days` as in F-48).

**Affected components:** `internal/birdnet`, `internal/web`, `pages/statistics.js`, `widgets.js`, `weather.js`, `internal/i18n/locales`.

**Dependencies:** F-47, F-48; F-52/F-53 extend the data basis.

**Acceptance criteria**

- Averages per condition match the filtered statistics totals (F-48).
- With too few days a notice is shown instead of a number.

**Extension options:** hourly weather (F-52/F-53) as a row in the heatmap (F-58); export for teaching (F-24).

### F-64 ⬜ Live spectrogram (computed in the browser)

Running spectrogram of the microphone signal (both comparison projects offer it). Attractive for the projector preset and for understanding what BirdNET "sees".

**Technical requirements**

- The Pi only delivers a compressed audio stream (e.g. Opus/MP3 or PCM at a low rate); the FFT runs in the browser (Web Audio `AnalyserNode`, canvas), so that the Pi Zero 2 W does not have to compute additionally.
- Stream only while the view is open, max. 1–2 simultaneous listeners (load test F-54); stopped when leaving the page.
- Display from 250 Hz to 12 kHz, color scale as in F-06; detections are overlaid as a marker with the species name (F-33).
- Privacy: live audio only in the local network and only if allowed by the preset (new flag, e.g. `allow_live_audio`, default off); notice in `privacy.md`.

**Affected components:** `internal/web` (stream endpoint), audio pipeline (branch), new page or home card, `internal/config/preset.go`, `documentation/privacy.md`.

**Dependencies:** F-45 (preset flag), F-54 (load), F-29 (human detection: speech can be heard live – clarify before release).

**Acceptance criteria**

- The spectrogram runs smoothly on an older tablet; the CPU load of the Pi rises by < 10 % with one listener.
- Without preset release the stream endpoint is locked (403).

**Extension options:** spectrogram only without audible sound (more privacy-friendly); "freeze" a still image and save it.

### F-76 ✅ Morning chorus "Who sings first?"

Ranking of a day: which species was heard first in the morning, and how long before or after sunrise? Example question: "Who is the early riser in our garden?"

- **Window:** 120 minutes before to 240 minutes after the day's sunrise; without a location 03:00–10:00 local time. `morningWindow(dayStart, utcOffset, sun)` in `widgets.js` calculates it from `sun` of the day query (`species-activity`, F-20) and the UTC offset with which the day was queried; this way it is also correct on the day of a clock change.
- **Data:** a second request `GET /api/statistics/species-activity` for the window, with the same UTC offset. For this, `SpeciesActivity` has the field `first`: the earliest detection of the species in the period (`MIN(timestamp)` per species and hour, the minimum of these), as a timestamp like for a detection. No new endpoint; cache, weather filter (F-48) and hidden species (F-56) as before. When merging a species, `localizeActivity` keeps the earlier time.
- **Widget:** `firstSongList(species, {start, end, sunrise, href})` in `widgets.js`: ordered list (`<ol>`), sorted by `first`. Per row rank, species name, time (F-49) and the distance to sunrise in words ("38 min before sunrise", "1 h 12 min after sunrise", "at sunrise"); plus a timeline over the window with one dot per species, a line at sunrise and above it start, ☼ and end. The timeline is `aria-hidden`, the list carries the content. The timeline is below the text, next to it from 600 px widget width (container query; browsers without container queries show it below). At first at most 10 species, the rest via "Show all n species"; the focus then moves to the first new species.
- **Interaction:** the species name is a link to the detections of the species in the window (`#/detections?species=…&name=…&from=…&to=…`). If "Detections" is hidden in the preset, it is text.
- **Place:** statistics, section "Day overview" (F-67) below the heatmap, for the same day, with a line that names the window. If the day has detections but none in the window, an empty state is shown there; if the day has none at all, the section is missing (the empty state of the heatmap is enough). Block `first_song` of the overview for today (F-68, off by default, flag `show_charts`); without detections in the window it is missing like every block without data.
- **Live:** a live detection (F-33) of a species that has not yet occurred in the window enters the list without reloading (`noteFirstSong`), in the statistics and in the block.

**Affected components:** `internal/birdnet` (`SpeciesActivityRange`), `internal/web` (`localizeActivity`), `widgets.js` (`firstSongList()`, `morningWindow()`, `noteFirstSong()`), `pages/statistics.js`, `home-widgets.js` (data set `firstSongToday`), `home-layout.js`, `styles/components/pages.css`, `internal/i18n/locales`, `documentation/api.md`.

**Dependencies:** F-20 (endpoint, sun times), F-32 (coordinates), F-58 (day navigation); F-67 for the tab, F-68 for the block.

**Acceptance criteria (met)**

- The order matches "All detections" for the window; hidden detections (F-56) do not count.
- Without a location the fixed window applies, and the reference to sunrise is missing; without detections in the window an empty state appears.
- On the day of a clock change the window is correct (offset of the day as in F-58).
- The list is understandable without the timeline (screen reader, 360 px width). This has not been checked with a screen reader.

**Extension options:** evening chorus (last detection before sunset); average over 7 days ("sings on average 40 min before sunrise"); compare two days.

### F-77 🔶 Station calendar (days of the year)

Grid of all days: one column per week, one row per weekday, cell color = detections or species of the day, all species together. Shows the seasonal course, gaps and outages of the station. Complements F-61 (one species, date × time of day).

- **Data:** `GET /api/statistics?period=daily` returns all days with `count` and `species`; no backend part. The weather filter (F-48) applies.
- **Widget:** `calendarGrid(days, {metric, weeks, onDay})` in `widgets.js`. The last column is the current week; start of the week according to the format region (`weekStartsSunday()`, F-49). Number of weeks according to its own width (cell 14 px, gap 2 px, at most 53; `ResizeObserver` as in `heatmap()`), `weeks` limits it additionally. Colors: the heatmap classes `.heat-0` … `.heat-6` (`--color-heat-1…6`), level from `heatLevel`, logarithmic over the visible weeks. Month names above the week with the first of the month, weekdays on the left (every second one labeled), legend "few … many". Days without a detection are empty cells, future days are missing; today has a ring.
- **Operation:** `role="grid"` with rows (`role="row"`, weekday as `rowheader`) and one tab stop. ← / → change the week, ↑ / ↓ the weekday, Home / End jump to the first and last week of the row. Every cell has `aria-label` and `title` ("May 3, 2026: 412 detections, 18 species" or "… no detections"). Enter, space or tapping a day with detections calls `onDay(day)`; the statistics show this day in the day overview above (address via `replaceState`, the page scrolls to the section, focus on its heading). When redrawing (the width changes), the tab stop and focus stay on their day.
- **Toggle** Detections / Species below the section heading; state in the hash query (`#/statistics?…&metric=detections|species`, invalid value → `detections`).
- **Place:** statistics, section "Calendar" below the day overview (F-67); block `calendar` of the overview with the last 12 weeks and the link "Whole year" (`#/statistics?view=calendar`, scrolls to the section; F-68, compact, off by default, flag `show_charts`). The block loads the daily values via the context (data set `dailyStats`) and reloads them with the numbers after live detections. If "Statistics" is hidden in the preset, the cells are not links.

**Affected components:** `widgets.js` (`calendarGrid()`), `pages/statistics.js`, `home-widgets.js`, `home-layout.js`, `styles/components/pages.css`, `internal/i18n/locales`.

**Dependencies:** F-08 (daily values), F-49 (start of week), F-58 (color levels, day view), F-67 (tab and link); F-68 for the block.

**Acceptance criteria**

- The cell values match the daily table in the section "Trend" (same query).
- At 360 px width without horizontal scrolling (16 weeks instead of smaller cells).
- Color levels distinguishable in light and dark; every cell is reachable by keyboard.
- Open: response < 1 s on the Pi Zero 2 W with one year of data. Not measured on hardware.

**Extension options:** weather icon per day (F-63); mark days with a new species (F-59); selectable year; export as image/PDF (F-25).

### F-78 🔶 Records and streaks

Best values of the station as tiles: species overall, most active day, most species-rich day, current and longest streak, most active hour. Motivation for regular visitors and an eye-catcher in the projector preset.

**Technical requirements (current state)**

- Endpoint `GET /api/statistics/records?utcOffset=` → `{speciesTotal, daysActive, busiestDay: {date, count}, richestDay: {date, species}, currentStreak, longestStreak, busiestHour: {hour, count}}`. Without data `busiestDay`, `richestDay` and `busiestHour` are `null`. Open like `GET /api/summary` (F-72); the handler is thin.
- `Records(utcOffsetSeconds)` in `internal/birdnet/sqlite.go` (part of `DetectionRepository`):
  - Daily values from `Statistics("daily", …)` (cached), without weather filter: best values apply to the station.
  - Streak = consecutive local days with at least one detection. The current streak ends today or yesterday: a today without a detection yet does not break it; two empty days result in 0.
  - On a tie the earlier day keeps the record; for the hour the earlier one wins.
  - `speciesTotal` = different visible species overall (by scientific name, like `species` of the statistics).
  - `busiestHour` = local hour with the most detections of the last 30 days (condition on the timestamp index); `null` without a detection in this time.
  - Cached for 60 s per offset and visibility state, discarded on writing/deleting; hidden detections (F-32, F-56) do not count.
- Display: `recordTiles()` in `widgets.js` (six tiles; `statTile()` is the tile that "Today in numbers" uses as well). Only as the block `records` of the overview (F-68, wide, off by default); the tile row in the statistics was removed on 2026-11-20 (F-67). The date of the most active and of the most species-rich day leads to the day overview of the statistics (`#/statistics?view=day&day=…`).
- The overview loads the values once per page view (data set `records`), not after live detections and not at the change of day.
- Empty state: without detections the block shows "No records yet". The tile "Busiest hour" is missing if nothing was detected in the last 30 days.

**Deviations and limits**

- 🔶, because the response time on the Pi Zero 2 W with 100,000 detections has not been measured.
- One UTC offset applies to the whole history (as with `Statistics`): the browser sends its current one. Detections from the other half of the year (summer/winter time) therefore fall on the neighboring day in the hour around midnight. This shifts a streak only if a day has detections exclusively in this hour.
- With `show_charts` = off there is no "Day" view; the dates are then text without a link.

**Affected components:** `internal/birdnet` (`Records`), `internal/web` (`handleRecords`, route, route lists in `protection_test.go` and `privacy_test.go`), `api.js`, `widgets.js`, `home-widgets.js`, `home-layout.js`, `pages/statistics.js`, `styles/components/home.css`, `internal/i18n/locales`, `documentation/api.md`.

**Dependencies:** F-08; F-67 and F-68 for the places.

**Acceptance criteria**

- The values match the daily table and the species list; an empty database results in an empty state instead of zeros.
- The streak counts correctly across midnight and across a clock change (local days).
- Response < 1 s on the Pi Zero 2 W with 100,000 detections.

**Extension options:** records per species; notice "New record!" via live update (F-33); records of the year; day boundaries with the offset of the respective day.

### F-79 ✅ Activity curve today

Detections of all species per hour for today, with yesterday as comparison. Easier to read than the day heatmap (F-58) and the first chart of the overview on a phone.

- **Place:** block `hours` of the overview (F-68), visible in the default layout of `full` and `research`. Flag `show_charts`.
- **Data:** `species-activity` (F-20) for today and for yesterday, each `[local midnight, next midnight)` with the UTC offset of the day (as in F-58), hours summed over all species. No backend part. Both queries come from the context of the overview and are shared with the other blocks.
- **Widget:** `hourBars(hours, {compare, sun, nowHour, onBar})` in `widgets.js`: 24 bars, the comparison day as a step line on the same scale (token `--color-chart-compare`, with an outline in the surface color, so that the line stays readable also over a bar). Columns with a day/night background from `sun` as with the sparkline (`--color-spark-*`); axis 0/6/12/18 h (`fmtHour`); only the maximum is labeled. The current hour has a mark below the column and a stronger bar. Legend "today" (bars) and "yesterday" (line). `update()` redraws after a change and keeps the keyboard focus on the bar.
- **Interaction:** an hour with detections is a button over the full column height, with `aria-label` ("07:00–08:00: 31 detections, yesterday 22", times according to F-49), and opens the detections of the hour (`#/detections?from=…&to=…`). If "Detections" is hidden in the preset, the bars are not buttons. Below the chart there is a text line with the most active hour and yesterday's count up to the same time (from `summaryYesterday`, F-68).
- **Live:** a live detection (F-33) from today increases the bar of its hour without reloading.
- **Without data:** if there are no detections today or yesterday, the block is missing; the first live detection shows it. Without a location only the day/night background is missing.

**Affected components:** `widgets.js` (`hourBars()`), `home-widgets.js`, `styles/tokens/color-component-aliases.css`, `styles/themes/theme-dark.css`, `styles/components/pages.css`, `internal/i18n/locales`.

**Dependencies:** F-20 (endpoint), F-33 (live), F-68 (block); F-32 for the day/night background, optional.

**Acceptance criteria (met)**

- The sum of the bars equals "Detections today" in the block "Today in numbers". After a live detection the bars run ahead until the numbers are reloaded (~12 s).
- Readable at 360 px width; without a location only the day/night background is missing.
- Today and yesterday can be distinguished without color perception (bars and line); line and bars have ≥ 3:1 against their backgrounds in both schemes (`color_contrast_test.go`).
- A live detection increases the bar without reloading.

**Extension options:** comparison with the average of the last 7 days; the same curve in the day overview of the statistics above the heatmap; species instead of detections per hour.

### F-80 ✅ Day heatmap: total row and sum column

The heatmap in the day overview of the statistics (F-58) has a summary of the day as the top row and a column with the daily sum per species. Answers without calculating how much was going on in total that day and how many detections each species has.

- **Total row:** first row above the species, name "Total (x species)" or "Total (1 species)", x = number of species rows. Every cell is the sum of all species in this column (hour, in the 12- and 4-column split the time window).
- **Sum column:** column "Σ" after the species name and before the data cells with the species' detections of the day (sum of the row's cells); in the total row the sum of the day.
- **Data:** summed in the frontend from the response of `species-activity` (F-20). No backend part.
- **Color:** the total row has its own scale (the same 6 levels, logarithmic, relative to its own maximum), so that it does not compress the scale of the species. The sum column shows numbers without a color level.
- **Widget:** `heatmap()` with `opts.totals`; `opts.onTotalCell(fromHour, toHour, el)` and `opts.onSum(sp, el)` turn total cells and sums into buttons. In the 4-column split the name column is narrower (at most 7 rem), so that the cells stay as wide as without the sum column.
- **Interaction:** cell of the total row → "All detections" with `from`/`to` without a species; sum of a species → detections of the species for the whole day. The sum of the total row is not a link.
- **Live and weather filter:** row and column are calculated from the species at every drawing and thus follow the live count (F-33) and the weather filter (F-48) like the cells.
- **Overview:** the block "Through the day" (F-68) does not show the row and column; the daily totals are in "Today in numbers" and in the activity curve (F-79) there.
- **Limit:** like the cells from F-58, the new links in the statistics do not check whether "Detections" is hidden in the preset.

**Affected components:** `widgets.js` (`heatmap()`), `pages/statistics.js`, `styles/components/pages.css`, `internal/i18n/locales`.

**Dependencies:** F-58 (widget), F-20 (data); F-33 for the live count, optional.

**Acceptance criteria (met)**

- The total row is above the first species and is called "Total (x species)"; x equals the number of species rows.
- Every cell of the total row is the sum of the cells below it in the same column.
- The value of the sum column is the sum of the cells of its row; a click on a total cell or a sum shows exactly as many detections in the detection list.
- At 360 px width the heatmap with the additional column stays readable without horizontal scrolling.
- A day without detections still shows only the empty state, no total row.

**Extension options:** switchable sorting of the species by sum or name; share of the species in the day in percent; replace the total row with the activity curve (F-79).

---

## Part E – Page layout and personalization (2026-10-30)

Reorganization of the web UI modeled on BirdNET-Pi (Overview, Today's Detections, Species Stats) and BirdNET-Go (Dashboard, Detections with filters, Species, Analytics). Reason: the statistics bundle three views behind toggles below the chart plus a species list without a time reference; "All detections" has no filter except the weather; species have no page of their own. In future every page answers one question:

| Page | Question |
|---|---|
| Overview | What is happening now and today? |
| Detections | What was heard when? Listen, check, delete |
| Species | Which species do we have, and what do we know about a species? |
| Statistics | How does this change over weeks and months? |
| Settings | Device, analysis, system |

Shared rules for Part E:

- The filter and view state of a page is in the hash query (`#/<page>?…`), so that the back button, bookmarks and links from the heatmap, widgets and species page work uniformly. Only the weather filter stays in `sessionStorage` across pages (F-48).
- Personalization without accounts (`vision.md` §1): the operator sets the default in the preset (F-70), every device can customize it in its own browser (F-69). The Pi stores nothing per person.
- New home cards of other features (e.g. "Newly discovered" F-59, bird clock F-62, system status F-34, favorites F-23, morning chorus F-76, station calendar F-77, records F-78) are implemented as widgets of the registry from F-68.
- Order (decided 2026-11-13, clarification point 13): F-68 with F-79, F-69, F-67, F-77 with F-76, F-78, F-65, F-66. F-70 follows after the preset rework (clarification point 14). Every stage can be shipped on its own.

### F-65 🔶 Filter bar and filters for "All detections"

Makes long detection lists manageable: filters by time range, species, confidence and recording, grouping by day and grouping of the same species (BirdNET-Pi "Today's Detections" with search, BirdNET-Go "Search"). The filter bar is a shared widget that F-66 reuses.

**Technical requirements (current state)**

- Widget `filterBar({label, fields, more, active, onReset})` in `widgets.js` (design since F-81): the important fields (`fields`) are always visible in a wrapping row, with a small label above. The less frequently used ones (`more`) are collapsed behind "More filters (n)" at every width (`aria-expanded`); n counts the active filters with `more: true`. Below them the active filters as chips that remove the filter ("Blackbird ✕", `aria-label` "Remove filter: Blackbird"), and "Reset filters". Expanded, the body has two columns from 720 px. The page holds the state and calls `update()` after every change. Plus `filterField()` (labeled field), `chipGroup()` (one of several, `aria-pressed`) and `toggleChip()` (on/off).
- State in the hash query: `#/detections?species=…&name=…&range=today|yesterday|7d|30d&from=…&to=…&conf=high|medium&audio=1&sort=oldest|confidence&group=1&size=10|50&offset=…`; default values are not in the address, missing or invalid values count as "not filtered". Every change (filter, sorting, page size, grouping, paging) writes a history entry via `pushState`; the back button triggers a `hashchange`, and the router rebuilds the page from the address. A filter change jumps to the first page.
- The links from the heatmap, overview, morning chorus and activity curve (`species`, `name`, `from`, `to`, F-58) are the same parameters; the former scope chip is the chip of the bar. `from`/`to` (Unix seconds) take precedence over `range`.
- Filters:
  - Split: time range, species and confidence are in the row; date from–to, "Only with a recording", sorting and weather under "More filters".
  - Time range: All / Today / Yesterday / 7 days / 30 days (`range`, local days up to and including today, boundaries at local midnight) or date from–to (whole local days as `from`/`to`; a single date is this day).
  - Species: input field, below it (floating above the list) up to eight suggestions from `GET /api/species` (common or scientific name contains the input, language according to F-31), filtered on the client; Enter takes the first.
  - Confidence as a lower limit, select list with the words of the card: "All", "Likely · 75 % and up", "Very likely · 90 % and up"; thresholds `CONFIDENCE_MIN` in `dom.js`, which `confidenceClass` uses as well.
  - Only with a recording.
  - Sorting: newest first (default), oldest first, most confident first; one other than the default appears as a chip.
  - The weather filter (F-48) is in the bar, keeps its state in `sessionStorage` (not in the address) and appears as a chip; "Reset filters" resets it as well.
- Display: subheading per local day ("Today", "Yesterday", otherwise the date according to F-49). Toggle "Group the same species" (`group=1`): consecutive cards of the same species on the current page and on the same day are combined into one row ("Blackbird ×4 · 06:02–06:40", `<details>`), which expands into the cards; the cards are created on first opening (`detection.js` stays the only card). The toggle only redraws, without a request.
- API: `GET /api/detections` additionally has `minConfidence` (0–1, inclusive), `hasAudio` (`1`) and `sort` (`newest`|`oldest`|`confidence`); invalid values → 400. All filters can be combined with each other and with the weather filter. `detectionFilterFromRequest` in `internal/web/detections.go` validates, `DetectionsFiltered(DetectionFilter, limit, offset, WeatherFilter)` in `internal/birdnet/sqlite.go` queries (part of `DetectionRepository`; `DetectionsPage` and `DetectionsInRange` call it).
- Query plan: time and species go through `idx_detections_timestamp`/`idx_detections_scientific`. "Most confident first" has no index: SQLite reads the matching rows and keeps only the top `LIMIT+OFFSET` in the sorter (`SCAN detections | USE TEMP B-TREE FOR ORDER BY`). An index on `(confidence, timestamp)` was measured and rejected (numbers in the changelog of 2026-11-16); `TestConfidenceOrderQueryPlan` pins the plan.

**Deviations and limits**

- 🔶, because the response time on the Pi Zero 2 W with 100,000 detections has not been measured (development machine: at most 40 ms per request).
- With "most confident first" there are no day headings (the days are mixed); a grouped row then names the date range instead of the times if its cards are on different days.
- Grouping happens only within the current page: a sequence that extends over the page boundary appears as a separate row on both pages.
- The weather filter is not in the address: a shared link opens the list without it, and changing it writes a history entry only if it leads from a later page to the first.
- The back button rebuilds the page: "More filters" is collapsed again afterwards, expanded rows are closed.
- A page beyond the end (old link, last card of the last page deleted) shows the last existing page; the address is corrected via `replaceState`.
- The species suggestions are buttons below the field, not an ARIA combobox; they are reachable via Tab.

**Affected components:** `widgets.js` (`filterBar()`, `filterField()`, `chipGroup()`, `toggleChip()`), `pages/detections.js`, `api.js` (`listQuery`), `dom.js` (`CONFIDENCE_MIN`), `weather.js` (`weatherFilterSummary()`, `reset()` of the filter bar), `styles/components/pages.css`, `internal/web` (`detections.go`), `internal/birdnet` (`DetectionsFiltered`), `internal/i18n/locales`, `documentation/api.md`, `documentation/architecture.md`.

**Dependencies:** F-07, F-48, F-58 (links); none open.

**Acceptance criteria**

- Every filter and every combination returns the same set as a direct database query; `total` and the pager match.
- A link with filters opens the list exactly like that; the back button restores the previous filter.
- Existing heatmap links work unchanged.
- Response < 1 s on the Pi Zero 2 W with 100,000 detections for every filter combination (open, see above).
- Usable at 360 px width without horizontal scrolling.

**Extension options:** time-of-day filter (from–to or by sun times: morning/day/evening/night); "favorites only" (F-23) and "new" (F-59) as further chips; animal group filter (today the group is determined at runtime via `ClassifyTaxon`, there is no DB column); export of the filtered list (F-24); weather filter in the address.

### F-66 🔶 Page "Species" with a species page

A separate menu item for the station's species inventory (BirdNET-Pi "Species Stats", BirdNET-Go "Species"). Replaces the species list and species drilldown of the statistics and is the place where F-21, F-22, F-61 and F-62 will appear later. Implemented 2026-11-16; open is the measurement on an older tablet (last acceptance criterion).

**Technical requirements (implemented)**

- Route `species` in `nav.js`; menu: Overview · Detections · Species · Statistics · Settings (five entries in the bottom bar; below 400 px width with an 11 px label without side padding, so that "Settings" can be read in full at 360 px). The router in `app.js` understands a path part: `#/species` = list, `#/species/{key}` = species page (`key` = scientific name, otherwise common name; in the link with `encodeURIComponent`, the router decodes it and passes it as `render(container, { path })`). Visibility gating and the exception for `settings` apply unchanged, also for addresses with a path part.
- Presets: `species` in `knownPages` (`internal/config/preset.go`, order = menu) and thus in the built-ins `full`/`research`; `display` stays at `home`. Config migration v11 → v12: saved presets in which `statistics` is visible get `species` added (without it the new page would be hidden everywhere after the update, because `NormalizePreset` only filters pages). `TestKnownPagesMatchNavRoutes` keeps `knownPages` and the route table in `nav.js` equal, `TestPresetJSMatchesKnownFlags` the flags in `preset.js`.
- **List:** filter bar (`filterBar`, F-65) with time range (Today / 7 days / 30 days / Year / All time, from local midnight to the end of today; default All time), search (on the client in common and scientific name, without a request), under "More filters" sorting (most frequent first / last heard / A–Z / first discovered) and weather filter. State in the address (`#/species?range=30d&sort=recent&q=tit`): time range and sorting write a history entry, the search only replaces the address. Above the list are the number of species and the sum of the detections of the rows shown. Row: placeholder avatar (initial letter as in F-20), names, count in the time range, "last … ago"; row → species page. Every row is created once per response, sorting and searching only move them; `content-visibility: auto` saves layout for rows outside the screen. `GET /api/species` optionally takes `from`/`to` (Unix seconds) and additionally returns `firstSeen`.
- **Species page:** "← All species" (back to the list with its filters), header with names (language according to F-31 and scientific), placeholder image and link "More about this species ↗" (preset flag `show_species_info`, F-50). Weather filter. Key figures as tiles: detections overall, first, last, days detected (local days). Activity by time of day of the last 30 days as `sparkline()` (data from `species-activity`, F-20; not present with `show_charts` = off). Up to three best recordings (highest confidence with audio) and the five newest detections as cards, whose name is not a link here (`speciesLink: false`). Link "All detections of this species" → `#/detections?species=…&name=…` (F-65), if the page is visible. A species that is not stored shows "This species is not stored".
- Endpoint `GET /api/species/{key}` → `{commonName, scientificName, total, firstSeen, lastSeen, days, best: [Detection]}` (`SpeciesDetail` in `internal/birdnet`); cached for 60 s, the weather filter applies, detections hidden by F-32 and the species lists (F-26) do not count; species without a visible detection → 404, for a species hidden only by the species lists with `code: "species_hidden"` and `reason` (`blocked`/`not_allowed`); the page then explains this and, with the area `analysis`, offers the way back.
- **Statistics:** species list and species drilldown are dropped.
- **Linking:** a shared helper `speciesHref(sp, range)` in `nav.js` returns the target of a species name: species page; if `species` is hidden in the preset, "Detections" with a species filter (and the time range of the view, if there is one); if this page is hidden as well, `null` (no link). It is used by the detection card (`detection.js`), heatmap (F-58), activity view (F-20), morning chorus (F-76) in statistics and overview as well as "Today in numbers" and "Most active species" of the overview. For this, `heatmap()` takes `speciesHref` instead of `onSpecies`, `activityRow()` a link instead of a handler.

**Affected components:** `pages/species.js` (new), `nav.js`, `app.js`, `api.js`, `widgets.js`, `detection.js`, `home-widgets.js`, `pages/statistics.js`, `styles/components/{pages,detection,app-shell}.css`, `internal/web` (`detections.go`, `server.go`), `internal/birdnet` (`AllSpecies` with time range, `SpeciesDetail`), `internal/config` (`preset.go`, migration v12), `internal/i18n/locales`, `documentation/api.md`, `documentation/architecture.md`.

**Dependencies:** F-08 (species queries), F-20 (sparkline, endpoint), F-45 (page gating), F-65 (filter bar).

**Acceptance criteria**

- Every stored species has a species page; a direct link `#/species/{key}` also works with spaces and umlauts in the name. *Met (browser: `#/species/M%C3%B6nchsgrasm%C3%BCcke%20S%C3%BCd`; test `TestSpeciesListRangeAndDetail`).*
- The sum of the counts in the list equals the detections in the time range according to the statistics; the key figures of the species page match "All detections" filtered by the species. *Met (`TestAllSpeciesInRange`, `TestSpeciesDetail`; checked in the browser for 30 days and all time against `/api/detections`).*
- After the update, "Species" is visible in existing installations with visible statistics, not in the preset `display`. *Met (`TestMigrateVersion11To12AddsSpeciesPage`).*
- With `show_species_info` = off the info link is missing; the names stay visible (F-50). *Met.*
- A list with 300 species renders on an older tablet without noticeable delay. *Open: 304 species rendered in the desktop browser in 47 ms, not measured on an older tablet.*

**Extension options:** profile content (F-22), annual profile (F-21), calendar heatmap (F-61) and bird clock (F-62) as sections of the species page; badges from F-59 in the list; tile view with images as soon as F-22 provides images.

### F-67 ✅ Statistics with sections one below the other (trend analysis)

Organizes the statistics: three sections one below the other, state in the URL. Implemented 2026-11-15 as tabs, since 2026-11-20 as sections without a tab bar; the tab "Time of day" (F-20) and the tile row "Records and streaks" (F-78) were dropped in the process. Since F-66 the statistics only answer "How does this change over time?"; the species list and species drilldown are on the page "Species".

**Technical requirements**

- Sections from top to bottom, each a panel with a heading (`id` `stats-day`, `stats-calendar`, `stats-trend`): **Day overview** (heatmap F-58, below it "Who sings first?" F-76), **Calendar** (F-77), **Trend** (bars + table, F-08). The parameter of each section (day forward/back with date picker, detections/species, period) is directly below its heading. All three load in parallel, each with its own loading counter. When reloading, a section keeps its height until the new content is in place (the page does not get shorter, the scroll position stays).
- State in the hash query (`#/statistics?day=2026-10-28&metric=species&period=weekly`), nothing in `sessionStorage`. Missing or invalid values fall back to the default (today, `detections`, `daily`), a day in the future to today; an address with a query is corrected to the state shown. Every parameter change rewrites the address with `replaceState` (no history entry, no redrawing of the page); reloading and "Back" from a heatmap cell land on the same state.
- `view=day|calendar|trend` in the query (links of the overview) scrolls to this section after loading; a day from the calendar scrolls to the day overview and sets the focus on its heading. `scroll-margin-top` keeps the heading below the sticky app bar (from 1024 px also below the sidebar).
- Period and metric are a toggle (`.segmented`, `role="group"`, `aria-pressed`, F-81).
- The weather filter (F-48) is at the top of the page and applies to all three sections.
- `show_charts` = off: only "Trend" with the table.
- Species names in the heatmap and "Who sings first?" lead to the species page (F-66).
- The link "Whole day" of the overview (F-68) points to `#/statistics?view=day&day=<today>`, "Whole year" to `#/statistics?view=calendar`.
- Not yet included, later sections from Part D: "New" and weekly review (F-59), accumulation curve (F-60), weather (F-63).

**Affected components:** `pages/statistics.js`, `home-widgets.js` (links), `styles/components/pages.css` (`.stats-panel`, `.stats-param`, `.segmented`/`.segment`), `internal/i18n/locales` (`stats.section.*`), `documentation/architecture.md`.

**Dependencies:** F-08, F-58, F-76, F-77.

**Acceptance criteria (met)**

- Every state is reachable via a link and survives reloading.
- Order: day overview, calendar, trend; no tab bar, no "Time of day" view, no record tiles.
- With `show_charts` = off the table stays reachable.

**Extension options:** comparison of two periods in the section "Trend"; PDF export of the page (F-25); collapsible sections.

### F-68 🔶 Overview made of widgets

The overview consists of interchangeable blocks (widgets), modeled on the BirdNET-Go dashboard. Basis for personalization: every device can customize the default layout of its preset (F-69), with F-70 the operator sets the default. Open is the load measurement (last acceptance criterion).

- **Registry:** `home-widgets.js` keeps per widget `{id, title, column, flags, options, available, render(host, ctx, options) → cleanup}`. `title` is a function with a literal `t("…")` call, so that `TestAppI18nKeysExist` finds the key. `flags` hides a widget according to the preset (`show_charts`); if `available()` returns false (weather switched off, F-47), the widget does not get onto the page. `options` names the allowed values and the default per option (`{count: {values: [3, 5, 10], default: 5, label, text}}`); another value from the layout falls back to the default. `label()` and `text(value)` name the option and values in edit mode (F-69). `usableWidgets()` returns the widgets that the page can currently show (flags on, available).
- **Layout:** `home-layout.js`: `defaultLayout(presetName)` is the only source of the default layout and returns `{id: "builtin:<name>", start: null, widgets: [{id, visible, options}]}`, hidden widgets included; an unknown preset name gets the layout of `full`. Today a table in the code, with F-70 it comes from `/api/state`.
- **Context:** `createHomeContext(state)` shares the data between the widgets. `ctx.load(name)` loads each data set at most once per page view: `summary`, `summaryYesterday`, `activityToday`, `activityYesterday`, `activityWeek`, `recent` (always 10 entries, the widgets take their count from them), `weatherToday`, `state` (the state the page has already loaded). `ctx.reload(name)` reloads a data set in use and reports this via `ctx.onRefresh(fn)`; if reloading fails, the old data stays. Exactly one SSE connection (F-33) distributes new detections via `ctx.onDetection(fn)`. The context counts a live detection from today once into `activityToday` (`countLiveDetection`), the widgets only redraw; 12 s after the last live detection it reloads `summary` and `recent`. If the page stays open over midnight (projector), the first live detection of the new day switches the data sets in use to the new day: charts and weather immediately, numbers and list with the reload after 12 s, then also `activityToday` once more, so that this detection counts.
- **Mounting:** `mountWidgets(grid, layout, ctx)` puts a tile into the grid for every widget and renders it only when the tile is closer than 200 px to the visible area (`IntersectionObserver`; without it immediately). Until then the tile holds the space with a minimum height of 240 px, so that widgets further down stay outside. A widget without data hides its tile including the title and comes back as soon as data is there; if a required data set is missing, it shows the error with "Try again".
- **Station status:** the banner for required action and the clean-up notice (F-56) stay fixed at the top in `pages/home.js` and are not a widget.
- **Widgets:**
  - **Today in numbers** (`today`): detections and species since local midnight, below each the change compared to yesterday up to the same time ("▲ 11 more than yesterday at this time"); most frequent species as links. For this, `GET /api/summary` optionally takes `until` (Unix seconds, greater than `since`, otherwise 400); the client rounds `until` down to 5 minutes, so that one cache entry is enough for all devices. In the first five minutes after midnight the comparison period is empty and is not queried.
  - **Activity today** (`hours`): F-79. Flag `show_charts`.
  - **Weather today** (`weather`): the input form (F-47) with the flag `allow_weather_input` and the open area "Enter the weather" (F-72), otherwise the saved entry; without an entry the widget is then missing.
  - **Latest detections** (`recent`): detection rows, live rows at the top, link "See all detections" if the page is visible; option count 3 / 5 / 10, default 5 (until F-81: 3 / 6 / 10, default 6; a saved layout with 6 falls back to 5). After deleting a card, `summary` and `activityToday` reload.
  - **Through the day** (`heatmap`): today's day heatmap (`heatmap()`, F-58) with daylight and weather rows and live count; link "Whole day" to the day view of the statistics. Flag `show_charts`.
  - **Last heard** (`latest`): the newest detection, expanded with the player, intended for the projector.
  - **Most active species** (`top_species`): the five most active species with sparklines (`activityRow`, F-20); option time range today / 7 days. Only "today" counts live detections. Flag `show_charts`.
  - Added with their feature, off by default: station calendar (`calendar`, compact, F-77), morning chorus (`first_song`, wide, F-76), records and streaks (`records`, wide, F-78). A saved layout (F-69) gets them hidden at the end via `normalize`; the identifier of the default (`builtin:<name>`) stays, and so does a device's customization.
- **Default layout:** `full` and `research`: Today in numbers, Activity today and Weather today side by side, Latest detections, Through the day; the other widgets are hidden, the compact ones among them (Calendar, Last heard) come directly after Activity today and Weather in the order, so when switched on they are in the same row; the wide ones (Most active species, morning chorus, records) after Through the day. `display`: Last heard, Today in numbers, Latest detections. The former tile "last heard" of the "Today" numbers has been dropped.
- **Links:** species names (most frequent species, detection cards, Through the day, Most active species, morning chorus) lead to the species page (F-66, `speciesHref`); if the preset hides "Species", to `#/detections?species=…&name=…&from=…&to=…` for the time range of the widget; if "Detections" is hidden as well, they are not links. A heatmap cell and a bar lead to the hour in "All detections" (range link from F-58). "Whole day" opens today's day overview in the statistics (`#/statistics?view=day&day=<today>`, F-67). Links to pages that the preset hides are dropped.
- **Grid (F-81):** `size: "compact"` in the registry entry makes a widget compact (`hours`, `weather`, `calendar`, `latest`: fixed, low height); without `size` it is wide (`today`, `recent`, `heatmap`, `top_species`, `first_song`, `records`). Most active species and morning chorus are wide, because their length grows with the data and would leave empty space next to a short neighbor. All widgets are in the order of the layout in a wrapping flex container (`.home-flow`): a wide widget takes a row of its own, compact widgets that directly follow each other share a row with at least 320 px per widget (three at 1160 px content width, two on the tablet, one on the phone) and grow to the full row width; a compact widget on its own takes the whole width. In compact widgets the spectrogram preview and confidence bar of the detection rows are dropped. Calendar and heatmap choose the number of their columns according to their own width (`ResizeObserver`). Styles in `styles/components/home.css`.
- **Shared with the statistics:** `countLiveDetection()` (live count of the heatmap) and `activityRow()` are in `widgets.js`.
- **Limits:** in the layout `display`, "Last heard" shows the same detection as the first card of "Latest detections". `activityWeek` does not count live detections.

**Affected components:** `home-widgets.js`, `home-layout.js`, `pages/home.js`, `widgets.js`, `weather.js`, `pages/statistics.js`, `api.js`, `internal/web` (`/api/summary`), `internal/birdnet` (`Summary`), `styles/components/home.css` (import in `main.css`), `pages.css`, `internal/i18n/locales`.

**Dependencies:** F-07, F-20, F-33, F-47, F-58, F-79. F-66 and F-67 are not prerequisites (transitional links).

**Acceptance criteria**

- Met: the overview shows the default layout; a widget without data or with a switched-off flag is missing without a gap.
- Met: per page view every data set is loaded at most once; there is one SSE connection per tab.
- Met: live detections appear in "Latest detections" and increase the heatmap cell without reloading.
- Open: 30 clients with the overview open do not load the Pi more than the former overview (measurement as in F-54). Per page view the overview makes four more queries than before (`summary` for yesterday, `species-activity` twice, today's weather), all cached; this has not been measured.

**Extension options:** widgets from other features: "Newly discovered" and weekly review (F-59), accumulation curve (F-60), bird clock (F-62), system status (F-34), favorites (F-23).

### F-69 🔶 Customize the overview per device

Every device can put together the overview itself: show and hide widgets, reorder them, configure them and choose the start page. It is stored only in the browser, as with the color scheme (F-57); no accounts, nothing on the Pi. Open is the check on real devices: dragging with a finger on phone and tablet, operation with a screen reader.

- **Edit mode:** button "Customize" in the page header of the overview (`pages/home.js`). It replaces the grid with the editor (`home-edit.js`, `openEditor(host, layout, registry, {pages, onChange, onReset, onDone})`): compact rows, per widget with a handle, title, the widget's options (one select field per option), ↑ / ↓ and a switch. The rows are in a list in the order of the page (F-81), every row can be moved to any place. Below the title is the size ("Small · side by side" or "Large · whole width"), above the list the hint that small blocks directly following each other stand side by side. Visible compact widgets that share a row on the page are connected by a 3 px bar in `--color-accent` on the left edge of their rows (`is-paired`, switched-off rows in between included, because the page skips them); their size label is in the accent color. The bar follows every change, also while dragging. A switched-off widget keeps its row and place; the row has no fill and the title is dimmed. There is no separate section "Hidden": the switch shows the state, and when switched on again the widget is at its old place. Below: "Done" (renders the widgets anew; data sets and the `/events` connection of the context stay) and "Reset to standard" (with a confirmation; resets layout and start page). Every change is saved immediately and needs no settings password. The editor does not save by itself: it reports every change to `onChange`, `pages/home.js` takes care of saving. This way F-70 can use the same editor for the station layout.
- **Rows** exist only for widgets that the page can currently show (`usableWidgets()`, F-68). Entries without a row, e.g. the charts with `show_charts` = off, keep their place in the order. Below 560 px the options are in a second line.
- **Keyboard and screen reader:** ↑ / ↓ swap the row with its neighbor. The neighboring row is moved, so that the focus stays on the pressed button. At the start and end of the list the buttons are `aria-disabled` instead of `disabled`, because a disabled button loses the focus. An `aria-live` region announces the new position ("… is now at position 2 of 9"; switched-off widgets count), as well as showing and hiding and the reset. When switching off and on, the focus stays on the switch (checkbox with `role="switch"`), because the row does not move. When opening, the focus is on the editor's heading, after "Done" on "Customize".
- **Drag & drop** at the handle, without a library (pointer events): `touch-action: none` only on the handle, `setPointerCapture` on `pointerdown`; `pointermove` puts the row before the first row whose middle is below the pointer. In doing so, the rows in between move via `insertBefore`, not the dragged one: a row that leaves the document would lose the pointer capture of its handle. Closer than 60 px to the upper or lower edge of the visible area (below the app bar, above the bottom navigation bar) the page scrolls along via `requestAnimationFrame`, at most 16 px per frame. `pointerup` and `pointercancel` read the order from the DOM and save if it has changed. While dragging, `user-select: none` applies. The handle is invisible to keyboard and screen reader (`aria-hidden`, `tabindex="-1"`). The row jumps to its place, there is no movement animation; the transitions of color and shadow are dropped with `prefers-reduced-motion` (global rule in `app.css`).
- **Start page:** select field with the visible pages except the settings (Overview / Detections / Species / Statistics); with fewer than two pages it is missing. `app.js` opens the start page if the address names no page (`/`, also the installed app) and the preset shows the page, otherwise the default page. An unknown or hidden page in the address leads to the default page as before.
- **Storage** in `localStorage` under `sf.home`: `{version: 1, base, start, widgets: [{id, visible, options}]}`. `home-layout.js` is the only module with `localStorage` access (`TestOnlyHomeLayoutUsesLocalStorage` in `ui_test.go`): `loadLayout(presetName)`, `saveLayout(layout)`, `resetLayout()`, `normalize(stored, standard, registry)` and `startPage()`. Every access is in `try/catch`; without storage, with unreadable content or an unknown `version` the default applies. `normalize` discards unknown widget IDs, duplicate entries and unknown options, replaces invalid option values with the value of the default layout (otherwise the widget's default) and appends widgets missing in the storage (new with an update) with their default visibility.
- **`base`** is the `id` of the default layout from which the customization was made (`builtin:<preset>`, with F-70 the fingerprint of the station layout). If it no longer matches the current default, the default applies: the saved widgets are discarded, the start page stays, and the overview shows a notice once. This also applies when switching between `full` and `research`, although both have the same layout.
- **Preset `display`:** no "Customize" button. The overview shows the default layout and does not touch the storage; an earlier customization of the device applies again as soon as its preset is active again.
- **Without storage:** if the browser does not accept the saving, the editor shows a warning, and after "Done" the default is back. If all widgets are hidden, the overview points to "Customize".
- **Privacy:** the layout stays in the device's browser, the Pi learns nothing about it (`privacy.md` §2).
- **Limits:** private windows of current browsers have their own volatile storage; there the customization applies until the window is closed. The default applies only if the browser refuses the storage entirely. If someone deletes the browser's website data, the customization is gone. Address and port are part of the storage location: whoever opens the device once via `smartfinch.local` and once via the IP address has two separate customizations.

**Affected components:** `home-edit.js`, `home-layout.js`, `home-widgets.js` (`usableWidgets()`, `label`/`text` of the options), `pages/home.js`, `app.js`, `styles/components/home.css`, `internal/web/ui_test.go`, `internal/i18n/locales`, `documentation/privacy.md`, `documentation/architecture.md` (§4.2, §4.3).

**Dependencies:** F-68; F-57 as the pattern for settings per device.

**Acceptance criteria**

- Met: hiding, order, options and start page are kept on this device after reloading and after closing the browser tab; storage happens only in the browser.
- Met: "Reset to standard" restores the default layout.
- Met: if the browser refuses the storage, the overview works with the default layout (reproduced in the browser with blocked storage).
- Partly: editing is completely possible by keyboard; names, roles and announcements for screen readers are set, it has not been checked with a screen reader.
- Partly: dragging at the handle works with the mouse, also beyond the visible area; likewise with simulated touch events. It has not been checked on a real phone or tablet.

**Extension options:** selectable widget size (option `size` via the existing option mechanism, for widgets that can do both); several saved layouts per device (e.g. "Morning", "Evening").

### F-70 ⬜ Default overview of the station in the preset

The operator defines what the overview looks like on all devices and whether devices may customize it. The layout is part of the preset and thus also travels via code/QR (F-46).

**Technical requirements**

- Preset schema v2 (`preset_schema_version` = 2): new field `home_widgets` = ordered list `[{id, visible, options}]`; new flag `allow_customize` (missing = on, like all flags). v1 presets load with the built-in layout of their name. A v2 preset on a device with v1 software is rejected with `preset_too_new` as before (no silent partial import, F-45). Normalization: unknown widget IDs and options are discarded, invalid option values set to the default.
- Built-in layouts: the table from `defaultLayout()` (F-68) moves into the preset; `display` additionally gets `allow_customize` off.
- UI: Settings → General → preset panel → "Set the station overview" with the same editor as F-69. Saving is protected (F-41) and writes the active preset (`POST /api/settings/preset` with the full object). Switching to a built-in preset sets its layout.
- `/api/state` returns `homeWidgets` and a fingerprint of the layout (`homeLayoutVersion`), which F-69 compares `base` with.
- `allow_customize` = off: no "Customize" button; saved customizations of the devices are ignored, not deleted.

**Affected components:** `internal/config` (`preset.go`, migration, tests), `internal/web` (state, `/api/settings/preset`, tests), `preset.js`, `home-widgets.js`, `pages/settings.js`, `internal/i18n/locales`, `documentation/api.md`, `documentation/architecture.md`.

**Dependencies:** F-45, F-68, F-69; F-46 carries the layout along. Deferred until the preset concept has been reworked (clarification point 14).

**Acceptance criteria**

- A saved station layout appears on all devices without their own customization the next time the overview is loaded.
- With `allow_customize` = off all devices see the station layout, also those with an earlier customization.
- If the operator changes the layout, the new default applies again on customized devices, with a notice.
- v1 presets load without errors; a v2 preset on v1 software produces the known, localized message.

**Extension options:** list of allowed widgets instead of only "Customize on/off"; layout templates per teaching phase.

---

### F-81 🔶 New design: colors "Moss Fern", divider style, text navigation, compact detection rows

New design of the web UI after comparing several drafts (2026-11-17): minimalist and calm, slightly playful; detections need less space, the spectrogram becomes the player.

- **Colors (since 2026-11-19 "Moss Fern"):** palettes in `themes/theme-light.css`, built in OKLCH (the hue stays, lightness in fixed steps): beige for the light scheme (page `#f6f4ee`), `night` as a warm dark neutral for the dark one (page `#15120f`), fern green as the accent for both (graded by lightness), sun yellow (`--color-sun-500`, muted `-400`). Roles according to the draft: divider `--color-border-subtle` (`#d6d1c3`/`#3b362f`), border of chips, toggles and fields `--color-border-input` (`#c8c4b8`/`#49443d`), track `--color-background-surface-strong` (`#e8e4d8`/`#36322c`), accent `#3d653a`/`#b1d7ad`, surface `--color-accent-soft` `#b7d1aa`/`#36452f` with the new ring `--color-accent-soft-border` (light: same as the surface, dark `#667d5a`), day/night cells, six heatmap levels and highlight (`--color-highlight`, `--color-on-highlight`; muted in dark) per scheme. Spectrogram (since 2026-11-21): color scale "Fern & Sun" in the sidecar, frame `--color-spectrogram-bg` `#12100d`, labels `--color-spectrogram-text` = `--color-accent-120`; `--color-playhead` is the light beige `--color-night-50` in both schemes (yellow would get lost in the sun yellow of loud calls). `color_tokens.go` follows the dark page color.
- **Divider style:** panels (`.panel`), rows (detections, species, activity, morning chorus, overview editor, Wi-Fi lists, status cards) and the bottom navigation bar without a surface and without rounding; above every panel and every row a 1 px line in `--color-border-subtle`, likewise above the navigation bar. Key figure tiles (`.home-tile`: overview, species page "Detections/First/Last", records in the statistics) without a line at the top, instead a 3 px wide bar in `--color-accent` on the left; in it the number at the top, below it the label 16 px bold in `--color-text-primary`. Panel headings 21 px (h3: 18.5 px), bold, letter spacing −0.01 em; panels with 18 px space at the top and without horizontal padding. Avatars, active chips, the active nav pill, tonal buttons and links carry `--color-accent-soft` with the ring. Warnings, errors and the connected Wi-Fi keep their tinted surface; neutral state pills take the track color.
- **Fonts:** logo, headings and body text according to F-82; numbers, times and percentages in `--font-mono` (the device's monospace, no download).
- **Navigation:** from 1024 px text tabs below the header (scrolling along, active page underlined) instead of a sidebar; header and content centered at 1160 px. Below 1024 px the bar at the bottom unchanged (page color, line at the top).
- **Detection row** (`detection.js`, `createDetectionCard`): one row with play button, name, scientific name, 96 × 32 px spectrogram preview, confidence as three bars + percent, time and expand button (`aria-expanded`). Rows of a list are separated by lines. Below 600 px the preview is dropped, percent and time are stacked. New option `open` (create the row expanded, used by "Last heard").
- **Spectrogram player:** the dark spectrogram without a frame as a seek bar (playback position, played part, seconds scale, mark "12 kHz"). A transparent `<input type="range">` over the image takes clicks, dragging and keyboard (steps of 0.1 s; `aria-valuetext` "1.2 s of 3.0 s"). The `<audio>` element is created only on first playback; only one recording plays on the page at a time. The row's play button expands it and starts or pauses; collapsing pauses.
- **Loading spectrograms:** the preview loads via the existing queue (at most two at the same time, only visible rows); when expanding, the player shows the same image from the browser cache. Without an image the preview disappears, the player shows a notice.
- **Deleting:** a round trash can button (`.detection-delete`) instead of two text buttons; what is deleted is asked by the choice dialog `choiceDialog()` from `widgets.js` (native `<dialog>` with `showModal()`, the focus stays in the dialog, Esc and a click next to the card cancel, the focus starts on "Cancel" and returns to the button afterwards; styles in `components/dialog.css`). Replaces the two `confirm()` prompts.
- **Overview:** no side column; wide widgets over the full width, consecutive compact ones side by side (F-68, "Grid"); "Today in numbers" is at the top by default, the tiles flat with monospace numbers. "Latest detections" shows 5 by default. The editor (F-69) is a list with a size label per row and marks which compact widgets stand side by side.
- **Toggles:** every choice of one out of a few options has the same design (`.segmented` with `.segment` in `pages.css`): tab bars (`tabBar()`, settings), period/metric of the statistics, light/dark and the choices of the filter bars (`chipGroup()`: time range, confidence). One field, framed like the chips (`--color-border-input`), the chosen option filled in the accent color (`--color-segment-selected` = `--color-accent`, text `--color-on-segment-selected` = `--color-text-on-accent`). Long labels wrap; tab bars scroll sideways on narrow screens instead. On/off chips (`toggleChip()`) and the weather chips (multiple selection) stay chips.
- **Deviations and limits:** the spectrogram stays dark also in the light scheme; the image comes like that from the sidecar. The time scale takes the length from the audio metadata, before that `windowSeconds` (3 s). Not verified on hardware.

**Affected components:** `detection.js`, `home-widgets.js`, `home-layout.js`, `styles/themes/theme-light.css`, `styles/themes/theme-dark.css`, `styles/tokens/color-semantic.css`, `styles/tokens/color-component-aliases.css`, `styles/tokens/foundation.css`, `styles/components/{app-shell,app,pages,detection,home,network,setup,auth,dialog}.css`, `widgets.js`, `internal/web/color_tokens.go`, `internal/web/color_contrast_test.go`, `internal/i18n/locales`.

**Dependencies:** F-06 (spectrograms), F-07 (detection component), F-68 (overview).

**Acceptance criteria**

- Met: text and non-text contrasts of the new roles pass in both schemes (`color_contrast_test.go`, also digits on all heatmap levels, bars on the track and – dark – the ring against the page).
- Deviation from the "Moss Fern" draft: digits on the dark heatmap levels 1–3 in `--color-night-50` (`#f7f2ea`) instead of the text color, which only reaches 3.9:1 on level 3; surface and partial surface stay opaque in the page color instead of `transparent`, so that popovers and dialogs cover. Open as in the draft: heatmap level 1 light against the page only 1.15:1.
- Met: a collapsed detection takes up one row (about 64 px); expanded it shows the player, details and actions.
- Met: the player can be operated by keyboard and names position and length for screen readers.
- Met: consecutive compact widgets stand side by side from 1024 px, a compact widget on its own and every wide one takes the whole width; on the phone everything is stacked.
- Open: playback and seeking checked with real recordings and sidecar spectrograms on the Pi.

**Extension options:** light spectrogram (color scale in the sidecar per scheme); choice of the accent color (e.g. black/white/orange) in the settings; zoom into a section of the recording.

---

### F-82 🔶 Fonts: logo in Comfortaa, heading and text font selectable per device

The app gets its own fonts. The name in the app bar ("Smartfinch Pi") is always in Comfortaa. For headings and body text every device chooses itself in the settings (General → "Appearance"): headings in Fraunces (default) or Comfortaa, text in Lexend (default, wide spacing), the device's system font, Atkinson Hyperlegible Next (for low vision, unambiguous characters like `I l 1`), Andika (for beginning readers, `a` and `g` in handwriting form) or Noto Sans (largest language coverage).

- **Fonts:** Comfortaa, Fraunces, Lexend, Atkinson Hyperlegible Next, Andika and Noto Sans (all SIL OFL 1.1, Fontsource 5.3.0), one woff2 file per script under `static/styles/fonts/` (variable; Andika static in 400 and 700), licenses as `OFL-<font>.txt` next to them, everything embedded in the binary (no CDN, offline). Coverage: Comfortaa Latin incl. extensions, Greek, Cyrillic, Vietnamese; Noto Sans additionally Greek extended and Devanagari; Andika Latin, Cyrillic, Vietnamese; Fraunces and Lexend Latin and Vietnamese; Atkinson Hyperlegible Next Latin incl. extensions. Missing characters (e.g. Greek in Fraunces, Chinese everywhere) come character by character from the device's font. No italic styles: the browser slants the few italic texts (scientific names) itself.
- **Scope:** logo = `.brand` (`--font-logo`). Headings = h1–h3, page, panel and section titles (`--font-display`, `font-size-adjust: 0.5` aligns the x-heights). Text = everything else (`--font-sans`): body text, buttons, forms. Species names in detection rows and form subheadings follow the text font; numbers and times stay in the device's monospace.
- **Operation:** two toggles below the color scheme; every option is labeled in its own font, the five text fonts wrap on the phone. The choice takes effect immediately, without a save button and without the settings password.
- **Bottom navigation:** the text web fonts run wider than the system font; with them (also with the default Lexend) the labels are 11 px (below 400 px width 10.5 px) with −0.02 em letter spacing, so that "Settings" stays unabbreviated even in bold at 360 px.
- **Storage:** cookies `sf_heading_font` (`comfortaa`) and `sf_body_font` (`system`, `atkinson`, `andika`, `noto`), one year; the default deletes the cookie, unknown values count as the default. Only in the browser, the Pi stores nothing.
- **No flash:** `handleApp` reads the cookies and renders `data-heading-font`/`data-body-font` on `<html>` (`fontAttrs` in `ui.go`); `static/app/fonts.js` sets the same attribute when toggling. The browser loads a font file only when text in this font contains a character from its range; a font that is not chosen costs nothing. Until the file is there, the browser shows the fallback font (`font-display: swap`).

**Affected components:** `internal/web` (`ui.go`, `server.go`), `static/app/fonts.js`, `static/app/pages/settings.js`, `static/styles/tokens/font-faces.css`, `static/styles/tokens/foundation.css`, `static/styles/components/` (`app.css`, `app-shell.css`, `pages.css`, `detection.css`), `static/styles/fonts/`, `internal/i18n/locales`.

**Dependencies:** F-57 (same pattern and same settings section), F-81 (design).

**Acceptance criteria**

- Met: the logo is in Comfortaa in both shells (app and setup).
- Met: without a choice, headings appear in Fraunces and text in Lexend; after a choice it stays on this device also after reloading, other devices are not affected.
- Met: the first frame already shows the chosen font (attributes rendered on the server); invalid cookie values do not reach the page (`TestShellFollowsFontCookies`).
- Met: no external font source; every embedded file is referenced and has its license (`TestWebfontsAreEmbeddedAndReferenced`); `fonts.js` and the server use the same lists (`TestFontsJSMatchesServer`).
- Open: loading time and rendering checked on the Pi and on real phones/tablets.

**Extension options:** further fonts to choose from; font size per device.

---

### F-83 🔶 Device notices for feedback from testers

Settings → Device → "Notices" lists what the device itself has noticed or fixed, so that testers can see it and send it along without SSH and `journalctl` (question "do others have this too?"). They are sent along via the report in the tab "Feedback" (F-84); below the notices there is a link to it.

- **Notices** (code → level; texts under `settings.notices.<code>`):

  | Source | Code | Level | When |
  |---|---|---|---|
  | Wi-Fi watchdog | `wifi_watchdog_reassociated` / `_rekey_reassociated` / `_failed` / `_reset` / `_reset_failed` / `_still_stalled` / `_resumed` | warning / warning / error / warning / error / error / info | 5 min without multicast → reconnect, likewise already 2 min after a change of the group key, its failure, another 5 min without reception → Wi-Fi driver reloaded (every repetition), its failure, no reception even after the reload (once per outage), reception back |
  | Run marker | `app_crashed` | error | previous run ended without a clean shutdown, same boot (crash, OOM kill) |
  | Run marker | `unclean_shutdown` | error | previous run ended without a clean shutdown, different boot (power failure, plug pulled, system hung) |
  | Device monitor | `undervoltage` | error | firmware flag "under-voltage since boot", once per boot |
  | Device monitor | `throttled` | warning | flags "throttled / frequency capped / temperature limit since boot", once per boot |
  | Device monitor | `temperature_high` | warning | ≥ 80 °C; again only after < 75 °C, at most hourly |
  | Device monitor | `clock_unsynced` | warning | no NTP synchronization 15 min after the start, once per boot |
  | Device monitor | `clock_jump` | info | clock set by ≥ 2 min (wall clock against monotonic clock), at most every 10 min |
  | Analysis | `analysis_failing` / `analysis_recovered` | error / info | 3 analysis errors in a row (first line of the message), then the first success |
  | Analysis | `captures_dropped` | warning | queue full, recording discarded; at most hourly, with the count since the start |
  | Storage | `storage_evicted` | warning | retention deletes because of the space reserve; at most daily |
  | Storage | `storage_low` | error | reserve not reached even after deleting; at most every 12 h |
  | Database | `database_error` | error | write error in the SQLite writer; at most hourly |
  | Update | `update_download_failed` | error | download, checksum or start of the update unit failed (with code) |
  | Update | `update_failed` / `update_rolled_back` / `update_interrupted` | error | result of the update unit in `status.json`, at startup once per update |

- **Storage:** the watchdog writes `/var/lib/smartfinch/wifi-watchdog.log` (≤ 200 lines, format `<epoch> <event> <interface> <minutes>`). All other notices are kept by `NoticeLog` (`internal/system/noticelog.go`) in `notices.json` next to the config (≤ 200, written atomically, only when adding). Throttling per code in the process memory; "once per boot/update" via `AddOnce` (the same code with the same parameters, e.g. the boot ID, is not entered twice, not even after a restart of the app).
- **Grouped:** identical notices (same code, same interface or same update versions; `GroupNotices`) are shown as one row with the newest time and "24 times, first on …". Expanded (`<details>`) it shows all times by day; changing details such as minutes or temperature come from the newest entry. This way a watchdog firing every hour no longer fills the list; with hourly outages (reconnect + reception back), 200 lines are enough for a good four days.
- **Run marker:** `running` next to the config with the boot ID, written at every start, deleted on a clean shutdown (SIGTERM from systemd, also on restart, shutdown and update).
- **Device monitor** (`devicemonitor.go`, real mode only): once per minute `get_throttled` from sysfs (`/sys/devices/platform/*/*firmware/get_throttled`, otherwise `vcgencmd get_throttled`) and the temperature; the NTP query once after 15 min.
- **Report:** see F-84 (tab "Feedback", `GET /api/system/report`). Copying via the Clipboard API, otherwise `execCommand("copy")` (under `http://<name>.local` there is no secure context).
- **UI:** `pages/settings-notices.js`, panel below "System status"; the list refreshes only while the tab "Device" is open (background request, does not keep a session open). Warnings yellow, errors red, info in the accent tone.
- **Limits:** the Pi has no real-time clock; an event before the time synchronization carries a wrong time (`clock_jump` shows the jump). A crash is noticed only at the next start and carries its time. Being killed with SIGKILL after the stop timeout counts as a crash. `temperature_high` always names °C. Notices cannot be acknowledged or deleted in the UI. Not verified on hardware.

**Affected components:** `deploy/tune-host.sh`, `internal/system` (`notices.go`, `noticelog.go`, `devicemonitor.go`, `devicereport.go`, `runmarker.go`), `internal/birdnet` (`manager.go`, `sqlite.go`), `internal/update` (`manager.go`, `files.go`), `internal/web` (`server.go`, `report.go`), `main.go`, `static/app/api.js`, `static/app/dom.js` (`copyText`), `static/app/pages/settings-notices.js`, `static/app/pages/settings.js`, `styles/components/pages.css`, `internal/i18n/locales`.

**Dependencies:** F-11 (status), F-39 (update), F-72 (area "Check the device").

**Acceptance criteria**

- Met: if the watchdog reconnects, a warning with time, interface and duration appears under Device (`TestWifiWatchdogEvents`, `TestReadWiFiWatchdogEvents`).
- Met: crash and power failure are distinguished at the next start (`TestRecordPreviousRun`); under-voltage and throttling once per boot, also across restarts of the app (`TestDeviceMonitorThrottleOncePerBoot`); temperature with hysteresis, clock not synchronized and clock jump (`TestDeviceMonitorTemperatureHysteresis`, `TestDeviceMonitorClock`).
- Met: analysis fails and runs again, storage low, update failed (`TestAnalysisFailingAndRecoveredNotices`, `TestRetentionRaisesStorageNotices`, `TestInstallRejectsChecksumMismatch`, `TestApplyStatusProblem`).
- Met: repetitions appear as one row with the count and all times (`TestGroupNotices`).
- Met: the log stays at 200 entries and survives broken files (`TestNoticeLog*`); every notice has a text (`TestNoticeCodesAreTranslated`); the report contains no names or addresses (`TestSystemReport`, F-84).
- Open: check on the Pi (under-voltage with a weak power supply, pulling the plug, crash via `kill -9`).

**Extension options:** microphone disconnected or only silence; fallback into the emergency hotspot; acknowledge notices; temperature in °F for US formats.

### F-84 🔶 Feedback page (GitHub issues and report)

Settings → "Feedback" is a separate tab: at the top the link to the project's GitHub issues (and to a tester survey, if one is set), below it the report for feedback. The tab is always visible. It replaces "Copy report" under Device → Notices (F-83); there is only a link to here left.

- **GitHub issues:** panel "Report a problem or idea" with a button to `https://github.com/birdnet-team/smartfinch-pi/issues/new/choose` (`ISSUES_URL` in `pages/settings-feedback.js`; same repository as `update.DefaultRepo`), opened in a new tab (`rel="noopener noreferrer"`). There the user picks the issue form "Problem report" (`.github/ISSUE_TEMPLATE/problem-report.yml`: "What happened?" required, "Smartfinch report" as a plain-text field with `render: text`, so the pasted report keeps its lines) or a blank issue for ideas. The panel says that this needs internet on the user's device and a GitHub account, that issues are public and the report should be checked before posting, and that GitHub's privacy rules apply. The Pi sends nothing in the process. Open to everyone, also without sign-in.
- **Survey (optional):** `SURVEY_URLS` (per UI language, `en` falls back to `de`), empty by default. If set, the same panel adds a thank-you text for testers and a second button to the survey, with a notice about the provider's privacy policy.
- **Report** (area "Check the device", F-72): field "What happened?" (optional; if empty, a template with four questions goes into the text), three switches (default on): latitude rounded to whole degrees, most frequent species of the last 7 days with confidence, browser details with interface errors. Above the preview it says which kinds of data the report contains (one line per section), what is never in it (device name, addresses, Wi-Fi names, place name, exact coordinates, passwords) and that testers may leave out anything they do not want to share. The preview is editable: lines or whole sections can be deleted before copying; a change to the description or the switches regenerates the text (the notice says this as well). The text of the preview is what is copied or saved as `smartfinch-report-YYYY-MM-DD.txt`; without a clipboard it is selected. First line `Smartfinch report (format 2) of …`, second line a notice that only technical details are included and parts can be deleted before sending (for the pasted text in an issue or email), then sections with `== … ==`.
- **Content:** description · device (version, model, system, cores, RAM total/available, swap, load 1/5/15 min, RAM of the app, uptime, temperature, `get_throttled` in plain text, clock synchronized and time zone) · services (`smartfinch`, `birdnet-server`: state, since, restarts, RAM) · network (Wi-Fi/hotspot/LAN, signal in dBm, band and frequency, bit rate, Wi-Fi power saving, driver) · microphone (active ALSA source) · bird detection (counters since the start, queue, sorted out by animal group/location/species list, merged, last recording with RMS, last analysis, last error) · settings (recording, pause, overlap, minimum confidence, repeat interval, animal groups, location filter with week and number of species, rounded latitude, species lists, retention, preset, languages, weather, protection, first start) · detections (total since, 24 h, 7 days with number of species, last, top 10 with count, average and highest confidence) · storage (medium the system runs from: for an SD card or eMMC manufacturer and OEM ID, product name, month of manufacture, size and, for SD cards, speed classes from the SD status register as `C10 U3 V30 A2`; for a USB drive vendor and model, for an NVMe SSD the model; never serial number or CID; then SD card free/total/reserve, recordings, database, spectrogram cache) · browser (user agent, language, window and pixel density, light/dark, installed as an app, HTTPS, last 20 script errors) · notices (as in F-83, grouped with all times).
- **Data sources:** `GET /api/system/report` (extended, see `api.md`) and `GET /api/system/notices`. Device, service, network and medium data is read by `system.DeviceReport` (`/proc`, `/sys`; the medium is the disk of the file system mounted at `/` in `/proc/self/mountinfo`, found in `/sys/block`, `mediumreport.go`; `systemctl show --timestamp=unix`, `iw dev <if> info|link|get power_save`; the SSID and BSSID lines of `iw` are skipped), real mode only. Detections: `SQLiteStore.DetectionReport` (index on `timestamp`, without cache, only at the push of a button). Browser details and script errors (`errors.js`) are read by the browser itself; they do not go to the Pi.
- **Loading:** the report is fetched when the tab is first opened and afterwards only via "Refresh", never in the 5 s poller of the settings.
- **Limits:** issues need a GitHub account; the report is pasted by hand (a prefilled issue URL would be too long and would put the report into the address). Except for "active", the location filter state appears as a code (`off`, `no_location`, `pending`, `unavailable`). Older systemd versions without `--timestamp=unix` deliver no services. `fmtBytes` shows values below 1 MB as "0 MB" and the medium size in binary units (a 64 GB card as about 59.5 GB). The manufacturer IDs of SD cards are not published officially, so the report shows the IDs and no brand; counterfeit cards may report wrong IDs and classes. Speed classes need a kernel that exports the SD status register (`ssr` in sysfs); without it they are missing. Not verified on hardware.

**Affected components:** `internal/system/devicereport.go`, `internal/system/mediumreport.go`, `internal/birdnet` (`sqlite.go`, `persistence.go`), `internal/web` (`report.go`, `server.go`), `static/app/pages/settings-feedback.js`, `static/app/pages/settings-notices.js`, `static/app/pages/settings.js`, `static/app/errors.js`, `static/app/app.js`, `styles/components/pages.css`, `internal/i18n/locales`.

**Dependencies:** F-83 (notices), F-72 (area "Check the device"), F-26 (species list numbers), F-32 (location filter).

**Acceptance criteria**

- Met: the tab "Feedback" is in the settings; issue panel without sign-in, report with the area "Check the device"; the link from Device → Notices opens it (checked in the browser).
- Met: the report contains device, services, network, microphone, analysis, settings, detections, storage, browser and notices; description and switches change the preview immediately; copying and saving deliver the preview text (checked in the browser).
- Met: above the preview are the kinds of data and the notice that everything may be left out; a section deleted in the preview is missing in the copied text; the text itself starts with the same notice (checked in the browser).
- Met: no device name, web name, address, SSID, place name, longitude or exact latitude in the report; latitude 52.52 → 53 (`TestSystemReport`); SSID/BSSID from `iw` are not taken over (`TestParseIWLinkSkipsNames`); script errors without the address of the page (checked in the browser).
- Met: detection numbers and top species with confidence (`TestDetectionReport`); parsers for `/proc/meminfo`, `/proc/loadavg`, `systemctl show`, `iw` and `get_throttled` bits (`internal/system/devicereport_test.go`); medium of the root file system for SD card and USB drive, speed classes from the SD status register, no serial number or CID in the report, no medium on overlay (`internal/system/mediumreport_test.go`).
- Met: the panel links to the issues of `update.DefaultRepo`, and the issue form has a plain-text field for the report (`TestFeedbackLinksToRepoIssues`); without a survey URL, no survey and no placeholder are shown (checked in the browser).
- Open: check on the Pi (services, signal, power saving, driver, swap, SD card data and speed classes).

**Extension options:** report as JSON for automatic evaluation; lines from the app log as soon as they can be reliably cleaned of SSIDs and addresses; history of the installed versions.

---

## Clarification points

Product questions for the affected features: decided ones keep their reasoning; open ones are decided before the feature is implemented and documented here:

1. **Species images/profile content (F-20, F-22):** ~~Source and license?~~ In progress by the operator; placeholders until then. **BirdNET model license:** clarified – team-internal, CC BY-NC-SA unproblematic for research/education (observe attribution/ShareAlike).
2. **BirdNET location filter (F-32):** ~~Can the meta model be used offline?~~ **Clarified (2026-10-22): yes.** `meta-model.tflite` is a small TFLite model (input `[1, 3]` = lat/lon/week, output `[1, 6522]` with sigmoid) and runs in the sidecar without internet; implemented in F-32.
3. **Human detection (F-29):** ~~recommendation "do not persist at all" – confirm.~~ **Decided: do not persist at all.** Detections of the BirdNET human classes are never stored, and a window with a detected voice keeps no recording, not even for a bird detected at the same time; the bird detection itself stays. Implemented since 2026-10-21 (F-29 partial scope); hiding instead of not storing is not offered.
4. **AP default (F-02):** ~~leave open or protected by default?~~ **Decided (2026-11-02): the hotspot password stays optional**, also in the wizard; the wizard points out the consequences of an open hotspot (F-73). With an open hotspot the SSID is enough for the Wi-Fi QR (F-55).
5. **Password model (F-41):** ~~Keep device access (SSH) and web settings separate – confirm.~~ **Decided (2026-11-02): separate.** Smartfinch stores only the web hash and does not change any SSH settings; whether and how SSH is used (password, key, off) is decided by the operator of the device. The SD image ships SSH switched off and without a default password (F-71).
6. **Minimum audio retention (F-38):** default 24 h or 7 days?
7. **Research mode scope (F-50):** ~~What exactly is hidden?~~ **Decided (2026-07-02): only image/description are hidden, the species name (de + scientific) stays visible.** Users know what was detected and look the content up themselves. Enforced on the client (see F-45).
8. **Weather edit semantics (F-47):** ~~confirmed?~~ **Decided (2026-07-02): "one entry/day/Pi, last one wins" confirmed; minimal change trail = `updated_at` is stored and shown in the UI (without a person). No history.**
9. **Reference hardware:** **Decided (2026-11-30):** the Zero 2 W is the lower bound; Smartfinch must run on it. When more people connect at the same time, a stronger device (Pi 4 or 5) is recommended. Test devices are a Zero 2 W and a Pi 4 (4 GB, in use since October 2026); all tests incl. F-54 run on both. F-54 shows from how many simultaneous clients the stronger device is recommended.
10. **Standard set of presets (F-45):** ~~Which presets?~~ **Decided (2026-07-02): a set of 3** – "Full view" (everything visible), "Research yourself" (research mode on), "Display only / projector" (only home/live, no inputs, no settings). The concrete flag assignment is fixed during the F-45 implementation.
11. **Discovery fallback (F-55):** are mDNS + hotspot SSID enough, or is a status display/LED on the field device wanted (effort/benefit)? Client isolation in guest or organization Wi-Fi networks may block any phone→Pi traffic; the hotspot then becomes the primary mode, and F-54 is tested in hotspot mode.
12. **Weather storage unit (F-47/F-49):** ~~Recommendation~~ **Decided (2026-07-02): temperature is stored canonically in °C** (`temperature_c`, no `unit` column); conversion (display and input) only in the presentation layer. Temperature filters (F-48) thus work uniformly in °C.
13. **Order of Part E (F-65…F-70):** **Decided (2026-11-13):** the customizable overview comes first: F-68 with F-79, F-69, F-67, F-77 with F-76, F-78, then F-65 and F-66; F-70 after clarification point 14. Reordering is done with ↑ / ↓ and via drag & drop.
14. **Rework the preset concept (F-45, F-46):** the operator is not yet satisfied with the presets and is working them out further first (2026-10-30). Until then F-46 is deferred; the code format should only be created on the reworked preset schema. In doing so, merge the preset flags `allow_inputs` and `allow_weather_input` with the protection levels (F-72): preset = what you see, protection level = what you may change without a password.
15. **Password and Wi-Fi on group devices (F-72, F-73):** groups partly set up their device themselves. Today anyone may switch on the protection for the first time; a group could thus set the password and lock out the supervising person. **Decided (2026-11-02): the group may set the password itself; no technical protection against it.** The group's results are assessed; whoever locks out the supervising person harms their own assessment. The way back is the reset file on the SD card (F-72). The protection is thus directed against other devices, not against the own group. Independently of this: groups should not learn the password of the local Wi-Fi; the supervising person takes over the Wi-Fi step, or the devices run only in the hotspot.
16. **Publicly reachable Pi (F-72):** how a device becomes reachable from the internet has not been decided yet (2026-11-06). The options are a reverse proxy or tunnel (e.g. with TLS at the proxy) and port forwarding at the router. This determines: whether the Pi trusts `X-Forwarded-For` of a known proxy address (today never; behind a proxy all clients otherwise have the same address, and IP binding of the session as well as the login limit per IP have no effect), where TLS ends (without TLS, password and cookie can be read on the internet) and whether signing in from outside should be possible at all. Until decided: the level "View only" for such a device; then nothing can be changed and nothing deleted without sign-in, and every browser sets light/dark itself.
