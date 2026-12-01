// statistics.js — analytics: how detections change over time. The species
// list and the species pages live on their own page (F-66, pages/species.js).
// Aggregates are cached server-side; this page just renders them. Buckets
// follow the viewer's local day (api.statistics sends the UTC offset). Weeks
// follow the format region (F-49): ISO calendar weeks from Monday ("KW 43"),
// or US weeks from Sunday named by their first day ("Week of 10/18/2026").
// The weather filter (F-48) narrows all sections to matching days.
//
// Three sections, one below the other (F-67): "day" (heatmap, F-58: species
// × hour of one day with daylight and weather, live detections counted in;
// below it the dawn chorus of the same day, F-76: which species was heard
// first), "calendar" (F-77: a cell per day, coloured by detections or
// species) and "trend" (bars and table per period). The preset flag
// show_charts hides the heatmap, the calendar and the bars: then only the
// trend table is left. The sections' parameters live in the hash query
// ("#/statistics?day=2026-10-28&metric=species&period=weekly"); a change
// replaces the address, so a reload or "back" from a heatmap cell finds the
// same state. "view=day|calendar|trend" in the query (links from the
// overview) scrolls to that section. Species names lead to the species page
// (speciesHref, F-66).

import { h, clear, fmtDate, fmtDayMonth, fmtTime, currentLocale, isoWeek, weekStartsSunday } from "../dom.js";
import { api, subscribeDetections } from "../api.js";
import { t, tf } from "../i18n.js";
import { flag, FLAGS } from "../preset.js";
import { speciesHref } from "../nav.js";
import { weatherFilterBar, weatherFilter, weatherSummary, weatherEnabled, localDate } from "../weather.js";
import {
  pageHeader, panel, emptyState, spinner, errorPanel, heatmap, countLiveDetection,
  calendarGrid, firstSongList, morningWindow, noteFirstSong,
} from "../widgets.js";

const PERIODS = [
  { id: "daily", max: 14 },
  { id: "weekly", max: 12 },
  { id: "monthly", max: 12 },
  { id: "yearly", max: 6 },
];

// The sections, top to bottom; "view" in the query scrolls to one of them.
const SECTIONS = ["day", "calendar", "trend"];

// What a calendar cell shows (F-77).
const METRICS = [{ id: "detections" }, { id: "species" }];

// readQuery takes { view, period, day, metric } from the hash query. Anything
// missing or invalid falls back to the default, a day in the future to
// today; view is "" without a valid section.
function readQuery() {
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  const today = localDate();
  const day = q.get("day") || "";
  const isDay = /^\d{4}-\d{2}-\d{2}$/.test(day) && localDate(dayDate(day)) === day;
  return {
    view: SECTIONS.includes(q.get("view")) ? q.get("view") : "",
    period: PERIODS.some((p) => p.id === q.get("period")) ? q.get("period") : PERIODS[0].id,
    day: isDay && day <= today ? day : today,
    metric: METRICS.some((m) => m.id === q.get("metric")) ? q.get("metric") : METRICS[0].id,
  };
}

// stateHref is the address of the sections' parameters.
function stateHref({ period, day, metric }) {
  return "#/statistics?day=" + day + "&metric=" + metric + "&period=" + period;
}

// dayDate turns "YYYY-MM-DD" into local midnight of that day.
function dayDate(day) {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y, m - 1, d);
}

function shiftDay(day, delta) {
  const d = dayDate(day);
  d.setDate(d.getDate() + delta);
  return localDate(d);
}

export async function render(container) {
  container.appendChild(pageHeader(t("stats.title"), t("stats.subtitle")));
  if (weatherEnabled()) {
    container.appendChild(panel(null, weatherFilterBar(() => loadAll())));
  }

  const charts = flag(FLAGS.showCharts);
  const state = readQuery();
  let heat = null; // { day, species, element } of the heatmap on screen
  let song = null; // { day, species, window, element, host } of the dawn chorus under it
  // Only the newest load of a section may draw into its host.
  const loads = { day: 0, calendar: 0, trend: 0 };

  // remember puts the state into the address without a history entry and
  // without a re-render (replaceState fires no hashchange).
  function remember() {
    if (location.hash !== stateHref(state)) history.replaceState(null, "", stateHref(state));
  }
  if (location.hash.includes("?")) remember();

  // --- Sections --------------------------------------------------------------
  // Each section is a panel: title, its parameter, its content.
  const dayHost = h("div", { class: "chart-host" });
  const calendarHost = h("div", { class: "chart-host" });
  const trendHost = h("div", { class: "chart-host" });

  const prevDay = h("button", {
    class: "btn-secondary", type: "button", text: "‹", "aria-label": t("stats.heatmap.prev"),
    onClick: () => setHeatDay(shiftDay(state.day, -1)),
  });
  const nextDay = h("button", {
    class: "btn-secondary", type: "button", text: "›", "aria-label": t("stats.heatmap.next"),
    onClick: () => setHeatDay(shiftDay(state.day, 1)),
  });
  const dayInput = h("input", {
    type: "date", class: "heat-date", "aria-label": t("stats.heatmap.date_label"),
    onChange: (e) => { if (e.target.value) setHeatDay(e.target.value <= localDate() ? e.target.value : localDate()); },
  });
  const dayNav = h("div", { class: "heat-nav stats-param" }, [prevDay, dayInput, nextDay]);

  function setHeatDay(day) {
    if (day === state.day) return;
    state.day = day;
    remember();
    loadHeatmap();
  }

  const metricSwitch = segmented(t("calendar.metric_label"), METRICS, "calendar.metric.", state.metric, (id) => {
    state.metric = id;
    remember();
    loadCalendar();
  });
  const periodSwitch = segmented(t("stats.period_label"), PERIODS, "stats.period.", state.period, (id) => {
    state.period = id;
    remember();
    loadTimeline();
  });

  const sections = {};
  const section = (id, children) => {
    const el = panel(t("stats.section." + id), children, { class: "stats-panel" });
    el.id = "stats-" + id;
    el.querySelector(".panel-title").tabIndex = -1; // focus target of openDay
    sections[id] = el;
    container.appendChild(el);
  };
  if (charts) {
    section("day", [dayNav, dayHost]);
    section("calendar", [metricSwitch, calendarHost]);
  }
  section("trend", [periodSwitch, trendHost]);

  function loadAll() {
    const all = [loadTimeline()];
    if (charts) all.push(loadHeatmap(), loadCalendar());
    return Promise.all(all);
  }

  async function loadTimeline() {
    const load = ++loads.trend;
    const period = state.period;
    loading(trendHost);
    try {
      const data = await api.statistics(period, weatherFilter(), weekStartsSunday() ? "sunday" : "monday");
      if (load !== loads.trend) return;
      const cfg = PERIODS.find((p) => p.id === period);
      const buckets = (data.buckets || []).slice(0, cfg.max).reverse(); // oldest→newest
      settle(trendHost);
      if (buckets.length === 0) {
        trendHost.appendChild(emptyState(t(weatherFilter() ? "weather.filter_empty" : "stats.empty"), null));
        return;
      }
      if (charts) trendHost.appendChild(buildBars(buckets, period));
      trendHost.appendChild(buildTable(buckets, period));
    } catch (err) {
      if (load === loads.trend) settle(trendHost).appendChild(errorPanel(err, loadTimeline));
    }
  }

  // loadHeatmap shows state.day: species and hours from the activity endpoint
  // (the day's own UTC offset, so a DST day keeps its hours), the weather
  // entry of the day when there is one.
  async function loadHeatmap() {
    const load = ++loads.day;
    heat = null;
    song = null;
    const today = localDate();
    dayInput.value = state.day;
    dayInput.max = today;
    nextDay.disabled = state.day >= today;
    loading(dayHost);
    const day = state.day;
    const start = dayDate(day);
    const end = dayDate(shiftDay(day, 1));
    const noon = new Date(start.getFullYear(), start.getMonth(), start.getDate(), 12);
    const utcOffset = -noon.getTimezoneOffset();
    try {
      const [data, weather] = await Promise.all([
        api.speciesActivity(start.getTime() / 1000, end.getTime() / 1000, weatherFilter(), utcOffset),
        weatherEnabled() ? api.weather(day, day).catch(() => null) : null,
      ]);
      if (load !== loads.day) return; // a newer request owns the host
      const species = data.species || [];
      const entry = weather && (weather.days || []).find((d) => d.date === day);
      clear(dayHost); // keeps its height until the dawn chorus is in
      dayHost.appendChild(h("p", { class: "activity-legend muted" }, [
        t("stats.heatmap.legend"),
        " ",
        data.sun ? "" : t("stats.activity.no_location"),
      ]));
      if (species.length === 0) {
        dayHost.appendChild(emptyState(t(weatherFilter() ? "weather.filter_empty" : "stats.heatmap.empty"), null));
        settle(dayHost, false);
      } else {
        // openRange shows the detections of [fromHour, toHour) of the day,
        // of one species or (sp null) of all.
        const openRange = (sp, fromHour, toHour) => {
          const from = new Date(start.getFullYear(), start.getMonth(), start.getDate(), fromHour);
          const to = new Date(start.getFullYear(), start.getMonth(), start.getDate(), toHour);
          const q = new URLSearchParams();
          if (sp) {
            q.set("species", sp.scientificName || sp.commonName);
            q.set("name", sp.commonName || sp.scientificName);
          }
          q.set("from", String(from.getTime() / 1000));
          q.set("to", String(to.getTime() / 1000));
          location.hash = "#/detections?" + q.toString();
        };
        const element = heatmap(species, {
          sun: data.sun,
          weather: entry ? weatherSummary(entry) : "",
          nowHour: day === today ? new Date().getHours() : null,
          totals: true,
          speciesHref: (sp) => speciesHref(sp, { from: start.getTime() / 1000, to: end.getTime() / 1000 }),
          onCell: openRange,
          onTotalCell: (fromHour, toHour) => openRange(null, fromHour, toHour),
          onSum: (sp) => openRange(sp, 0, 24),
        });
        dayHost.appendChild(element);
        element.update();
        heat = { day, species, element };
        const songHost = h("div", { class: "first-song-host" });
        dayHost.appendChild(h("section", { class: "stats-section" }, [
          h("h3", { class: "stats-section-title", text: t("first_song.title") }),
          songHost,
        ]));
        loadFirstSong(load, day, morningWindow(start, utcOffset, data.sun), utcOffset, songHost);
      }
    } catch (err) {
      if (load === loads.day) settle(dayHost).appendChild(errorPanel(err, loadHeatmap));
    }
  }

  // loadFirstSong fills the dawn chorus under the heatmap (F-76): the
  // species of the day's morning window, asked with the day's UTC offset
  // like the heatmap, ranked by their first detection.
  async function loadFirstSong(load, day, win, utcOffset, host) {
    clear(host).appendChild(spinner(t("common.loading")));
    try {
      const data = await api.speciesActivity(win.start, win.end, weatherFilter(), utcOffset);
      if (load !== loads.day) return;
      song = { day, species: data.species || [], window: win, element: null, host };
      drawFirstSong();
      settle(dayHost, false);
    } catch (err) {
      if (load !== loads.day) return;
      settle(dayHost, false);
      clear(host).appendChild(errorPanel(err, () => loadFirstSong(load, day, win, utcOffset, host)));
    }
  }

  function drawFirstSong() {
    const { species, window: win, host } = song;
    clear(host).appendChild(h("p", { class: "activity-legend muted", text: firstSongIntro(win) }));
    if (species.length === 0) {
      song.element = null;
      host.appendChild(emptyState(t(weatherFilter() ? "weather.filter_empty" : "first_song.empty"), null));
      return;
    }
    song.element = firstSongList(species, {
      ...win,
      href: (sp) => speciesHref(sp, { from: win.start, to: win.end }),
    });
    host.appendChild(song.element);
  }

  // loadCalendar shows a cell per day (F-77) from the daily buckets, the
  // same numbers as the trend table.
  async function loadCalendar() {
    const load = ++loads.calendar;
    loading(calendarHost);
    try {
      const data = await api.statistics("daily", weatherFilter(), weekStartsSunday() ? "sunday" : "monday");
      if (load !== loads.calendar) return;
      const buckets = data.buckets || [];
      settle(calendarHost);
      if (buckets.length === 0) {
        calendarHost.appendChild(emptyState(t(weatherFilter() ? "weather.filter_empty" : "stats.empty"), null));
        return;
      }
      calendarHost.appendChild(h("p", { class: "activity-legend muted", text: t("calendar.legend") }));
      const element = calendarGrid(buckets, { metric: state.metric, onDay: openDay });
      calendarHost.appendChild(element);
      element.update(); // attached now: its width decides the weeks
    } catch (err) {
      if (load === loads.calendar) settle(calendarHost).appendChild(errorPanel(err, loadCalendar));
    }
  }

  // openDay shows a calendar cell's day in the heatmap above; the focus
  // follows to the section title, because the heatmap replaces nothing the
  // keyboard was on.
  function openDay(day) {
    state.day = day;
    remember();
    loadHeatmap();
    const title = sections.day.querySelector(".panel-title");
    sections.day.scrollIntoView({ block: "start" });
    title.focus({ preventScroll: true });
  }

  // Live detections (F-33) raise today's heatmap cell in place. With a
  // weather filter the day might not count at all, so they wait for a reload.
  function onLiveDetection(det) {
    if (!heat || heat.day !== localDate() || weatherFilter()) return;
    if (localDate(new Date(det.timestamp)) !== heat.day) return;
    if (countLiveDetection(heat.species, det)) heat.element.update();
    if (song && song.day === heat.day && noteFirstSong(song.species, det, song.window)) {
      if (song.element) song.element.update();
      else drawFirstSong();
    }
  }

  const closeEvents = subscribeDetections(onLiveDetection);
  await loadAll();
  // A link from the overview names the section it is about; the sections
  // above it have their height now.
  if (state.view && sections[state.view]) sections[state.view].scrollIntoView({ block: "start" });
  return closeEvents;
}

// loading shows the spinner in a section's host and keeps the host at its
// current height until settle(): otherwise a reload (another period, metric
// or day) makes the page shorter for a moment, and the browser pulls the
// scroll position up with it.
function loading(host) {
  host.style.minHeight = host.offsetHeight ? host.offsetHeight + "px" : "";
  clear(host).appendChild(spinner(t("common.loading")));
}

// settle releases the height held by loading(); empty (default) also clears
// the host for its new content.
function settle(host, empty = true) {
  host.style.minHeight = "";
  return empty ? clear(host) : host;
}

// segmented is a section's parameter as a segmented control (F-81): one of items is
// pressed; onPick(id) runs when another one is chosen. The texts are
// t(prefix + id).
function segmented(label, items, prefix, active, onPick) {
  const group = h("div", { class: "segmented stats-param", role: "group", "aria-label": label });
  const mark = (id) => {
    for (const btn of group.children) {
      const on = btn.dataset.id === id;
      btn.classList.toggle("active", on);
      btn.setAttribute("aria-pressed", String(on));
    }
  };
  for (const item of items) {
    group.appendChild(h("button", {
      class: "segment", type: "button", dataset: { id: item.id }, text: t(prefix + item.id),
      onClick: (e) => {
        if (e.currentTarget.classList.contains("active")) return;
        mark(item.id);
        onPick(item.id);
      },
    }));
  }
  mark(active);
  return group;
}

function buildBars(buckets, period) {
  const max = Math.max(...buckets.map((b) => b.count), 1);
  return h("div", { class: "bar-chart", "aria-hidden": "true" }, buckets.map((b) =>
    h("div", { class: "bar-col", title: `${longLabel(b.label, period)}: ${b.count}` }, [
      h("div", { class: "bar-fill-wrap" }, [
        h("span", { class: "bar-value", text: String(b.count) }),
        h("div", { class: "bar-fill", style: `height:${Math.round((b.count / max) * 100)}%` }),
      ]),
      h("div", { class: "bar-label", text: shortLabel(b.label, period) }),
    ])
  ));
}

// firstSongIntro says which window the dawn chorus covers.
function firstSongIntro(win) {
  const range = { from: fmtTime(win.start * 1000), to: fmtTime(win.end * 1000) };
  return win.sunrise != null
    ? tf("first_song.intro", { ...range, sunrise: fmtTime(win.sunrise * 1000) })
    : tf("first_song.intro_fixed", range) + " " + t("stats.activity.no_location");
}

function buildTable(buckets, period) {
  const rows = buckets.slice().reverse().map((b) =>
    h("tr", null, [
      h("td", { text: longLabel(b.label, period) }),
      h("td", { text: String(b.count) }),
      h("td", { text: String(b.species) }),
    ])
  );
  return h("table", { class: "stats-table" }, [
    h("thead", null, h("tr", null, [
      h("th", { text: t("stats.col_period") }), h("th", { text: t("stats.col_detections") }), h("th", { text: t("stats.col_species") }),
    ])),
    h("tbody", null, rows),
  ]);
}

// Bucket labels from the API: "2026-06-11" (daily), "2026-06-08" (weekly:
// the week's first day), "2026-06" (monthly), "2026" (yearly). Month names
// follow the UI language, numeric dates the format region.
function labelDate(label) {
  const [y, m, d] = label.split("-").map(Number);
  return new Date(y, (m || 1) - 1, d || 1);
}

function shortLabel(label, period) {
  if (period === "daily") return fmtDayMonth(labelDate(label));
  if (period === "weekly") {
    if (weekStartsSunday()) return fmtDayMonth(labelDate(label));
    return tf("stats.week_short", { n: isoWeek(labelDate(label)).week });
  }
  if (period === "monthly") return labelDate(label).toLocaleDateString(currentLocale(), { month: "short" });
  return label;
}

function longLabel(label, period) {
  if (period === "daily") return fmtDate(labelDate(label));
  if (period === "weekly") {
    if (weekStartsSunday()) return tf("stats.week_of", { date: fmtDate(labelDate(label)) });
    const { week, year } = isoWeek(labelDate(label));
    return tf("stats.week_long", { n: week, year });
  }
  if (period === "monthly") return labelDate(label).toLocaleDateString(currentLocale(), { month: "long", year: "numeric" });
  return label;
}
