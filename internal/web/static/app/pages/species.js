// species.js — "Species" (F-66): the station's species. Without a path it is
// the list ("#/species?range=30d&sort=recent&q=tit"): a row per species
// with its count in the chosen time span and when it was last heard, behind
// a filter bar (F-65) with time span, search (in the browser, no request),
// order and the weather filter (F-48). With a path it is one species' page
// ("#/species/Turdus%20merula"; the key is the scientific name, else the
// common name): names, totals, the time of day over the last 30 days, the
// best recordings and the newest detections. Every species name in the app
// leads here (speciesHref in nav.js). With the analysis area the page can
// block the species; a species the species lists hide (F-26) says so and
// offers the way back.

import { h, clear, fmtDate, fmtNumber, fmtRelative, currentLocale } from "../dom.js";
import { api } from "../api.js";
import { t, tf, errorText } from "../i18n.js";
import { withLogin, can, AREAS } from "../auth.js";
import { flag, FLAGS } from "../preset.js";
import { routeVisible, speciesPath } from "../nav.js";
import { createDetectionCard, speciesInfoURL } from "../detection.js";
import { weatherFilterBar, weatherFilter, weatherFilterSummary, weatherEnabled } from "../weather.js";
import {
  pageHeader, panel, emptyState, spinner, errorPanel, filterBar, filterField, chipGroup, statTile, sparkline, choiceDialog,
} from "../widgets.js";

// Time spans of the list in local days ending today; "all" has no bounds.
const RANGES = [
  { id: "today", days: 1 },
  { id: "7d", days: 7 },
  { id: "30d", days: 30 },
  { id: "year", days: 365 },
  { id: "all", days: 0 },
];
const DEFAULT_RANGE = "all";
const SORTS = ["count", "recent", "name", "first"];
// The species page's time of day covers the last 30 local days.
const ACTIVITY_DAYS = 30;
const RECENT_COUNT = 5;

// The list the "back" link of a species page returns to: the list's last
// address while the app is open, so its filters survive the visit.
let listAddress = "#/species";

export async function render(container, { path } = {}) {
  if (path) return renderSpecies(container, path);
  return renderList(container);
}

const keyOf = (sp) => sp.scientificName || sp.commonName;
const nameOf = (sp) => sp.commonName || sp.scientificName;

// dayStart is local midnight, days away from today, in unix seconds.
function dayStart(days) {
  const d = new Date();
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + days).getTime() / 1000;
}

// rangeBounds is the list's time span as { from, to } in unix seconds, up to
// the end of today so the answer stays cached for the day; null for "all".
function rangeBounds(id) {
  const range = RANGES.find((r) => r.id === id);
  if (!range || !range.days) return null;
  return { from: dayStart(1 - range.days), to: dayStart(1) };
}

// --- List --------------------------------------------------------------------

function readQuery() {
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  return {
    range: RANGES.some((r) => r.id === q.get("range")) ? q.get("range") : DEFAULT_RANGE,
    sort: SORTS.includes(q.get("sort")) ? q.get("sort") : SORTS[0],
    q: (q.get("q") || "").trim(),
  };
}

// listHref is the address of a state; defaults are left out.
function listHref(state) {
  const q = new URLSearchParams();
  if (state.range !== DEFAULT_RANGE) q.set("range", state.range);
  if (state.sort !== SORTS[0]) q.set("sort", state.sort);
  if (state.q) q.set("q", state.q);
  const query = q.toString();
  return "#/species" + (query ? "?" + query : "");
}

// COMPARE orders the rows; ties go by name.
const byName = (a, b) => nameOf(a).localeCompare(nameOf(b), currentLocale());
const COMPARE = {
  count: (a, b) => b.count - a.count || byName(a, b),
  recent: (a, b) => new Date(b.lastSeen) - new Date(a.lastSeen) || byName(a, b),
  name: byName,
  first: (a, b) => new Date(a.firstSeen) - new Date(b.firstSeen) || byName(a, b),
};

async function renderList(container) {
  const state = readQuery();
  listAddress = listHref(state);
  let species = []; // the answer for the time span: [{ ..., row }]
  let loads = 0; // only the newest load may draw the list

  // A filter that needs new data writes a history entry; typing in the
  // search only replaces the address (no entry per letter).
  function remember(push) {
    const href = listHref(state);
    listAddress = href;
    if (location.hash === href) return;
    if (push) history.pushState(null, "", href);
    else history.replaceState(null, "", href);
  }

  const rangeChips = chipGroup(
    RANGES.map((r) => ({ id: r.id, text: t("species.range." + r.id) })),
    state.range,
    (id) => { state.range = id; remember(true); bar.update(); load(); },
  );
  const search = h("input", {
    type: "search", class: "filter-species", autocomplete: "off", value: state.q,
    placeholder: t("species.filter.search_placeholder"),
    onInput: () => { state.q = search.value.trim(); remember(false); bar.update(); draw(); },
  });
  const sortSelect = h("select", {
    class: "page-size",
    onChange: (e) => { state.sort = e.target.value; remember(true); bar.update(); draw(); },
  }, SORTS.map((id) => h("option", { value: id, text: t("species.sort." + id) })));
  sortSelect.value = state.sort;
  const weatherBar = weatherEnabled() ? weatherFilterBar(() => { bar.update(); load(); }) : null;

  function activeFilters() {
    const active = [];
    if (state.range !== DEFAULT_RANGE) {
      active.push({ text: t("species.range." + state.range), onRemove: () => { state.range = DEFAULT_RANGE; rangeChips.set(state.range); remember(true); bar.update(); load(); } });
    }
    if (state.q) {
      active.push({ text: tf("species.filter.search_chip", { q: state.q }), onRemove: () => { state.q = search.value = ""; remember(false); bar.update(); draw(); } });
    }
    if (state.sort !== SORTS[0]) {
      active.push({ text: t("species.sort." + state.sort), more: true, onRemove: () => { state.sort = sortSelect.value = SORTS[0]; remember(true); bar.update(); draw(); } });
    }
    if (weatherBar && weatherFilter()) active.push({ text: weatherFilterSummary(), more: true, onRemove: () => weatherBar.reset() });
    return active;
  }

  function resetFilters() {
    const reload = state.range !== DEFAULT_RANGE;
    state.range = DEFAULT_RANGE;
    state.sort = sortSelect.value = SORTS[0];
    state.q = search.value = "";
    rangeChips.set(state.range);
    remember(true);
    bar.update();
    if (weatherBar && weatherFilter()) weatherBar.reset(); // reloads
    else if (reload) load();
    else draw();
  }

  const bar = filterBar({
    label: t("species.filter.label"),
    fields: [
      filterField(t("species.filter.time"), rangeChips.element),
      filterField(t("species.filter.search"), search),
    ],
    more: [
      filterField(t("species.filter.sort"), sortSelect),
      weatherBar,
    ],
    active: activeFilters,
    onReset: resetFilters,
  });

  const summary = h("p", { class: "species-summary muted", role: "status" });
  const list = h("div", { class: "species-list" });
  container.appendChild(pageHeader(t("species.title"), t("species.subtitle")));
  container.appendChild(panel(null, [bar.element, summary, list]));

  // row builds a species' line once per answer; sorting and the search only
  // move or hide the existing lines.
  function row(sp) {
    const name = nameOf(sp);
    const when = sp.lastSeen ? fmtRelative(sp.lastSeen) : "";
    return h("a", {
      class: "species-row", href: speciesPath(keyOf(sp)),
      "aria-label": tf("species.row_label", { name, n: sp.count, when }),
    }, [
      h("span", { class: "activity-avatar", "aria-hidden": "true", text: name.charAt(0).toUpperCase() }),
      h("span", { class: "species-names" }, [
        h("span", { class: "species-common", text: name }),
        sp.scientificName && sp.scientificName !== name ? h("span", { class: "species-latin", text: sp.scientificName }) : null,
        when ? h("span", { class: "species-last", text: tf("species.last_seen", { when }) }) : null,
      ]),
      h("span", { class: "species-count", "aria-hidden": "true", text: fmtNumber(sp.count) }),
    ]);
  }

  // draw shows the species that match the search in the chosen order.
  function draw() {
    clear(list);
    if (species.length === 0) {
      summary.textContent = "";
      const filtered = state.range !== DEFAULT_RANGE || weatherFilter();
      list.appendChild(emptyState(t(filtered ? "species.range_empty" : "species.empty"), filtered ? null : t("home.empty_hint")));
      return;
    }
    const typed = state.q.toLocaleLowerCase();
    const shown = species
      .filter((sp) => !typed || nameOf(sp).toLocaleLowerCase().includes(typed) || (sp.scientificName || "").toLocaleLowerCase().includes(typed))
      .sort(COMPARE[state.sort]);
    const detections = shown.reduce((sum, sp) => sum + sp.count, 0);
    summary.textContent = tf("species.summary", { species: fmtNumber(shown.length), detections: fmtNumber(detections) });
    if (shown.length === 0) {
      list.appendChild(emptyState(tf("species.search_empty", { q: state.q }), null));
      return;
    }
    const rows = document.createDocumentFragment();
    for (const sp of shown) rows.appendChild(sp.row || (sp.row = row(sp)));
    list.appendChild(rows);
  }

  async function load() {
    const run = ++loads;
    summary.textContent = "";
    clear(list).appendChild(spinner(t("common.loading")));
    try {
      const data = await api.species(weatherFilter(), rangeBounds(state.range));
      if (run !== loads) return;
      species = data.species || [];
      draw();
    } catch (err) {
      if (run === loads) clear(list).appendChild(errorPanel(err, load));
    }
  }

  await load();
}

// --- Species page ----------------------------------------------------------------

async function renderSpecies(container, key) {
  const back = h("a", { class: "species-back", href: listAddress, text: t("species.back") });
  const head = h("div", { class: "species-head-host" });
  const body = h("div", { class: "species-body" });
  container.append(back, head);
  if (weatherEnabled()) container.appendChild(panel(null, weatherFilterBar(() => load())));
  container.appendChild(body);

  let loads = 0;

  async function load() {
    const run = ++loads;
    clear(body).appendChild(panel(null, spinner(t("common.loading"))));
    const filter = weatherFilter();
    const from = dayStart(1 - ACTIVITY_DAYS), to = dayStart(1);
    try {
      const [detail, activity, recent] = await Promise.all([
        api.speciesDetail(key, filter),
        flag(FLAGS.showCharts) ? api.speciesActivity(from, to, filter).catch(() => null) : null,
        api.speciesDetections(key, RECENT_COUNT, 0, filter),
      ]);
      if (run !== loads) return;
      clear(head).appendChild(speciesHead(detail, key, load));
      clear(body);
      body.appendChild(panel(null, factTiles(detail)));
      if (activity) body.appendChild(activityPanel(activity, key));
      body.appendChild(cardsPanel(t("species.best.title"), detail.best || [], t("species.best.empty"), load));
      body.appendChild(cardsPanel(t("species.recent.title"), recent.items || [], t(filter ? "weather.filter_empty" : "species.recent.empty"), load,
        routeVisible("detections") && detail.total > 0
          ? h("a", {
            class: "home-show-all",
            href: "#/detections?" + new URLSearchParams({ species: key, name: detail.commonName || key }).toString(),
            text: t("species.all_detections"),
          })
          : null));
    } catch (err) {
      if (run !== loads) return;
      if (err.status === 404) {
        clear(head).appendChild(pageHeader(key));
        clear(body).appendChild(panel(null, err.code === "species_hidden"
          ? hiddenSpecies(key, err.reason, load)
          : emptyState(t("species.not_found"), t("species.not_found_hint"))));
        return;
      }
      clear(body).appendChild(panel(null, errorPanel(err, load)));
    }
  }

  await load();
}

// hiddenSpecies explains why a species page is empty: the species lists
// (F-26) hide it. With the analysis area it offers the way back.
function hiddenSpecies(key, reason, reload) {
  const blocked = reason === "blocked";
  const box = emptyState(
    blocked ? t("species.hidden.blocked_title") : t("species.hidden.not_allowed_title"),
    blocked ? t("species.hidden.blocked_hint") : t("species.hidden.not_allowed_hint"));
  if (!flag(FLAGS.allowInputs) || !can(AREAS.analysis)) return box;
  const msg = h("p", { class: "species-action-error", role: "alert" });
  const btn = h("button", {
    class: "btn-secondary", type: "button",
    text: blocked ? t("species.hidden.unblock") : t("species.hidden.allow"),
    onClick: async () => {
      btn.disabled = true;
      msg.textContent = "";
      try {
        await withLogin(() => (blocked
          ? api.removeSpeciesListEntry("block", key)
          : api.addSpeciesListEntry("allow", key, "manual")));
        reload();
      } catch (err) {
        btn.disabled = false;
        if (err.status !== 401) msg.textContent = errorText(err);
      }
    },
  });
  box.append(btn, msg);
  return box;
}

// speciesHead names the species in the station's species language (F-31)
// and scientifically, with a placeholder picture and, unless the preset
// hides it (F-50), the link to more about the species. With inputs allowed
// and the analysis area open it offers to block the species (F-26), with
// the same choice as the detection's trash button.
function speciesHead(detail, key, reload) {
  const name = detail.commonName || detail.scientificName || key;
  const info = detail.scientificName && flag(FLAGS.showSpeciesInfo)
    ? h("a", {
      class: "detection-info-link", href: speciesInfoURL(detail.scientificName),
      target: "_blank", rel: "noopener noreferrer", text: t("detection.species_info"),
    })
    : null;
  let block = null;
  let msg = null;
  if (detail.scientificName && flag(FLAGS.allowInputs) && can(AREAS.analysis)) {
    msg = h("p", { class: "species-action-error", role: "alert" });
    block = h("button", {
      class: "btn-ghost species-block", type: "button", "aria-haspopup": "dialog", text: t("species.block"),
      onClick: async () => {
        const choice = await choiceDialog({
          title: t("detection.action_title"),
          text: name,
          choices: [{ id: "block", label: tf("detection.block", { name }), hint: t("detection.block_hint") }],
        });
        if (choice !== "block") return;
        block.disabled = true;
        msg.textContent = "";
        try {
          await withLogin(() => api.addSpeciesListEntry("block", detail.scientificName, "manual"));
          reload();
        } catch (err) {
          block.disabled = false;
          if (err.status !== 401) msg.textContent = errorText(err);
        }
      },
    });
  }
  return h("div", { class: "page-header species-head" }, [
    h("span", { class: "activity-avatar species-picture", "aria-hidden": "true", text: name.charAt(0).toUpperCase() }),
    h("div", { class: "species-head-text" }, [
      h("h1", { class: "page-title", text: name }),
      detail.scientificName && detail.scientificName !== name ? h("p", { class: "species-latin species-head-latin", text: detail.scientificName }) : null,
      info || block ? h("div", { class: "species-head-actions" }, [info, block]) : null,
      msg,
    ]),
  ]);
}

function factTiles(detail) {
  const date = (value) => (value ? fmtDate(value) : "–");
  return h("div", { class: "home-tiles", role: "group", "aria-label": t("species.facts") }, [
    statTile(t("species.stat.total"), fmtNumber(detail.total)),
    statTile(t("species.stat.first"), date(detail.firstSeen), detail.firstSeen ? fmtRelative(detail.firstSeen) : null),
    statTile(t("species.stat.last"), date(detail.lastSeen), detail.lastSeen ? fmtRelative(detail.lastSeen) : null),
    statTile(t("species.stat.days"), fmtNumber(detail.days)),
  ]);
}

// activityPanel is the species' time of day over the last 30 days as a
// sparkline (F-20 data); a species not heard in that time says so.
function activityPanel(activity, key) {
  const sp = (activity.species || []).find((s) => keyOf(s) === key);
  const content = sp
    ? [
      h("p", { class: "activity-legend muted", text: t("stats.activity.legend") + " " + tf("species.activity.count", { n: sp.count }) }),
      sparkline(sp.hours || [], activity.sun),
    ]
    : h("p", { class: "muted", text: t("species.activity.empty") });
  return panel(t("species.activity.title"), content);
}

// cardsPanel lists detections as cards; on the species' own page the name
// links nowhere. A deleted card reloads the page.
function cardsPanel(title, items, empty, reload, footer) {
  const list = h("div", { class: "detection-list" },
    items.length
      ? items.map((det) => createDetectionCard(det, { speciesLink: false, onRemoved: reload }))
      : h("p", { class: "muted", text: empty }));
  return panel(title, [list, footer]);
}
