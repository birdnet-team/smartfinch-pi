# deploy/

Installation, release and host files for the Raspberry Pi. The procedure (one-liner, SD image, releases, update, development deploys, sidecar, host tuning, verification) is in [`documentation/deployment.md`](../documentation/deployment.md).

| Path | Content |
|---|---|
| `install.sh` | Installer and updater from a release (the one-liner) |
| `install-smartfinch.sh`, `tune-host.sh` | App installation, host tuning (swap, Wi-Fi power saving, Wi-Fi watchdog) |
| `deploy-pi.ps1`, `install-birdnet-pi.ps1` | Deploy and sidecar installation from Windows |
| `systemd/`, `avahi/`, `networkmanager/` | Units, DNS-SD record, captive portal DNS |
| `birdnet/` | Python TFLite sidecar, its unit and installer |
| `release/` | Model download with pinned checksums, release packaging |
| `image/` | SD image build and first-boot service |
