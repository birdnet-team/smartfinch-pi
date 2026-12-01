package config

import "strings"

// Defaults of a new device (F-71/F-73).
//
// Every new device starts as smartfinch-pi with an open hotspot. Several of
// them set up in one room were indistinguishable in the WLAN list, and with
// one SSID and no password a phone could even roam from one to the other in
// the middle of the wizard. Until the setup is completed, the hotspot SSID
// therefore carries the last four hex digits of the board serial, and the
// device name follows a hostname that was set in the Raspberry Pi Imager, so
// the wizard does not rename the device back to the default.

// raspberryPiOSHostname is the hostname Raspberry Pi OS ships with; it never
// names a particular device.
const raspberryPiOSHostname = "raspberrypi"

// SeedNewDevice applies the device-specific defaults to a config that was
// never set up and reports whether anything changed. osHostname and serial
// come from the system adapter; an empty value leaves that default alone.
// Values the wizard already changed are kept, so a restart in the middle of
// the setup does not undo them.
func (c *Config) SeedNewDevice(osHostname, serial string) bool {
	if c.SetupCompleted {
		return false
	}
	changed := false
	hotspot := &c.Network.Hotspot
	if hotspot.SSID == DefaultHotspotSSID && hotspot.LastApplyStatus == "" {
		if ssid := deviceHotspotSSID(serial); ssid != "" {
			hotspot.SSID = ssid
			changed = true
		}
	}
	if c.Device.Hostname == DefaultHostname {
		if name := imagerHostname(osHostname); name != "" && name != c.Device.Hostname {
			c.Device.Hostname = name
			changed = true
		}
	}
	return changed
}

// deviceHotspotSSID returns "Smartfinch-<last four hex digits of serial>",
// or "" if serial is not a hex number of at least four digits.
func deviceHotspotSSID(serial string) string {
	serial = strings.ToLower(strings.TrimSpace(serial))
	if len(serial) < 4 {
		return ""
	}
	for _, r := range serial {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return ""
		}
	}
	return "Smartfinch-" + serial[len(serial)-4:]
}

// imagerHostname returns the OS hostname as device name, or "" if it names no
// particular device (unset, localhost, the Raspberry Pi OS default).
func imagerHostname(osHostname string) string {
	label, _, _ := strings.Cut(osHostname, ".")
	name := NormalizeHostname(label)
	if name == "localhost" || name == raspberryPiOSHostname || ValidateHostname(name) != nil {
		return ""
	}
	return name
}
