# Troubleshooting and FAQ

[← Guide](README.md)

Many problems leave a trace under Settings → Device → "Notices" and Settings → Analysis → "Error log". For a problem you cannot solve, open an issue from Settings → Feedback and paste the report.

## Station not reachable

Go through these steps in order:

1. **Power.** Does an LED on the Pi light up? After plugging in, wait two to three minutes.
2. **Hotspot visible?** Look for `Smartfinch-xxxx` (or the hotspot name you chose; stations set up with early versions: `Smartfinch-Pi-Hotspot`) in the Wi-Fi list of your phone. If it is there, the station did not find its saved Wi-Fi. Join the hotspot and open `http://10.42.0.1`. As soon as the saved Wi-Fi is in range again, the station returns to it by itself within about 5 minutes. To make it try at once, save the Wi-Fi again under Settings → Network → "Wi-Fi". If it never returns, check the Wi-Fi password under Settings → Network → "Wi-Fi" → "Change password", and that your Wi-Fi uses 2.4 GHz: the Pi Zero 2 W cannot join a 5 GHz Wi-Fi. A Wi-Fi that allows only WPA3 does not work either; WPA2 or the mixed mode WPA2/WPA3 does. Stations with version `v0.1.0` can stay in the hotspot although the saved Wi-Fi is in range; `v0.1.1` fixes this. Without internet such a station cannot update itself: flash the SD image of `v0.1.1` or newer again, which erases the station's settings and detections. With SSH access there is a way that keeps them ([`deployment.md`](../deployment.md#troubleshooting-pi-not-reachable-in-wi-fi)).
3. **Same network?** Your device must be in the same Wi-Fi as the station, not in a guest network or on mobile data.
4. **Address.** On Android, `.local` addresses often do not work; use the name in the router, if Settings → Network → "Name & address" shows the line "Via the router", or the IP address ([When the address does not open](first-start.md#when-the-address-does-not-open)). After a rename, the old `.local` address no longer works.
5. **The router lists the station, but it does not answer.** Some routers stop delivering certain network messages to the Pi after a while. The station notices this and reconnects by itself within a few minutes; these events appear under Settings → Device → "Notices". If it stays unreachable for more than 15 minutes, unplug it and plug it back in. Technical details for administrators: [`deployment.md`](../deployment.md#troubleshooting-pi-not-reachable-in-wi-fi).

Unplugging without shutting down can damage the SD card. Do it only when the station cannot be reached any other way.

## No detections

- **The header shows "Analysis paused":** Settings → Analysis → "Bird detection" → "Start".
- **The header shows "BirdNET starting …" for a long time or "BirdNET error":** right after an installation, the BirdNET service needs a few minutes on a Pi Zero 2 W. If the error stays, look at Settings → Analysis → "Error log" and restart the station (Settings → Device → "Restart & shut down").
- **Microphone:** Settings → Device → "System status", line "Microphone". "No microphone": check the plug, try another USB port; a Pi Zero 2 W needs the OTG adapter on the USB port, not on the power port. Then run the "Microphone level test":
  - "No signal": usually the capture level of the microphone is at 0. With SSH access, raise it with `alsamixer` (F4 shows the capture level) or `amixer sset Mic 100%`, then save it for the next start with `sudo alsactl store`. Without SSH, try another microphone.
  - "Level too low": move the microphone closer to the birds or raise the capture level as above.
- **Wrong clock:** if the station's time is wrong, detections land on the wrong day and "today" looks empty. Settings → General → "Time & date" → "Set time from this device".
- **Filters too strict:** in "Species lists", the mode "Only species on the list" drops everything else. A very high "Minimum confidence" (above 90 %) lets little through. A wrong location makes the species filter expect the wrong birds; check the place on the map under Settings → General → "Location".
- **Nothing to hear:** birds sing most in the early morning and in spring. At night, in winter and in rain there is little. Noise from roads or ventilation covers song.
- **Notice "Analysis cannot keep up: recordings were dropped":** the Pi is too slow for the settings. Reduce "Analysis window overlap" or lengthen "Pause afterwards" (Settings → Analysis → "Analysis").

## Many false detections

- Set the location, so that the species filter by place and season works (it is on by default).
- Raise "Minimum confidence", for example to 80 %.
- Block species that are detected wrongly again and again: trash button on the detection → "Block …".
- For a fixed set of species, switch "Species lists" to "Only species on the list".
- Leave mammals, insects and amphibians off ("Detected animal groups").
- Move the microphone away from sources of noise; protect it from wind.
- Earlier false detections of species that do not occur at the location can be hidden: Settings → Analysis → "Species filter by place and season" → "Also hide detections of such species stored before". Nothing is deleted.

Always listen to the recording before you rely on a rare species.

## Under-voltage

The notice "Under-voltage since boot: the power supply delivers too little current." means the power supply is too weak. It can cause crashes and SD card errors. Use a stronger power supply (Pi Zero 2 W: 2.5 A, Pi 4: 3 A, Pi 5: the official 27 W supply) and a short, thick cable. Phone chargers and long or thin cables are the most common cause.

## Shared Wi-Fi: devices cannot reach the station

Many Wi-Fi networks of organizations, guest networks and public hotspots block connections between devices (client isolation): phones reach the internet but not each other. The station is then connected, but nobody can open it, neither with `.local` nor with the IP address.

- **Best:** ask the IT contact for a network without client isolation for the station and the devices that should open it, for example a separate device Wi-Fi.
- **Otherwise:** run the station only with its hotspot. Do not save the shared Wi-Fi on the station; then it stays in its hotspot. Everyone joins with the hotspot code: Settings → Network → "QR codes for connecting", "Show hotspot code", then the address code.

A saved Wi-Fi cannot be removed in the settings yet. If the shared Wi-Fi is already saved, flash the card again, leave Wi-Fi empty in the Imager customisation and skip the Wi-Fi step in the wizard ([Installation](installation.md)).

A Wi-Fi with a sign-in page in the browser gives the station no internet. That does not matter for daily use, only for updates.

## Forgotten settings password

The settings protection can be switched off through the SD card. This has not yet been checked on real devices.

1. Unplug the station (shutting down in the settings needs the password). Take out the SD card and put it into a computer.
2. Open the drive of the card that the computer shows (on Windows the only visible drive of the card, named `bootfs`).
3. Create an empty file named `smartfinch-reset` there. `smartfinch-reset.txt` also works (Windows often adds the extension without showing it).
4. Put the card back and start the station. The protection is now off, the old password is deleted and the file is gone. Set a new password under Settings → Security.

All other settings stay. If nothing changes: stations that were only ever updated through the settings may lack the part that reads the file. Update the station once with the install command ([Updating](updating.md#when-the-install-command-is-needed)).

Anyone who can take out the SD card can do this. Keep the enclosure locked.

## Wiping a station completely

Before a station is handed on or disposed of, flash the SD card again with Raspberry Pi Imager ([Installation](installation.md#way-1-sd-image)). This removes all detections, recordings, settings and saved Wi-Fi passwords.

"Restart initial setup" in the settings only opens the wizard again; it deletes nothing. Single detections and recordings can be deleted with the trash button on the detection. There is no button that deletes everything at once.

## A detection has no recording

- BirdNET heard a human voice in the same 3 seconds: such recordings are never kept.
- The recording was deleted to free space, or it was older than the storage period, if one is set.
- Someone chose "Delete recording only".

## FAQ

**Does the station need internet?** No. Only the install command and updates need internet. Detection, the web page and the hotspot work offline.

**Does the station send data to the internet?** No. It only connects when someone presses "Check for updates" or installs an update. See the [privacy notice](privacy-notice.md).

**Do visitors need an app or accounts?** No. Every browser in the same network opens the station.

**Can I download the detections?** Not yet. A CSV/JSON export is planned.

**Can several stations run in one place?** Yes. Give each one its own name.

**How long are recordings kept?** By default until the SD card runs full; then the oldest are deleted first. A fixed number of days can be set under Settings → Device → "Storing recordings".

**May I use Smartfinch commercially?** No. The BirdNET model is licensed for non-commercial use only.
