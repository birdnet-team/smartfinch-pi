# Security policy

Smartfinch Pi runs in home and organization networks, is reachable by everyone in that network or in its hotspot, and is installed with root rights (`curl … | sudo sh`). Vulnerabilities therefore matter even though the device stores no personal data of its users by design ([`documentation/privacy.md`](documentation/privacy.md)).

## Reporting a vulnerability

**Do not open a public issue**, and do not paste details into the Feedback tab's problem report: both are public.

Report privately through GitHub: [Report a vulnerability](https://github.com/birdnet-team/smartfinch-pi/security/advisories/new) (tab "Security" → "Report a vulnerability"). Please include:

- the affected version (Settings → Device → system status, or `curl http://<device>/healthz`) and the Pi model;
- what an attacker needs (same network, hotspot, a signed-in session, SSH, access to the SD card);
- steps to reproduce or a proof of concept, and the impact you expect.

This is a small project maintained in spare time. You will get an answer, usually within two weeks. Please give us reasonable time to release a fix before you publish details; we will credit you in the advisory unless you prefer otherwise.

## Supported versions

Only the latest release gets security fixes; there are no backports. Devices update by running the install command again or through Settings → Device → "Software update" ([`deployment.md`](documentation/deployment.md#update-through-the-ui-f-39)).

## Scope

In scope:

- the Go app: web UI, JSON API, sign-in, sessions, CSRF protection, protection levels, captive portal;
- the BirdNET sidecar (`deploy/birdnet/`), which must only listen on `127.0.0.1`;
- installation and update: `deploy/install.sh`, the release workflow, the update through the UI and its unit, the SD image;
- systemd units, host tuning and other scripts under `deploy/`.

Out of scope: Raspberry Pi OS itself (report to the Raspberry Pi Foundation or Debian), third-party packages installed by the installer, and the BirdNET model.

## Known limits

These are documented design limits of version 1, not vulnerabilities. Reports that show a way around the stated mitigations are welcome.

- **No HTTPS.** Sign-in and session cookie travel in plain text in the local network and in the open hotspot. A session is bound to the IP address of the sign-in and ends after 30 minutes without activity ([`architecture.md`](documentation/architecture.md), access protection; `privacy.md` P-6).
- **Physical access is full access.** Whoever can remove the SD card can read everything on it, including Wi-Fi passwords stored in plain text by NetworkManager, and can switch the settings protection off with the reset file ([`deployment.md`](documentation/deployment.md#forgotten-password-reset-file-f-72)).
- **Install and update trust GitHub.** `install.sh` and the update through the UI check every download against `SHA256SUMS` from the same release. This detects damaged downloads, but not a tampered release: the files are not signed, so the chain of trust is the GitHub account and HTTPS. To check before running anything as root, download `install.sh` and `SHA256SUMS` first and run `sha256sum -c SHA256SUMS --ignore-missing` instead of piping into `sudo sh` ([`deployment.md`](documentation/deployment.md#installation-via-one-liner)).
- **SSH belongs to the operating system.** It is off in the SD image, with no default user or password. If you enable it, its configuration is your responsibility.

## Recommendations for operators

- Set a settings password (Settings → Security) and choose a protection level that fits the group.
- Put the Pi in a guest or device Wi-Fi, not in the main network.
- Lock the enclosure or keep the device where the SD card cannot be removed unnoticed.
- Keep the device on the latest release.
