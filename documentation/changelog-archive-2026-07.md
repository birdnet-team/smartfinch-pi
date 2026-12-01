# Changelog – archive up to 2026-07

Entries up to and including July 2026, moved unchanged from `changelog.md` (translated to English on 2026-11-30). New entries belong in `changelog.md`; this archive is no longer extended and does not need to be read for changes.

## 2026-07-03 – F-45: presets – project configurations as visibility/feature flags

**What (code):** the heart of the preset concept (E-1): a preset controls what the station shows.

- `internal/config/preset.go` (new): `PresetConfig` with `preset_schema_version` (= 1), `name`, `visible_pages`, `flags`; flags v1: `show_species_info` (F-50), `show_charts`, `allow_weather_input` (F-47 preparation). `NormalizePreset`: unknown flags/pages are discarded, missing flags → true, `home` guaranteed (the shell always needs a landing page). Three built-in presets per clarification point 10: `full` (everything), `research` (`show_species_info` off), `display` (home only, no inputs); IDs in the config, display names localized in the client (`preset.<id>` keys).
- Config schema v3: top-level `preset` object (deliberate deviation from the F-45 wording "in the runtime config" – runtime stays pure analysis configuration); migration v2→v3 sets the default preset, existing devices behave unchanged.
- API: `GET /api/presets` (built-ins + active preset), `POST /api/settings/preset` (protected F-41; built-in via `{name}` or full object as import path for F-46; **newer `schemaVersion` → 400 with `code: "preset_too_new"`** – no silent partial import, the client localizes the message). `/api/state` returns `ui.preset` (name, version, pages, flags); `ui.visiblePages` now comes from the preset.
- UI: preset panel in the settings (radio cards with description, "Active" chip, apply → reload so that navigation/router gating/flags take effect immediately; 401→login→retry). **Lockout protection:** the router always allows `#/settings`, even if the preset removes the page from the menu – otherwise "Display only / projector" would be a trap without a way back; the real protection of the settings is the password (F-41). All other hidden pages stay blocked even via a direct URL.
- Locale keys `settings.preset.*`, `preset.*` (de/en); CSS `.preset-*`; `api.js`: `presets()`, `savePreset()`, errors now also carry `err.code`.

**What (docs):** `api.md`, `features.md` (F-45 ✅ incl. the documented lockout deviation), this entry.

**Verification:** `internal/config/preset_test.go` (built-in shapes, normalization, home guarantee, empty preset → default, migration v2→v3) and `internal/web/preset_test.go` (default state, built-in switch affects `visiblePages` without a restart, custom normalization, `preset_too_new`, unknown name → 400, preset list); 401 endpoint list extended. Not run in this environment – locally/CI. Hardware check: apply the preset "Display only / projector" → menu shows only home, `#/statistics` via URL is redirected, `#/settings` via URL stays reachable → back to "full".

## 2026-07-03 – F-35: microphone level test in the UI and setup wizard

**What (code):** last item of the phase 1 block "Stability & access" – makes the most common field problem ("nothing is detected" because the mic is muted) visible without a restart.

- `internal/birdnet/leveltest.go` (new): `Manager.TestCapture` – analysis active → reuse the last cycle measurement (fresh = one cycle + 15 s buffer), otherwise `ErrCaptureBusy`; analysis off → 2 s short recording in tmpfs via the existing `captureChunk`, RMS via `audioSampleStats`, file discarded immediately; no mic → `ErrNoMicrophone`; safe mode → deterministically simulated value. `LevelVerdict`: silent < 0.0003 RMS, too low < 0.003, otherwise ok (thresholds from F-35).
- `internal/web`: `POST /api/audio/test` (protected F-41) – "busy"/"no_microphone" as a structured 200 response (measurement results, not request errors), otherwise `{rms, samples, verdict, source, capturedAt, simulated}`.
- Settings (`pages/settings.js`): panel "Microphone level test" – verdict chip (ok/too low/no signal), log-scaled level bar (0.0001–0.1 RMS), source of the measurement, amixer/alsamixer hint for a muted input; 401→login→retry. Locale keys `settings.mic.*` (de/en); CSS `.mic-*`/`.level-*`.
- Setup wizard (`ui.go`): "Test level" button in the final step (analysis is disabled during setup → direct recording without collisions); result inline.
- `api.js`: `audioLevelTest()`.

**What (docs):** `api.md` (`POST /api/audio/test`), `features.md` (F-35 ✅), this entry.

**Verification:** `internal/birdnet/leveltest_test.go` (verdict thresholds, safe mode simulation, busy with an active cycle without a fresh measurement, reuse of the cycle measurement, no-mic case) and `internal/web/audiotest_test.go` (endpoint shape, 503 without a manager); 401 endpoint list extended. Not run in this environment – locally/CI. Hardware check: Settings → "Test level" with the analysis running (expected source: analysis cycle) and with the analysis stopped (short recording); unplug the mic once → "No microphone found".

## 2026-07-02 – F-33: live updates – detection events via SSE

**What (code):** new detections appear on Home without a reload (the "wow" effect, roadmap phase 1).

- `internal/birdnet/manager.go`: new hook `SetDetectionListener` – fires per detection after the ring insert + handover to the persister, **outside** the manager lock (the listener must never stall the worker); `pushDetections` restructured accordingly.
- `internal/web/events.go` (new): detection hub with `subscribe`/`publish` (buffered channels, drop on slow consumer per the design principle "nothing blocks the pipeline") and `Server.PublishDetection` (derives `hasAudio` so that the SSE and REST shapes are identical). `handleEvents` additionally streams `event: detection`; wiring in `main.go`.
- Client: `subscribeDetections` in `api.js` (EventSource; browser auto-reconnect). `detection.js` gets a `live` option: live cards show a "New" badge instead of media/delete actions, because the DB `id` is only created at the batch flush (≤ 10 s) – `/api/detections/0/*` would be broken. `home.js` prepends live cards, caps them at 10 and reloads the list ~12 s after the last event (then with real IDs incl. audio/spectrogram). New locale keys `detection.live`/`detection.live_pending`; CSS `.detection-card.live`/`.live-badge`.

**What (docs):** `api.md` (`/events` with `event: detection`), `features.md` (F-33 ✅), this entry.

**Verification:** `internal/web/events_test.go` (end to end: an open `/events` stream receives a published detection with the correct payload) and `manager_test.go` (listener hook fires per detection, deadlock-free). **Confirmed locally on 2026-07-02: `go vet ./...` clean, `go test ./...` completely green (audio, birdnet, config, system, web) – applies to all entries of this day; this fulfills the phase 0 gate.** Hardware check: leave Home open, play reference audio → card appears < 5 s with the "New" badge, after ~12 s with audio.

## 2026-07-02 – F-37 (partial scope): time without internet – take over the client time + fake-hwclock

**What (code):** time strategy from roadmap phase 1 implemented (the Zero 2 W has no RTC; a wrong time breaks timestamps and the weather date join F-48).

- `internal/system/time.go` (new): `TimeStatus` (epochMs, timezone, NTPSynced via `timedatectl show`) and `SetSystemTime` – real mode: NTP takes precedence (`ErrNTPActive` if synchronized), `timedatectl set-ntp false` → `date -u -s @epoch` → `fake-hwclock save` (best effort) → NTP on again; safe mode: simulated clock offset in the adapter (flow testable without the host clock).
- `internal/web`: `GET /api/system/time` (open, read status) and `POST /api/system/time` (protected F-41; plausibility window 2024–2100 → 400, NTP active → 409). Tests in `time_test.go` (get/set flow with offset verification, rejection of implausible values, 401 with active protection).
- Setup wizard (`ui.go`): **automatically** takes over the client time when loading in setup mode if the drift is > 2 min and there is no NTP sync (silent, best effort).
- Settings (`pages/settings.js`): panel "Time & date" – Pi time vs. device time, deviation in seconds, "Take over the time from this device" (with 401→login→retry); with NTP sync only a hint instead of the button. Locale keys `settings.time.*` (de/en); `api.js` extended with `systemTime`/`setSystemTime`.
- `deploy/install-smartfinch.sh`: enables `fake-hwclock` (time survives a reboot) and `timedatectl set-ntp true` (NTP corrects as soon as there is internet) – both best effort.

**What (docs):** `api.md` (time endpoints), `features.md` (partial scope of F-37 as implemented), this entry.

**Why:** pilot gate 7 ("time/date correct even without internet"); decision from review round 3.

**Verification:** tests written, not run in this environment (no Go toolchain) – `go vet ./... && go test ./...` locally/CI. Hardware check after deploy: boot the Pi without internet → wizard/settings correct the time; check `fake-hwclock` after the install script has run (`systemctl status fake-hwclock`).

## 2026-07-02 – F-41 frontend: login dialog, 401 handling, security panel

**What (code):** F-41 completed end to end (previously backend only – the UI could lock itself out with protection enabled).

- `static/app/auth.js` (new): modal login dialog that appears on every 401 for a writing request (password, error/429 message, cancel). Auth state with a subscriber mechanism for panels.
- `api.js`: `setUnauthorizedHandler` (401 on non-auth paths → dialog), `authStatus()` restores the CSRF token after a reload.
- `internal/web/auth.go`: `GET /api/auth/status` returns the CSRF token for a valid session (otherwise a reloaded client would have to log in again despite a valid cookie).
- `app.js`: bootstrap calls `initAuth()` and registers the 401 handler.
- `pages/settings.js`: new security panel – enable protection (set a password), change the password, disable protection (with confirmation), sign out; reacts live to auth changes.
- `components/auth.css` (new, included in `main.css`); locale keys `auth.*`, `settings.security.*`, `common.cancel` (de/en).

**What (docs):** `features.md` F-41 to ✅; `api.md` (`/api/auth/status` returns CSRF); this entry.

**Verification:** new test `TestAuthStatusReturnsCSRFForAuthenticatedSession` in `auth_test.go` (existing: 401 without a session, login/CSRF/logout, rate limit, first activation). **Not run in this environment** – no Go toolchain, and the Linux sandbox mount showed outdated/truncated file versions during editing (known mount sync limit; the source files written with the file tools are complete). Run `go vet ./...` and `go test ./...` locally (or the new CI) before the next deploy. Not verified on hardware.

## 2026-07-02 – Fix: deploy-pi.ps1 parameter binding + fail fast

**What:** debugged a failed deploy. Cause 1: `documentation/deployment.md` documented the call with usage brackets (`[-PiHost … ]`); copied literally, PowerShell bound the tokens positionally – `$PiHost` became `"[-PiHost"`, `raspberrypi.local` slipped into `$Image` (hence the Docker image `raspberrypi.local:latest`, the ssh error "Could not resolve hostname [-pihost", scp interpreted the target as a local path). Cause 2: `$ErrorActionPreference = "Stop"` does not apply to native exit codes – the script reported "Deploy completed." despite three failed steps.

**Fix:** `deploy/deploy-pi.ps1` – `[CmdletBinding()]` (parameters only by name; wrong tokens abort with a binding error), `Assert-SaneValue` (brackets/whitespace in PiUser/PiHost/Image/Output → clear error message with an example call), `Invoke-Native` (every docker/scp/ssh call throws on exit code ≠ 0; no more "Deploy completed." after errors). `deployment.md` now shows copyable calls without brackets.

**Verification:** real deploy run against the Pi: build/upload/install/restart successful (service runs with `/opt/smartfinch/smartfinch`), fail fast demonstrably works.

**Addendum (same day):** the run uncovered a third bug – in the verify step, `readlink -f /proc/<pid>/exe` as the deploy user failed on the root-owned process (EACCES), `set -e` aborted silently with exit 1. Fix: `sudo readlink` in `deploy-pi.ps1` **and** in the `Makefile` target `verify-pi` (same logic, same bug).

**Addendum 3 – CRLF hardening:** the deploy failed again: the here-strings of the remote scripts carried Windows line endings, so `\r` arrived on the Pi (`set -eu\r` → "invalid option", `smartfinch.service\x0d` → unit not found). Fix: CR characters are removed from both remote scripts before sending via ssh (robust against any file line endings) and `.gitattributes` enforces LF for `*.sh` and systemd units (scripts executed on the Pi must never carry CRLF). Run `git add --renormalize .` once after the commit.

**Addendum 4 – quoting hardening (Base64 transport):** the next layer of the same problem: Windows PowerShell 5.1 does not pass embedded **double quotes** correctly to native programs – the remote scripts arrived on the Pi without their `"` (`echo ERROR: … (wanted …)` → Bash syntax error at the bare brackets; the deploy itself had already succeeded at that point, `running binary: /opt/smartfinch/smartfinch` was verified). Fix: new function `Invoke-RemoteScript` – remote scripts travel Base64-encoded (`ssh <target> "echo <b64> | base64 -d | bash"`) and are thus immune to any quoting layer between Windows and the Pi shell. Verification: a successful run is pending (next deploy).

**Addendum 2 (same day) – language selection UI (F-30):** new panel "Language" on the settings page (`pages/settings.js`): selection from `availableLanguages()` (display names via the keys `lang.de`/`lang.en`), saves via `POST /api/settings/language`, the page reloads afterwards (the shell re-bootstraps with the new bundle). New locale keys `settings.language.*` + `lang.*` (de/en). The new code runs entirely through `t()`; the existing strings of the settings page remain F-30 work. Verification on the Pi: `/api/i18n` and `/api/auth/status` return the expected responses (the user's deploy run).

## 2026-07-02 – Phase 0.B implemented: i18n foundation, config migrations, router gating, F-41 backend, CI

**What (code):**

- **i18n cleaned up and connected to the frontend (F-30, part):** duplicate folders `internal/web/locales` and `web/locales` deleted – only `internal/i18n/locales` (embedded) remains. New: `GET /api/i18n` (bundle `{language, languages, strings}`), frontend module `static/app/i18n.js` with `t(key)`; navigation (`nav.js`), app chrome (`app.js`, status chip, skip link, aria labels) and the home page (`pages/home.js`) run entirely through i18n; locale files extended with `app.*`, `nav.*`, `home.*`, `auth.*`. `ui_language` new in the device config, changeable via `POST /api/settings/language`.
- **Config migration framework:** `internal/config/migrations.go` – versioned, idempotent steps following the pattern of the `sqliteMigrations`; runs in `Store.loadLocked` before `ApplyDefaults`. `CurrentVersion` 1 → 2 (the migration adds `ui_language`, default `de`). Configs of newer versions stay untouched (downgrade not supported, documented). Tests: v1→v2 jump, unversioned legacy file, idempotency across save/reload, gap guard of the migration list.
- **Data-driven navigation + router gating:** `/api/state` returns `config.ui = {language, visiblePages}` (today all pages; preset flags F-45 will filter here later). `nav.js` builds the route table from `buildRoutes(visiblePages)`; the router in `app.js` blocks unknown/hidden pages even via a direct URL (`location.replace` to the default route). The bootstrap loads i18n + state before the first render.
- **F-41 backend enforced:** `internal/web/auth.go` – in-memory cookie sessions (HttpOnly, SameSite=Lax, 12 h), CSRF token per session (`X-CSRF-Token` for non-GET, otherwise 403), login rate limit (10 failed attempts/5 min/IP → 429; even the correct password is then rejected). Middleware `requireSettingsAuth` on `/api/setup/*`, `/api/settings/*`, `/api/analysis/*`; the first setup stays open (no password exists). New: `POST /api/auth/login|logout`, `GET /api/auth/status`, `POST /api/settings/password` (first activation open = act of locking; a password change invalidates all sessions, the caller gets a fresh session). `api.js` sends the CSRF token automatically. The login dialog in the client follows in phase 1.
- **CI:** `.github/workflows/ci.yml` – `go vet`, `go test ./...`, cross-builds linux/arm64 and linux/armv7 (CGO_ENABLED=0) on push/PR.

**What (docs):** `api.md` (auth/i18n/settings endpoints, protection rules), `architecture.md` (§4.2 module table + i18n.js, §6 migrations + access protection, §9.3 i18n progress), `features.md` (F-30/F-41 progress).

**Why:** roadmap phase 0.B – technical foundations before feature breadth; gate criteria 2–6.

**Verification:** new tests in `internal/config/migrations_test.go` and `internal/web/auth_test.go` (401 without a session, login/CSRF/logout flow, rate limit, open endpoints with protection disabled, first activation, i18n bundle de/en, `ui` block in the state). **Not run locally** (no Go toolchain in the editing environment) – `go test ./...` + `go vet ./...` must run green on the development machine or in the new CI before the gate counts as met. Not verified on hardware.

## 2026-07-02 – Review round 3: companion app out of V1, time strategy, pilot gate extended

**What:** critical pre-implementation review of the roadmap against the current code and platform realities; identified gaps worked in after the user's decision.

- **Companion app cut from V1** (user decision; later its own repo). Core finding: the "app" from E-4 does not exist technically as a standalone instance – the PWA is the web UI served by the respective Pi. Every Pi = its own browser origin with its own storage (preset library/notes would be bound to one Pi); service workers and camera access require a secure context (HTTPS), which `http://<host>.local` does not provide; multi-Pi would mean CORS + cross-origin auth. Consequences: F-51 (notes) and the "PWA remembers Pis" list (F-55) moved to phase 3; F-46 switched to QR as URL (native camera instead of an in-app scanner); code/QR is the primary preset backup; E-4 clarified in `vision.md`; cut list extended with the companion app and HTTPS/TLS.
- **Time strategy pulled forward to phase 1** (partial scope of F-37): the Zero 2 W has no RTC; offline, the weather date join (F-48) would otherwise break. Take over the time from the client during setup + set it manually in the settings; `fake-hwclock`/NTP in the install script (the deploy scripts contain nothing for this so far). Pilot gate 7 sharpened accordingly (contradiction "time correct" vs. F-37 in phase 3 resolved).
- **Pilot gate extended:** power-loss test (item 8) and an operations runbook for the partner on site (item 9; update/data export/backup/replacement device). F-54 load test explicitly in hotspot mode; new early **Wi-Fi smoke test in a network with client isolation** in phase 1 (client isolation may block any phone→Pi traffic).
- **F-41 hardened:** CSRF protection and login rate limiting in the basic scope; plain-text password over HTTP as a documented V1 limit.
- **Decided:** preset/research mode enforcement client-side (educational hurdle, not a security feature; documented in F-45). The pilot has a partner on site → F-39 stays on the cut list. New clarification point 12 (store the weather temperature canonically in °C instead of a `unit` column per row). Phase 0 time window in the overview table corrected to weeks 1–4 (contradiction with the section heading).

**Why:** user request "identify problems that are not yet, or only insufficiently, described in roadmap.md". The two points classified as blockers (PWA origin/secure context, time strategy) affected basic assumptions of several phase 1 features. Decisions confirmed by the user on 2026-07-02.

**Addendum (same day) – clarification points 7–10 decided:**

- **Clarification point 7 (F-50):** the research mode hides **only image/description**; the species name (de + scientific) stays visible. A graded mode stays an extension.
- **Clarification point 8 (F-47):** edit semantics "one entry/day/Pi, last one wins" confirmed; minimal change trail = `updated_at` stored and visible in the UI (without a person, no history).
- **Clarification point 9 (reference hardware):** partly decided – currently **only the Zero 2 W is available** (the only test/reference device); the decision on the recommended device (Pi 4) follows once procured. F-54 runs on the Zero first, repeated on the recommended device. The only remaining open 0.A item.
- **Clarification point 10 (F-45):** default set = **three presets**: "Full view", "Research yourself", "Display only / projector". The flag assignment is fixed during implementation.
- **Clarification point 12 (F-47/F-49):** temperature is **stored canonically in °C** (`temperature_c`, no `unit` column); °F only as display/input conversion in the presentation layer. F-47 schema and F-49 adjusted accordingly.
- Worked into `features.md` (F-45/F-47/F-50 + list of clarification points) and `roadmap.md` (0.A, phase 2/F-54).

**Verification:** findings checked against the current code (no TLS/CORS in `internal/web`; service worker registration in `app.js`; no avahi/NTP/fake-hwclock in `deploy/`; `weather`/`preset` not yet present in the Go code). Documentation only, no code changed; not verified on hardware.

## 2026-07-02 – Project planning: vision, roadmap, privacy, presets and weather

**What:** after a clarification round on the overall project (direction, companion app, weather, privacy, framework as a research project with a pilot in DE/US), three new documents added and `features.md` extended.

**Addendum (same day) – hardware and discovery clarification:**

- `vision.md §4.4` sharpened: the Zero 2 W is the deliberate **lower bound** with a duty cycle (`record_seconds`/`pause_seconds`, exists); clarified that the duty cycle only relieves the inference, **not** the simultaneous HTTP clients – the load test (F-54) stays necessary independently.
- `vision.md §4.7` rewritten: the Bluetooth idea classified as a **discovery problem**; BLE justified as the wrong tool (a PWA cannot do Web Bluetooth on iOS → would force a native app; radio contention on the Zero 2 W). The current code already solves discovery via `<hostname>.local` (mDNS, field `device.localUrl`) + a fixed hotspot SSID.
- New feature **F-55 – device discovery without Bluetooth** (announce mDNS/`.local` reliably incl. the missing Avahi service file, the PWA remembers known Pis, optional status display; BLE only as a native-app-only future option). Placed in the pilot core and `roadmap.md` phase 1; clarification point 11 added.

**Why:** the user's feedback that the Zero 2 W is deliberately the minimum configuration and that Bluetooth was meant as a reachability solution. The code shows that mDNS + hotspot SSID solve the discovery problem without the disadvantages of BLE.

**Addendum 2 (same day) – pre-implementation review, phase 0 extended:**

- Code-based assessment "what must be clarified/optimized before further development". Result worked into `roadmap.md` **phase 0**, split into **0.A decisions** and **0.B technical foundations** (with verified code locations), phase 0 window extended to weeks 1–4, new gate with 6 criteria.
- Identified foundations (before feature breadth): **clean up i18n** (three identical locale folders, only `internal/i18n/locales` used; `nav.js` labels hard-coded), **config migration framework** (only additive `ApplyDefaults`, no transform path; DB `sqliteMigrations` as the pattern), **data-driven navigation + router gating** (static `ROUTES` in `nav.js`), **auth F-41** (no middleware in `server.go`), **frontend consolidation** (setup wizard as a Go string in `ui.go` vs. ES modules), **CI** (no `.github/workflows`).
- F-41 in `roadmap.md` pulled forward from phase 1 to phase 0 (0.B); only UI polish remains in phase 1.
- Clarification points defused: BirdNET license **clarified** (the user is a team member; uncritical for research/education, observe attribution/ShareAlike); species images/profiles being handled by the operator. Clarification point 1 updated in `features.md`.

**Verification:** locations checked against the current code (`go.mod` Go 1.25; `internal/i18n/i18n.go`; `internal/config/config.go`; `internal/web/static/app/nav.js`; `internal/web/server.go`; `internal/web/ui.go`; absence of `.github/workflows`). Documentation only, no code changed.

**New:**

- `vision.md` – vision and **fixed product decisions** (E-1…E-7): bioacoustics focus, "projects" = versioned presets (only visibility/feature flags, no new data model), personal notes only on the device, weather as structured shared Pi data, app as preset library, V1 purely local, bilingualism release-critical, performance measurability. Contains a **critical assessment** (schedule vs. scope, data minimization, weather integrity, hardware Zero 2 W vs. Pi 4/5, i18n, preset schema drift, PWA limits).
- `roadmap.md` – phases 0–3 with a **pilot gate** (hard release criteria) and an explicit **cut list** (what deliberately does not come in V1). Pilot target window 3–6 months.
- `privacy.md` – privacy principles with the overriding principle "no personal data of users on Pi/cloud" (COPPA/GDPR relief), data class table, open legal points, checklist for the pilot gate.

**Changed:**

- `features.md` – new **part C** with F-45…F-54: presets (F-45), preset code/QR + Wi-Fi `WIFI:` QR (F-46), structured weather entry (F-47), weather filter (F-48), units/formats DE/US (F-49), research mode (F-50), private PWA notes (F-51), automatic weather (F-52), sensors (F-53), load test (F-54). Clarification points extended with nos. 7–10; prioritization switched to phase-based (pilot core / hardening / after the pilot) and coupled to `roadmap.md`.
- `README.md` – index extended with `vision.md`, `roadmap.md`, `privacy.md`; guide and as-of date updated.

**Why:** before further development, the user wanted a rough overall plan and separate documents per requirement area, explicitly with a critical view of idea and implementation. Core risk according to the assessment: schedule versus scope – hence the hard V1 prioritization. Decisions were confirmed in the clarification of 2026-07-02.

**Verification:** documentation only, no code changed; config/DB field references (`RuntimeConfig`, `weather_days`, `settings_password_enabled`) checked against `internal/config/config.go`. Not verified on hardware.

## 2026-06-12 – Complete revision of the documentation

**New structure** in `documentation/`: `README.md` (index), `architecture.md`, `birdnet-pipeline.md`, `api.md`, `deployment.md`, `features.md`, `agent-guidelines.md`, `changelog.md`.

**Removed (content consolidated, history is in Git):**

- `Architecture.md` – described the planned target state before implementation (technology recommendations "Go or Python", separate services per component). Much of it had been implemented and was thus redundant; other parts contradicted the current state (e.g. three separate services instead of the real two; SSE recommendation vs. the actual polling of the pages). Valid content (design principles, performance budgets, data model, evaluability) has gone into `architecture.md` §2/§5/§8 and F-34.
- `documetation.md` (typo in the name) – was the best but unstructured source: system model, rebuild blueprint, BirdNET setup, web app, detection lifecycle, overlap, API, all grown in one file. Split into `architecture.md` (system, frontend, DB, weaknesses), `birdnet-pipeline.md` (lifecycle, windows/overlap, spectrogram), `api.md` (endpoints) and `deployment.md` (setup/verification). The "rebuild blueprint" (hypothetical hexagonal structure) was removed: it described a non-existent codebase and was confusing as an instruction; the patterns worth keeping (adapter boundary, config first, safe/real, atomic saving) are now binding principles in `architecture.md`.
- `UserStories.md` (1025 lines, US-01…US-55) – replaced by a feature backlog on request. Implemented stories are documented as features F-01…F-11 with a description of the current state; open stories were condensed into backlog features F-20…F-44 with technical requirements, dependencies, acceptance criteria and extensions. The open clarification points (ch. 15) live on, shortened, in `features.md`; those already decided (confidence default ~0.7, overlap behavior) were removed.
- `ReadMe.md` – two-line note, replaced by the documentation index `README.md`.
- `anleitung.txt` – deploy commands, fully absorbed into `deployment.md` (uniform format, no duplication with `deploy/README.md`).

**New:**

- `features.md` completely new as a backlog: previously a loose collection (settings sketch + two statistics chart specs); the chart specs are now F-20/F-21, the settings items have gone into F-09/F-26/F-31/F-32/F-36. Extended with 14 further features from user stories and code analysis (among others F-23 favorites – the DB column already exists, F-41 settings protection – the config flags already exist).
- `agent-guidelines.md` new: binding rules for changes, documentation duties, tests, naming conventions (derived from the existing code: camelCase API, snake_case config/DB, `SMARTFINCH_` env), quality checklist and Definition of Done.
- `api.md` new: previously only the newer endpoints were documented; now a complete reference incl. setup, audio and portal routes (verified against `internal/web/server.go`).

**Corrected contradictions:**

- Data model: the old `Architecture.md` named `species`/`timestamp (unix or ISO)`; now the real schema is documented (`common_name`, `scientific_name`, `window_seconds`, `overlap_used`, Unix timestamp) incl. indexes and the migration list.
- Architecture diagram: three planned services → the real two (smartfinch + birdnet-server) with the reasoning for fault isolation.
- `system_events` table (planned) does not exist – removed; error visibility runs through `/api/birdnet/logs` (extension: F-43).

**Reasoning for the structure:** separation by lifetime and audience – architecture (stable), pipeline (core function, detailed), API (reference), features (living backlog), deployment (ops), guidelines (rules). One file per purpose instead of one grown catch-all file; every document carries an as-of date.
