# Smartfinch Pi – Documentation

Smartfinch Pi is a local BirdNET detection system for the Raspberry Pi. It runs on a Pi Zero 2 W as the minimum; when many people use it at the same time, a Pi 4 or 5 is recommended. A Go service provides the web UI, the API and the capture worker; a Python sidecar runs the BirdNET inference. Everything runs offline, without a cloud.

This documentation is the **binding development basis** for human developers and AI agents. Anyone working on the project reads `agent-guidelines.md` first and follows the rules defined there.

**Setting up and using a station** (no development knowledge needed): [`guide/`](guide/README.md).

## Documents

| File | Content | Audience |
|---|---|---|
| [guide/](guide/README.md) | Guide for setting up and looking after a station: hardware, installation, first start, use, updates, troubleshooting, privacy notice | People running a station |
| [vision.md](vision.md) | Vision, non-goals, fixed product decisions (E-1…E-8), target groups | Everyone |
| [privacy.md](privacy.md) | Privacy principles (no personal data of users), properties verified by tests | Everyone |
| [architecture.md](architecture.md) | System architecture: backend, frontend, database, design principles | Everyone |
| [birdnet-pipeline.md](birdnet-pipeline.md) | Full flow from audio capture → detection → display | Everyone |
| [api.md](api.md) | Reference of all HTTP endpoints | Developers |
| [features.md](features.md) | Feature backlog: implemented and open features with requirements, dependencies and acceptance criteria | Everyone |
| [deployment.md](deployment.md) | Build, installation, verification on the Pi | Developers/ops |
| [agent-guidelines.md](agent-guidelines.md) | Binding rules for changes, tests, naming, language, documentation | Everyone |
| [changelog.md](changelog.md) | Change log of code and documentation (from October 2026) | Everyone |
| [changelog-archive-2026-07.md](changelog-archive-2026-07.md) | Older changelog entries up to July 2026 (closed, only when needed) | Everyone |

## Guide

**New developers** read `vision.md` → `architecture.md` → `birdnet-pipeline.md` to get started; setup, model download and checks are in [`CONTRIBUTING.md`](../CONTRIBUTING.md).

**For every change** (human or agent): follow `agent-guidelines.md` and read only the documents the task touches (table above; mapping by task in `AGENTS.md` in the repo root). `features.md` and `changelog.md` are large and are never read in full: in `features.md` the status index at the top and then only the `### F-xx` section, in `changelog.md` only the header (format) and the newest entry. After every change: update the affected documents and `changelog.md`.

## Licenses

The code is licensed under the MIT License ([`LICENSE`](../LICENSE)). The BirdNET model (CC BY-NC-SA 4.0) and the map data in `map-data.js` (Natural Earth, GeoNames CC BY 4.0) have their own licenses; details and required attributions in [`NOTICE`](../NOTICE). New third-party models, data or libraries are added there.

## Maintaining this documentation

The documentation describes the **current state** of the code plus the planned backlog (`features.md`). Outdated statements are removed, not commented out. Every code change that affects the documentation updates at least `features.md`, the affected architecture file and `changelog.md` (see `agent-guidelines.md`); a change to what a person setting up or using a station sees or does also updates the matching page of `guide/`. All documentation is written in English (see `agent-guidelines.md` §6).

As of: 2026-12-01
