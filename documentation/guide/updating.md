# Updating

[← Guide](README.md)

There are two ways to update a station. Both keep the settings, detections and recordings.

| | Through the settings | With the install command |
|---|---|---|
| Updates | Only the Smartfinch app | Everything: app, system services, scripts, the BirdNET service and model |
| You need | Internet on the station | Internet on the station and SSH access |
| Terminal | Not needed | One command |

## Through the settings

1. The station needs internet: it must be connected to a Wi-Fi with internet access, not only to its hotspot. A Wi-Fi with a sign-in page (as in some hotels and public networks) does not let it through.
2. Settings → Device → "Software update" → **"Check for updates"**. The station only looks for updates when you press this button.
3. If a new version is shown, tap **"Install version …"**. "What's new? ↗" shows the release notes.
4. The software restarts. The page is unreachable for a moment and detection pauses for about one to two minutes. If the new version does not start, the previous one comes back by itself.

The panel shows the installed version and the result of the last update. The station asks GitHub only for stable releases. As long as there are only pre-releases, it reports "No version has been released yet."; install a pre-release with the install command instead.

Stations with version `v0.1.0-rc1`, `rc2` or `rc3` look for updates at the project's old address and never find a newer version through the settings. Update them once with the install command; after that, the settings find new versions again.

Messages and what they mean:

| Message (beginning) | What to do |
|---|---|
| "No connection to the update server." | The station has no internet. Check the Wi-Fi (Settings → Network). |
| "The secure connection to the update server was refused, probably because the station's clock is wrong." | Settings → General → "Time & date" → "Set time from this device", then check again. |
| "The station's update service could not be started; nothing was installed." | The station was installed before updates through the settings existed. Update it once with the install command. |

## When the install command is needed

The update through the settings replaces only the Smartfinch app. Use the install command when:

- the release notes say that the release changes more than the app (system services, scripts, the BirdNET service or the model);
- the station reports "The station's update service could not be started";
- the reset file for a forgotten password has no effect ([Troubleshooting](troubleshooting.md#forgotten-settings-password)): stations that were only ever updated through the settings may lack the service that reads it;
- you want to install a pre-release.

When in doubt, use the install command: it always updates everything and keeps your data.

## With the install command

Log in via SSH and run the same command as for the installation ([Installation](installation.md#way-2-install-command)):

```sh
curl -fsSL https://github.com/birdnet-team/smartfinch-pi/releases/latest/download/install.sh | sudo sh
```

For a specific version, for example a pre-release, take the command from the notes of that release on <https://github.com/birdnet-team/smartfinch-pi/releases>.

### Stations from the SD image without SSH

The SD image has SSH switched off. If SSH was not switched on in Raspberry Pi Imager, the install command cannot be run. The only way is to flash the card again with the new image, this time with SSH switched on. **This deletes all detections, recordings and settings**, and there is no export yet. Then set the station up again ([First start](first-start.md)).
