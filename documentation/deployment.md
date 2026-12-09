# Deployment

As of: 2026-12-01. Two systemd services on the Pi: `smartfinch.service` (Go app + capture worker) and `birdnet-server.service` (Python TFLite sidecar); plus `smartfinch-update.service`, which only runs when triggered from the UI (F-39), and `smartfinch-reset.service`, which only runs at boot when there is a reset file on the boot partition (F-72). Details on the runtime architecture: `architecture.md`; pipeline verification: `birdnet-pipeline.md`.

A device is set up from a release (F-71): via a one-liner on a fresh Raspberry Pi OS or via an SD image. Deploying from the development machine (from "Build" on) is for development. The step-by-step guide for the person setting up a station is [`guide/`](guide/README.md); this file is the technical reference.

## Installation via one-liner

On a fresh Raspberry Pi OS (Bookworm or newer, 64 or 32 bit; Pi Zero 2 W, 3, 4, 5) via SSH:

```sh
curl -fsSL https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/install.sh | sudo sh
```

`deploy/install.sh` (pinned to its version and repo in the release) does the following:

1. Checks architecture and system: `dpkg --print-architecture` `arm64` → binary `smartfinch-linux-arm64`, `armhf` → `smartfinch-linux-armv7`; ARMv6 (Pi 1, Zero, Zero W) is rejected. Without `systemctl` or `nmcli` it aborts (installing NetworkManager afterwards could cut the SSH connection). `armhf` with Python ≥ 3.12 (32-bit Trixie) is rejected before anything is installed: there is no 32-bit TFLite runtime for it (see "BirdNET sidecar"); `install-birdnet.sh` checks the same.
2. Installs missing packages: `python3-venv`, `iw`, `wireless-tools`, `alsa-utils`, `avahi-daemon`, `avahi-utils` (`avahi-publish` for the web name, F-55), `dnsmasq-base` (DHCP and captive portal DNS in the hotspot, F-02), `fake-hwclock`.
3. Downloads `SHA256SUMS`, the binary, `smartfinch-deploy.tar.gz` and `birdnet-model-v2.4.tar.gz` of this release to `/var/tmp` (not `/tmp`: a small tmpfs on Trixie) and aborts on a checksum mismatch.
4. Host tuning once (see below), then `install-smartfinch.sh` (app, unit, `/opt/smartfinch/tune-host.sh`, Avahi service and captive portal DNS, see "Reachability") and `install-birdnet.sh` (venv, model, labels, unit); both run with `SMARTFINCH_TUNE_HOST=0`. The `pip install` takes several minutes on the Zero 2 W; the wizard is reachable before that.
5. Prints the address: `http://<hostname>.local` and the IPs (port 80; `:8080` still works). A new device shows the wizard there.

**Update:** run the same command again. Binary, units, scripts and model are replaced, the venv stays, `/var/lib/smartfinch` (config, DB, clips) is not touched. A specific version: `…/releases/download/v0.1.0/install.sh` instead of `…/releases/latest/download/install.sh`.

**Without a pipe:** download `install.sh` and `SHA256SUMS`, `sha256sum -c SHA256SUMS --ignore-missing`, then `sudo sh install.sh`.

**Prerequisites:** internet during the installation (GitHub, Debian package sources, PyPI); publicly downloadable release files, i.e. a public repository (from a private one, GitHub delivers the files only with authentication).

Environment variables of `install.sh`, `install-smartfinch.sh` and `install-birdnet.sh`: `SMARTFINCH_RELEASE_DIR` (release files from this directory instead of downloading, `install.sh` only), `SMARTFINCH_IMAGE_BUILD=1` (installation into an SD image: enable services, start nothing, no host tuning), `SMARTFINCH_TUNE_HOST=0` (the caller does the host tuning). The variables of `tune-host.sh` still apply, e.g. `curl … | sudo SMARTFINCH_SWAP_MB=0 sh`.

## SD image

Flash `smartfinch-<version>-arm64.img.xz` from the release with Raspberry Pi Imager 2. The base is Raspberry Pi OS Lite 64 bit (Trixie, version pinned in `deploy/image/base-image.env`) for Pi Zero 2 W, 3, 4 and 5.

- **Imager repository file** `smartfinch-imager.json` (release asset, written by `deploy/release/imager-json.sh`): an `os_list` with one entry for the image of the release, `init_format: "cloudinit-rpi"` (as Raspberry Pi's own list declares for Raspberry Pi OS Lite Trixie), devices `pi5-64bit`, `pi4-64bit`, `pi3-64bit` (the Zero 2 W uses `pi3-64bit`), download and unpacked size and SHA-256. Loaded in Imager under App Options → Content Repository → "Use custom URL" (`https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/smartfinch-imager.json`, or `releases/download/<tag>/…` for a pre-release) or with `rpi-imager --repo <url-or-file>`, Imager lists Smartfinch and offers OS customisation (hostname, user, SSH, Wi-Fi, locale), which it applies through cloud-init of the base image. With "Use custom", Imager 2 offers no customisation, because only a repository entry declares `init_format`. Local run: `sh deploy/release/imager-json.sh <tag> <image.img.xz> <out.json>` (`SMARTFINCH_REPO` as for `package.sh`).

- **First boot** without keyboard, screen and SSH: Raspberry Pi OS expands the file system to the card and generates SSH host keys and machine-id. `smartfinch-firstboot.service` switches the Wi-Fi on as soon as NetworkManager is running and the Wi-Fi chip is present (`nmcli radio wifi on`, waits at most 60 s), runs the host tuning (swap, Wi-Fi power saving, watchdog) and then disables itself. The app creates the hotspot (F-02); wizard at `http://smartfinch-pi.local` or `http://10.42.0.1`; in the hotspot it usually opens by itself when connecting (captive portal). No internet is needed for this.
- **In the image:** app, sidecar with venv, model and labels, both services enabled; Wi-Fi country `DE` (`cfg80211.ieee80211_regdom=DE` in `cmdline.txt`) and NetworkManager's Wi-Fi switch on (`WirelessEnabled=true` in `/var/lib/NetworkManager/NetworkManager.state`), as `raspi-config` does when choosing the country. A country chosen in Imager replaces it. Raspberry Pi OS additionally blocks all radio chips at every boot (`options rfkill default_state=0` from `raspberrypi-sys-mods`) until the block has been lifted once. The first-boot service does that; systemd remembers the state for all further boots.
- **Hostname** `smartfinch-pi` instead of `raspberrypi` (`/etc/hostname`, line `127.0.1.1` in `/etc/hosts`), equal to the default device name of the config (`config.DefaultHostname`, a test checks that they match); `avahi-daemon` is enabled. So a new device is reachable at `http://smartfinch-pi.local` from the first boot, in the hotspot as well as via network cable or in the Wi-Fi from the Imager settings, and the wizard suggests the same name. A hostname set in Imager replaces it; the app then takes it over as the device name (see "Device name" below). `.local` needs mDNS on the client: Windows 10+, macOS, iOS and Linux with `nss-mdns` resolve it, Android depending on the manufacturer only from version 12 or 13; otherwise use the IP. In the hotspot the name is unique, because every hotspot is its own network with only one Pi; the hotspots themselves differ by their SSID (`Smartfinch-<4 hex characters>`, see "Device name" below). Only several new devices in the same LAN or Wi-Fi announce themselves as `smartfinch-pi.local`, `smartfinch-pi-2.local` etc. (Avahi's conflict resolution) until the wizard renames them; for that case, better set a separate hostname for each in Imager.
- **No hotspot after the first boot:** flash the same image with user and SSH in the Imager settings, but without Wi-Fi, and log in via network cable (Pi 4). Expected: `rfkill list wifi` → `Soft blocked: no`, `nmcli radio wifi` → `enabled`, `journalctl -b -u smartfinch-firstboot` → line `WLAN on: enabled`. If the Wi-Fi stays blocked, `sudo nmcli radio wifi on` switches it on by hand; the hotspot follows within about 30 s. If the Wi-Fi is on, `journalctl -b -u NetworkManager | grep -i hotspot` shows why the hotspot does not start; `no-secrets` or `wep-key0` means: the profile comes from a version before 2026-11-03; after the update, the app rewrites it at startup.
- **Not in the image:** SSH host keys, machine-id (as in the base image), config, DB, clips. The build aborts if `/var/lib/smartfinch` is not empty.
- **SSH** is off, there is no default user and no default password (as with Raspberry Pi OS). User, SSH and Wi-Fi can be preset in the Imager settings. The app binary can be updated through the UI (see "Update through the UI"); releases that change units, scripts or the sidecar still need the one-liner and thus SSH access.

Build the image yourself (Linux, root; needs util-linux, e2fsprogs, curl, xz and on x86 `qemu-user-static`; works without udev, so it also runs in a privileged container):

```sh
sh deploy/release/fetch-model.sh /tmp/birdnet-model
sh deploy/release/package.sh v0.0.0-dev /tmp/birdnet-model dist
sudo sh deploy/image/build-image.sh dist smartfinch.img
```

`build-image.sh` downloads the base image (checksum from `base-image.env`), grows it by 2 GB (`SMARTFINCH_IMAGE_GROW_MB`), installs via `install.sh` with `SMARTFINCH_IMAGE_BUILD=1` in a chroot environment, sets the Wi-Fi country (`SMARTFINCH_WIFI_COUNTRY`, default `DE`) and removes build and device state. `SMARTFINCH_BASE_IMAGE=/path.img.xz` uses an already downloaded base image. New base image: change URL and SHA-256 in `base-image.env` together (source in the comment there).

## Creating a release

A tag `v*` on `main` starts `.github/workflows/release.yml`:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

1. **package:** `go vet`, `go test`, fetch the model (`deploy/release/fetch-model.sh`), build the release files (`deploy/release/package.sh`).
2. **image:** build the SD image under qemu (`deploy/image/build-image.sh`), compress with xz, write the Imager repository file (`deploy/release/imager-json.sh`).
3. **publish:** `SHA256SUMS` over all files, GitHub release with the install command in the notes. Tags with a hyphen (`v0.2.0-rc1`) become pre-releases so that `releases/latest` stays on the last stable version.

If a release changes more than the app binary (units, scripts, Avahi/NetworkManager files, sidecar or model), add a line to its release notes saying that the install command is needed: the update through the UI does not install these parts, and `guide/updating.md` tells users to look for this line.

| Release file | Content |
|---|---|
| `install.sh` | Installer/updater, pinned to the version |
| `smartfinch-linux-arm64`, `smartfinch-linux-armv7` | App binary (`CGO_ENABLED=0`, `main.version` = tag, `main.releaseRepo` = repository from `SMARTFINCH_REPO`, where the update through the UI looks) |
| `smartfinch-deploy.tar.gz` | `install-smartfinch.sh`, `tune-host.sh`, `systemd/`, `avahi/`, `networkmanager/`, `birdnet/` (sidecar, unit, installer), `LICENSE`, `NOTICE`, `VERSION` |
| `birdnet-model-v2.4.tar.gz` | `audio-model-fp16.tflite`, `meta-model.tflite`, `labels/de.txt`, `labels/en_us.txt`, `NOTICE` |
| `smartfinch-<version>-arm64.img.xz` | SD image |
| `smartfinch-imager.json` | Raspberry Pi Imager repository file for this image (see "SD image") |
| `SHA256SUMS` | SHA-256 of all files above |

The BirdNET model is not in Git. `fetch-model.sh` downloads `BirdNET_v2.4_tflite_fp16.zip` from the Zenodo record (DOI 10.5281/zenodo.15050749) and checks the files taken over against `deploy/release/birdnet-model.sha256`; a changed file aborts the release. The attribution (`NOTICE`) is in the model archive and on the device under `/opt/smartfinch/birdnet/model/NOTICE`. For development, the same script fetches the model: `sh deploy/release/fetch-model.sh data/BirdNET_v2.4_tflite_fp16`.

## Update through the UI (F-39)

Settings → Device → "Software update". Not verified on hardware. The Pi asks GitHub only at the push of a button ("Check for updates") and only for stable releases (`releases/latest`); a repository without a stable release makes the UI report "No version has been released yet." The first stable release is `v0.1.0`.

1. **Service** (`smartfinch.service`, must not write to `/opt`): downloads `smartfinch-linux-<arch>` and `SHA256SUMS` of the offered tag to `SMARTFINCH_UPDATE_DIR` (`/var/lib/smartfinch/update`), checks SHA-256, writes `smartfinch.new` and `pending.json` and runs `systemctl start --no-block smartfinch-update.service`.
2. **Update unit** (`smartfinch-update.service`, oneshot, root, writes only `/opt/smartfinch` and `/var/lib/smartfinch`, without `[Install]`, so it never starts at boot): runs the installed binary as `smartfinch apply-update`. It deletes `pending.json` immediately (one attempt per download), copies with a repeated checksum to `/opt/smartfinch/smartfinch.new`, keeps the previous binary as `/opt/smartfinch/smartfinch.old`, renames the new one over `smartfinch` (atomically) and restarts `smartfinch.service`.
3. **Health check and rollback:** `http://127.0.0.1:8080/healthz` must report the new version within 90 s and again 15 s later. Otherwise the unit copies `smartfinch.old` back, runs `reset-failed` and restarts the service. Result in `/var/lib/smartfinch/update/status.json` (`installed`, `rolled_back`, `failed`); the UI shows it as "Last update".

Only the app binary is swapped. Units, `tune-host.sh`, Avahi/NetworkManager files, sidecar and model stay; a release that changes them still needs the one-liner (so a device from the image needs SSH). This also applies to `smartfinch-reset.service` (F-72): a device that was updated to a version with F-72 only through the UI does not have the unit, and the reset file has no effect there until the one-liner or a deploy has run once. **Devices installed before F-39** do not have the update unit and need the one-liner once (otherwise the UI reports that the update service could not be started; nothing is installed then). Port 8080 in the health check is fixed: `smartfinch.service` must listen on `:8080` (`SMARTFINCH_ADDR`).

**Releases from the old repository:** until December 2026 the project lived in `rajsei/smartfinch-pi`. `birdnet-team/smartfinch-pi` is a new repository without that Git history; the tags and releases `v0.1.0-rc1` to `rc3` stayed in the old one. These releases carry the old name in `main.releaseRepo` and `install.sh`, so the update through the UI on such a device never finds a release from the new repository. Update such a device once with the install command of a release from `birdnet-team/smartfinch-pi`; from then on it looks in the new repository.

```sh
systemctl cat smartfinch-update                   # unit present
journalctl -u smartfinch-update -n 30             # "update v… → v…: installed" or "… did not come up: …"
cat /var/lib/smartfinch/update/status.json        # {"state":"installed","from":…,"to":…}
ls -l /opt/smartfinch/smartfinch*                 # smartfinch and smartfinch.old
curl -s http://127.0.0.1:8080/healthz             # "version": new version
```

**Reproduce a rollback on the device:** slip in a binary that exits immediately as the download and start the unit by hand; afterwards the old version must be running and `status.json` must report `rolled_back`:

```sh
sudo sh -c 'd=/var/lib/smartfinch/update; mkdir -p $d && printf "#!/bin/sh\nexit 1\n" > $d/smartfinch.new &&
  s=$(sha256sum $d/smartfinch.new | cut -d" " -f1) &&
  printf "{\"version\":\"v9.9.9\",\"from\":\"test\",\"sha256\":\"%s\"}" "$s" > $d/pending.json'
sudo systemctl start smartfinch-update            # takes a good 90 s
cat /var/lib/smartfinch/update/status.json        # "state":"rolled_back"
```

Back to the previous version by hand: `sudo cp /opt/smartfinch/smartfinch.old /opt/smartfinch/smartfinch.tmp && sudo mv /opt/smartfinch/smartfinch.tmp /opt/smartfinch/smartfinch && sudo systemctl restart smartfinch`.

## Forgotten password: reset file (F-72)

Not verified on hardware. Anyone who no longer knows the settings password switches the protection off via the SD card:

1. Switch the Pi off, put the SD card into a PC. Open the boot partition (FAT, on Windows the only visible drive of the card, `bootfs`).
2. Create an empty file `smartfinch-reset` there. `smartfinch-reset.txt` also works (Windows often appends the extension invisibly).
3. Put the card back, start the Pi. Afterwards the protection is off, the old password deleted and the file removed; a new one is set in Settings → Security.

Flow: `smartfinch-reset.service` (oneshot, root, `Before=smartfinch.service`, `WantedBy=multi-user.target`) starts only if one of the files exists under `/boot/firmware` (Bookworm and newer) or `/boot` (`ConditionPathExists=|…`). It runs `smartfinch reset-protection`: this first deletes the file(s) and only then switches off `settings_password_enabled` in the config and empties the hash `web_password_hash`. If a file cannot be deleted, the protection stays unchanged (otherwise a new password would be deleted again at every boot). The unit writes only `/var/lib/smartfinch` and the boot partition (`ProtectSystem=strict`, `ReadWritePaths=`); the service itself must not write to `/boot`. The protection level and all other settings stay. Anyone who can pull the SD card has full access anyway (`privacy.md` P-6); the reset file is therefore no additional risk.

The unit is installed and enabled by `install-smartfinch.sh` (one-liner, image) and `deploy-pi.ps1`; without a file it does nothing.

```sh
systemctl is-enabled smartfinch-reset             # enabled
journalctl -u smartfinch-reset -b                 # "reset file [...] found and removed: settings protection switched off, password deleted"
ls /boot/firmware/smartfinch-reset* 2>/dev/null   # nothing left
curl -s http://127.0.0.1:8080/api/auth/status     # "authRequired":false
```

Reproduce without the card: `sudo touch /boot/firmware/smartfinch-reset && sudo reboot`.

## Build (Pi Zero 2 W, arm64)

CGO is disabled, so the Go cross-compiler is enough – no Docker needed:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags="-s -w -X main.version=$(git describe --always --dirty)" -o app-arm64 .
```

`main.version` appears in the settings (system status); without `-X` it shows `dev`. Alternatively Docker-based: `make build-arm64` (or `build-armv7` for 32 bit), sets the version itself.

## Deploy from the development machine

```sh
make deploy-pi                       # build → upload → install → restart → verification
make deploy-pi PI_HOST=raspberrypi.local PI_USER=admin
```

Windows without make:

```powershell
# All parameters optional (defaults: -PiHost raspberrypi.local, -PiUser admin):
powershell -ExecutionPolicy Bypass -File .\deploy\deploy-pi.ps1
# With your own values (do NOT type the square brackets):
powershell -ExecutionPolicy Bypass -File .\deploy\deploy-pi.ps1 -PiHost my-pi.local -PiUser admin
```

The target does: arm64 build (Docker) → upload to `/tmp/smartfinch.new` → install to `/opt/smartfinch/smartfinch` → unit files `deploy/systemd/smartfinch.service`, `smartfinch-update.service` (F-39, not enabled) and `smartfinch-reset.service` (F-72, enabled) to `/etc/systemd/system/` + create `/var/lib/smartfinch` → host tuning (`deploy/tune-host.sh`, see "Host tuning") → Avahi service and captive portal DNS (see "Reachability") → sidecar script `deploy/birdnet/birdnet_server.py` to `/opt/smartfinch/birdnet/` and restart `birdnet-server.service`, only if the sidecar is installed and the script has changed (before the app restart, so that spectrograms of an older render style are rendered right away by the new sidecar) → enable `smartfinch.service` and `smartfinch-reset.service`, restart `smartfinch.service` → verify that the running process really uses `/opt/smartfinch/smartfinch`.

The unit file is overwritten on every deploy (the repo is the source), so the deploy also works on a fresh Pi. Local changes to the unit on the Pi are lost in the process – they belong in the repo. The first installation of the BirdNET sidecar (venv, model, unit) is still a separate, one-time step (see below); afterwards every deploy keeps its script up to date. `deploy-pi.ps1` uploads the script with its own `scp` (it is too large for the Base64 install script), so with password login there is one more prompt. The install and verify steps run `ssh -t` (a terminal on the Pi), so a deploy user whose `sudo` needs a password gets asked for it once per step; a user with `NOPASSWD` (the default first user of Raspberry Pi OS) is not asked.

Manually (fallback):

```sh
scp app-arm64 deploy/systemd/smartfinch.service deploy/systemd/smartfinch-update.service deploy/systemd/smartfinch-reset.service admin@raspberrypi.local:/tmp/
ssh admin@raspberrypi.local 'sudo install -m 0755 /tmp/app-arm64 /opt/smartfinch/smartfinch && \
  sudo install -m 0644 /tmp/smartfinch.service /etc/systemd/system/smartfinch.service && \
  sudo install -m 0644 /tmp/smartfinch-update.service /etc/systemd/system/smartfinch-update.service && \
  sudo install -m 0644 /tmp/smartfinch-reset.service /etc/systemd/system/smartfinch-reset.service && \
  sudo systemctl daemon-reload && sudo systemctl enable smartfinch-reset && sudo systemctl restart smartfinch'
```

**Important:** do not install to `/usr/local/bin/smartfinch` if the service points to `/opt/smartfinch/smartfinch`. Check with `sudo systemctl cat smartfinch.service`.

Or via the install script: `sudo ./deploy/install-smartfinch.sh ./app-arm64`

## Installing the BirdNET sidecar (once per device)

Needs the model in `data/BirdNET_v2.4_tflite_fp16` (not in Git; fetch it with `sh deploy/release/fetch-model.sh data/BirdNET_v2.4_tflite_fp16`). The one-liner installs the sidecar as well. Without the sidecar, the app reports `birdnet sidecar request failed ... connection refused`.

The model folder includes `meta-model.tflite` (range model for the species filter by location and season, F-32). In addition, the Windows script uploads `labels/de.txt` and `labels/en_us.txt`: from these, the app reads the German and English species names (F-31, `SMARTFINCH_SPECIES_LABELS_DIR=/opt/smartfinch/birdnet/model/labels` in `smartfinch.service`). If a file is missing, the app shows the stored names in that language and the settings point this out. Both installation paths upload it as well; if it is missing, the sidecar still runs and the app stores all species (Settings → Location shows "Species filter unavailable"). **Devices with a sidecar from before 2026-10-22** need a reinstallation of the sidecar (same command), otherwise the `/species` endpoint is missing; the app deploy alone is not enough for that. **Devices with a sidecar from before 2026-10-23** only have `de.txt`; for English species names, reinstall the sidecar or just add the file (the app finds it within a minute, without a restart):

```sh
scp data/BirdNET_v2.4_tflite_fp16/labels/en_us.txt admin@raspberrypi.local:/tmp/
ssh admin@raspberrypi.local 'sudo install -m 0644 /tmp/en_us.txt /opt/smartfinch/birdnet/model/labels/en_us.txt && rm /tmp/en_us.txt'
```

Windows (upload + installation, two SSH connections):

```powershell
powershell -ExecutionPolicy Bypass -File .\deploy\install-birdnet-pi.ps1 -PiHost raspberrypi.local -PiUser admin
```

Manually:

```sh
ssh admin@raspberrypi.local 'mkdir -p /tmp/birdnet-model/labels /tmp/birdnet-deploy'
scp data/BirdNET_v2.4_tflite_fp16/audio-model-fp16.tflite data/BirdNET_v2.4_tflite_fp16/meta-model.tflite admin@raspberrypi.local:/tmp/birdnet-model/
scp data/BirdNET_v2.4_tflite_fp16/labels/de.txt data/BirdNET_v2.4_tflite_fp16/labels/en_us.txt admin@raspberrypi.local:/tmp/birdnet-model/labels/
scp deploy/birdnet/birdnet_server.py deploy/birdnet/birdnet-server.service deploy/birdnet/install-birdnet.sh deploy/tune-host.sh admin@raspberrypi.local:/tmp/birdnet-deploy/
ssh admin@raspberrypi.local 'sudo sh /tmp/birdnet-deploy/install-birdnet.sh /tmp/birdnet-model'
```

The script sets up `/opt/smartfinch/birdnet/` incl. venv and `birdnet-server.service`. TFLite runtime depending on the Pi's Python version:

- Python ≤ 3.11 (Raspberry Pi OS Bookworm): `numpy<2` + `tflite-runtime` (wheels for aarch64 and armv7l).
- Python ≥ 3.12 (Raspberry Pi OS Trixie: 3.13): `numpy` + `ai-edge-litert==2.2.0` – `tflite-runtime` has no wheels for it. `ai-edge-litert` has aarch64 wheels only, so 32-bit Trixie (`armhf`) has no TFLite runtime; the script stops there before it installs anything. Needs noticeably more RAM than `tflite-runtime`; after the installation check `systemctl status birdnet-server` (line `Memory: … (max: 280M)`) and raise `MemoryMax` in the unit on OOM kills.

## Host tuning: swap, Wi-Fi power saving, Wi-Fi watchdog

`deploy/tune-host.sh` adjusts the host system. `make deploy-pi`, `deploy-pi.ps1` and `install-smartfinch.sh` call it on every deploy, `install-birdnet.sh` before the `pip install`, `install.sh` once before both installers, and the SD image at first boot. `install-smartfinch.sh` puts it on the device as `/opt/smartfinch/tune-host.sh`. The script is idempotent and aborts neither deploy nor installation; it only warns.

- **Swap:** with less than 1500 MB RAM (Zero 2 W, Pi 3) it creates `/var/swap.smartfinch` with 1024 MB, enables the file and adds it to `/etc/fstab`. Existing swap (dphys-swapfile on Bookworm, rpi-swap/zram on Trixie) stays. The file is only created if at least 512 MB remain free afterwards.
- **Wi-Fi power saving off:** a udev rule `/etc/udev/rules.d/70-smartfinch-wifi-powersave.rules` sets `power_save off` for every `wlan*` interface, at boot and on reconnecting. In addition, a NetworkManager drop-in `/etc/NetworkManager/conf.d/99-smartfinch-wifi-powersave.conf` (`wifi.powersave = 2`). The value applies immediately, without a restart.
- **Wi-Fi watchdog:** some pairs of Wi-Fi chip and router (observed e.g. with a Telekom Speedport) stop delivering broadcasts and multicasts after a while, while unicast keeps working. With these routers, the outage starts right after the hourly change of the group key, on 2.4 and 5 GHz. The router shows the Pi as connected, but ARP and mDNS stay unanswered: the web UI and SSH are unreachable from the LAN until a reboot. Usually a reassociation with the router fixes this without a reboot, but not always. `smartfinch-wifi-watchdog.service` (script `/usr/local/sbin/smartfinch-wifi-watchdog`) therefore reads the interface's multicast counter every minute and reassociates (`wpa_cli reassociate`, otherwise `nmcli connection up`) when the counter has stood still for 5 min. After a change of the group key, 2 min are enough: every minute, the watchdog reads the new lines of wpa_supplicant from the journal (`journalctl -t wpa_supplicant` with a cursor in `/run/smartfinch-wifi-watchdog.cursor`, a few milliseconds) and looks for `<iface>: WPA: Group rekeying completed`. If no multicast arrives twice in a row after this check, it reassociates. Without this rule, every key change cost 5 min, and when the reassociation landed on the other band shortly before its key change, 11 min per hour. Without the journal or without these lines, only the 5-min rule applies. A network in which by chance no multicast arrives for 2 min after a key change costs an unnecessary reassociation (a few seconds). If the counter then stands still for another 5 min (also if the reassociation failed), it reloads the Wi-Fi driver: `modprobe -r` with the modules holding it (e.g. `brcmfmac_wcc`), then load again; this restarts the chip's firmware. Without a loadable driver module, it instead takes the interface down and up again (`ip link`). NetworkManager reconnects by itself afterwards; in addition, the watchdog triggers `nmcli connection up`. If that does not help, it repeats the reload with doubling intervals (10, 20, 40, 60 min, then hourly) until multicast arrives again. It is armed from the start, because every deploy restarts it and a restart can fall in the middle of an outage. After a reassociation it is armed again only once multicast arrives again; a network entirely without multicast thus costs one reassociation per start and afterwards at most one driver reload (briefly without Wi-Fi) per hour. A connection drop restarts the count, except while it is fixing an outage (its own reload disconnects); in hotspot mode it does nothing. Every action is in the journal and as a line in `/var/lib/smartfinch/wifi-watchdog.log` (at most 200 lines); the app shows them under Settings → Device → Notices (F-83). The rules are checked by `internal/system/wifi_watchdog_test.go`, which runs the script with faked commands.
- **Why own files instead of `sed`:** the old BirdNET-Pi recipe (`sed` on `/etc/dphys-swapfile`, a line in `/etc/rc.local`) failed silently as soon as these files changed. Bookworm has no `rc.local`, Trixie no dphys-swapfile any more.
- **Switch off/adjust** via environment variable, e.g. `sudo SMARTFINCH_SWAP_MB=0 sh /opt/smartfinch/tune-host.sh` (in the repo `deploy/tune-host.sh`): `SMARTFINCH_SWAP_MB` (size, `0` = no swap), `SMARTFINCH_SWAP_MAX_RAM_MB` (RAM limit), `SMARTFINCH_WIFI_POWERSAVE_OFF=0` (leave the Wi-Fi unchanged), `SMARTFINCH_WIFI_WATCHDOG=0` (no watchdog; an installed one is removed), `SMARTFINCH_WIFI_WATCHDOG_STALL_MIN` (minutes without multicast, default 5, at least 3), `SMARTFINCH_WIFI_IFACE` (monitored interface, default `wlan0`). `SMARTFINCH_WIFI_WATCHDOG_EVENTS` (event file, default `/var/lib/smartfinch/wifi-watchdog.log`) is read by the watchdog script, and the Smartfinch service reads it for the notices; in safe mode, the app shows notices only with this variable.
- **Device notices (F-83):** besides the watchdog file, the app creates `notices.json` (≤ 200 notices) and the run marker `running` next to the config (`/var/lib/smartfinch`). It reads undervoltage from `/sys/devices/platform/*/*firmware/get_throttled`, without this file via `vcgencmd get_throttled`. To check on the Pi: `sudo kill -9 $(pidof smartfinch)` produces "app crashed" after the restart by systemd, pulling the plug produces "not shut down properly".
- **Check:** `swapon --show` (line `/var/swap.smartfinch`), `iw dev wlan0 get power_save` (`Power save: off`), `systemctl status smartfinch-wifi-watchdog` (active), `journalctl -u smartfinch-wifi-watchdog` (lines `reassociating` and `resumed`; after a key change `after a group rekey - reassociating`, matching in time `Group rekeying completed` in `journalctl -t wpa_supplicant`).
- **Undo:** `sudo swapoff /var/swap.smartfinch && sudo rm /var/swap.smartfinch`, delete the line from `/etc/fstab`, remove the two rule files; watchdog with `sudo SMARTFINCH_WIFI_WATCHDOG=0 sh /opt/smartfinch/tune-host.sh`.

### Troubleshooting: Pi not reachable in Wi-Fi

- **The router shows the Pi as connected, `ping` and `<name>.local` fail:** test with a static ARP entry on the computer (Windows, admin PowerShell: `netsh interface ipv4 add neighbors "Ethernet" <IP> <MAC> store=active`; Linux: `sudo arp -s <IP> <MAC>`). If the Pi then answers, system and services are running and only broadcast reception has failed (see Wi-Fi watchdog). On the Pi, `sudo wpa_cli -i wlan0 reassociate` reassociates immediately. Delete the entry afterwards (`netsh interface ipv4 delete neighbors "Ethernet" <IP>`), otherwise it masks the fault.
- **The phone sees `Smartfinch-a1b2` (devices set up earlier: `Smartfinch-Pi-Hotspot`):** the Pi is in the emergency hotspot (F-02), reachable through this Wi-Fi at `http://10.42.0.1`; when connecting, the phone usually opens the app by itself (captive portal). NetworkManager never starts the hotspot itself (profile `autoconnect=false`); the app's hotspot supervisor starts it when `wlan0` stays without a connection. When a stored Wi-Fi is in range again, the Pi switches back by itself: every 5 min (`SMARTFINCH_HOTSPOT_RETURN_MIN`) it scans through NetworkManager (`nmcli device wifi list --rescan auto`, works with the hotspot up) and joins a stored Wi-Fi it sees, after failures up to 60 min apart. Hidden networks, and all of them after a failed scan, are joined without a scan, only while no device is connected to the hotspot (`iw dev wlan0 station dump` empty). Saving a Wi-Fi after the setup, and completing the setup, makes it try within about 10 s. If it stays in the hotspot: `journalctl -u smartfinch | grep -i -E "hotspot|WLAN"` shows the tries (`saved WLAN … in range … switching`, `trying saved WLAN … without a scan`), failures (`joining WLAN … failed: …` with the nmcli message, e.g. `Secrets were required` for a wrong password) and `hotspot restored`; a stored Wi-Fi that never appears is not in the scan (`nmcli -f SSID,CHAN,SIGNAL,SECURITY device wifi list`). `nmcli -f NAME,AUTOCONNECT,AUTOCONNECT-PRIORITY,DEVICE connection show` shows the profiles; Wi-Fi networks with a priority not above that of the hotspot (hotspot priority above 0) do not trigger a switch. The Pi Zero 2 W only uses 2.4 GHz, and profiles saved by the app use WPA2-PSK (`wifi-sec.key-mgmt wpa-psk`), so a WPA3-only network fails. Up to `v0.1.0` the Pi could stay in the hotspot with a stored Wi-Fi in range (fixed in `v0.1.1`). Such a device has no internet for the update through the UI; with SSH through the hotspot (`ssh <user>@10.42.0.1`), `sudo nmcli connection up id "<profile>"` brings it into the Wi-Fi (the SSH session drops), after which the update through the UI installs the fix. Without SSH, flash the SD image of `v0.1.1` or newer.
- **Logs of an earlier boot:** if `journalctl --list-boots` only shows the current boot, the journal is volatile. Make it persistent with `sudo mkdir -p /var/log/journal && sudo systemctl restart systemd-journald`.

## Runtime environment

- `smartfinch.service` runs with `SMARTFINCH_SYSTEM_MODE=real` (onboarding needs NetworkManager profiles and the OS hostname). Required tools on the Pi: `nmcli`, `iwgetid`, `iw` (hotspot clients, power saving), `hostnamectl`, `arecord`; for the `.local` address `avahi-daemon` (preinstalled on Raspberry Pi OS), for the web name `avahi-publish` (`avahi-utils`; if it is missing, the UI reports "not available").
- File system hardening: `ProtectSystem=strict` makes the file system read-only for the service (also `/usr`, `/opt` with its own binary, `/boot`). Only `/var/lib/smartfinch` (config, DB, clips), `/run/smartfinch` (captures), the private `/tmp` and `/etc` stay writable; plus the API file systems such as `/sys`, through which "Identify device" makes the green LED blink (F-74, `/sys/class/leds/ACT`). If `ProtectKernelTunables=` is added, `/sys` becomes read-only and the button reports an error. `/etc` entirely, because the hostname change replaces `/etc/hosts` through a temp file in `/etc` and taking over the time calls `fake-hwclock save` (`/etc/fake-hwclock.data`). `/var/lib/smartfinch` must exist before the start, otherwise systemd aborts with `226/NAMESPACE`; all deploy paths create it. That is why the binary in `/opt/smartfinch` is not swapped by the service but by `smartfinch-update.service` (see "Update through the UI").
- Keeping audio recordings: only the `retain_audio` setting counts. The unit no longer sets `SMARTFINCH_AUDIO_RETAIN`; config migration v10 → v11 takes over the previously forced value (`true`) into the config once.
- Device name: on wizard completion and on renaming in the settings, the service sets the OS hostname (`hostnamectl set-hostname`), adjusts the line `127.0.1.1` in `/etc/hosts` and restarts `avahi-daemon`. Afterwards, the device is reachable at `http://<name>.local`; the old `.local` address no longer (IP access stays).
- New device: as long as setup is not completed, the service checks two defaults at every start (`config.SeedNewDevice`, before the hotspot bootstrap; log line `new device: …`). The hotspot SSID `Smartfinch-Pi-Hotspot` becomes `Smartfinch-<last 4 hex characters of the serial number>` (from `/sys/firmware/devicetree/base/serial-number`; safe mode simulates `Smartfinch-0000`), so that several new devices in a room can be told apart in the Wi-Fi list. The device name `smartfinch-pi` takes over an OS hostname that is not a default (`raspberrypi`, `localhost`), i.e. the one set in Imager; so the wizard does not rename the device again. Values changed in the wizard (SSID, device name, an applied hotspot) and devices that are set up stay untouched. The SSID does not show which case has which SSID: switch new devices on one after the other and name each one right away in the wizard.
- Sidecar at Nice=10 and MemoryMax=280M. It loads the range model (~30 MB) only for species list requests and releases it again after 60 s without a request.
- General environment variables (default in the code → value in `smartfinch.service`): `SMARTFINCH_ADDR` (alias `_HTTP_ADDR`, comma-separated list, `:8080` → `:80,:8080`), `SMARTFINCH_CONFIG` (alias `_CONFIG_PATH`, `data/smartfinch-config.json` → `/var/lib/smartfinch/config.json`), `SMARTFINCH_SYSTEM_MODE` (safe mode → `real`), `SMARTFINCH_WIFI_IFACE` (Wi-Fi interface, `wlan0` → not set), `SMARTFINCH_HOTSPOT_RETURN_MIN` (minutes between the tries to leave an active hotspot for a stored Wi-Fi, `5` → not set; `0` = only after saving a Wi-Fi or completing the setup; the hotspot still starts when no Wi-Fi is connected), `SMARTFINCH_UPDATE_DIR` (staging of the update through the UI, `data/update` → `/var/lib/smartfinch/update`, the same value in `smartfinch-update.service`). Host-wide variables of `tune-host.sh`: see above. Environment variables of the pipeline: `birdnet-pipeline.md`.

### Reachability: port 80, web name, captive portal (F-02, F-55)

- **Port 80 and 8080:** the unit sets `SMARTFINCH_ADDR=:80,:8080`; the service runs as root and may open port 80. Displayed addresses and QR codes do without a port (`http://<name>.local`); 8080 stays for old links. A port that cannot be opened appears as `warning: cannot listen on …` in the journal; the app keeps running on the others.
- **Avahi service:** `/etc/avahi/services/smartfinch-http.service` announces `_http._tcp` on port 80; `avahi-daemon` loads new files by itself.
- **Web name:** the service starts `avahi-publish --address --no-reverse <webname>.local <IP>` as a child process (visible with `ps -ef | grep avahi-publish`) and restarts it on an IP change and after a restart of `avahi-daemon`. If another device holds the name, the service stops it and reports "conflict" (journal: `web name …`) instead of falling back to `name-2.local`.
- **Captive portal:** `/etc/NetworkManager/dnsmasq-shared.d/smartfinch-captive.conf` (`address=/#/10.42.0.1`) applies only to the hotspot's dnsmasq and takes effect from the next hotspot start; the hotspot profile fixes the address `10.42.0.1/24`. Only what arrives via `10.42.0.1` is redirected. Consequence: hotspot clients have no internet, even if the Pi is online via LAN cable. After "Unlock the normal browser" in the sign-in window, the Pi reports "online" to this phone; then the normal browser also opens `http://10.42.0.1`. Check from a laptop in the hotspot: before "Unlock the normal browser", `curl.exe -i http://captive.apple.com/hotspot-detect.html` returns `302`; after "Unlock the normal browser" in the browser of the same laptop, `200` with `Success`. Android may afterwards ask about "limited connectivity": choose "Yes".
- **Wi-Fi with client isolation** (common in guest and organization networks): phones reach the Pi there neither via `.local` nor via IP. Then only the hotspot remains: do not store that Wi-Fi on the Pi, so that it stays in the hotspot, and connect phones with the Wi-Fi QR code (Settings → Network → "QR codes for connecting").

## Verification after deploy

```sh
systemctl status birdnet-server smartfinch        # both active (running)
curl http://127.0.0.1:7667/healthz                # {"ok": true, ..., "labels": 6522, "rangeModel": true}
curl http://raspberrypi.local/api/birdnet/health   # ready:true, runnerConfigured:true, microphoneReady:true
curl http://raspberrypi.local/api/birdnet/status   # processedWindows rises; lastError empty
# With a settings password, both return only the rough state without sign-in ("restricted":true, F-72);
# the same applies from the Pi itself. Details then in the settings after signing in.
systemctl is-enabled smartfinch-reset             # enabled (F-72)
sudo ss -ltnp | grep smartfinch                   # listens on *:80 and *:8080
journalctl -u birdnet-server -n 20                # "analyzed ... N windows in X.Xs"
journalctl -u smartfinch -n 20
hostnamectl --static; grep 127.0.1.1 /etc/hosts   # both show the device name given in the wizard
avahi-resolve -n "$(hostname).local"              # resolves (package avahi-utils)
avahi-resolve -n amsel.local                      # web name, if set: same IP
avahi-browse -rt _http._tcp                       # "Smartfinch Pi <hostname>", port 80
cat /etc/NetworkManager/dnsmasq-shared.d/smartfinch-captive.conf   # address=/#/10.42.0.1
```

In the hotspot, from a connected computer: `nslookup example.com 10.42.0.1` returns `10.42.0.1`; `curl -i http://captive.apple.com/hotspot-detect.html` answers `302` with `Location: http://10.42.0.1/`. In Wi-Fi, the same path on the Pi (`curl -i http://<name>.local/hotspot-detect.html`) returns `Success` after setup.

Microphone: `arecord -l` must list the USB device; `/api/audio/status` must report `hasMicrophone:true`. With `lastCaptureRms` ~0.0003 the recording level is muted:

```sh
amixer -c 0 sset Mic 16 && sudo alsactl store
```

## Local development (Docker, amd64)

```sh
docker run -d --name smartfinch-test -p 8080:8080 -v "${PWD}:/src" -w /src \
  -e SMARTFINCH_CONFIG=/src/data/smartfinch-config.json golang:1.25 go run .
```

`data/smartfinch-config.json` is runtime state and not versioned. If the file is missing, the app starts with defaults and creates it on the first save.

Without `SMARTFINCH_SYSTEM_MODE=real`, the app runs in safe mode (OS actions simulated) – no Pi needed. Tests: `go test ./...`.

## Testing

In the repo root directory:

```bash
gofmt -l .      # no output = formatted (otherwise CI fails)
go vet ./...
go test ./...
go build ./...
```
