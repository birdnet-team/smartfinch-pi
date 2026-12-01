package web

import (
	"encoding/json"
	"net/http"
	"testing"
)

// F-45: fresh devices run the "full" preset — everything visible.
func TestStateDefaultsToFullPreset(t *testing.T) {
	ts, _ := newServerWithTranslator(t)

	state := getState(t, ts.URL)
	if state.Config.UI.Preset.Name != "full" {
		t.Fatalf("default preset: got %q, want full", state.Config.UI.Preset.Name)
	}
	if len(state.Config.UI.VisiblePages) != 5 {
		t.Fatalf("default preset must expose all pages: %v", state.Config.UI.VisiblePages)
	}
	if !state.Config.UI.Preset.Flags["show_species_info"] {
		t.Fatalf("default flags must be true: %v", state.Config.UI.Preset.Flags)
	}
}

// Applying a built-in preset changes visiblePages and flags without restart.
func TestApplyBuiltinPresetFiltersPages(t *testing.T) {
	ts, store := newServerWithTranslator(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/preset", map[string]any{"name": "display"}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("apply display preset: status %d", resp.StatusCode)
	}

	state := getState(t, ts.URL)
	if state.Config.UI.Preset.Name != "display" {
		t.Fatalf("preset not applied: %q", state.Config.UI.Preset.Name)
	}
	if len(state.Config.UI.VisiblePages) != 1 || state.Config.UI.VisiblePages[0] != "home" {
		t.Fatalf("display preset must expose home only: %v", state.Config.UI.VisiblePages)
	}
	if cfg, _ := store.Load(); cfg.Preset.Name != "display" {
		t.Fatalf("preset not persisted: %+v", cfg.Preset)
	}

	// Switch back works the same way (acceptance: change without restart).
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/preset", map[string]any{"name": "research"}, nil, "")
	resp.Body.Close()
	state = getState(t, ts.URL)
	if state.Config.UI.Preset.Flags["show_species_info"] {
		t.Fatalf("research preset must hide species info: %v", state.Config.UI.Preset.Flags)
	}
	if len(state.Config.UI.VisiblePages) != 5 {
		t.Fatalf("research preset keeps all pages: %v", state.Config.UI.VisiblePages)
	}
}

// A custom preset is normalized: unknown pages/flags dropped, home ensured.
func TestApplyCustomPresetNormalizes(t *testing.T) {
	ts, _ := newServerWithTranslator(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/preset", map[string]any{
		"name":          "mein-projekt",
		"schemaVersion": 1,
		"visiblePages":  []string{"detections", "bogus"},
		"flags":         map[string]bool{"show_species_info": false, "made_up": true},
	}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("apply custom preset: status %d", resp.StatusCode)
	}

	state := getState(t, ts.URL)
	pages := state.Config.UI.VisiblePages
	if len(pages) != 2 || pages[0] != "home" || pages[1] != "detections" {
		t.Fatalf("custom preset pages not normalized: %v", pages)
	}
	if _, exists := state.Config.UI.Preset.Flags["made_up"]; exists {
		t.Fatalf("unknown flag must be dropped: %v", state.Config.UI.Preset.Flags)
	}
}

// Presets from a newer schema are rejected with a clear error code — never
// silently part-imported (acceptance F-45/F-46 groundwork).
func TestApplyPresetRejectsNewerSchema(t *testing.T) {
	ts, _ := newServerWithTranslator(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/preset", map[string]any{
		"name":          "future",
		"schemaVersion": 99,
		"visiblePages":  []string{"home"},
	}, nil, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("newer schema: status %d, want 400", resp.StatusCode)
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "preset_too_new" {
		t.Fatalf("expected error code preset_too_new, got %q", body.Code)
	}
}

func TestApplyPresetRejectsUnknownName(t *testing.T) {
	ts, _ := newServerWithTranslator(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/preset", map[string]any{"name": "does-not-exist"}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown preset: status %d, want 400", resp.StatusCode)
	}
}

// GET /api/presets lists the three shipped presets plus the active one.
func TestPresetListEndpoint(t *testing.T) {
	ts, _ := newServerWithTranslator(t)

	var list struct {
		SchemaVersion int `json:"schemaVersion"`
		Presets       []struct {
			Name         string   `json:"name"`
			VisiblePages []string `json:"visiblePages"`
		} `json:"presets"`
		Active struct {
			Name string `json:"name"`
		} `json:"active"`
	}
	getJSON(t, ts.URL+"/api/presets", &list)
	if len(list.Presets) != 3 {
		t.Fatalf("expected 3 built-in presets, got %d", len(list.Presets))
	}
	if list.Active.Name != "full" {
		t.Fatalf("active preset: got %q, want full", list.Active.Name)
	}
	if list.SchemaVersion != 1 {
		t.Fatalf("schema version: got %d", list.SchemaVersion)
	}
}
