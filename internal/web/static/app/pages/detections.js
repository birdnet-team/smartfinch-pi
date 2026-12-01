// detections.js — "All Detections": the stored history, paginated, with a
// filter bar (F-65): time span, species, confidence, "with recording" and the
// order, plus the weather filter (F-48), which keeps its own state across
// pages. Everything else is in the hash query, e.g.
// "#/detections?species=Turdus%20merula&range=7d&conf=high&audio=1&sort=confidence&group=1&size=50&offset=50";
// a change writes a history entry, "back" restores the filter before it.
// The links of the heatmap and the overview (F-58: species, name, from, to)
// are the same parameters. The list has a heading per day and can fold
// neighbouring detections of one species into a row. Only one page worth of
// cards exists in the DOM at a time.

import { h, clear, fmtDate, fmtTime, localMidnight, CONFIDENCE_MIN } from "../dom.js";
import { api } from "../api.js";
import { t, tf } from "../i18n.js";
import { createDetectionCard } from "../detection.js";
import { weatherFilterBar, weatherFilter, weatherFilterSummary, weatherEnabled, localDate } from "../weather.js";
import {
  pageHeader, panel, emptyState, spinner, pager, errorPanel, filterBar, filterField, chipGroup, toggleChip,
} from "../widgets.js";

const PAGE_SIZES = [10, 20, 50];
const DEFAULT_SIZE = 20;
// Presets of the time span, in local days ending today ("" = any time).
const RANGES = ["today", "yesterday", "7d", "30d"];
const RANGE_DAYS = { today: [0, 1], yesterday: [-1, 0], "7d": [-6, 1], "30d": [-29, 1] };
// Lower bounds of the confidence filter, named like the card's badge.
const CONFIDENCES = ["high", "medium"];
const SORTS = ["newest", "oldest", "confidence"];
const MAX_SUGGESTIONS = 8;

// readQuery takes the list's state from the hash query. Anything missing or
// invalid falls back to "not filtered"; from/to (unix s) win over a preset.
function readQuery() {
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  const pick = (key, allowed) => (allowed.includes(q.get(key)) ? q.get(key) : "");
  const from = Number(q.get("from")), to = Number(q.get("to"));
  const custom = Number.isInteger(from) && Number.isInteger(to) && from > 0 && to > from;
  const size = Number(q.get("size")), offset = Number(q.get("offset"));
  return {
    species: q.get("species") || "",
    name: q.get("name") || "",
    range: custom ? "" : pick("range", RANGES),
    from: custom ? from : null,
    to: custom ? to : null,
    conf: pick("conf", CONFIDENCES),
    audio: q.get("audio") === "1",
    sort: pick("sort", SORTS) || "newest",
    group: q.get("group") === "1",
    size: PAGE_SIZES.includes(size) ? size : DEFAULT_SIZE,
    offset: Number.isInteger(offset) && offset > 0 ? offset : 0,
  };
}

// listHref is the address of a state; defaults are left out.
function listHref(state) {
  const q = new URLSearchParams();
  if (state.species) q.set("species", state.species);
  if (state.species && state.name) q.set("name", state.name);
  if (state.from != null) {
    q.set("from", state.from);
    q.set("to", state.to);
  } else if (state.range) q.set("range", state.range);
  if (state.conf) q.set("conf", state.conf);
  if (state.audio) q.set("audio", "1");
  if (state.sort !== "newest") q.set("sort", state.sort);
  if (state.group) q.set("group", "1");
  if (state.size !== DEFAULT_SIZE) q.set("size", state.size);
  if (state.offset) q.set("offset", state.offset);
  const query = q.toString();
  return "#/detections" + (query ? "?" + query : "");
}

// dayStart is local midnight, days away from today, in unix seconds.
function dayStart(days) {
  const d = new Date(localMidnight() * 1000);
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + days).getTime() / 1000;
}

// timeBounds is the state's time span as { from, to } in unix seconds
// ([from, to), at local midnight for the presets), or null for any time.
function timeBounds(state) {
  if (state.from != null) return { from: state.from, to: state.to };
  if (!state.range) return null;
  const [first, end] = RANGE_DAYS[state.range];
  return { from: dayStart(first), to: dayStart(end) };
}

const atMidnight = (d) => d.getHours() === 0 && d.getMinutes() === 0 && d.getSeconds() === 0;

// wholeDays is a from/to span of whole local days as { first, last } (Dates
// of its first and last day), or null when it starts or ends inside a day.
function wholeDays(state) {
  if (state.from == null) return null;
  const first = new Date(state.from * 1000), end = new Date(state.to * 1000);
  if (!atMidnight(first) || !atMidnight(end)) return null;
  return { first, last: new Date(end.getFullYear(), end.getMonth(), end.getDate() - 1) };
}

// timeText names the time span on its chip: the preset, a day, a span of
// days, or a span within a day as a heatmap cell links it
// ("28.10.2026, 07:00–08:00").
function timeText(state) {
  if (state.from == null) return t("detections.range." + state.range);
  const days = wholeDays(state);
  if (days) {
    return days.first.getTime() === days.last.getTime() ? fmtDate(days.first) : `${fmtDate(days.first)}–${fmtDate(days.last)}`;
  }
  const from = new Date(state.from * 1000), to = new Date(state.to * 1000);
  // An end at midnight still belongs to the day before it.
  if (localDate(from) === localDate(new Date(to.getTime() - 1000))) return `${fmtDate(from)}, ${fmtTime(from)}–${fmtTime(to)}`;
  return `${fmtDate(from)}, ${fmtTime(from)} – ${fmtDate(to)}, ${fmtTime(to)}`;
}

function confidenceText(id) {
  return tf("detections.confidence_from", { word: t("detection.confidence." + id), percent: Math.round(CONFIDENCE_MIN[id] * 100) });
}

const speciesKey = (det) => det.scientificName || det.commonName || "";

export async function render(container) {
  const state = readQuery();
  let place = "";
  try {
    const appState = await api.state();
    place = (appState.config && appState.config.runtime && appState.config.runtime.location) || "";
  } catch (_) {}

  let species = []; // all stored species, for the suggestions and the chip's name
  let loads = 0; // only the newest load may draw the list
  const openRuns = new Set(); // folded rows the user opened, kept across a reload after a delete

  // navigate puts the state into the address as a new history entry.
  // pushState fires no hashchange, so the router does not re-render; "back"
  // does, and the page is rebuilt from the address.
  function navigate() {
    if (location.hash !== listHref(state)) history.pushState(null, "", listHref(state));
  }

  // changed runs after a filter, the order or the page size changed: back to
  // the first page, a history entry, chips and list redrawn.
  function changed() {
    state.offset = 0;
    openRuns.clear();
    navigate();
    syncFields();
    bar.update();
    load();
  }

  // --- Fields of the filter bar ---------------------------------------------
  const rangeChips = chipGroup(
    [{ id: "", text: t("detections.range.all") }, ...RANGES.map((id) => ({ id, text: t("detections.range." + id) }))],
    state.range,
    (id) => { state.range = id; state.from = state.to = null; changed(); },
  );
  const dateInput = (label) => h("input", { type: "date", class: "filter-date", "aria-label": label, max: localDate(), onChange: datesChanged });
  const fromInput = dateInput(t("detections.filter.date_from"));
  const toInput = dateInput(t("detections.filter.date_to"));

  // datesChanged turns the two date fields into a span of whole local days;
  // one date alone is that day, both empty is any time.
  function datesChanged() {
    const days = [fromInput.value, toInput.value].filter(Boolean).sort();
    if (days.length === 0) {
      if (state.from == null) return;
      state.from = state.to = null;
    } else {
      const [y1, m1, d1] = days[0].split("-").map(Number);
      const [y2, m2, d2] = days[days.length - 1].split("-").map(Number);
      state.from = new Date(y1, m1 - 1, d1).getTime() / 1000;
      state.to = new Date(y2, m2 - 1, d2 + 1).getTime() / 1000;
      state.range = "";
    }
    changed();
  }

  const speciesInput = h("input", {
    type: "search", class: "filter-species", autocomplete: "off", placeholder: t("detections.filter.species_placeholder"),
    onInput: suggest,
    onKeydown: (e) => {
      if (e.key === "Enter" && suggestions.firstChild && suggestions.firstChild.dataset.key) {
        e.preventDefault();
        suggestions.firstChild.click();
      } else if (e.key === "Escape") clear(suggestions);
    },
  });
  const suggestions = h("div", { class: "filter-suggestions", role: "group", "aria-label": t("detections.filter.species_suggestions") });

  // suggest lists the stored species whose common or scientific name contains
  // what was typed; a tap makes one the filter.
  function suggest() {
    clear(suggestions);
    const typed = speciesInput.value.trim().toLocaleLowerCase();
    if (!typed) return;
    const hits = species.filter((sp) =>
      (sp.commonName || "").toLocaleLowerCase().includes(typed) || (sp.scientificName || "").toLocaleLowerCase().includes(typed));
    if (hits.length === 0) {
      suggestions.appendChild(h("span", { class: "muted", text: t("detections.filter.species_none") }));
      return;
    }
    for (const sp of hits.slice(0, MAX_SUGGESTIONS)) {
      const key = sp.scientificName || sp.commonName;
      suggestions.appendChild(h("button", {
        class: "filter-suggestion", type: "button", dataset: { key },
        onClick: () => {
          state.species = key;
          state.name = sp.commonName || sp.scientificName;
          speciesInput.value = "";
          clear(suggestions);
          changed();
          speciesInput.focus({ preventScroll: true });
        },
      }, [
        h("span", { class: "species-common", text: sp.commonName || sp.scientificName }),
        sp.scientificName && sp.commonName ? h("span", { class: "species-latin", text: sp.scientificName }) : null,
      ]));
    }
  }

  // Lowest first: "all", then the thresholds upwards.
  const confSelect = h("select", {
    class: "filter-confidence",
    onChange: (e) => { state.conf = e.target.value; changed(); },
  }, [
    h("option", { value: "", text: t("detections.confidence_all") }),
    ...[...CONFIDENCES].reverse().map((id) => h("option", { value: id, text: confidenceText(id) })),
  ]);
  const audioChip = toggleChip(t("detections.filter.audio"), state.audio, (on) => { state.audio = on; changed(); });
  const sortSelect = h("select", {
    class: "page-size",
    onChange: (e) => { state.sort = e.target.value; changed(); },
  }, SORTS.map((id) => h("option", { value: id, text: t("detections.sort." + id) })));

  // The weather filter keeps its state for the browser tab, not in the
  // address; a change goes back to the first page like any other filter.
  const weatherBar = weatherEnabled() ? weatherFilterBar(changed) : null;

  // syncFields shows the state in the fields (after a chip removed a filter).
  function syncFields() {
    rangeChips.set(state.from != null ? null : state.range);
    const days = wholeDays(state);
    fromInput.value = days ? localDate(days.first) : "";
    toInput.value = days ? localDate(days.last) : "";
    confSelect.value = state.conf;
    audioChip.set(state.audio);
    sortSelect.value = state.sort;
    sizeSelect.value = String(state.size);
    groupChip.set(state.group);
  }

  // speciesName is the filtered species as the chip names it: the name in
  // the link, else the stored one, else the key.
  function speciesName() {
    if (state.name) return state.name;
    const hit = species.find((sp) => (sp.scientificName || sp.commonName) === state.species);
    return (hit && hit.commonName) || state.species;
  }

  function activeFilters() {
    const active = [];
    // more: the filter sits behind "More filters" and counts there.
    const add = (text, clearIt, more) => active.push({ text, more, onRemove: () => { clearIt(); changed(); } });
    if (state.species) add(speciesName(), () => { state.species = state.name = ""; });
    if (state.from != null || state.range) add(timeText(state), () => { state.range = ""; state.from = state.to = null; }, state.from != null);
    if (state.conf) add(confidenceText(state.conf), () => { state.conf = ""; });
    if (state.audio) add(t("detections.filter.audio"), () => { state.audio = false; }, true);
    if (state.sort !== "newest") add(t("detections.sort." + state.sort), () => { state.sort = "newest"; }, true);
    // Its reset runs changed() itself.
    if (weatherBar && weatherFilter()) active.push({ text: weatherFilterSummary(), more: true, onRemove: () => weatherBar.reset() });
    return active;
  }

  function resetFilters() {
    state.species = state.name = state.range = state.conf = "";
    state.from = state.to = null;
    state.audio = false;
    state.sort = "newest";
    if (weatherBar && weatherFilter()) weatherBar.reset(); // runs changed()
    else changed();
  }

  // --- Toolbar: page size and folding -----------------------------------------
  const sizeSelect = h("select", {
    class: "page-size", "aria-label": t("detections.page_size"),
    onChange: (e) => { state.size = Number(e.target.value); changed(); },
  }, PAGE_SIZES.map((n) => h("option", { value: n, text: String(n) })));
  // Folding changes only how the page on screen is drawn: no request.
  const groupChip = toggleChip(t("detections.group"), state.group, (on) => {
    state.group = on;
    openRuns.clear();
    navigate();
    if (shown) draw(shown);
  });

  const bar = filterBar({
    label: t("detections.filter.label"),
    fields: [
      filterField(t("detections.filter.time"), rangeChips.element),
      filterField(t("detections.filter.species"), speciesInput, suggestions),
      filterField(t("detections.filter.confidence"), confSelect),
    ],
    more: [
      filterField(t("detections.filter.dates"), h("div", { class: "filter-dates" }, [
        h("label", { class: "toolbar-label" }, [t("detections.filter.date_from"), fromInput]),
        h("label", { class: "toolbar-label" }, [t("detections.filter.date_to"), toInput]),
      ])),
      filterField(t("detections.filter.recording"), h("div", { class: "filter-chips", role: "group" }, audioChip.element)),
      filterField(t("detections.filter.sort"), sortSelect),
      weatherBar,
    ],
    active: activeFilters,
    onReset: resetFilters,
  });
  syncFields();

  const toolbar = h("div", { class: "toolbar" }, [
    h("label", { class: "toolbar-label" }, [t("detections.page_size_label"), sizeSelect]),
    groupChip.element,
  ]);
  const list = h("div", { class: "detection-list" });
  const pagerHost = h("div", { class: "pager-host" });
  let shown = null; // the items on screen

  container.appendChild(pageHeader(t("detections.title"), t("detections.subtitle")));
  container.appendChild(panel(null, [bar.element, toolbar, list, pagerHost]));

  // The names for the suggestions; a link without "name" gets its chip text.
  api.species().then((data) => {
    species = data.species || [];
    if (state.species && !state.name) bar.update();
    suggest();
  }).catch(() => {});

  // --- List ----------------------------------------------------------------------
  const card = (det) => createDetectionCard(det, { location: place, onRemoved: () => load() });

  // dayHeading names a local day: today, yesterday, else the date.
  function dayHeading(day) {
    const text = day === localDate() ? t("detections.day.today")
      : day === localDate(new Date(dayStart(-1) * 1000)) ? t("detections.day.yesterday")
        : fmtDate(day + "T00:00:00");
    return h("h2", { class: "day-heading", text });
  }

  // runRow folds neighbouring detections of one species into a row
  // ("Blackbird ×4 · 06:02–06:40") that opens to their cards, built on first use.
  function runRow(run, id) {
    const times = run.map((det) => new Date(det.timestamp).getTime());
    const first = Math.min(...times), last = Math.max(...times);
    const span = localDate(new Date(first)) === localDate(new Date(last))
      ? `${fmtTime(first)}–${fmtTime(last)}`
      : `${fmtDate(first)}–${fmtDate(last)}`;
    const cards = h("div", { class: "detection-run-cards" });
    const fill = () => { if (!cards.firstChild) run.forEach((det) => cards.appendChild(card(det))); };
    const row = h("details", { class: "detection-run" }, [
      h("summary", { text: tf("detections.run", { name: run[0].commonName || run[0].scientificName, n: run.length, span }) }),
      cards,
    ]);
    if (openRuns.has(id)) {
      row.open = true;
      fill();
    }
    row.addEventListener("toggle", () => {
      if (row.open) {
        openRuns.add(id);
        fill();
      } else openRuns.delete(id);
    });
    return row;
  }

  // draw renders the page's items: a heading per day while the list is in
  // time order (by confidence the days are mixed), folded rows when asked.
  function draw(items) {
    clear(list);
    const byDay = state.sort !== "confidence";
    let day = null, run = [];
    const flush = () => {
      if (run.length > 1) list.appendChild(runRow(run, `${day}|${speciesKey(run[0])}|${run[0].id}`));
      else if (run.length === 1) list.appendChild(card(run[0]));
      run = [];
    };
    for (const det of items) {
      const detDay = byDay ? localDate(new Date(det.timestamp)) : null;
      if (detDay !== day) {
        flush();
        day = detDay;
        list.appendChild(dayHeading(day));
      } else if (!state.group || (run.length && speciesKey(run[0]) !== speciesKey(det))) flush();
      run.push(det);
    }
    flush();
  }

  async function load() {
    const run = ++loads;
    clear(list).appendChild(spinner(t("common.loading")));
    clear(pagerHost);
    shown = null;
    try {
      const bounds = timeBounds(state);
      const page = await api.detections(state.size, state.offset, weatherFilter(), {
        species: state.species,
        from: bounds && bounds.from,
        to: bounds && bounds.to,
        minConfidence: state.conf ? CONFIDENCE_MIN[state.conf] : 0,
        hasAudio: state.audio,
        sort: state.sort === "newest" ? "" : state.sort,
      });
      if (run !== loads) return;
      const items = page.items || [];
      // A page past the end (an old link, the last card of a page deleted):
      // show the last page there is.
      if (items.length === 0 && page.total > 0 && state.offset > 0) {
        state.offset = Math.floor((page.total - 1) / state.size) * state.size;
        history.replaceState(null, "", listHref(state));
        load();
        return;
      }
      clear(list);
      if (page.total === 0) {
        const filters = activeFilters();
        if (filters.length === 0) list.appendChild(emptyState(t("detections.empty"), t("home.empty_hint")));
        else if (filters.length === 1 && weatherFilter()) list.appendChild(emptyState(t("weather.filter_empty"), null));
        else list.appendChild(emptyState(t("detections.filter_empty"), t("detections.filter_empty_hint")));
        return;
      }
      shown = items;
      draw(items);
      pagerHost.appendChild(pager(page.total, state.size, state.offset, (newOffset) => {
        state.offset = newOffset;
        openRuns.clear();
        navigate();
        load();
      }));
    } catch (err) {
      if (run !== loads) return;
      clear(list).appendChild(errorPanel(err, load));
    }
  }

  await load();
}
