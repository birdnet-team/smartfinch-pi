// home-layout.js — which widgets the overview shows, in which order and with
// which options (F-68), and what this device made of it (F-69).
// defaultLayout() is the only source of the standard layout; the widgets
// themselves live in the registry of home-widgets.js.
// A layout is { id, start, widgets: [{ id, visible, options }] }: the order of
// widgets is the order on the page, hidden ones are listed too. start is the
// page an address without a page opens (null: the default).
//
// A device's own layout stays in its browser: localStorage["sf.home"] =
//   { version: 1, base, start, widgets: [{ id, visible, options }] }
// base is the id of the standard layout the changes started from. This is the
// only module that touches localStorage (ui_test.go), and every access sits
// in try/catch: where the browser has no store or blocks it (some private
// modes), the standard layout applies.

import { WIDGETS } from "./home-widgets.js";

const STORAGE_KEY = "sf.home";
const VERSION = 1;

const shown = (id, options = {}) => ({ id, visible: true, options });
const hidden = (id, options = {}) => ({ id, visible: false, options });

// Everyone's own devices: numbers first, then the compact charts side by
// side (F-81), then the list and the heatmap. The hidden compact widgets sit
// with the visible ones, so switching one on puts it into that line; the
// hidden wide ones follow the heatmap.
const STANDARD = [
  shown("today"),
  shown("hours"),
  shown("weather"),
  hidden("calendar"),
  hidden("latest"),
  shown("recent", { count: 5 }),
  shown("heatmap"),
  hidden("top_species", { range: "today" }),
  hidden("first_song"),
  hidden("records"),
];

// The projector: the newest bird large, the numbers, the list.
const PROJECTOR = [
  shown("latest"),
  shown("today"),
  shown("recent", { count: 5 }),
  hidden("hours"),
  hidden("weather"),
  hidden("heatmap"),
  hidden("top_species", { range: "today" }),
  hidden("calendar"),
  hidden("first_song"),
  hidden("records"),
];

const BUILTIN = { full: STANDARD, research: STANDARD, display: PROJECTOR };

// defaultLayout is the standard layout of a preset (config.ui.preset.name);
// an unknown name gets the one of "full". Every call returns a fresh copy.
export function defaultLayout(presetName) {
  const name = Object.prototype.hasOwnProperty.call(BUILTIN, presetName) ? presetName : "full";
  return {
    id: "builtin:" + name,
    start: null,
    widgets: BUILTIN[name].map((w) => ({ id: w.id, visible: w.visible, options: { ...w.options } })),
  };
}

// readStored is what this browser keeps, or null: nothing stored, no store,
// broken JSON, or a version this code does not know.
function readStored() {
  try {
    const raw = JSON.parse(localStorage.getItem(STORAGE_KEY) || "null");
    return raw && typeof raw === "object" && raw.version === VERSION ? raw : null;
  } catch (_) {
    return null;
  }
}

// writeStored stores value (null: forgets it) and reports whether that worked.
function writeStored(value) {
  try {
    if (value) localStorage.setItem(STORAGE_KEY, JSON.stringify(value));
    else localStorage.removeItem(STORAGE_KEY);
    return true;
  } catch (_) {
    return false;
  }
}

// cleanOptions are a widget's options with a valid value each: the stored
// one, else the standard layout's, else the widget's default. Options the
// widget does not know are dropped.
function cleanOptions(def, given, standard) {
  const out = {};
  for (const [name, spec] of Object.entries(def.options || {})) {
    const value = [given, standard].map((o) => (o ? o[name] : undefined)).find((v) => spec.values.includes(v));
    out[name] = value === undefined ? spec.default : value;
  }
  return out;
}

// normalize makes a usable layout from whatever was stored: the stored
// widgets in their order, without ids the registry does not know, doubles
// and invalid option values; then the widgets the store does not list (new
// with an update) as the standard layout has them, hidden if even that does
// not name them. stored may be null or anything else; the result always has
// the standard's id.
export function normalize(stored, standard, registry) {
  const defs = new Map(registry.map((def) => [def.id, def]));
  const standardById = new Map(standard.widgets.map((w) => [w.id, w]));
  const widgets = [];
  const seen = new Set();
  const add = (id, visible, options) => {
    const def = defs.get(id);
    if (!def || seen.has(id)) return;
    seen.add(id);
    const fallback = standardById.get(id);
    widgets.push({
      id,
      visible: typeof visible === "boolean" ? visible : Boolean(fallback && fallback.visible),
      options: cleanOptions(def, options, fallback && fallback.options),
    });
  };

  const given = stored && typeof stored === "object" ? stored : {};
  for (const item of Array.isArray(given.widgets) ? given.widgets : []) {
    if (item && typeof item === "object") add(item.id, item.visible, item.options);
  }
  for (const item of standard.widgets) add(item.id, item.visible, item.options);
  for (const def of registry) add(def.id, false);

  return { id: standard.id, start: typeof given.start === "string" ? given.start : null, widgets };
}

// loadLayout is the overview of this device: its stored layout while that
// still builds on the preset's current standard, otherwise the standard.
// replaced is true exactly once after the standard changed under a stored
// layout: the stored widgets are dropped then (the start page stays), and
// the overview says so.
export function loadLayout(presetName) {
  const standard = defaultLayout(presetName);
  const stored = readStored();
  const outdated = Boolean(stored && typeof stored.base === "string" && stored.base !== standard.id);
  if (outdated) {
    writeStored(typeof stored.start === "string" ? { version: VERSION, start: stored.start } : null);
  }
  // Without a matching base only the start page counts.
  const usable = stored && stored.base !== standard.id ? { start: stored.start } : stored;
  return { ...normalize(usable, standard, WIDGETS), replaced: outdated };
}

// saveLayout stores a layout for this device. false: the browser did not
// take it, so the next page view shows the standard again.
export function saveLayout(layout) {
  return writeStored({
    version: VERSION,
    base: layout.id,
    start: layout.start || null,
    widgets: layout.widgets.map((w) => ({ id: w.id, visible: w.visible, options: { ...w.options } })),
  });
}

// resetLayout forgets everything this device stored: layout and start page.
export function resetLayout() {
  return writeStored(null);
}

// startPage is the page this device opens first (a route id), or null. The
// router decides whether the preset still shows that page.
export function startPage() {
  const stored = readStored();
  return stored && typeof stored.start === "string" ? stored.start : null;
}
