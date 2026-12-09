# Smartfinch Pi - Offline bird station with BirdNET

<p align="center">
  <img src="internal/web/static/icons/app-icon.svg" alt="Smartfinch Pi" width="250">
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/birdnet-team/smartfinch-pi/releases/latest"><img src="https://img.shields.io/github/v/release/birdnet-team/smartfinch-pi?label=version" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/platform-Raspberry%20Pi-c51a4a.svg" alt="Platform: Raspberry Pi">
  <img src="https://img.shields.io/badge/Go-%3E%3D1.25-00add8.svg" alt="Go >=1.25">
  <img src="https://img.shields.io/badge/model-BirdNET%20v2.4-2e7d32.svg" alt="Model: BirdNET v2.4">
</p>

Offline bird station: a Raspberry Pi with a USB microphone records outdoors, recognizes bird species with BirdNET and shows them in a web page that every phone, tablet or laptop in the same Wi-Fi can open. Everything runs on the Pi, without a cloud and without accounts. It is meant for anyone, at home, in a club or in educational settings.

<p align="center">
  <a href="https://github.com/birdnet-team/smartfinch-pi/releases/latest"><b>Download SD image</b></a>&nbsp;·&nbsp;
  <a href="documentation/guide/installation.md"><b>Installation</b></a>&nbsp;·&nbsp;
  <a href="documentation/guide/README.md"><b>Guide</b></a>&nbsp;·&nbsp;
  <a href="https://github.com/birdnet-team/smartfinch-pi/releases"><b>All releases</b></a>
</p>

**Found a problem or have an idea? [Report a problem](https://github.com/birdnet-team/smartfinch-pi/issues/new?template=problem-report.yml), [open an issue](https://github.com/birdnet-team/smartfinch-pi/issues/new) or read [CONTRIBUTING.md](CONTRIBUTING.md).**

---

## Features

- Bird detection with BirdNET v2.4, filtered by location and season, with 3-second recordings and spectrograms.
- Overview of the day, full history with filters, species pages and statistics.
- Setup wizard over the station's own Wi-Fi hotspot; no keyboard, screen or terminal needed.
- Presets that decide what the station shows (full view, research yourself, projector), species lists, weather entry.
- Optional settings password with protection levels.
- German and US English.
- Updates through the settings.

## Hardware

Raspberry Pi Zero 2 W as the minimum; Pi 4 or 5 when many people connect at the same time. A USB microphone, a matching power supply and a microSD card with 16 GB or more. Details: [guide/hardware.md](documentation/guide/hardware.md).

## Status

Early stage: stable releases exist since v0.1.0 (December 2026), but several features are not yet verified on real devices, and detections cannot be exported yet. Details: [project status and limits](documentation/guide/README.md#project-status-and-limits).

## Guide

Setting up and looking after a station: **[documentation/guide](documentation/guide/README.md)** (hardware, installation, first start, use, updates, troubleshooting, privacy notice).

## Quick start

Flash the SD image with Raspberry Pi Imager 2: add `https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/smartfinch-imager.json` as a custom content repository (App Options → Content Repository), choose "Smartfinch Pi" and, if you like, set user, SSH and Wi-Fi in the customisation. Or install on a fresh Raspberry Pi OS (Bookworm or newer) over SSH:

```sh
curl -fsSL https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/install.sh | sudo sh
```

The command installs the newest stable release; running it again updates and keeps the data. Step by step: [guide/installation.md](documentation/guide/installation.md).

## Development

A Go service provides the web UI, the JSON API and the capture worker; a Python sidecar runs the BirdNET inference. Build and deploy to a Pi (build → upload → install → restart → verification):

```sh
make deploy-pi PI_HOST=raspberrypi.local PI_USER=admin
```

Windows without make:

```powershell
powershell -ExecutionPolicy Bypass -File .\deploy\deploy-pi.ps1 -PiHost raspberrypi.local -PiUser admin
```

The BirdNET sidecar is installed once, separately, and needs the BirdNET model, which is not in the repository (`sh deploy/release/fetch-model.sh data/BirdNET_v2.4_tflite_fp16`). Procedure, prerequisites, releases and verification: [documentation/deployment.md](documentation/deployment.md).

## Documentation

Start with the index [documentation/README.md](documentation/README.md): vision, architecture, BirdNET pipeline, API, feature backlog and the binding rules for developers and agents.

## Contributing and security

Local development, the BirdNET model, checks and pull requests: [CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md), not as a public issue.

## License

The code is licensed under the [MIT License](LICENSE).

Third-party models and data are not covered by it. The BirdNET model is licensed under **CC BY-NC-SA 4.0** (no commercial use, share alike). The offline map data comes from Natural Earth (public domain) and GeoNames (CC BY 4.0). Because of the model's NC condition, commercial operation of Smartfinch Pi with BirdNET is not permitted, even though the code itself is MIT-licensed. Details and required attributions: [NOTICE](NOTICE).
