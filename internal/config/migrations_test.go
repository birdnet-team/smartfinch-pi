package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfigFile persists raw JSON as the store's config file.
func writeConfigFile(t *testing.T, dir, raw string) string {
	t.Helper()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A persisted version-1 config is transformed to the current schema on load.
func TestMigrateVersion1To2AddsUILanguage(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{
		"version": 1,
		"setup_completed": true,
		"device": {"hostname": "garden-finch"},
		"runtime": {"record_seconds": 30}
	}`)

	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatalf("load v1 config: %v", err)
	}
	if cfg.Version != CurrentVersion {
		t.Fatalf("version not migrated: got %d, want %d", cfg.Version, CurrentVersion)
	}
	if cfg.Device.UILanguage != DefaultUILanguage {
		t.Fatalf("ui_language not defaulted: got %q, want %q", cfg.Device.UILanguage, DefaultUILanguage)
	}
	// Existing values must survive the migration untouched.
	if cfg.Device.Hostname != "garden-finch" || !cfg.SetupCompleted {
		t.Fatalf("migration corrupted existing values: %+v", cfg)
	}
}

// A config without any version field (pre-versioning era) is treated as v1.
func TestMigrateUnversionedConfigTreatedAsV1(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{"device": {"hostname": "old-finch"}}`)

	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatalf("load unversioned config: %v", err)
	}
	if cfg.Version != CurrentVersion {
		t.Fatalf("version not migrated: got %d, want %d", cfg.Version, CurrentVersion)
	}
	if cfg.Device.UILanguage != DefaultUILanguage {
		t.Fatalf("ui_language not defaulted: got %q", cfg.Device.UILanguage)
	}
}

// Migration steps must be idempotent: loading, saving, and reloading a
// migrated config must not change it again.
func TestMigrateIsIdempotentAcrossSaveReload(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{"version": 1, "device": {"hostname": "garden-finch", "ui_language": "en"}}`)
	store := NewStore(path)

	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	// A v1 file that already carries a value (e.g. hand-edited) keeps it.
	if cfg.Device.UILanguage != "en" {
		t.Fatalf("migration must not overwrite existing ui_language, got %q", cfg.Device.UILanguage)
	}

	if _, err := store.Save(func(*Config) error { return nil }); err != nil {
		t.Fatal(err)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Version != CurrentVersion || reloaded.Device.UILanguage != "en" {
		t.Fatalf("reload after save changed migrated values: %+v", reloaded.Device)
	}
}

// Configs from a newer schema (downgrade) are not touched by Migrate.
func TestMigrateLeavesNewerVersionsUntouched(t *testing.T) {
	cfg := Config{Version: CurrentVersion + 1}
	if cfg.Migrate() {
		t.Fatal("Migrate must not modify configs from a newer schema")
	}
	if cfg.Version != CurrentVersion+1 {
		t.Fatalf("version was downgraded: %d", cfg.Version)
	}
}

// The migration list itself must stay ordered and gapless up to CurrentVersion
// — this guards against a forgotten migration entry after a version bump.
func TestMigrationListCoversCurrentVersion(t *testing.T) {
	expected := 2
	for _, m := range migrations {
		if m.toVersion != expected {
			t.Fatalf("migrations must be ascending and gapless: got step to %d, want %d", m.toVersion, expected)
		}
		expected++
	}
	if expected-1 != CurrentVersion {
		t.Fatalf("missing migration: last step reaches %d, CurrentVersion is %d", expected-1, CurrentVersion)
	}
}

func TestNormalizeUILanguage(t *testing.T) {
	cases := map[string]string{
		"de": "de", "en": "en", "EN": "en", " De ": "de",
		"": DefaultUILanguage, "fr": DefaultUILanguage, "klingon": DefaultUILanguage,
	}
	for in, want := range cases {
		if got := NormalizeUILanguage(in); got != want {
			t.Fatalf("NormalizeUILanguage(%q) = %q, want %q", in, got, want)
		}
	}
}

// JSON round-trip: the persisted field name is stable (ui_language).
func TestUILanguagePersistsAsSnakeCase(t *testing.T) {
	data, err := json.Marshal(DefaultConfig(timeNowUTC()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"ui_language":"de"`) {
		t.Fatalf("marshalled config missing ui_language field: %s", string(data))
	}
}

// v3 → v4: the old DefaultConfig runtime triple (30 s / 0 s / 0.2, the swap
// thrashing combination from architecture.md §8) is replaced by the unified
// defaults; values the operator changed survive.
func TestMigrateV3ReplacesUntouchedLegacyRuntimeDefaults(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{
		"version": 3,
		"setup_completed": true,
		"runtime": {"record_seconds": 30, "pause_seconds": 0, "confidence_threshold": 0.2, "analysis_enabled": true}
	}`)
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	r := cfg.Runtime
	if r.RecordSeconds != DefaultRecordSeconds || r.PauseSeconds != DefaultPauseSeconds || r.ConfidenceThreshold != DefaultConfidenceThreshold {
		t.Fatalf("legacy defaults not replaced: %+v", r)
	}
	if !r.AnalysisEnabled {
		t.Fatal("migration must not touch analysis_enabled")
	}

	custom := writeConfigFile(t, t.TempDir(), `{
		"version": 3,
		"runtime": {"record_seconds": 30, "pause_seconds": 0, "confidence_threshold": 0.5}
	}`)
	cfg, err = NewStore(custom).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Runtime.RecordSeconds != 30 || cfg.Runtime.PauseSeconds != 0 || cfg.Runtime.ConfidenceThreshold != 0.5 {
		t.Fatalf("customized runtime values were overwritten: %+v", cfg.Runtime)
	}
}

// v4 → v5 set the repeat cooldown to 60 s, v8 turns that default off again;
// existing devices keep birds-only (group switches off).
func TestMigrateV4EndsWithRepeatCooldownOff(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{"version": 4, "runtime": {"record_seconds": 15, "pause_seconds": 5, "confidence_threshold": 0.7}}`)
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Runtime.RepeatCooldownSeconds != 0 {
		t.Fatalf("repeat cooldown = %d, want 0", cfg.Runtime.RepeatCooldownSeconds)
	}
	if cfg.Runtime.IncludeMammals || cfg.Runtime.IncludeInsects || cfg.Runtime.IncludeAmphibians {
		t.Fatal("animal groups must default to off")
	}

	// An explicit 0 in a current config stays 0 (store every window).
	off := writeConfigFile(t, t.TempDir(), `{"version": 5, "runtime": {"repeat_cooldown_seconds": 0}}`)
	cfg, err = NewStore(off).Load()
	if err != nil || cfg.Runtime.RepeatCooldownSeconds != 0 {
		t.Fatalf("explicit 0 not kept: %d err=%v", cfg.Runtime.RepeatCooldownSeconds, err)
	}
}

// v5 → v6: the fixed 500-clip cap (~144 MB) evicted rare species within
// hours. Devices on that default switch to the free-space reserve; a count the
// operator chose stays, and an age of 0 (which acted as 14 days) keeps doing
// so.
func TestMigrateVersion5To6SwitchesToFreeSpaceReserve(t *testing.T) {
	for _, tc := range []struct {
		name               string
		maxClips, days     int
		wantClips, wantDay int
	}{
		// Load runs every later step too: v12 → v13 lifts the old 14 days.
		{"old default", 500, 14, 0, 0},
		{"operator's count", 2000, 30, 2000, 30},
		{"zero age acted as default", 500, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfigFile(t, t.TempDir(), fmt.Sprintf(`{
				"version": 5,
				"runtime": {"record_seconds": 15, "audio_max_clips": %d, "audio_retention_days": %d}
			}`, tc.maxClips, tc.days))
			cfg, err := NewStore(path).Load()
			if err != nil {
				t.Fatal(err)
			}
			r := cfg.Runtime
			if r.AudioMaxClips != tc.wantClips || r.AudioRetentionDays != tc.wantDay || r.AudioMinFreePercent != DefaultAudioMinFreePercent {
				t.Fatalf("migrated runtime: clips %d, days %d, reserve %d%%", r.AudioMaxClips, r.AudioRetentionDays, r.AudioMinFreePercent)
			}
		})
	}
}

// Since v6, 0 days / 0 clips are explicit choices ("no cap") that survive a
// reload; before, ApplyDefaults silently turned them back into 14 / 500.
func TestZeroRetentionCapsSurviveReload(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{
		"version": 6,
		"runtime": {"record_seconds": 15, "audio_max_clips": 0, "audio_retention_days": 0, "audio_min_free_percent": 20}
	}`)
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if r := cfg.Runtime; r.AudioMaxClips != 0 || r.AudioRetentionDays != 0 || r.AudioMinFreePercent != 20 {
		t.Fatalf("explicit caps changed on load: %+v", r)
	}
}

// v6 → v7 (F-32): the range filter is switched on for existing devices, but
// stays without effect until coordinates are entered; the site name keeps
// its field.
func TestMigrateVersion6To7AddsRangeFilter(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{
		"version": 6,
		"runtime": {"record_seconds": 15, "location": "Gartenhaus"}
	}`)
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	r := cfg.Runtime
	if !r.RangeFilterEnabled || r.RangeFilterThreshold != DefaultRangeFilterThreshold {
		t.Fatalf("range filter after migration: enabled %v, threshold %v", r.RangeFilterEnabled, r.RangeFilterThreshold)
	}
	// Stored detections stay visible unless the operator opts in.
	if r.RangeFilterHideStored {
		t.Fatal("hiding stored detections must be off after migration")
	}
	if _, _, ok := r.Coordinates(); ok {
		t.Fatal("migration must not invent coordinates")
	}
	if r.Location != "Gartenhaus" {
		t.Fatalf("site name = %q, want it kept", r.Location)
	}
}

// v7 → v8: the old default cooldown of 60 s is switched off; a value the
// operator chose stays.
func TestMigrateVersion7To8TurnsDefaultCooldownOff(t *testing.T) {
	for _, tc := range []struct{ from, want int }{{60, 0}, {120, 120}, {0, 0}} {
		path := writeConfigFile(t, t.TempDir(), fmt.Sprintf(`{
			"version": 7,
			"runtime": {"record_seconds": 15, "repeat_cooldown_seconds": %d}
		}`, tc.from))
		cfg, err := NewStore(path).Load()
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Runtime.RepeatCooldownSeconds; got != tc.want {
			t.Fatalf("cooldown %d migrated to %d, want %d", tc.from, got, tc.want)
		}
	}

	// From v8 on a chosen 60 s stays.
	kept := writeConfigFile(t, t.TempDir(), `{"version": 8, "runtime": {"record_seconds": 15, "repeat_cooldown_seconds": 60}}`)
	cfg, err := NewStore(kept).Load()
	if err != nil || cfg.Runtime.RepeatCooldownSeconds != 60 {
		t.Fatalf("cooldown 60 changed on load: %d err=%v", cfg.Runtime.RepeatCooldownSeconds, err)
	}
}

// From v7 on a switched-off filter stays off.
func TestRangeFilterDisabledSurvivesReload(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{
		"version": 7,
		"runtime": {"record_seconds": 15, "range_filter_enabled": false, "range_filter_threshold": 0.1, "range_filter_hide_stored": true}
	}`)
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Runtime.RangeFilterEnabled || cfg.Runtime.RangeFilterThreshold != 0.1 || !cfg.Runtime.RangeFilterHideStored {
		t.Fatalf("range filter changed on load: %+v", cfg.Runtime)
	}
}

// v8 → v9 keeps the weather feature on; from v9 on "off" stays off.
func TestMigrateVersion8To9EnablesWeather(t *testing.T) {
	old := writeConfigFile(t, t.TempDir(), `{"version": 8, "runtime": {"record_seconds": 15}}`)
	cfg, err := NewStore(old).Load()
	if err != nil || !cfg.Runtime.WeatherEnabled {
		t.Fatalf("weather not enabled by migration: %v err=%v", cfg.Runtime.WeatherEnabled, err)
	}

	off := writeConfigFile(t, t.TempDir(), `{"version": 9, "runtime": {"record_seconds": 15, "weather_enabled": false}}`)
	cfg, err = NewStore(off).Load()
	if err != nil || cfg.Runtime.WeatherEnabled {
		t.Fatalf("weather switched back on during load: %v err=%v", cfg.Runtime.WeatherEnabled, err)
	}
}

// v9 → v10 renames the untouched default hotspot SSID. An applied hotspot and
// an SSID the operator chose stay as they are.
func TestMigrateVersion9To10RenamesDefaultHotspotSSID(t *testing.T) {
	cases := []struct {
		name, hotspot, want string
	}{
		{"never applied", `{"ssid": "SmartFinch-Pi-Hotspot"}`, DefaultHotspotSSID},
		{"applied", `{"ssid": "SmartFinch-Pi-Hotspot", "last_apply_status": "ok"}`, LegacyHotspotSSID},
		{"custom", `{"ssid": "Garden-AP"}`, "Garden-AP"},
	}
	for _, tc := range cases {
		path := writeConfigFile(t, t.TempDir(), `{"version": 9, "runtime": {"record_seconds": 15}, "network": {"hotspot": `+tc.hotspot+`}}`)
		cfg, err := NewStore(path).Load()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if cfg.Network.Hotspot.SSID != tc.want {
			t.Fatalf("%s: ssid = %q, want %q", tc.name, cfg.Network.Hotspot.SSID, tc.want)
		}
	}
}

// v10 → v11 persists the retention the service unit used to force; from v11
// on "off" stays off, since no environment override remains.
func TestMigrateVersion10To11KeepsAudioRetention(t *testing.T) {
	old := writeConfigFile(t, t.TempDir(), `{"version": 10, "runtime": {"record_seconds": 15, "retain_audio": false}}`)
	cfg, err := NewStore(old).Load()
	if err != nil || !cfg.Runtime.RetainAudio {
		t.Fatalf("retention not kept by migration: %v err=%v", cfg.Runtime.RetainAudio, err)
	}

	off := writeConfigFile(t, t.TempDir(), `{"version": 11, "runtime": {"record_seconds": 15, "retain_audio": false}}`)
	cfg, err = NewStore(off).Load()
	if err != nil || cfg.Runtime.RetainAudio {
		t.Fatalf("retention switched back on during load: %v err=%v", cfg.Runtime.RetainAudio, err)
	}
}

// v11 → v12: stored presets that show the statistics get the species page
// (F-66), in menu order; a preset without the statistics (projector) stays
// as it was.
func TestMigrateVersion11To12AddsSpeciesPage(t *testing.T) {
	custom := writeConfigFile(t, t.TempDir(), `{"version": 11, "preset": {"preset_schema_version": 1, "name": "projekt",
		"visible_pages": ["home", "statistics", "settings"], "flags": {"show_charts": false}}}`)
	cfg, err := NewStore(custom).Load()
	if err != nil {
		t.Fatalf("load v11 config: %v", err)
	}
	want := []string{"home", "species", "statistics", "settings"}
	if strings.Join(cfg.Preset.VisiblePages, ",") != strings.Join(want, ",") {
		t.Fatalf("visible pages: got %v, want %v", cfg.Preset.VisiblePages, want)
	}
	if cfg.Preset.Flags[FlagShowCharts] {
		t.Fatal("migration changed a flag")
	}

	full := writeConfigFile(t, t.TempDir(), `{"version": 11, "preset": {"preset_schema_version": 1, "name": "full",
		"visible_pages": ["home", "statistics", "detections", "settings"]}}`)
	if cfg, err = NewStore(full).Load(); err != nil || len(cfg.Preset.VisiblePages) != 5 {
		t.Fatalf("full preset: pages %v err=%v", cfg.Preset.VisiblePages, err)
	}

	for _, pages := range []string{`["home"]`, `["home", "detections", "settings"]`} {
		path := writeConfigFile(t, t.TempDir(), `{"version": 11, "preset": {"preset_schema_version": 1, "name": "display",
			"visible_pages": `+pages+`}}`)
		cfg, err := NewStore(path).Load()
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		for _, page := range cfg.Preset.VisiblePages {
			if page == "species" {
				t.Fatalf("pages %s: species added without statistics: %v", pages, cfg.Preset.VisiblePages)
			}
		}
	}
}

// v12 → v13: the age cap is off by default. Devices still on the old default
// of 14 days drop it; an age the operator chose and an explicit 0 stay.
func TestMigrateVersion12To13DropsDefaultAgeCap(t *testing.T) {
	for _, tc := range []struct {
		name          string
		days, wantDay int
	}{
		{"old default", 14, DefaultAudioRetentionDays},
		{"operator's age", 30, 30},
		{"already off", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfigFile(t, t.TempDir(), fmt.Sprintf(`{
				"version": 12,
				"runtime": {"record_seconds": 15, "audio_retention_days": %d, "audio_max_clips": 800}
			}`, tc.days))
			cfg, err := NewStore(path).Load()
			if err != nil {
				t.Fatal(err)
			}
			if r := cfg.Runtime; r.AudioRetentionDays != tc.wantDay || r.AudioMaxClips != 800 {
				t.Fatalf("migrated runtime: days %d, clips %d", r.AudioRetentionDays, r.AudioMaxClips)
			}
		})
	}
}
