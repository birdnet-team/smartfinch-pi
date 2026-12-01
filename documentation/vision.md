# Smartfinch Pi – Vision & product decisions

As of: 2026-12-01. This document describes the **vision** of Smartfinch Pi, the **deliberately made product decisions** and the **target groups**. It deliberately sits next to `architecture.md` (describes the current state) and `features.md` (backlog): where `features.md` says *what* is built, this document says *why* – and *why certain things are deliberately not* built.

It is based on the clarifications of 2026-07-02. Contradictions with older notes are resolved in favor of this document.

---

## 1. What Smartfinch Pi is – and what it is not

Smartfinch Pi is a **local bioacoustic detection system** based on BirdNET. It is public and meant for anyone who wants to know which birds are around: at home, in a garden, in a club or in a nature project. One goal is that it also works in educational settings. A Pi records continuously outdoors, detects species and presents the results through a local web UI/PWA. People use this data for their own observations (journal, species profiles, comparisons). The UI speaks neutrally and names no roles (e.g. "Signed in").

**Core statement on direction:** it is *always* about bioacoustics. "Other projects" does **not** mean a generic data collection platform but **different configurations of the same system** – implemented through *presets* that show or hide pages, information and charts. BirdNET will in future also detect insects, amphibians and mammals; the processing pipeline stays the same (filters specific to species groups have low priority).

**Deliberate non-goals (V1):**

- No generic "all-kinds-of-projects" platform with a freely definable data model.
- No user accounts, no server-side user management.
- No own cloud backend, no remote access over the internet.
- No storage of personal data of users on the Pi or in the cloud.
- No native app (iOS/Android) in V1.
- No cross-device companion app in V1 – in V1 the "app" is the web UI of the respective Pi; the standalone companion app (preset library, multi-Pi, notes, Pi search via Bluetooth) follows after V1 as its own repo (see the clarification on E-4; device discovery without Bluetooth: F-55).

---

## 2. Guiding product decisions (fixed on 2026-07-02)

These decisions are binding for V1 planning. Changes are documented here and in the changelog.

**E-1 – Focus stays on bioacoustics, "projects" = presets.** A preset is a **versioned set of visibility and feature flags** (which pages, charts, info texts and input options are visible), plus a few content switches (e.g. "show bird info: yes/no" for the research mode). A preset is **not** its own data model and **not** a plugin architecture. → F-45.

**E-2 – Personal notes stay on the device.** Free-text notes (journal) are stored exclusively **locally in the PWA on the user's own smartphone**. They leave the device only through an **active export** (file/PDF) by the user themselves. The Pi never stores them. → F-51, `privacy.md`.

**E-3 – Weather is structured, shared Pi data.** Per day, simple **structured** weather details are stored on the Pi: a choice (e.g. sunny / cloudy / rain) and a temperature (number). This data is **shared** (station related, not personal) and editable by everyone the protection level allows (E-8). It is the basis for filters ("show only warm/sunny days"). No free text, no real name. → F-47, F-48.

**E-4 – App as preset library, the Pi is replaceable.** The preset library of whoever looks after the stations lives in the **PWA** (more consistent than individual Pis, which fail or exist several times). Presets can additionally be exported as **code/QR** and stored outside the app (string or QR image). A Pi is configured by going into its settings (via the app or directly) **or** by applying a preset via code/QR during setup. → F-45, F-46.

> **Clarification (2026-07-02, review round 3):** the cross-device **companion app is cut from V1** (later its own repo). Technical reason: today the "PWA" is the web UI served by the respective Pi – every Pi is its own browser origin with its own storage, and service workers/camera require a secure context (HTTPS), which `http://<host>.local` does not provide. An in-app library across several Pis therefore does not exist in V1. **In V1, the code/QR export is the primary storage and transfer medium for presets** (printed or saved as a file); "the Pi is replaceable" holds through the code, not through an app library. → F-46.

**E-5 – V1 is purely local.** Synchronization and access happen only in the same network or through the Pi hotspot. No internet requirement, no cloud transfer. Remote access is a later, optional feature (preferably via tunnel/VPN instead of an own backend). → `privacy.md` P-1, P-4.

**E-6 – Bilingualism is release-critical.** The target markets are the **USA and Germany**. Complete de/en (UI and species names) as well as **localized units and formats** (°F/°C, date/number format, sun times) are therefore **not medium-term but V1 requirements**. → F-30, F-31, F-49.

**E-7 – Performance is measurable.** **No** research/usage data of users is collected. **System metrics** (inference time, real-time factor, CPU/RAM/temperature), however, are to be recorded and exportable in order to make devices and configurations scientifically comparable. This stays out of everyday use (only for tech-savvy users). → F-34.

**E-8 – Protection model: one password, protection levels, enforced on the Pi (2026-11-02).** There is one settings password and no accounts. When it is set, a protection level defines what may be changed without signing in ("View only", "Standard", "Research", "Custom"; working names). Everything else is neither visible nor changeable without signing in, and the Pi enforces this, not just the browser. The yardstick is someone in the same network who has an AI explain developer tools, direct API calls, sniffing and password guessing to them. What cannot be protected without HTTPS and with access to the SD card is documented instead of promised. Sign-in status and sign-out are visible everywhere. → F-41, F-72, `privacy.md` P-6.

---

## 3. Target groups and their core needs

**Users of a station (primary):** want to see live which birds were detected, look at species profiles/images (if the preset allows it), enter their own observations and weather, and keep their notes on their own device. Operation must work without instructions, without login and for all ages – for everything the protection level allows (E-8). Groups sometimes get their own device and set it up themselves (F-73).

**Operators** (whoever sets up and looks after a station, e.g. a family, a club or an educator): want to set up a project quickly (choose a preset), control the depth of information (e.g. hide bird info so that users look species up themselves), reuse presets and transfer them to several/new Pis. They need reliability, a simple setup path without a terminal and the certainty that others in the network cannot sabotage a station through the settings (E-8). Setup happens through the device's hotspot: when connecting, the wizard opens by itself; after finishing, it shows how the device can be reached (address and QR codes) and restarts. After that, the hotspot opens the overview; a new setup is only an emergency path in the settings (F-02, F-73).

**Tech-savvy users and research:** want to run several Pis, switch between them in the app, compare metrics and place the system scientifically. Remote access is desirable, but not V1.

---

## 4. References

- Feature details (requirements, acceptance): `features.md`
- Privacy principles: `privacy.md`
- Current architecture: `architecture.md`
