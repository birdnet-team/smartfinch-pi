# Smartfinch Pi – Privacy principles

As of: 2026-12-01. Smartfinch Pi is public and can be used by anyone in Germany, the USA and elsewhere, **including minors**, for example in educational settings. Privacy is therefore not an add-on but a **release prerequisite**. This document records the binding principles and the properties verified by tests. It is deliberately brief and practical – it does not replace legal advice.

---

## 1. Overriding principle

> **No personal data of users is stored on or transmitted from the Pi or a cloud.**

Everything a person creates personally (free-text notes, journal) stays **locally on their own device** and leaves it only through an **active export they trigger themselves**. This principle is the basis for the system staying largely **outside** the costly obligations of GDPR data processing agreements and COPPA consent.

Why this matters so much: as soon as personal data of users, in particular of children, ends up on central infrastructure (Pi or server), obligations arise depending on the country, such as parental consent (COPPA, US, under 13), a data protection impact assessment, data processing agreements with every operator, and data subject rights (access/erasure). That is hardly feasible for a small open-source project. Data minimization is therefore not just "nice" but the load-bearing architecture decision.

---

## 2. Data classes and where they live

| Data type | Personal reference | Storage location | Transmission |
|---|---|---|---|
| Bird detections (species, time, confidence, audio clip) | no | Pi (SQLite + clips) | local/hotspot only |
| Weather entries (enum + temperature, per day/Pi) | **no** (no names) | Pi (SQLite) | local/hotspot only |
| Personal free-text notes / journal | yes (potentially) | **only the user's own device (PWA)** | only on active export by the user |
| System metrics (CPU, inference time, …) | no | Pi, exportable | local; export by the operator |
| Species lists (F-26: scientific name, time, source per entry) | no (no free text) | Pi (config) | none; export as a text file only at the push of a button, species names only |
| Network/device settings | no | Pi (config, secrets only in the OS layer) | none; device name and web name are announced via mDNS in the local network or hotspot (F-55); in a Wi-Fi the Pi asks the network's DNS server for its own name in the router's local domain (F-55) |
| A device's light/dark choice (F-57) | no | only the device's browser (cookie `sf_theme`) | sent to the Pi with every request, not stored there |
| A device's own overview and start page (F-69) | no | only the device's browser (`localStorage`, key `sf.home`) | none; the Pi learns nothing about it |
| Device notices (F-83) | no | Pi (`/var/lib/smartfinch/wifi-watchdog.log` and `notices.json`, at most 200 each: time, event, technical details such as interface, minutes, boot ID, versions, error text; run marker `running` with boot ID) | none automatically; only through the report in the "Feedback" tab (F-84) |
| Report for feedback (F-84) | no (technical; free text optional) | nothing new is stored: the Pi assembles it at the push of a button from existing data; description, browser details (user agent, language, window size) and the last 20 script errors stay in the memory of the browser tab | none automatically; "Copy report" or "Save as file" puts the text on the clipboard or into a file, without device name, web name, addresses, Wi-Fi names (SSID/BSSID), location label, longitude and serial numbers (of the Pi and of the SD card; the card's model data such as manufacturer ID, product name and month of manufacture is included). Latitude only rounded to whole degrees (bands of about 110 km) and can be switched off; script errors without the page address. It is passed on only if someone pastes and sends it themselves; the description field asks not to enter personal names. The "Feedback" tab links to the project's GitHub issues: pasted there, the report is public; the tab and the issue form say so |

**Consequences for the implementation:**

- Weather entries must contain **no free-text field** and **no name/initials**. They are deliberately anonymous and shared.
- Notes (F-51) are kept exclusively in the local PWA storage (IndexedDB). There is **no** endpoint that transfers notes to the Pi.
- The Pi stores no mapping of "which device/person entered what".
- The customized overview (F-69) lives only in the browser's `localStorage`: order, visibility and options of the widgets, the start page and the ID of the default layout, nothing else (no name, no device ID, no free text). Unlike the cookie `sf_theme`, this storage is not sent to the Pi with any request, and there is no endpoint for it. Only `home-layout.js` accesses `localStorage` (`TestOnlyHomeLayoutUsesLocalStorage`). On shared devices the customization applies to everyone using the same browser; "Reset to standard" or clearing the site data removes it.
- Species lists (F-26) store per entry only the scientific name, the time and the source (`manual`, `import`, `detection`); a reason as free text is deliberately not provided. The export contains only species names; the import is only checked, not stored. Human voices and noises cannot be listed. The statistics of discarded species live only in memory. None of this is sent.
- Every device in the same network sees the device name and web name (mDNS). Therefore do not use personal names, but e.g. bird or room names.
- Router name (F-55): while the app is open in a browser, the Pi asks the DNS server from the Wi-Fi's DHCP (normally the router) at most every 5 minutes for `<device name>.<local domain>`, the domain the router itself handed out, to check whether the router knows it. The router has the device name from the DHCP request anyway. Nothing is stored except the result in memory; a router that forwards names of its own domain to an outside DNS server would see the device name there.
- In the hotspot, the Pi answers all DNS queries of the clients with its own address (captive portal, F-02). The app does not store these queries, and the drop-in does not enable a query log. For "Unlock the normal browser" in the sign-in window, the app remembers the client's hotspot IP only in memory, until one hour after its last request, without a log and never on the SD card.
- Settings protection (F-41, F-72): the app keeps sessions, failed sign-in attempts and addresses with a successful sign-in (to exempt them from the shared login throttle) only in memory, each with the client's IP address: sessions up to 30 min without activity or 12 h, failed attempts per address for their 5-min window, sign-in addresses 12 h; expired entries are cleared by the next sign-in or the next failed attempt. The shared throttle counts only failed attempts, without addresses. None of this goes onto the SD card or into the log; a restart of the service deletes everything.

---

## 3. Principles in detail

**P-1 – Local by default.** V1 transmits nothing to the internet. Synchronization only in the local network or through the Pi hotspot. Only installation and update via the one-liner (F-71) download files from GitHub, the Debian package sources and PyPI; only the usual download requests go out, no data from the device. The update through the UI (F-39) asks GitHub only when someone presses "Check for updates" or "Install" in the settings, never automatically and never when opening the app: one request to `api.github.com` for the latest release, and when installing, the download of the binary and `SHA256SUMS`. The requests contain only the URL and the fixed user agent `smartfinch-pi`, neither version nor device ID nor detections; as with every download, GitHub sees the IP address of the connection (`TestNoConnectionWithoutCheckAndAnonymousRequest`). The link "More about this species ↗" on detection cards (F-50) is a deliberate user action: it opens Wikipedia in the user's browser (if it has internet); the Pi itself sends nothing. In the "Research yourself" preset it is hidden. Likewise, the "Open survey" button in the "Feedback" tab (F-84) opens the tester survey in the user's browser; the survey provider's rules apply there, the Pi sends nothing. The map for the location picker (F-32) is part of the app and loads no tiles from the internet: the station's location goes to no map service; it is stored rounded to about 1 km.

**P-2 – Data minimization.** Only what the function needs is collected. No names, no device IDs and no location data of the people who use a station.

**P-3 – Notes belong to their author.** Free text stays on the device. Export is always a deliberate user action (file/PDF), never automatic, never to the Pi.

**P-4 – No hidden channel.** Optional external connections (e.g. BirdWeather, F-42) and remote access are **off by default**, must be enabled deliberately and transmit exclusively **non-personal** detection data. Before activation, the UI shows which data leaves the device.

**P-5 – Visible data flows.** Operators can see what is stored and (if enabled) transmitted.

**P-6 – Separate secrets.** Passwords/secrets (Wi-Fi, web access) are kept only as a hash or in the OS layer, never in plain text in config or logs. Web settings protection and device access (SSH) stay separate. No UI and no endpoint returns a stored Wi-Fi password. The single exception is the password of the Pi hotspot for the Wi-Fi QR code (F-55): `GET /api/setup/hotspot/credentials` reads it from the NetworkManager profile only at the push of a button, with active protection only with a settings sign-in (F-41, F-72; also in setup mode), with `Cache-Control: no-store` and without a log; the UI shows it in the QR code and next to it in plain text, with a notice. There is no QR code for other Wi-Fi networks (e.g. a home or organization network). **Limits:** the OS layer (NetworkManager) stores Wi-Fi and hotspot passwords in plain text under `/etc/NetworkManager/system-connections/` (readable only by root, but on the SD card readable by anyone with access to the card); whoever can pull the card has full access. Recommendation: lock the enclosure and give the Pi its own guest or device Wi-Fi instead of the main network. Without HTTPS and in the open hotspot, sign-in and session can be read in the network; a sniffed session, however, is valid only from the IP address of the sign-in and ends after 30 min without activity (F-72). Anyone in the same network who takes over that address can still use it. With active protection, the device shows no Wi-Fi names, hotspot data, device names, addresses or coordinates without sign-in, not even through `/api/state` (F-72). The reset file on the boot partition (F-72) switches the protection off, but requires access to the card and thus does not extend who has full access.

**P-7 – Erasability.** Detection and weather data can be deleted locally on the Pi, but only individually: a detection including its recording (`DELETE /api/detections/{id}`), only its recording (`DELETE /api/detections/{id}/audio`), all detections of excluded species (`DELETE /api/detections/excluded`), all detections hidden by the species lists (`DELETE /api/species-lists/hidden`, F-26; blocking alone deletes nothing) and the weather entry of a day (`DELETE /api/weather/{date}`). Recordings are also removed by retention (F-05). **Limits:** there is neither a button nor an endpoint that deletes all detections, recordings and weather entries at once. "Restart initial setup" (`POST /api/setup/reset`) only reopens the wizard and deletes nothing. Wiping a device completely, e.g. before handing it on, is only possible outside the app: reflash the card, or stop the service via SSH and delete the contents of `/var/lib/smartfinch` (config, DB, recordings). Stored Wi-Fi credentials live with NetworkManager (P-6) and disappear only with a reflash.

---

## 4. Verified properties

Each property is backed by a test or a documented check. A new route or outgoing connection makes `TestRouteTableIsPinned` or `TestOutboundConnectionsOnlyFromSidecarClientAndUpdate` fail until it has been checked against this list and §1–3.

- Weather entries demonstrably contain no names/free text (schema checked: `weather_days` = date, condition enum, temperature, timestamp; the API rejects unknown fields – `TestWeatherEndpoints`).
- No endpoint exists that transfers personal notes to the Pi (route table checked: the Pi accepts data only for weather, settings, setup, sign-in and analysis control, plus the species lists (F-26: only scientific names with time and source, no free text; `/api/species-lists/resolve` checks imported text without storing it); notes (F-51) are not implemented. Every new route fails in `TestRouteTableIsPinned` until it has been checked and added).
- External connection and remote access are disabled by default (the app contains neither an external connection (F-42 open) nor remote access. Connections are opened only by the client of the BirdNET sidecar on `127.0.0.1` and by the update at the push of a button (P-1) – `TestOutboundConnectionsOnlyFromSidecarClientAndUpdate`, `TestNoConnectionWithoutCheckAndAnonymousRequest`. SSH belongs to the operating system, not to the app: off in the SD image; whether it is enabled is decided by the operator of the device (F-71, clarification point 5)).
- Passwords do not appear in plain text in config or logs (hotspot, Wi-Fi and settings passwords appear neither in a file of the config directory nor in the log after saving and signing in – `TestPasswordsStayOutOfConfigAndLog`; the config holds only the hash of the settings password – `TestEnableProtectionViaPasswordEndpoint`. Checked in safe mode; what NetworkManager itself stores is described under P-6 "Limits").

---

## References

- Product decisions: `vision.md` (E-2, E-5, E-8)
- Human detection: `features.md` F-29
