// preset.js — the active preset's feature flags on the client (F-45). The
// server sends them in /api/state (config.ui.preset); app.js stores them once
// at bootstrap and pages ask flag(name). Presets are a pedagogical measure,
// not a security boundary — protected actions stay behind the settings
// password (F-41).

let active = { name: "full", flags: {} };

export function initPreset(preset) {
  if (preset && typeof preset === "object") {
    active = { name: preset.name || "full", flags: preset.flags || {} };
  }
  document.body.dataset.preset = active.name;
}

// flag reports whether a preset flag is on. Missing flags count as on, the
// same rule the server's NormalizePreset applies.
export function flag(name) {
  return active.flags[name] !== false;
}

export function presetName() {
  return active.name;
}

// Flag names (schema v1, mirrors internal/config/preset.go).
export const FLAGS = {
  showSpeciesInfo: "show_species_info",
  showCharts: "show_charts",
  allowInputs: "allow_inputs",
  allowWeatherInput: "allow_weather_input",
};
