package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestOpenAreasPerLevel(t *testing.T) {
	for level, want := range map[string][]string{
		LevelViewOnly: {},
		LevelStandard: {AreaWeather, AreaDeviceCheck},
		LevelResearch: {AreaWeather, AreaDeviceCheck, AreaAnalysis, AreaDetectionDelete},
		LevelCustom:   {AreaAnalysis},
		"":            {AreaWeather, AreaDeviceCheck}, // configs older than F-72
		"unknown":     {AreaWeather, AreaDeviceCheck},
	} {
		d := DeviceConfig{ProtectionLevel: level, CustomOpenAreas: []string{AreaAnalysis, "network", AreaAnalysis}}
		if got := d.OpenAreas(); !slices.Equal(got, want) {
			t.Errorf("level %q: open areas %v, want %v", level, got, want)
		}
	}
}

// The custom areas only apply to "custom"; returned slices are copies.
func TestOpenAreasAreCopies(t *testing.T) {
	d := DeviceConfig{ProtectionLevel: LevelStandard}
	areas := d.OpenAreas()
	areas[0] = AreaDetectionDelete
	if got := d.OpenAreas(); got[0] != AreaWeather {
		t.Fatalf("level table changed through a returned slice: %v", got)
	}
}

// Regression (F-72, setup gap): protection must not depend on the setup
// being completed.
func TestProtectionEnabledIgnoresSetupMode(t *testing.T) {
	d := DeviceConfig{SettingsPasswordEnabled: true, WebPasswordHash: "x"}
	if !d.ProtectionEnabled() {
		t.Fatal("password set and on: protection off")
	}
	d.DisableProtection()
	if d.ProtectionEnabled() || d.WebPasswordHash != "" {
		t.Fatalf("after DisableProtection: %+v", d)
	}
}

func TestProtectionLevelIsNormalizedOnLoad(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(c *Config) error {
		c.Device.ProtectionLevel = "whatever"
		c.Device.CustomOpenAreas = []string{AreaDetectionDelete, "network", AreaWeather}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Device.ProtectionLevel != LevelStandard {
		t.Fatalf("level %q, want standard", cfg.Device.ProtectionLevel)
	}
	if want := []string{AreaWeather, AreaDetectionDelete}; !slices.Equal(cfg.Device.CustomOpenAreas, want) {
		t.Fatalf("custom areas %v, want %v", cfg.Device.CustomOpenAreas, want)
	}
}
