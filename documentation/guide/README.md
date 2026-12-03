# Smartfinch Pi – Guide

For the person who sets up and looks after a Smartfinch station: for example a family, a club, an educator or the IT contact of an organization. No programming knowledge is needed. Developers and operators find the technical reference in [`../deployment.md`](../deployment.md).

Smartfinch Pi turns a Raspberry Pi with a USB microphone into a bird station. It records outdoors, recognizes bird species with the BirdNET model and shows the results in a web page that every phone, tablet or laptop in the same Wi-Fi can open. Everything runs on the Pi itself, without a cloud and without accounts.

## Contents

| Page | What it covers |
|---|---|
| [Hardware](hardware.md) | Which Pi, power supply, SD card, microphone, enclosure, where to put the microphone |
| [Installation](installation.md) | SD image or install command, flashing with Raspberry Pi Imager |
| [First start](first-start.md) | Hotspot, setup wizard, what to do when the address does not open |
| [Using the station](using.md) | The pages, confidence, presets, species lists, password protection, microphone test |
| [Updating](updating.md) | Update through the settings or with the install command |
| [Troubleshooting and FAQ](troubleshooting.md) | Not reachable, no or wrong detections, under-voltage, client isolation in shared Wi-Fi, forgotten password, wiping a device |
| [Privacy notice](privacy-notice.md) | What the station records and stores, and what not |

## Project status and limits

Read this before you use Smartfinch with a group.

- **Early version.** v0.1.0 (December 2026) is the first stable release. Expect bugs, and expect that some later versions need the install command, or on a station without SSH a new installation ([Updating](updating.md#when-the-install-command-is-needed)).
- **Not yet checked on real devices:** whether the SD image starts its hotspot on every Pi model, whether phones open the setup wizard by themselves when they join the hotspot, the update through the settings, and the reset file for a forgotten password. These features are built and tested in software, but nobody has confirmed them end to end on hardware yet. Please report what you observe (Settings → Feedback).
- **Not finished yet:** the protection levels (Settings → Security) and the presets (Settings → General). They work, but may change in a later version; the settings mark them with "Not finished yet". Feedback on them is welcome (Settings → Feedback).
- **No data export yet.** Detections can be viewed, filtered and listened to on the station, but not downloaded as a file. Wiping or reflashing the SD card loses them.
- **No commercial use.** The code is licensed under the MIT License, but the BirdNET model is licensed under CC BY-NC-SA 4.0 (non-commercial). A station with BirdNET must not be operated commercially. Details: [`NOTICE`](../../NOTICE).
- **No encrypted connection.** The web page uses `http://`, not `https://`. In the same network, the settings password and the sign-in can be read by someone who records the traffic. Use a password that you use nowhere else.
- **BirdNET makes mistakes.** A detection is a well-founded guess, not proof. Listen to the recording before you rely on it; see [Confidence](using.md#confidence-how-sure-birdnet-is).
- **Not every second is analyzed.** By default the station records 15 seconds, then pauses 5 seconds.

## Getting help

Problems and ideas: open an issue on GitHub from Settings → Feedback ("Open an issue on GitHub ↗"). Copy the report from the same tab into the issue; it contains no device names, addresses, Wi-Fi names or exact location. Issues are public: do not post names of people or passwords. Security vulnerabilities go privately, as described in [`SECURITY.md`](../../SECURITY.md).
