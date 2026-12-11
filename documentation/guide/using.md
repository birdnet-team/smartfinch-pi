# Using the station

[← Guide](README.md)

Open the address of the station in a browser in the same network, for example `http://robin.local` (in the hotspot: `http://10.42.0.1`). Every device that opens the address sees the same detections. There are no user accounts.

## The pages

| Page | What it shows |
|---|---|
| **Overview** | What the station heard today: today's numbers, activity over the day, latest detections, the weather entry and more. "Customize" changes order and choice of the building blocks and the start page, for this device only. |
| **Detections** | The complete history. Filter by time span, species, confidence and recording, and change the order. |
| **Species** | Every bird species the station has heard. Tap a species for its own page. |
| **Statistics** | Detections over time and by species. |
| **Settings** | Six tabs: General, Device, Network, Security, Analysis, Feedback. |

The header shows the state of the detection: "BirdNET active", "Analysis paused", "BirdNET starting …" or "BirdNET error". With a settings password, it also shows "Sign in" or "Signed in · Sign out".

Every detection can be played back. The spectrogram shows the recording as a picture: time from left to right, pitch from bottom to top. Each recording is 3 seconds long.

**Language** (German or US English, units and date format): Settings → General → "Language and formats". It applies to everyone who uses this station. **Light or dark** ("Appearance") applies only to the device on which you choose it.

## Confidence: how sure BirdNET is

For every 3-second piece of the recording, BirdNET computes a confidence per species between 0 and 100 %. It says how well the sound matches what BirdNET learned about this species. It is not the probability that the detection is correct: a squeaking door can still get a high value for an owl.

The station shows it in words and as a number:

| Word | Confidence |
|---|---|
| Very likely | 90 % and more |
| Likely | 75 % to below 90 % |
| Possible | below 75 % |

Only detections at or above the **minimum confidence** are stored, by default 70 %. Change it under Settings → Analysis → "Analysis" → "Minimum confidence": higher means fewer false alarms but also fewer hits.

Good practice: listen to the recording and look at the spectrogram before you count a detection, especially for rare species and "Possible".

## Location and species filter

With the station's location (Settings → General → "Location"), BirdNET estimates which birds occur there at this time of year, based on eBird observations. New detections of other species, for example from other continents, are then not stored. The filter is on by default and needs the location. Details and the list of expected species: Settings → Analysis → "Species filter by place and season". "Minimum probability of occurrence" is 3 % by default: lower lets rare visitors through, higher filters more strictly.

## Presets

A preset decides what the station shows: Settings → General → "Preset (project configuration)" → "Apply preset".

Presets are not finished yet: which presets exist and what they show or hide may change in a later version. Feedback on them is welcome ("Give feedback" above the list, or Settings → Feedback).

| Preset | For |
|---|---|
| Full view | Everything visible, with a link "More about this species" (Wikipedia). The default. |
| Research yourself | No link to species information, for looking species up yourself. Species names stay visible. |
| Display only / projector | Only the overview in large type, without menu or buttons. For a projector or a screen in the hallway. The gear at the top right leads to the settings. |

In the "Display only" preset, the menu is gone. The gear icon at the top right opens the settings; there, the house icon in the same place leads back to the overview. The address with `/#/settings` at the end, for example `http://robin.local/#/settings`, works as well.

A preset is not a protection: it only hides things. To prevent changes, set a settings password.

## Species lists

Settings → Analysis → "Species lists" decides which species the station stores:

- **All species except blocked ones** (default): good for observing and research; rare visitors are recorded too.
- **Only species on the list**: for a fixed selection, for example the garden birds of a project. Fewer false detections, but species that are not on the list are missing even if they were there.

**Block a species** when the same sound is detected wrongly again and again (for example a squeaking door as a tawny owl): on the detection, tap the trash button and choose "Block …". New detections of a blocked species are not stored; detections already stored are hidden, not deleted. Unblock it under Settings → Analysis → "Species lists".

Lists can be imported and exported as a text file in the BirdNET format (one species per line).

**Animal groups:** besides birds, BirdNET knows a few mammals, insects and amphibians, nearly all from North America. In Europe they are mostly false alarms; they are off by default (Settings → Analysis → "Detected animal groups"). Human voices and noises are never stored.

## Password protection

Without a password, everyone in the network can change the settings, including Wi-Fi, name and protection. When others use the station, set a password: Settings → Security → "Enable protection" (at least 8 characters). You stay signed in on the device on which you set it; other devices need the password from then on.

The **protection level** decides what is possible without signing in:

| Level | Open without signing in |
|---|---|
| View only | Nothing can be changed or deleted. For stations that many or unknown people can reach. |
| Standard | Enter the weather and check the device (system status, microphone test). The default. |
| Research | Weather, device check, trying out the analysis (start/pause, animal groups, tuning, species lists) and deleting detections. |
| Custom | Each of these areas separately. |

The protection levels are not finished yet: the levels and what they leave open may change in a later version; the settings password itself is not affected. Feedback on the levels is welcome ("Give feedback" above the levels, or Settings → Feedback).

Always protected, whatever the level: network, security, language, preset, weather on/off, location, time, storage, update, restart, initial setup and error log. Viewing detections, playing recordings and switching light/dark always stay open.

A sign-in applies only to the device it was made on and ends after 30 minutes without activity, at the latest after 12 hours. Forgot the password: see [Troubleshooting](troubleshooting.md#forgotten-settings-password).

## Microphone level test

Settings → Device → "Microphone level test" → "Test level" records 2 seconds and judges the level:

| Result | Meaning |
|---|---|
| Level OK | The microphone delivers a usable signal. |
| Level too low | The signal is very quiet. Move the microphone closer to the birds or raise the input gain. |
| No signal | Usually the capture level is at 0, or the plug is loose. See [Troubleshooting](troubleshooting.md#no-detections). |

Test after the setup, after moving the station and whenever detections stop.

## Weather

The overview has a weather entry: one entry per day (condition and temperature, no names); the last save of the day counts. Overview, statistics and detections can then be filtered by weather. Switch the weather off under Settings → General → "Weather" → "Use weather".

## Recordings and storage

Settings → Device → "Storing recordings": by default recordings are kept without a time limit, so a larger SD card keeps more of them. To delete them after a number of days, enter it under "Keep for (days)". When space on the SD card runs low, the oldest recordings (or the least confident ones, if chosen) are deleted first; the detection itself stays in the list. Recordings in which BirdNET detected a human voice are never kept.

Delete a single detection or only its recording with the trash button on the detection (with password protection only if signed in, or if the protection level allows it).

## Fine-tuning the analysis

Settings → Analysis → "Analysis". The defaults suit most stations.

- **Recording length / Pause afterwards:** by default 15 s recording, 5 s pause, so the microphone listens 75 % of the time.
- **Analysis window overlap:** more overlap catches more calls at window borders but needs much more computing power. On a Pi Zero 2 W stay between 0.0 and 1.0 s.
- **Store the same species at most once per … seconds:** a long song otherwise counts again in every 3-second window. 0 (default) stores every window; for example 60 stores at most one detection of a species per minute.

"Bird detection" → "Pause" / "Start" stops and resumes the analysis.

## Restart and shut down

Settings → Device → "Restart & shut down". **Always shut down before unplugging**: cutting the power can damage the SD card. After "Shut down", wait until the green LED stops blinking, then unplug. Plug it back in to start the station.

"Identify device" → "Blink the LED" makes the green LED blink for 30 seconds, to find the right station among several.

## Feedback

Settings → Feedback: "Open an issue on GitHub ↗" for problems and ideas (needs internet on your device and a GitHub account; issues are public). "Copy report" or "Save as file" produces a technical report of the station to paste into the issue. It contains no device names, serial numbers, addresses, Wi-Fi names or exact location.
