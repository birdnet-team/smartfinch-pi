package config

import (
	"testing"
	"time"
)

// F-31/F-49: both settings default to "follow the UI language", so devices
// configured before the fields existed get English names and US formats as
// soon as the UI is English, without a migration.
func TestEffectiveSpeciesLanguageAndFormatRegion(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		device                  DeviceConfig
		wantSpecies, wantRegion string
	}{
		{"defaults follow German UI", DeviceConfig{UILanguage: "de"}, "de", FormatRegionDE},
		{"defaults follow English UI", DeviceConfig{UILanguage: "en"}, "en", FormatRegionUS},
		{"explicit settings win", DeviceConfig{UILanguage: "en", SpeciesLanguage: "de", FormatRegion: "de"}, "de", FormatRegionDE},
		{"German UI with US formats", DeviceConfig{UILanguage: "de", SpeciesLanguage: "en", FormatRegion: "us"}, "en", FormatRegionUS},
		{"unknown values follow the UI", DeviceConfig{UILanguage: "en", SpeciesLanguage: "fr", FormatRegion: "uk"}, "en", FormatRegionUS},
	} {
		if got := tc.device.EffectiveSpeciesLanguage(); got != tc.wantSpecies {
			t.Errorf("%s: species language %q, want %q", tc.name, got, tc.wantSpecies)
		}
		if got := tc.device.EffectiveFormatRegion(); got != tc.wantRegion {
			t.Errorf("%s: format region %q, want %q", tc.name, got, tc.wantRegion)
		}
	}
}

func TestApplyDefaultsNormalizesLocaleSettings(t *testing.T) {
	cfg := Config{Device: DeviceConfig{SpeciesLanguage: " EN ", FormatRegion: "metric"}}
	cfg.ApplyDefaults(time.Now())
	if cfg.Device.SpeciesLanguage != "en" {
		t.Errorf("species language %q, want en", cfg.Device.SpeciesLanguage)
	}
	if cfg.Device.FormatRegion != "" {
		t.Errorf("unknown format region kept: %q", cfg.Device.FormatRegion)
	}
}
