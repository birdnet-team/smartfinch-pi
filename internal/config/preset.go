package config

import "strings"

// Presets (F-45): a "project" is a versioned, named set of visibility and
// feature flags — which pages, charts, info texts, and inputs the
// station shows. A preset is NOT a data model and NOT a plugin architecture
// (vision.md E-1). Enforcement is client-side by design: presets are a
// pedagogical measure, not a security feature — security is the settings
// password (F-41, decided 2026-07-02).

// CurrentPresetSchemaVersion is the preset format version. It is embedded in
// exported preset codes (F-46) so foreign devices can detect "too new"
// presets and report a clear message instead of silently mis-importing.
const CurrentPresetSchemaVersion = 1

// Built-in preset IDs (clarification point 10, decided 2026-07-02). The ID is stored
// in the config; display names are localized in the client (i18n keys
// preset.<id>).
const (
	PresetFull     = "full"     // "Full view": everything visible
	PresetResearch = "research" // "Research yourself": species info hidden (F-50)
	PresetDisplay  = "display"  // "Display only / projector": home/live only, no inputs
)

// Preset flag names (schema v1). Unknown flags in a loaded preset are
// dropped; missing flags default to true (forward/backward compatibility).
const (
	FlagShowSpeciesInfo   = "show_species_info"   // F-50 research mode (false = hidden)
	FlagShowCharts        = "show_charts"         // statistics charts
	FlagAllowWeatherInput = "allow_weather_input" // F-47 weather entry widget
	// FlagAllowInputs gates actions in the station's UI (start analysis,
	// delete detections/audio). Off for projector use. Additive within schema
	// v1: presets without it default to true like every missing flag.
	FlagAllowInputs = "allow_inputs"
)

// knownPresetFlags is the closed set of flags schema v1 understands.
var knownPresetFlags = []string{FlagShowSpeciesInfo, FlagShowCharts, FlagAllowWeatherInput, FlagAllowInputs}

// knownPages is the full page set of the app shell in menu order. It must
// match the route definitions in nav.js (TestKnownPagesMatchNavRoutes).
var knownPages = []string{"home", "detections", "species", "statistics", "settings"}

// KnownPages returns the page set of the app shell in menu order.
func KnownPages() []string { return append([]string{}, knownPages...) }

// KnownPresetFlags returns the flags schema v1 understands.
func KnownPresetFlags() []string { return append([]string{}, knownPresetFlags...) }

// PresetConfig is the persisted preset (config schema v3+).
type PresetConfig struct {
	SchemaVersion int             `json:"preset_schema_version"`
	Name          string          `json:"name"`
	VisiblePages  []string        `json:"visible_pages"`
	Flags         map[string]bool `json:"flags"`
}

// DefaultPreset is the out-of-the-box configuration: everything visible.
func DefaultPreset() PresetConfig {
	return builtinPreset(PresetFull)
}

// BuiltinPresets returns the shipped presets in display order.
func BuiltinPresets() []PresetConfig {
	return []PresetConfig{
		builtinPreset(PresetFull),
		builtinPreset(PresetResearch),
		builtinPreset(PresetDisplay),
	}
}

// BuiltinPreset resolves a built-in preset by ID; ok is false for unknown IDs.
func BuiltinPreset(name string) (PresetConfig, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case PresetFull, PresetResearch, PresetDisplay:
		return builtinPreset(strings.ToLower(strings.TrimSpace(name))), true
	}
	return PresetConfig{}, false
}

func builtinPreset(name string) PresetConfig {
	p := PresetConfig{
		SchemaVersion: CurrentPresetSchemaVersion,
		Name:          name,
		VisiblePages:  append([]string{}, knownPages...),
		Flags: map[string]bool{
			FlagShowSpeciesInfo:   true,
			FlagShowCharts:        true,
			FlagAllowWeatherInput: true,
			FlagAllowInputs:       true,
		},
	}
	switch name {
	case PresetResearch:
		// Users look species up themselves (F-50): names stay visible,
		// info content (image/description) is hidden.
		p.Flags[FlagShowSpeciesInfo] = false
	case PresetDisplay:
		// Projector mode: live view only, no inputs. The settings page stays
		// reachable (never in the menu): the app bar shows a gear for it.
		p.VisiblePages = []string{"home"}
		p.Flags[FlagAllowWeatherInput] = false
		p.Flags[FlagShowCharts] = false
		p.Flags[FlagAllowInputs] = false
	}
	return p
}

// NormalizePreset sanitizes a loaded or imported preset in place:
// unknown flags are dropped, missing flags default to true, pages are
// filtered to the known set, and "home" is guaranteed so the shell always
// has a landing page. An empty preset becomes the default (full).
//
// NOTE: NormalizePreset intentionally does NOT reject newer schema versions
// — callers that accept external input (settings endpoint, preset import
// F-46) must check SchemaVersion against CurrentPresetSchemaVersion first
// and surface a clear, localized message.
func NormalizePreset(p *PresetConfig) {
	if p.SchemaVersion <= 0 {
		p.SchemaVersion = CurrentPresetSchemaVersion
	}
	p.Name = strings.ToLower(strings.TrimSpace(p.Name))
	if p.Name == "" {
		*p = DefaultPreset()
		return
	}

	// Pages: keep known ones in canonical order; guarantee "home".
	visible := map[string]bool{}
	for _, page := range p.VisiblePages {
		visible[strings.ToLower(strings.TrimSpace(page))] = true
	}
	pages := make([]string, 0, len(knownPages))
	for _, page := range knownPages {
		if visible[page] {
			pages = append(pages, page)
		}
	}
	if len(pages) == 0 || !containsString(pages, "home") {
		pages = append([]string{"home"}, pages...)
	}
	p.VisiblePages = pages

	// Flags: closed set, missing → true ("ignore unknown, default missing").
	flags := make(map[string]bool, len(knownPresetFlags))
	for _, flag := range knownPresetFlags {
		value, ok := p.Flags[flag]
		if !ok {
			value = true
		}
		flags[flag] = value
	}
	p.Flags = flags
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
