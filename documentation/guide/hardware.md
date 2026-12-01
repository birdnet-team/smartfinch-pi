# Hardware

[← Guide](README.md)

## Shopping list

| Part | Recommendation |
|---|---|
| Raspberry Pi | **Pi 4 or Pi 5** when many people connect at the same time. **Pi Zero 2 W** is the minimum and enough for a few devices at a time. A Pi 3 also works. Not supported: Pi 1, Pi Zero and Pi Zero W. |
| Power supply | Pi Zero 2 W and Pi 3: 5 V, 2.5 A (micro-USB). Pi 4: 5 V, 3 A (USB-C). Pi 5: the official 27 W USB-C supply (5 V, 5 A). Preferably the official Raspberry Pi supply, with a short cable. |
| microSD card | 16 GB or more from a known brand (rated A1 or A2). A larger card keeps more recordings. |
| USB microphone | Any USB microphone that works without a driver (USB Audio Class). The Pi Zero 2 W needs an adapter from micro-USB (OTG) to USB-A. |
| Enclosure | Weatherproof and lockable, with ventilation. |
| For the setup | A computer with an SD card reader, and a phone, tablet or laptop with Wi-Fi. |

No specific microphone models have been tested and recommended yet. Connect only one USB microphone: the station picks it automatically and offers no choice between several microphones.

### Why the power supply matters

A weak power supply or a long, thin cable causes under-voltage. The Pi then crashes now and then, and the SD card can be damaged. Phone chargers often deliver too little current. The station notices under-voltage and reports it under Settings → Device → "Notices".

## Where to put the station

- **Outdoors, protected from rain and sun.** The Pi itself is not waterproof. Mount the enclosure under a roof edge or a canopy, out of direct sun (heat). Point the microphone downwards or protect it with a wind and rain shield.
- **Away from noise.** Roads, ventilation, fans, doors and the playground during breaks cover bird song and cause false detections.
- **No targeted recording of speech.** Do not place the microphone next to a bench, entrance or window where people talk. The station never keeps recordings with a detected human voice, but quiet voices are not always recognized (see the [privacy notice](privacy-notice.md)).
- **Close to the birds.** Near hedges, trees, a feeder or a nest box.
- **In Wi-Fi range.** The station must reach your Wi-Fi, or the devices that open it must be within range of the station's own hotspot. The Pi's Wi-Fi reaches less far than a router, especially through walls.
- **Power.** Use an outdoor-rated socket or extension cable. Before unplugging, shut the station down in the settings (see [Restart and shut down](using.md#restart-and-shut-down)).
- **Locked.** Whoever can take out the SD card can read everything on it, including saved Wi-Fi passwords. Lock the enclosure, and if possible give the station its own guest or device Wi-Fi instead of the main Wi-Fi.

## Several stations

Several stations can run in one place. Give each one its own name during setup (for example a bird or room name) and a sticker on the enclosure. During setup, "Blink the LED" makes the green LED of the station you are connected to blink for 30 seconds.
