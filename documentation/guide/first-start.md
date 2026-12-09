# First start

[← Guide](README.md)

A new station opens its own Wi-Fi network, the hotspot, and shows a setup wizard there. You need a phone, tablet or laptop with Wi-Fi; no internet is needed.

## 1. Join the hotspot

1. Plug in the station and wait a few minutes (the very first start takes longest).
2. Open the Wi-Fi list on your phone or laptop. Join **`Smartfinch-xxxx`**. The four characters at the end differ from station to station. The hotspot of a new station has no password.
3. Usually a sign-in window opens by itself and shows the setup wizard. If nothing opens, open `http://10.42.0.1` in the browser.

Several new stations in one room look alike in the Wi-Fi list. Switch them on one after the other and set each one up before you switch on the next.

### The "Connected to the hotspot" notice

Above the wizard, phones see the notice "Connected to the hotspot" with the button **"Unlock the normal browser"**. This button does not finish the setup; the wizard continues below the notice. The sign-in window is a small browser of its own that closes when you leave it. It is enough for the wizard. For longer use:

- Tap "Unlock the normal browser". After that, the normal browser also opens the station at `http://10.42.0.1`.
- While your phone is connected to the hotspot, other apps and websites do not work, not even over mobile data. Switch back to your normal Wi-Fi when you are finished.
- Android may ask whether to stay connected despite limited connectivity: choose "Yes".

## The setup wizard

The wizard has six steps. "Next" and "Back" move between them; you can change everything later in the settings.

1. **Welcome.** Choose the language (German or US English) and tap "Start setup".
2. **Device name.** The station will be reachable under this name, for example `robin` → `http://robin.local`. Lowercase letters, digits and hyphens; spaces become hyphens. Everyone in the same network sees the name, so do not use names of people; use a bird, place or room name.
3. **Location.** Tap the place on the map where the station will record, or search for the nearest larger town, and give the location a name. With a location, BirdNET stores only birds that occur there at this time of year. This removes most false detections of species from other continents. The coordinates are stored rounded to about 1 km. Without a location, all species are stored.
4. **Emergency hotspot.** The station opens this network whenever no saved Wi-Fi is in range. Keep the name or change it, and set a password (at least 8 characters, entered twice), then tap "Save hotspot". Without a password, anyone in range can connect and read the traffic, including the settings password.
5. **Wi-Fi.** Tap "Search networks", choose your Wi-Fi, enter its password and tap "Save Wi-Fi". Skip this step if the station should run only with its hotspot, for example when the Wi-Fi blocks connections between devices (see [Troubleshooting](troubleshooting.md#shared-wi-fi-devices-cannot-reach-the-station)), or when the people setting it up should not learn the Wi-Fi password.
6. **Done.** Check the summary. **Take a photo of it**: the line "Address afterwards" is the address of the station from now on.
   - "Test level" checks whether the microphone hears anything ("Level OK", "Level too low" or "No signal", see [Microphone level test](using.md#microphone-level-test)).
   - "Blink the LED" makes the green LED of this station blink for 30 seconds, so you can tell which station you are setting up.
   - "Start bird detection after setup" is on by default.
   - Tap **"Complete setup"**.

The wizard also takes the time from your device if the station's clock is wrong. Without internet, the Pi has no other source for the correct time.

## After the setup

- **With a saved Wi-Fi:** a few seconds after "Complete setup", the station leaves the hotspot and joins the saved Wi-Fi. Your device loses the hotspot. Connect it to the same Wi-Fi and open the address from the summary, for example `http://robin.local`. If the station cannot join the Wi-Fi (wrong password, out of range), its hotspot is back within a few minutes.
- **Without Wi-Fi:** the station stays in its hotspot. Devices join the hotspot and open `http://10.42.0.1` or the address from the summary.
- If the saved Wi-Fi is not reachable later (power cut, router off, the station was moved), the station opens its hotspot again within one or two minutes. As soon as the Wi-Fi is back in range, the station returns to it by itself within about 5 minutes; a device connected to the hotspot loses it then. To make it try at once, save the Wi-Fi again under Settings → Network → "Wi-Fi".

Recommended next steps, all under "Settings":

1. **Security → "Enable protection"**: set a settings password, so that others in the network cannot change the network or delete detections ([Password protection](using.md#password-protection)).
2. **General → "Preset (project configuration)"**: choose what the station shows ([Presets](using.md#presets)).
3. **Device → "Microphone level test"** once the station is in its final place.
4. **Network → "QR codes for connecting"**: print the codes or show them on the projector, so that others can connect without typing. The address opens only on a phone in the same network as the station: in the Wi-Fi the station is in, or in its hotspot when the station cannot reach a Wi-Fi. From another Wi-Fi, a guest Wi-Fi or mobile data it does not open. Step 1 of the panel names the network the station is in right now. The "Show hotspot code" button gives a code only for the hotspot, never for your own Wi-Fi, so that its password is not passed on; people join your Wi-Fi as usual. If the station falls back to its hotspot, the address is `http://10.42.0.1`, and a printed code with the IP address or the router name does not open there. In the Wi-Fi, the address code contains the IP address of the station, because it opens on every phone (see [When the address does not open](#when-the-address-does-not-open)); the switch ".local name" puts the name address in the code instead. If the router knows the station by name (many home routers do, for example a FRITZ!Box as `robin.fritz.box`), there is a third switch, "Router name": that address also opens on Android and stays the same when the IP address changes. Before you print a code with the IP address, reserve a fixed address for the station in the router; otherwise the router may give it a new address later, for example after a power cut, and the printed code stops working.

## When the address does not open

`http://<name>.local` needs name resolution in the local network (mDNS): the phone or laptop does not ask the router for the name, but asks all devices in the network at once, and the station answers. This works only when both sides take part:

- **The device must support it.** Windows 10 and newer, macOS, iOS and most Linux systems do. **Android** does only from version 12 or 13, depending on the manufacturer.
- **The network must let these requests through.** Many guest and organization Wi-Fis, and some routers and mesh systems, filter them out. Then the name does not open, although the station is reachable through its IP address.

That is why the address QR code contains the IP address by default.

**Name in the router.** Many home routers know the station by its device name in their own network domain, for example `http://robin.fritz.box` on a FRITZ!Box. A phone asks the router for this name like for any website, so it also opens on Android and does not change with the IP address. When the station finds such a name, Settings → Network → "Name & address" shows it in the line "Via the router". It does not open on a phone that uses its own DNS service instead of the router (on Android: Settings → "Private DNS" with a provider name).

Otherwise use the IP address:

- **In the hotspot** the address is always `http://10.42.0.1`.
- **In the Wi-Fi**, find the IP address in one of these ways:
  - On a device where the name works (for example a laptop): Settings → Network → "Name & address", line "Via IP address", or the address code under "QR codes for connecting".
  - In the device list of the router, under the name of the station.
  - Ask whoever runs the network, for example the IT contact. They can also reserve a fixed address for the station, so that a bookmark keeps working.
- Open `http://<IP address>`, for example `http://192.168.1.57`.

Other causes:

- Your device is in a different network than the station (for example a guest Wi-Fi, or mobile data).
- The station was renamed: the old `.local` address stops working.
- The Wi-Fi blocks connections between devices: see [Troubleshooting](troubleshooting.md#shared-wi-fi-devices-cannot-reach-the-station).
