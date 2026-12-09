# Installation

[← Guide](README.md)

There are two ways to install Smartfinch. Both end in the same setup wizard ([First start](first-start.md)).

## Which way?

| | SD image | Install command |
|---|---|---|
| You need | A computer with an SD card reader and Raspberry Pi Imager 2 | A Pi with Raspberry Pi OS (Bookworm or newer), SSH access and internet |
| Terminal | Not needed | One command |
| Internet on site | Not needed | Needed during the installation |
| Pi models | Zero 2 W, 3, 4, 5 (64-bit only) | Zero 2 W, 3, 4, 5 (64-bit system; 32-bit only with Bookworm) |
| Later updates | App updates through the settings; some updates need SSH (see [Updating](updating.md)) | App updates through the settings, everything else with the same command |
| Good for | Most people; preparing several stations | People who use SSH anyway; a Pi that already runs Raspberry Pi OS |

**Recommendation:** use the SD image. If you or someone who helps you can use SSH, switch SSH on while flashing (step 4 below). Then the station can also receive updates that the settings cannot install.

Both ways install from the project's release page: <https://github.com/birdnet-team/smartfinch-pi/releases>. The Smartfinch list in Imager and the install command take the release marked "Latest" by themselves. Versions with a hyphen, such as `v0.2.0-rc1`, are pre-releases for testing (see [status](README.md#project-status-and-limits)).

## Way 1: SD image

1. **Install Raspberry Pi Imager** (version 2 or newer) from <https://www.raspberrypi.com/software/> and start it.
2. **Add the Smartfinch list.** Select "App Options" at the bottom left, then "Edit" next to "Content Repository". Choose "Use custom URL", enter

   ```
   https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/smartfinch-imager.json
   ```

   and select "Apply & Restart". Imager now lists Smartfinch instead of Raspberry Pi OS. This address always leads to the newest release. For a pre-release, replace `latest/download` with `download/<version>`, for example `download/v0.2.0-rc1`. If Imager cannot load the list, the release has no list yet (releases up to `v0.1.1`); then flash as described under "Without the Smartfinch list" below.
3. **Choose device, system and card.**
   - Device: your Pi model.
   - Operating system: "Smartfinch Pi" with its version. Imager downloads the image itself and checks it.
   - Storage: the SD card. Everything on the card is deleted.
4. **Customise (optional).** After the storage choice, Imager offers to customise the system. Everything here is optional; the station also works without it.

   | Setting | Recommendation |
   |---|---|
   | Hostname | Leave it as it is: the station is then called `smartfinch-pi` and gets its final name in the wizard. When you prepare several stations for the same network, give each one its own name here, for example `robin` or `room-12`. |
   | Localisation | Choose your country and time zone. The image is preset to the Wi-Fi rules of Germany (`DE`); in the USA choose `US`. The time zone cannot be changed in the Smartfinch settings later. |
   | User and password | Only needed for SSH. Choose a strong password. |
   | SSH | Switch it on if someone should be able to log in for maintenance and updates. Without SSH, some updates require reflashing the card ([Updating](updating.md)). |
   | Wi-Fi | Optional. Without it, the station opens its own hotspot at the first start; you can add your Wi-Fi in the wizard. |

5. **Write** the card, put it into the Pi, connect the microphone and plug in the power.

The first start takes a few minutes: the Pi expands the file system and prepares the system. Then the hotspot `Smartfinch-xxxx` appears. Continue with [First start](first-start.md).

To flash Raspberry Pi OS again later, set "Content Repository" in "App Options" back to the official list.

**Without the Smartfinch list:** download `smartfinch-<version>-arm64.img.xz` from the release page (under "Assets") and choose "Use custom" at the end of the system list in step 3. Imager then skips the customisation in step 4: no SSH, no user and no Wi-Fi from Imager. Optional: download `SHA256SUMS` as well and check the image with `sha256sum -c SHA256SUMS --ignore-missing`.

## Way 2: install command

You need a Pi with Raspberry Pi OS (Lite is enough), internet on the Pi and an SSH connection to it. Raspberry Pi Imager sets up user, SSH and Wi-Fi for a fresh Raspberry Pi OS in the customisation step.

- **64-bit Raspberry Pi OS, Bookworm or newer:** recommended; the SD image uses it too.
- **32-bit Raspberry Pi OS:** only the older Bookworm version ("Legacy" in Imager). On the current 32-bit version (Trixie), BirdNET cannot be installed; the command stops right at the start with "32-bit Raspberry Pi OS with Python 3.13 … is not supported" and changes nothing. Flash the 64-bit version instead.

1. Log in: `ssh <user>@<hostname>.local`, for example `ssh admin@raspberrypi.local`.
2. Run the install command. It installs the newest stable release:

   ```sh
   curl -fsSL https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/install.sh | sudo sh
   ```

   For a specific version, for example a pre-release, use the command from the notes of that release instead; it names the version, for example:

   ```sh
   curl -fsSL https://github.com/birdnet-team/smartfinch-pi/releases/download/v0.1.0/install.sh | sudo sh
   ```

3. Wait. The command installs the missing system packages, the Smartfinch app and the BirdNET service with its model. On a Pi Zero 2 W this takes a while; the BirdNET part alone needs several minutes.
4. At the end, the command prints the address of the station, for example `http://raspberrypi.local`. Open it in a browser in the same network; the setup wizard appears. Continue with [The setup wizard](first-start.md#the-setup-wizard).

The command checks every downloaded file against the checksums of the release and stops if one does not match. If you do not want to pipe a download into `sudo sh`: download `install.sh` and `SHA256SUMS` from the release page, check them with `sha256sum -c SHA256SUMS --ignore-missing`, then run `sudo sh install.sh`.

After the installation, the Pi opens its own hotspot `Smartfinch-xxxx` whenever no saved Wi-Fi is in range. This is intended: it keeps the station reachable.
