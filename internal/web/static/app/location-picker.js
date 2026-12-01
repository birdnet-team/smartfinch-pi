// location-picker.js — choose the station's place on a map (F-32). Shared by
// the setup wizard and the settings page.
//
// The base map ships with the app (map-data.js, loaded on first use): it
// works on the station's own hotspot without internet, and the station's
// location is never sent to a tile server. The BirdNET range model needs the
// place only to 10–25 km, so outlines of countries, states, rivers and lakes
// plus the larger towns are enough to find it. Tapping the map, picking a
// town in the search and typing or pasting coordinates all set the same
// pair; the server stores it rounded to two decimals (~1 km).

import { h, clear, fmtNumber } from "./dom.js";
import { t, tf, currentLanguage } from "./i18n.js";
import { spinner } from "./widgets.js";

const WORLD = 256; // Web Mercator world width in map units
const MAX_SCALE = 320; // px per map unit: ~0.3 km per px in Central Europe
const MAX_LAT = 84;
const MIN_LAT = -60;
const TAP_SLOP = 6; // px a tap may move before it counts as a drag
const ACCURACY_KM = 12; // radius of the "this is precise enough" circle
const PLACE_VIEW_KM = 220; // view width after choosing a town
const HOME = { lat: 51.2, lon: 10.4, km: 1100 }; // Central Europe
const MAX_LABELS = 80;
const NEAR_KM = 30; // "near <town>" in the status line
const TIER_HEAD_START_KM = [15, 10, 6, 3, 0];

let pickerCount = 0;
let mapPromise = null; // decoded map, shared by all pickers of the page

export function project(lon, lat) {
  const s = Math.sin((Math.max(MIN_LAT, Math.min(MAX_LAT, lat)) * Math.PI) / 180);
  return [((lon + 180) / 360) * WORLD, (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * WORLD];
}

export function unproject(x, y) {
  const n = Math.PI - (2 * Math.PI * y) / WORLD;
  return [(x / WORLD) * 360 - 180, (180 / Math.PI) * Math.atan(Math.sinh(n))];
}

// kmPerUnit is the ground distance of one map unit at a latitude.
function kmPerUnit(lat) {
  return (40075 * Math.cos((lat * Math.PI) / 180)) / WORLD;
}

// decodeLine reads one polyline-encoded line of map-data.js (hundredths of a
// degree, lon/lat deltas) into projected map units.
export function decodeLine(str) {
  const points = [];
  let i = 0;
  const value = [0, 0];
  while (i < str.length) {
    for (let axis = 0; axis < 2; axis++) {
      let shift = 0;
      let result = 0;
      let b;
      do {
        b = str.charCodeAt(i++) - 63;
        result |= (b & 0x1f) << shift;
        shift += 5;
      } while (b >= 0x20);
      value[axis] += result & 1 ? ~(result >> 1) : result >> 1;
    }
    points.push(project(value[0] / 100, value[1] / 100));
  }
  return points;
}

function pathOf(lines, closed) {
  const n = (v) => Math.round(v * 1000) / 1000;
  return lines.map((pts) => "M" + pts.map((p) => n(p[0]) + " " + n(p[1])).join("L") + (closed ? "Z" : "")).join("");
}

// foldName makes town search ignore case, accents, ß and umlauts spelled out
// ("koln" and "koeln" find Köln). Names and queries fold the same way.
export function foldName(s) {
  return String(s).trim().toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "")
    .replace(/ß/g, "ss").replace(/([aou])e/g, "$1");
}

function loadMap() {
  if (!mapPromise) {
    mapPromise = import("./map-data.js").then(({ default: raw }) => {
      const english = currentLanguage() !== "de";
      return {
        // One path per country: fill-rule evenodd keeps enclaves and holes right.
        land: raw.countries.map((rings) => pathOf(rings.map(decodeLine), true)),
        lakes: pathOf(raw.lakes.flat().map(decodeLine), true),
        rivers: pathOf(raw.rivers.map(decodeLine), false),
        states: pathOf(raw.states.map(decodeLine), false),
        // Sorted by importance (tier), so the first match is the largest town.
        cities: raw.cities.map(([lon, lat, tier, de, en]) => ({
          lat: lat / 100,
          lon: lon / 100,
          tier,
          name: english && en ? en : de,
          keys: en ? [foldName(de), foldName(en)] : [foldName(de)],
          xy: project(lon / 100, lat / 100),
        })),
      };
    });
    mapPromise.catch(() => { mapPromise = null; }); // a later picker tries again
  }
  return mapPromise;
}

// matchTown finds a typed town among exact and prefix matches, the most
// important first; an exact name gets a head start of one and a half tiers.
// So "Freiburg" finds Freiburg im Breisgau, not the small Swiss Freiburg,
// while "Hof" stays Hof, not Hofheim.
export function matchTown(cities, query) {
  let best = null;
  let bestScore = Infinity;
  for (const town of cities) {
    const exact = town.keys.includes(query);
    if (!exact && !town.keys.some((k) => k.startsWith(query))) continue;
    const score = town.tier - (exact ? 1.5 : 0);
    if (score < bestScore) {
      best = town;
      bestScore = score;
    }
  }
  return best;
}

// parseCoordinatePair reads "lat, lon" as copied from a map (Google Maps,
// OpenStreetMap); returns [lat, lon] strings or null. Both numbers need a
// decimal point, so a single value with a decimal comma ("52,52") is pasted
// as typed instead of being split.
export function parseCoordinatePair(text) {
  const m = /(-?\d{1,3}\.\d+)(?:\s*[,;]\s*|\s+)(-?\d{1,3}\.\d+)/.exec(text || "");
  return m ? [m[1], m[2]] : null;
}

function validPoint(lat, lon) {
  return Number.isFinite(lat) && Number.isFinite(lon) && Math.abs(lat) <= 90 && Math.abs(lon) <= 180 &&
    !(Math.round(lat * 100) === 0 && Math.round(lon * 100) === 0);
}

const round2 = (v) => Math.round(v * 100) / 100;

// formatPoint renders "51,34° N, 12,37° O": numbers in the format region
// (F-49), directions in the UI language.
export function formatPoint(lat, lon) {
  return tf("location.point", {
    lat: fmtNumber(Math.abs(lat), 2),
    ns: t(lat >= 0 ? "location.north" : "location.south"),
    lon: fmtNumber(Math.abs(lon), 2),
    ew: t(lon >= 0 ? "location.east" : "location.west"),
  });
}

// buildLocationPicker returns the picker for an initial {latitude, longitude}
// (null = not set):
//   element    the DOM to insert (map, town search, coordinate fields, hints)
//   read()     {latitude, longitude} or {clearCoordinates: true} for a save;
//              throws on half a pair
//   set(l, l)  show the stored pair after a save
//   isDirty()  the fields differ from the initial or last stored pair
export function buildLocationPicker(initial = {}) {
  const id = ++pickerCount;
  let data = null;
  let point = null; // { lat, lon } shown by the marker
  let placeName = ""; // town chosen in the search
  let stored = ["", ""];
  let size = { w: 0, h: 0 };
  const view = { cx: WORLD / 2, cy: WORLD / 2, k: 1 };
  // Until the user moves the map, every resize re-fits the start view: the
  // first size seen while the page is still laying out can be far off.
  let moved = false;
  let frame = 0;

  // --- Coordinate fields (also the keyboard and screen reader path) ---------
  // step "any": coordinates pasted from a map carry six decimals.
  const coordInput = (name, min, max, placeholder) => h("input", {
    type: "number", id: name, min, max, step: "any", inputmode: "decimal", placeholder,
  });
  const latIn = coordInput("latitude", "-90", "90", "52.52");
  const lonIn = coordInput("longitude", "-180", "180", "13.40");
  for (const input of [latIn, lonIn]) {
    // Maps copy a place as one string ("52.520008, 13.404954"): pasting it
    // into either field fills both.
    input.addEventListener("paste", (e) => {
      const pair = parseCoordinatePair((e.clipboardData || window.clipboardData).getData("text"));
      if (!pair) return;
      e.preventDefault();
      [latIn.value, lonIn.value] = pair;
      fromFields(true);
    });
    input.addEventListener("input", () => fromFields(false));
  }
  const manual = h("div", { class: "loc-manual" }, [
    h("p", { class: "loc-manual-title", text: t("location.manual") }),
    h("div", { class: "field-grid" }, [
      h("div", { class: "field" }, [h("label", { for: "latitude", text: t("settings.location.latitude") }), latIn]),
      h("div", { class: "field" }, [h("label", { for: "longitude", text: t("settings.location.longitude") }), lonIn]),
    ]),
    h("p", { class: "field-hint", text: t("settings.location.coords_hint") }),
  ]);

  // --- Town search ----------------------------------------------------------
  const listId = "locPlaces" + id;
  const datalist = h("datalist", { id: listId });
  const search = h("input", {
    type: "search", id: "locSearch" + id, list: listId, autocomplete: "off", enterkeyhint: "search",
    placeholder: t("location.search_placeholder"),
  });
  const searchMsg = h("p", { class: "field-hint loc-search-msg", "aria-live": "polite" });
  search.addEventListener("change", () => findTown(false, false));
  // Picking a suggestion is an input without typing; Chrome fires no change.
  // A picked name means exactly that town.
  search.addEventListener("input", (e) => {
    if (e.inputType == null || e.inputType === "insertReplacementText") findTown(false, true);
  });
  search.addEventListener("keydown", (e) => {
    if (e.key !== "Enter") return;
    e.preventDefault(); // Enter here must not submit the surrounding form
    findTown(true, false);
  });

  // --- Map --------------------------------------------------------------------
  const statusId = "locStatus" + id;
  const world = h("g", { class: "loc-map-world" });
  const labels = h("g", { class: "loc-map-labels" });
  const marker = h("g", { class: "loc-map-marker" });
  const svg = h("svg", { class: "loc-map-svg", "aria-hidden": "true" }, [world, labels, marker]);
  const loading = h("div", { class: "loc-map-overlay" }, spinner(t("location.map_loading")));
  const wheelHint = h("div", { class: "loc-wheel-hint", hidden: true, text: t("location.wheel_hint") });
  const zoomButton = (label, text, factor) => h("button", {
    class: "loc-zoom-btn", type: "button", "aria-label": label, text,
    onClick: () => zoomAt(size.w / 2, size.h / 2, factor),
  });
  const surface = h("div", {
    class: "loc-map", tabindex: "0", role: "application",
    "aria-label": t("location.map_label"), "aria-describedby": statusId,
  }, [
    svg,
    h("div", { class: "loc-zoom" }, [zoomButton(t("location.zoom_in"), "+", 2), zoomButton(t("location.zoom_out"), "−", 0.5)]),
    h("span", { class: "loc-attribution", text: t("location.attribution") }),
    wheelHint,
    loading,
  ]);

  const status = h("span", { id: statusId });
  const clearBtn = h("button", {
    class: "loc-clear", type: "button", text: t("location.clear"),
    onClick: () => {
      latIn.value = "";
      lonIn.value = "";
      fromFields(false);
    },
  });

  const element = h("div", { class: "loc-picker" }, [
    h("p", { class: "loc-where", text: t("location.hint_where") }),
    h("div", { class: "field loc-search" }, [
      h("label", { for: "locSearch" + id, text: t("location.search_label") }),
      search,
      datalist,
      searchMsg,
    ]),
    surface,
    h("p", { class: "loc-status", "aria-live": "polite" }, [status, clearBtn]),
    h("p", { class: "field-hint", text: t("location.hint_accuracy") }),
    manual,
  ]);

  // --- View -------------------------------------------------------------------
  const minScale = () => Math.max(1, size.w / WORLD);
  const clampScale = (k) => Math.max(minScale(), Math.min(MAX_SCALE, k));

  function clampCenter() {
    view.cx = Math.max(0, Math.min(WORLD, view.cx));
    view.cy = Math.max(project(0, MAX_LAT)[1], Math.min(project(0, MIN_LAT)[1], view.cy));
  }

  function toScreen(xy) {
    return [(xy[0] - view.cx) * view.k + size.w / 2, (xy[1] - view.cy) * view.k + size.h / 2];
  }

  // measure reads the map's size; false while it is not laid out.
  function measure() {
    const r = svg.getBoundingClientRect();
    if (!r.width) return false;
    size = { w: r.width, h: r.height };
    svg.setAttribute("viewBox", `0 0 ${size.w} ${size.h}`);
    return true;
  }

  function centerOn(lat, lon, km) {
    // A search can come before the first resize callback (slow first frame).
    if (!size.w) measure();
    [view.cx, view.cy] = project(lon, lat);
    view.k = clampScale(size.w / (km / kmPerUnit(lat)));
    clampCenter();
    schedule();
  }

  function startView() {
    if (point) centerOn(point.lat, point.lon, PLACE_VIEW_KM * 3);
    else if (startsInEurope()) centerOn(HOME.lat, HOME.lon, HOME.km);
    else {
      view.cx = WORLD / 2;
      view.cy = WORLD / 2;
      view.k = minScale();
    }
  }

  function pan(dx, dy) {
    moved = true;
    view.cx -= dx / view.k;
    view.cy -= dy / view.k;
    clampCenter();
    schedule();
  }

  function zoomAt(sx, sy, factor) {
    moved = true;
    const k = clampScale(view.k * factor);
    const wx = (sx - size.w / 2) / view.k + view.cx;
    const wy = (sy - size.h / 2) / view.k + view.cy;
    view.cx = wx - (sx - size.w / 2) / k;
    view.cy = wy - (sy - size.h / 2) / k;
    view.k = k;
    clampCenter();
    schedule();
  }

  function schedule() {
    if (!frame) frame = requestAnimationFrame(draw);
  }

  function draw() {
    frame = 0;
    if (!size.w) return;
    const tx = size.w / 2 - view.cx * view.k;
    const ty = size.h / 2 - view.cy * view.k;
    world.setAttribute("transform", `matrix(${view.k} 0 0 ${view.k} ${tx} ${ty})`);
    drawLabels();
    drawMarker();
  }

  // drawLabels places the most important visible towns first and skips
  // labels that would overlap; more tiers appear as the map zooms in.
  function drawLabels() {
    clear(labels);
    if (!data) return;
    const maxTier = view.k < 6 ? 0 : view.k < 20 ? 1 : view.k < 50 ? 2 : view.k < 120 ? 3 : 4;
    const boxes = [];
    for (const town of data.cities) {
      if (town.tier > maxTier) break;
      const [sx, sy] = toScreen(town.xy);
      if (sx < -4 || sx > size.w || sy < 6 || sy > size.h - 6) continue;
      const box = [sx - 4, sy - 8, sx + 10 + town.name.length * 6.6, sy + 8];
      if (boxes.some((b) => b[0] < box[2] && box[0] < b[2] && b[1] < box[3] && box[1] < b[3])) continue;
      boxes.push(box);
      labels.append(
        h("circle", { class: "loc-town-dot", cx: sx, cy: sy, r: town.tier === 0 ? 3 : 2.4 }),
        h("text", { class: "loc-town" + (town.tier <= 1 ? " major" : ""), x: sx + 6, y: sy + 4, text: town.name }),
      );
      if (boxes.length >= MAX_LABELS) break;
    }
  }

  function drawMarker() {
    clear(marker);
    if (!point) return;
    const [sx, sy] = toScreen(project(point.lon, point.lat));
    const r = (ACCURACY_KM / kmPerUnit(point.lat)) * view.k;
    if (r > 9) marker.appendChild(h("circle", { class: "loc-accuracy", cx: sx, cy: sy, r }));
    marker.appendChild(h("circle", { class: "loc-pin", cx: sx, cy: sy, r: 7 }));
  }

  // --- Selection ----------------------------------------------------------------
  function choose(lat, lon, name) {
    moved = true;
    lat = round2(lat);
    lon = round2(lon);
    latIn.value = String(lat);
    lonIn.value = String(lon);
    point = { lat, lon };
    placeName = name || "";
    showStatus();
    schedule();
  }

  function selectAt(sx, sy) {
    const [lon, lat] = unproject((sx - size.w / 2) / view.k + view.cx, (sy - size.h / 2) / view.k + view.cy);
    if (lat > MAX_LAT || lat < MIN_LAT) return;
    choose(lat, lon, "");
  }

  // fromFields follows typed or pasted coordinates; recenter moves the map
  // to them (a paste), while typing only moves the marker.
  function fromFields(recenter) {
    const lat = Number(latIn.value);
    const lon = Number(lonIn.value);
    placeName = "";
    point = latIn.value.trim() !== "" && lonIn.value.trim() !== "" && validPoint(lat, lon) ? { lat, lon } : null;
    if (point && size.w) {
      const [sx, sy] = toScreen(project(point.lon, point.lat));
      if (recenter || sx < 0 || sx > size.w || sy < 0 || sy > size.h) centerOn(point.lat, point.lon, Math.max(PLACE_VIEW_KM, size.w / view.k * kmPerUnit(point.lat)));
    }
    showStatus();
    schedule();
  }

  // nearestTown names a town for the status line. Larger towns get a head
  // start in km, so a tap in Munich's outskirts reads "near München", not
  // the suburb next door.
  function nearestTown(lat, lon) {
    if (!data) return null;
    let best = null;
    let bestScore = Infinity;
    const kx = Math.cos((lat * Math.PI) / 180) * 111.32;
    for (const town of data.cities) {
      const km = Math.hypot((town.lon - lon) * kx, (town.lat - lat) * 110.57);
      const score = km - TIER_HEAD_START_KM[town.tier];
      if (km <= NEAR_KM && score < bestScore) {
        best = town;
        bestScore = score;
      }
    }
    return best;
  }

  function showStatus() {
    clearBtn.hidden = !point;
    if (!point) {
      status.textContent = t("location.none");
      return;
    }
    const where = formatPoint(point.lat, point.lon);
    const near = placeName ? null : nearestTown(point.lat, point.lon);
    status.textContent = placeName
      ? tf("location.selected_town", { town: placeName, point: where })
      : near
        ? tf("location.selected_near", { town: near.name, point: where })
        : tf("location.selected", { point: where });
  }

  function findTown(fromEnter, exactOnly) {
    const query = foldName(search.value);
    searchMsg.textContent = "";
    if (!query) return;
    if (!data) {
      searchMsg.textContent = t("location.map_loading");
      return;
    }
    const town = exactOnly
      ? data.cities.find((c) => c.keys.includes(query))
      : matchTown(data.cities, query);
    if (!town) {
      // "change" also fires when the field loses focus: only an explicit
      // search reports a miss.
      if (fromEnter || search.value.trim().length > 2) searchMsg.textContent = t("location.search_none");
      return;
    }
    search.value = town.name;
    choose(town.lat, town.lon, town.name);
    centerOn(town.lat, town.lon, PLACE_VIEW_KM);
  }

  // --- Input: drag to pan, tap to choose, pinch/wheel/buttons to zoom -----------
  const pointers = new Map();
  let tap = null;
  const local = (e) => {
    const r = svg.getBoundingClientRect();
    return [e.clientX - r.left, e.clientY - r.top];
  };

  surface.addEventListener("pointerdown", (e) => {
    if (e.target.closest("button") || (e.pointerType === "mouse" && e.button !== 0)) return;
    surface.setPointerCapture(e.pointerId);
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    tap = pointers.size === 1 ? { x: e.clientX, y: e.clientY } : null;
  });
  surface.addEventListener("pointermove", (e) => {
    const prev = pointers.get(e.pointerId);
    if (!prev) return;
    if (pointers.size === 1) {
      pan(e.clientX - prev.x, e.clientY - prev.y);
      if (tap && Math.hypot(e.clientX - tap.x, e.clientY - tap.y) > TAP_SLOP) tap = null;
    } else if (pointers.size === 2) {
      const other = [...pointers].find(([pid]) => pid !== e.pointerId)[1];
      const before = Math.hypot(prev.x - other.x, prev.y - other.y);
      const after = Math.hypot(e.clientX - other.x, e.clientY - other.y);
      pan((e.clientX - prev.x) / 2, (e.clientY - prev.y) / 2);
      const [mx, my] = local({ clientX: (e.clientX + other.x) / 2, clientY: (e.clientY + other.y) / 2 });
      if (before > 0) zoomAt(mx, my, after / before);
    }
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  });
  const release = (e) => {
    if (!pointers.delete(e.pointerId)) return;
    if (e.type === "pointerup" && tap && pointers.size === 0) {
      const [sx, sy] = local(e);
      selectAt(sx, sy);
    }
    if (pointers.size === 0) tap = null;
  };
  surface.addEventListener("pointerup", release);
  surface.addEventListener("pointercancel", release);
  // The wheel scrolls the page, which is long around the map; zooming takes
  // Ctrl/⌘ (a trackpad pinch arrives as Ctrl+wheel) or the buttons.
  let hintTimer = 0;
  surface.addEventListener("wheel", (e) => {
    if (!e.ctrlKey && !e.metaKey) {
      wheelHint.hidden = false;
      clearTimeout(hintTimer);
      hintTimer = setTimeout(() => { wheelHint.hidden = true; }, 1500);
      return;
    }
    e.preventDefault();
    const [sx, sy] = local(e);
    zoomAt(sx, sy, Math.exp(-e.deltaY * (e.deltaMode === 1 ? 0.05 : 0.002)));
  }, { passive: false });
  surface.addEventListener("keydown", (e) => {
    if (e.target !== surface) return;
    const step = 60;
    const actions = {
      ArrowLeft: () => pan(step, 0),
      ArrowRight: () => pan(-step, 0),
      ArrowUp: () => pan(0, step),
      ArrowDown: () => pan(0, -step),
      "+": () => zoomAt(size.w / 2, size.h / 2, 2),
      "=": () => zoomAt(size.w / 2, size.h / 2, 2),
      "-": () => zoomAt(size.w / 2, size.h / 2, 0.5),
      Enter: () => selectAt(size.w / 2, size.h / 2),
      " ": () => selectAt(size.w / 2, size.h / 2),
    };
    if (!actions[e.key]) return;
    e.preventDefault();
    actions[e.key]();
  });

  new ResizeObserver(() => {
    if (!measure()) return;
    // A moved map keeps its center while it changes size (rotation, side bar).
    if (!moved) startView();
    view.k = clampScale(view.k);
    clampCenter();
    schedule();
  }).observe(svg);

  loadMap().then((map) => {
    data = map;
    world.append(
      ...map.land.map((d) => h("path", { class: "loc-land", d, "fill-rule": "evenodd" })),
      h("path", { class: "loc-lakes", d: map.lakes }),
      h("path", { class: "loc-rivers", d: map.rivers }),
      h("path", { class: "loc-states", d: map.states }),
    );
    const seen = new Set();
    for (const town of map.cities) {
      if (seen.has(town.name)) continue;
      seen.add(town.name);
      datalist.appendChild(h("option", { value: town.name }));
    }
    loading.remove();
    showStatus();
    schedule();
  }, () => {
    clear(loading).appendChild(h("p", { class: "loc-map-error", text: t("location.map_error") }));
  });

  function setFields(lat, lon) {
    latIn.value = lat == null ? "" : String(lat);
    lonIn.value = lon == null ? "" : String(lon);
    stored = [latIn.value, lonIn.value];
    placeName = "";
    point = lat == null || lon == null ? null : { lat, lon };
    showStatus();
    schedule();
  }
  setFields(initial.latitude, initial.longitude);

  return {
    element,
    read() {
      const latText = latIn.value.trim();
      const lonText = lonIn.value.trim();
      if (latText === "" && lonText === "") return { clearCoordinates: true };
      if (latText === "" || lonText === "") throw new Error(t("settings.location.coords_incomplete"));
      return { latitude: Number(latText), longitude: Number(lonText) };
    },
    set: setFields,
    isDirty() {
      return latIn.value.trim() !== stored[0] || lonIn.value.trim() !== stored[1];
    },
  };
}

// startsInEurope opens the map over Central Europe for German UIs and
// browsers in a European time zone; elsewhere it shows the whole world.
function startsInEurope() {
  let zone = "";
  try {
    zone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch (_) {}
  return currentLanguage() === "de" || zone.startsWith("Europe/");
}
