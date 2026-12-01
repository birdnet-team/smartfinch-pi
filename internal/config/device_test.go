package config

import (
	"testing"
	"time"
)

func TestSeedNewDeviceSetsSSIDAndImagerName(t *testing.T) {
	cfg := DefaultConfig(time.Now())
	if !cfg.SeedNewDevice("Vogel-3a", "10000000A1B2C3D4") {
		t.Fatal("fresh config: expected a change")
	}
	if cfg.Network.Hotspot.SSID != "Smartfinch-c3d4" {
		t.Fatalf("SSID = %q, want Smartfinch-c3d4", cfg.Network.Hotspot.SSID)
	}
	if cfg.Device.Hostname != "vogel-3a" {
		t.Fatalf("hostname = %q, want vogel-3a", cfg.Device.Hostname)
	}
	// Every start calls it again: the second run must change nothing.
	if cfg.SeedNewDevice("Vogel-3a", "10000000A1B2C3D4") {
		t.Fatal("second run: expected no change")
	}
}

func TestSeedNewDeviceKeepsDefaultNameWithoutImagerName(t *testing.T) {
	for _, osHostname := range []string{"", "raspberrypi", "localhost", "smartfinch-pi", "-"} {
		cfg := DefaultConfig(time.Now())
		cfg.SeedNewDevice(osHostname, "")
		if cfg.Device.Hostname != DefaultHostname {
			t.Fatalf("OS hostname %q: hostname = %q, want %q", osHostname, cfg.Device.Hostname, DefaultHostname)
		}
	}
	cfg := DefaultConfig(time.Now())
	cfg.SeedNewDevice("amsel.fritz.box", "")
	if cfg.Device.Hostname != "amsel" {
		t.Fatalf("FQDN: hostname = %q, want amsel", cfg.Device.Hostname)
	}
}

func TestSeedNewDeviceKeepsDefaultSSIDWithoutUsableSerial(t *testing.T) {
	for _, serial := range []string{"", "abc", "1000000g", " "} {
		cfg := DefaultConfig(time.Now())
		if cfg.SeedNewDevice("", serial) {
			t.Fatalf("serial %q: expected no change", serial)
		}
		if cfg.Network.Hotspot.SSID != DefaultHotspotSSID {
			t.Fatalf("serial %q: SSID = %q", serial, cfg.Network.Hotspot.SSID)
		}
	}
}

func TestSeedNewDeviceKeepsWizardChoices(t *testing.T) {
	// A restart in the middle of the setup must not undo the wizard.
	cfg := DefaultConfig(time.Now())
	cfg.Device.Hostname = "amsel"
	cfg.Network.Hotspot.LastApplyStatus = "ok"
	if cfg.SeedNewDevice("vogel-3a", "10000000a1b2c3d4") {
		t.Fatal("wizard choices: expected no change")
	}
	if cfg.Device.Hostname != "amsel" || cfg.Network.Hotspot.SSID != DefaultHotspotSSID {
		t.Fatalf("wizard choices changed: %q, %q", cfg.Device.Hostname, cfg.Network.Hotspot.SSID)
	}

	cfg = DefaultConfig(time.Now())
	cfg.Network.Hotspot.SSID = "Garten-Nord"
	cfg.SeedNewDevice("", "10000000a1b2c3d4")
	if cfg.Network.Hotspot.SSID != "Garten-Nord" {
		t.Fatalf("own SSID changed to %q", cfg.Network.Hotspot.SSID)
	}
}

func TestSeedNewDeviceLeavesSetUpDevicesAlone(t *testing.T) {
	cfg := DefaultConfig(time.Now())
	cfg.SetupCompleted = true
	if cfg.SeedNewDevice("vogel-3a", "10000000a1b2c3d4") {
		t.Fatal("set-up device: expected no change")
	}
	if cfg.Device.Hostname != DefaultHostname || cfg.Network.Hotspot.SSID != DefaultHotspotSSID {
		t.Fatalf("set-up device changed: %q, %q", cfg.Device.Hostname, cfg.Network.Hotspot.SSID)
	}
}

func TestApplyDefaultsKeepsValidWebNameOnly(t *testing.T) {
	cfg := DefaultConfig(time.Now())
	cfg.Device.WebName = "amsel"
	cfg.ApplyDefaults(time.Now())
	if cfg.Device.WebName != "amsel" {
		t.Fatalf("valid web name dropped: %q", cfg.Device.WebName)
	}
	cfg.Device.WebName = "Amsel Süd!"
	cfg.ApplyDefaults(time.Now())
	if cfg.Device.WebName != "" {
		t.Fatalf("invalid web name kept: %q", cfg.Device.WebName)
	}
}
