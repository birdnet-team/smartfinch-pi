# Privacy notice

[← Guide](README.md)

This page explains in plain language what a Smartfinch station records, what it stores and what it does not. It describes how the software works. It is not legal advice and does not replace the operator's own assessment, for example by an organization's data protection officer. Whoever operates the station is the contact for questions about its use. The technical principles behind this page are in [`privacy.md`](../privacy.md).

## In short

- The station listens for birds. It does not keep recordings in which it recognizes a human voice.
- Everything stays on the station. There is no cloud, no account, no tracking and no advertising.
- The station stores no names of people and no data about the devices that open it.
- Everyone in the station's network can see the detections and listen to the bird recordings.

## What the station records

A microphone outdoors records the surroundings in short pieces (by default 15 seconds, then a 5-second pause). The station analyzes each piece in its working memory and deletes it right afterwards; these pieces are never written to the SD card.

Only when BirdNET recognizes a bird, it keeps a **3-second recording** of the moment, so that everyone can listen to the call and look at its picture (spectrogram). By default, recordings are kept until space runs low; then the oldest are deleted automatically. The operator can set a number of days after which they are deleted.

**Human voices:** BirdNET also recognizes human voices. They are never stored as a detection. If BirdNET hears a voice in a 3-second piece, no recording of this piece is kept, even if a bird was singing at the same time. **Limit:** quiet or distant voices are not always recognized. A word can therefore occasionally be audible in a stored bird recording. That is why the station must be placed where people do not usually talk (not next to a bench, entrance or window). A single recording can be deleted at any time.

## What is stored on the station

| Data | Content | Personal? |
|---|---|---|
| Detections | Species, time, confidence, 3-second recording | No |
| Weather entries | Weather condition and temperature per day, no names or free text | No |
| Settings | Station name, location (rounded to about 1 km), Wi-Fi settings; the settings password only in a form that cannot be turned back into the password | No |
| Species lists | Names of bird species with date and source | No |
| Technical notices | Events such as restarts, power problems or Wi-Fi reconnections | No |

**Not stored:** names of people, user accounts, which device opened which page or who entered what. The light/dark choice and a customized overview stay in the browser of the device on which they were chosen. When a device joins the station's hotspot, the station does not record which websites the device tries to reach.

## Where data goes

Nowhere by itself. The station sends nothing to the internet on its own. Exceptions, each only after someone presses a button:

- **Update:** "Check for updates" and "Install" ask GitHub for a new version and download it. GitHub sees the internet address of the station's internet connection, as with every download; no detections or device data are sent.
- **Links:** "More about this species" opens Wikipedia, "Open an issue on GitHub" opens GitHub. These open in the browser of the device that taps the link, not on the station; the rules of these websites apply there.
- **Feedback report:** goes nowhere unless someone copies it and posts it. It contains technical details such as the Pi model and the type of SD card, but no device names, serial numbers, addresses, Wi-Fi names or exact location. Issues on GitHub are public.

## Who can see what

- Everyone who can reach the station in its network or hotspot can see the detections, statistics and weather entries and can listen to the recordings.
- Changes to the settings can be protected by a password ([Password protection](using.md#password-protection)). Whether others may delete detections or enter the weather depends on the chosen protection level.
- Every device in the same network sees the name of the station. Do not use names of people as station names.

## Deleting data

- Single detections or only their recordings: trash button on the detection.
- Recordings: automatically when space runs low, or after a set number of days (Settings → Device → "Storing recordings").
- Everything at once, for example before the station is handed on: flash the SD card again ([Wiping a station completely](troubleshooting.md#wiping-a-station-completely)). There is no button that deletes all data at once.

## Security limits

- The connection to the station is not encrypted (`http://`). Someone in the same network can read the settings password while it is entered. Use a password that is used nowhere else.
- Whoever has the SD card can read everything on it, including saved Wi-Fi passwords. Keep the enclosure locked and, if possible, give the station its own Wi-Fi network instead of the main network.
