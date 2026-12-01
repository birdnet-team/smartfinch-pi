package config

import "testing"

func TestBuiltinPresetsShape(t *testing.T) {
	presets := BuiltinPresets()
	if len(presets) != 3 {
		t.Fatalf("expected 3 built-in presets, got %d", len(presets))
	}
	byName := map[string]PresetConfig{}
	for _, p := range presets {
		if p.SchemaVersion != CurrentPresetSchemaVersion {
			t.Fatalf("preset %q has schema version %d", p.Name, p.SchemaVersion)
		}
		byName[p.Name] = p
	}

	full := byName[PresetFull]
	if len(full.VisiblePages) != 5 || !full.Flags[FlagShowSpeciesInfo] {
		t.Fatalf("full preset must show everything: %+v", full)
	}
	research := byName[PresetResearch]
	if research.Flags[FlagShowSpeciesInfo] {
		t.Fatalf("research preset must hide species info: %+v", research)
	}
	if len(research.VisiblePages) != 5 {
		t.Fatalf("research preset keeps all pages: %+v", research)
	}
	display := byName[PresetDisplay]
	if len(display.VisiblePages) != 1 || display.VisiblePages[0] != "home" {
		t.Fatalf("display preset must show home only: %+v", display)
	}
	if display.Flags[FlagAllowWeatherInput] || display.Flags[FlagAllowInputs] {
		t.Fatalf("display preset must not allow inputs: %+v", display)
	}
	if !full.Flags[FlagAllowInputs] || !research.Flags[FlagAllowInputs] {
		t.Fatal("full and research presets keep inputs (start analysis, delete)")
	}
}

func TestNormalizePresetSanitizes(t *testing.T) {
	p := PresetConfig{
		Name:         "  Custom-Projekt  ",
		VisiblePages: []string{"statistics", "bogus-page", "HOME"},
		Flags: map[string]bool{
			FlagShowSpeciesInfo: false,
			"unknown_flag":      true,
		},
	}
	NormalizePreset(&p)

	if p.SchemaVersion != CurrentPresetSchemaVersion {
		t.Fatalf("schema version not defaulted: %d", p.SchemaVersion)
	}
	if p.Name != "custom-projekt" {
		t.Fatalf("name not normalized: %q", p.Name)
	}
	// Unknown page dropped, order canonical, home kept.
	if len(p.VisiblePages) != 2 || p.VisiblePages[0] != "home" || p.VisiblePages[1] != "statistics" {
		t.Fatalf("pages not sanitized: %v", p.VisiblePages)
	}
	// Unknown flag dropped, missing flags default to true, explicit false kept.
	if _, exists := p.Flags["unknown_flag"]; exists {
		t.Fatal("unknown flag must be dropped")
	}
	if p.Flags[FlagShowSpeciesInfo] || !p.Flags[FlagShowCharts] || !p.Flags[FlagAllowWeatherInput] || !p.Flags[FlagAllowInputs] {
		t.Fatalf("flags not defaulted correctly: %v", p.Flags)
	}
}

func TestNormalizePresetGuaranteesHome(t *testing.T) {
	p := PresetConfig{Name: "custom", VisiblePages: []string{"settings"}}
	NormalizePreset(&p)
	if p.VisiblePages[0] != "home" {
		t.Fatalf("home must always be visible: %v", p.VisiblePages)
	}
}

func TestNormalizePresetEmptyBecomesDefault(t *testing.T) {
	p := PresetConfig{}
	NormalizePreset(&p)
	if p.Name != PresetFull || len(p.VisiblePages) != 5 {
		t.Fatalf("empty preset must become the default: %+v", p)
	}
}

// v2 → v3 migration: legacy configs get the default preset and behave as
// before (everything visible).
func TestMigrateVersion2To3AddsDefaultPreset(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), `{
		"version": 2,
		"setup_completed": true,
		"device": {"hostname": "garden-finch", "ui_language": "en"}
	}`)

	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatalf("load v2 config: %v", err)
	}
	if cfg.Version != CurrentVersion {
		t.Fatalf("version not migrated: got %d, want %d", cfg.Version, CurrentVersion)
	}
	if cfg.Preset.Name != PresetFull || len(cfg.Preset.VisiblePages) != 5 {
		t.Fatalf("default preset not applied: %+v", cfg.Preset)
	}
	// Untouched values survive.
	if cfg.Device.UILanguage != "en" {
		t.Fatalf("migration corrupted ui_language: %q", cfg.Device.UILanguage)
	}
}
