// home-widgets.js — the building blocks of the overview (F-68): the widget
// registry, the context that shares data and live detections between
// widgets, and mountWidgets(), which puts a layout (home-layout.js) on the
// page. A registry entry is
//   { id, title, size, flags, options, available, render(host, ctx, options) }
// title() is a function with a literal t("…") call, so the i18n key test
// finds the key. size (F-81): "compact" widgets need little room and stand
// side by side with the compact ones next to them in the layout; without it
// a widget takes the whole width. flags: preset flags that must all be on. options: { name: { values, default, label, text } };
// label() and text(value) name an option and its values in the edit mode
// (F-69). available(): false keeps the widget off the page (weather switched
// off). render() draws into host and may return a cleanup function. A widget
// without data hides itself and comes back when data arrives. Species names
// lead to the species page (speciesHref in nav.js, F-66).

import { h, clear, localMidnight, weekStartsSunday } from "./dom.js";
import { api, subscribeDetections } from "./api.js";
import { t, tf } from "./i18n.js";
import { can, AREAS } from "./auth.js";
import { flag, FLAGS } from "./preset.js";
import { speciesHref } from "./nav.js";
import { createDetectionCard } from "./detection.js";
import { weatherPanel, weatherSummary, weatherEnabled, localDate } from "./weather.js";
import {
  panel, emptyState, spinner, errorPanel, heatmap, hourBars, hourRange, activityRow, countLiveDetection,
  calendarGrid, firstSongList, morningWindow, noteFirstSong, statTile, recordTiles,
} from "./widgets.js";

// The SQLite persister flushes batches after at most 10 s; reload slightly
// later, so the re-loaded list carries real row ids for the live cards.
const REFRESH_AFTER_LIVE_MS = 12000;
// "recent" is loaded once with the largest count a widget can ask for.
const RECENT_COUNTS = [3, 5, 10];
const TOP_SPECIES_ROWS = 5;
// The server caches a summary per time range; an end rounded down to five
// minutes lets all devices share one entry.
const UNTIL_STEP_S = 300;
// The calendar widget shows the last weeks; the whole year is in the statistics.
const CALENDAR_WEEKS = 12;

// dayRange is a local calendar day (shift 0 = today, -1 = yesterday) as
// [from, to) in unix seconds, with the UTC offset of its noon: the day's own
// offset, so a day with a DST change keeps its hours (like the heatmap of
// the statistics).
function dayRange(shift = 0) {
  const now = new Date();
  const start = new Date(now.getFullYear(), now.getMonth(), now.getDate() + shift);
  const end = new Date(now.getFullYear(), now.getMonth(), now.getDate() + shift + 1);
  const noon = new Date(start.getFullYear(), start.getMonth(), start.getDate(), 12);
  return { start, from: start.getTime() / 1000, to: end.getTime() / 1000, utcOffset: -noon.getTimezoneOffset() };
}

// hourOfToday is the start of a local hour of today in unix seconds.
function hourOfToday(hour) {
  const { start } = dayRange(0);
  return new Date(start.getFullYear(), start.getMonth(), start.getDate(), hour).getTime() / 1000;
}

// --- Context -----------------------------------------------------------------

// createHomeContext shares the overview's data between its widgets. state is
// the /api/state answer the page loaded already (null: load on demand).
//   load(name)        the dataset, fetched at most once per page view
//   reload(name)      fetches a dataset in use again and tells onRefresh
//   reloadAll()       fetches every dataset in use again
//   onRefresh(fn)     fn(name, data) after a reload; returns "unsubscribe"
//   onDetection(fn)   fn(detection) for live detections (F-33) from the one
//                     SSE connection of the page; returns "unsubscribe"
//   close()           ends the connection and the timers
// Datasets: summary, summaryYesterday (until the same time of day),
// activityToday, activityYesterday, activityWeek, firstSongToday ({species,
// window}: this morning's species and their window, F-76), dailyStats (the
// daily buckets of the statistics, F-77), records (F-78: loaded once per
// page view, never reloaded for live detections or a new day), recent,
// weatherToday, state.
export function createHomeContext(state) {
  const cache = new Map(); // name → promise of the data
  const values = new Map(); // name → data, once loaded
  const refreshFns = new Set();
  const detectionFns = new Set();
  let day = localDate();
  let refreshTimer = null;
  let dayChanged = false;

  const activity = (range) => api.speciesActivity(range.from, range.to, null, range.utcOffset);
  const loaders = {
    summary: () => api.summary(localMidnight()),
    summaryYesterday: () => {
      const yesterday = dayRange(-1);
      const now = new Date();
      const sameTime = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1, now.getHours(), now.getMinutes());
      const until = Math.min(yesterday.to, Math.floor(sameTime.getTime() / 1000 / UNTIL_STEP_S) * UNTIL_STEP_S);
      // Right after midnight the range is empty; the server rejects that.
      if (until <= yesterday.from) return Promise.resolve({ detections: 0, species: 0, top: [], latest: null });
      return api.summary(yesterday.from, until);
    },
    activityToday: () => activity(dayRange(0)),
    activityYesterday: () => activity(dayRange(-1)),
    activityWeek: () => activity({ ...dayRange(0), from: dayRange(-6).from }),
    // The window follows today's sunrise, which today's activity brings
    // along. Right after midnight that dataset may still be yesterday's.
    firstSongToday: async () => {
      const range = dayRange(0);
      let today = await load("activityToday");
      if (today.sun && today.sun.date !== localDate(range.start)) today = await activity(range);
      const win = morningWindow(range.start, range.utcOffset, today.sun);
      const data = await activity({ from: win.start, to: win.end, utcOffset: range.utcOffset });
      return { species: data.species || [], window: win };
    },
    dailyStats: () => api.statistics("daily", null, weekStartsSunday() ? "sunday" : "monday"),
    records: () => api.records(),
    recent: () => api.recentDetections(Math.max(...RECENT_COUNTS)),
    weatherToday: () => {
      const date = localDate();
      return api.weather(date, date).then((data) => (data.days || []).find((d) => d.date === date) || null);
    },
    state: () => (state ? Promise.resolve(state) : api.state()),
  };

  function remember(name, promise) {
    cache.set(name, promise);
    promise.then((data) => { if (cache.get(name) === promise) values.set(name, data); }).catch(() => {});
    return promise;
  }

  function load(name) {
    return cache.get(name) || remember(name, loaders[name]());
  }

  // A dataset nobody loaded has nobody to refresh. A failed reload keeps the
  // data on screen.
  function reload(name) {
    if (!cache.has(name)) return Promise.resolve();
    const fresh = loaders[name]();
    return fresh.then((data) => {
      remember(name, fresh);
      values.set(name, data);
      for (const fn of [...refreshFns]) {
        try { fn(name, data); } catch (_) {}
      }
      return data;
    });
  }

  // reloadAll fetches every dataset in use again — after a change that
  // affects all of them, like blocking a species (F-26).
  function reloadAll() {
    return Promise.allSettled([...cache.keys()].map((name) => reload(name)));
  }

  const subscribe = (set) => (fn) => {
    set.add(fn);
    return () => set.delete(fn);
  };

  const closeEvents = subscribeDetections((det) => {
    if (localDate() !== day) {
      // The page stayed open past midnight (projector): "today" is a new
      // day. Numbers and list follow with the reload below, as always; the
      // rest now, and today's activity once more after the batch flush,
      // because the server does not know this detection yet.
      day = localDate();
      dayChanged = true;
      for (const name of [...cache.keys()]) {
        if (!["state", "summary", "recent", "records"].includes(name)) reload(name).catch(() => {});
      }
    } else {
      // Today's activity counts the detection in place, once for all widgets.
      const today = values.get("activityToday");
      if (today && Array.isArray(today.species) && localDate(new Date(det.timestamp)) === day) {
        countLiveDetection(today.species, det);
      }
    }
    for (const fn of [...detectionFns]) {
      try { fn(det); } catch (_) {}
    }
    // The detection gets its row id with the next batch flush; numbers and
    // list follow once, however many detections arrive meanwhile.
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      reload("summary").catch(() => {});
      reload("recent").catch(() => {});
      reload("dailyStats").catch(() => {});
      if (dayChanged) {
        dayChanged = false;
        reload("activityToday").catch(() => {});
      }
    }, REFRESH_AFTER_LIVE_MS);
  });

  return {
    load,
    reload,
    reloadAll,
    onRefresh: subscribe(refreshFns),
    onDetection: subscribe(detectionFns),
    close() {
      closeEvents();
      if (refreshTimer) clearTimeout(refreshTimer);
      refreshFns.clear();
      detectionFns.clear();
    },
  };
}

// --- Helpers for widgets -------------------------------------------------------

// setEmpty hides a widget's whole tile (title included) while it has nothing
// to show; the layout closes the gap.
function setEmpty(host, empty) {
  const box = host.closest(".home-widget");
  if (box) box.hidden = empty;
}

// bind draws a widget from its datasets and again whenever one of them is
// reloaded. need: datasets without which the widget shows an error with
// "try again"; want: datasets it can do without (null when they fail).
// draw(data) fills the emptied host and returns false when there is nothing
// to show. before() runs right before the host is emptied (a widget notes
// where the keyboard focus was). Returns { redraw, off }.
function bind(host, ctx, { need, want = [], before }, draw) {
  async function show() {
    let data;
    try {
      const loaded = await Promise.all([
        ...need.map((name) => ctx.load(name)),
        ...want.map((name) => ctx.load(name).catch(() => null)),
      ]);
      data = Object.fromEntries([...need, ...want].map((name, i) => [name, loaded[i]]));
    } catch (err) {
      setEmpty(host, false);
      clear(host).appendChild(errorPanel(err, () => Promise.allSettled(need.map((name) => ctx.reload(name))).then(show)));
      return;
    }
    if (before) before();
    setEmpty(host, false);
    clear(host);
    if (draw(data) === false) setEmpty(host, true);
  }
  const off = ctx.onRefresh((name) => {
    if (need.includes(name) || want.includes(name)) show();
  });
  show();
  return { redraw: show, off };
}

// pageVisible: does the active preset show a page? Links to hidden pages
// would only bounce back to the overview. Without a state everything counts
// as visible, like the navigation.
function pageVisible(state, id) {
  const pages = state && state.config && state.config.ui && state.config.ui.visiblePages;
  return !Array.isArray(pages) || pages.length === 0 || pages.includes(id);
}

function stationLocation(state) {
  return (state && state.config && state.config.runtime && state.config.runtime.location) || "";
}

// detectionsHref links to "All detections" narrowed to a time range and
// optionally one species (the range link of the heatmap, F-58).
function detectionsHref({ species, name, from, to }) {
  const q = new URLSearchParams();
  if (species) {
    q.set("species", species);
    q.set("name", name || species);
  }
  q.set("from", String(from));
  q.set("to", String(to));
  return "#/detections?" + q.toString();
}

const speciesKey = (sp) => sp.scientificName || sp.commonName;
const speciesName = (sp) => sp.commonName || sp.scientificName;

// sumHours adds the species' hourly counts into out (24 numbers).
function sumHours(species, out = new Array(24).fill(0)) {
  out.fill(0);
  for (const sp of species) (sp.hours || []).forEach((n, hour) => { out[hour] += n; });
  return out;
}

const total = (hours) => hours.reduce((sum, n) => sum + n, 0);

// --- Widgets -----------------------------------------------------------------

// versusYesterday words the change against yesterday up to the same time of
// day; nothing while there is nothing to compare.
function versusYesterday(now, then) {
  if (then == null || (!now && !then)) return null;
  if (now > then) return tf("home.today.more", { n: now - then });
  if (now < then) return tf("home.today.fewer", { n: then - now });
  return t("home.today.same");
}

// Today in numbers: detections and species since local midnight, each
// against yesterday at this time, and the most frequent species.
function renderToday(host, ctx) {
  const { off } = bind(host, ctx, { need: ["summary"], want: ["summaryYesterday"] }, ({ summary, summaryYesterday }) => {
    const before = summaryYesterday || {};
    host.appendChild(h("div", { class: "home-tiles" }, [
      statTile(t("home.today_detections"), String(summary.detections), versusYesterday(summary.detections, before.detections)),
      statTile(t("home.today_species"), String(summary.species), versusYesterday(summary.species, before.species)),
    ]));
    if (summary.detections === 0) {
      host.appendChild(h("p", { class: "muted home-today-empty", text: t("home.today_empty") }));
      return;
    }
    if (summary.top && summary.top.length) {
      const today = dayRange(0);
      host.appendChild(h("p", { class: "home-top" }, [
        h("span", { class: "home-top-label", text: t("home.top_label") }),
        ...summary.top.map((sp) => {
          const text = tf("home.top_item", { name: speciesName(sp), count: sp.count });
          const href = speciesHref(sp, today);
          return href
            ? h("a", { class: "home-top-chip", href, text })
            : h("span", { class: "home-top-chip", text });
        }),
      ]));
    }
  });
  return off;
}

// Activity today (F-79): detections of all species per hour as bars,
// yesterday as a step line. Live detections raise the current hour's bar.
function renderHours(host, ctx) {
  let live = null; // the chart on screen and what it was drawn from

  function writeNote() {
    const peak = Math.max(...live.hours);
    const parts = [];
    if (peak > 0) {
      const hour = live.hours.indexOf(peak);
      parts.push(tf("home.hours.peak", { range: hourRange(hour, hour + 1), n: peak }));
    } else {
      parts.push(t("home.today_empty"));
    }
    if (live.yesterday) parts.push(tf("home.hours.yesterday", { n: live.yesterday.detections }));
    live.note.textContent = parts.join(" ");
  }

  const bound = bind(host, ctx, { need: ["activityToday"], want: ["activityYesterday", "summaryYesterday", "state"] }, (data) => {
    live = null;
    const species = data.activityToday.species || [];
    const hours = sumHours(species);
    const compare = data.activityYesterday ? sumHours(data.activityYesterday.species || []) : null;
    if (total(hours) === 0 && (!compare || total(compare) === 0)) return false;
    const opts = {
      compare,
      sun: data.activityToday.sun,
      nowHour: new Date().getHours(),
      onBar: pageVisible(data.state, "detections")
        ? (hour) => { location.hash = detectionsHref({ from: hourOfToday(hour), to: hourOfToday(hour + 1) }); }
        : null,
    };
    live = { species, hours, opts, chart: hourBars(hours, opts), note: h("p", { class: "hour-note muted" }), yesterday: data.summaryYesterday };
    writeNote();
    host.append(live.chart, live.note);
    return true;
  });

  const offLive = ctx.onDetection(() => {
    if (!live) {
      bound.redraw(); // hidden so far: the first detection brings it up
      return;
    }
    sumHours(live.species, live.hours);
    live.opts.nowHour = new Date().getHours();
    live.chart.update();
    writeNote();
  });
  return () => { bound.off(); offLive(); };
}

// Weather today (F-47): the entry form where the preset allows weather
// input and the protection level opens it (F-72), otherwise the stored entry.
function renderWeather(host, ctx) {
  if (flag(FLAGS.allowWeatherInput) && can(AREAS.weather)) {
    clear(host).append(
      h("p", { class: "panel-subtitle", text: t("weather.subtitle") }),
      weatherPanel({
        initial: ctx.load("weatherToday"),
        // Other widgets show today's weather too.
        onChange: (date) => { if (date === localDate()) ctx.reload("weatherToday").catch(() => {}); },
      }),
    );
    return null;
  }
  return bind(host, ctx, { need: ["weatherToday"] }, ({ weatherToday }) => {
    if (!weatherToday) return false;
    host.appendChild(h("p", { class: "weather-readonly", text: weatherSummary(weatherToday) }));
    return true;
  }).off;
}

// Latest detections: the newest cards; live detections are put on top at
// once and get audio, spectrogram and actions with the reload that follows.
function renderRecent(host, ctx, options) {
  const list = h("div", { class: "detection-list" });
  let station = "";

  const bound = bind(host, ctx, { need: ["recent"], want: ["state"] }, ({ recent, state }) => {
    station = stationLocation(state);
    const items = (recent.detections || []).slice(0, options.count);
    clear(list);
    if (items.length === 0) list.appendChild(emptyState(t("home.empty_title"), t("home.empty_hint")));
    for (const det of items) {
      list.appendChild(createDetectionCard(det, {
        location: station,
        onRemoved: () => {
          if (!list.querySelector(".detection-card")) list.appendChild(emptyState(t("home.empty_after_delete"), null));
          // The numbers and charts counted the deleted detection.
          ctx.reload("summary").catch(() => {});
          ctx.reload("activityToday").catch(() => {});
        },
        // Blocking hides every detection of the species (F-26): other
        // cards, numbers and charts change too.
        onBlocked: () => ctx.reloadAll(),
      }));
    }
    host.appendChild(list);
    if (pageVisible(state, "detections")) {
      host.appendChild(h("a", { class: "home-show-all", href: "#/detections", text: t("home.show_all") }));
    }
    return true;
  });

  const offLive = ctx.onDetection((det) => {
    if (!list.isConnected) return; // still loading, or the error is on screen
    const empty = list.querySelector(".empty-state");
    if (empty) empty.remove();
    list.prepend(createDetectionCard(det, { location: station, live: true }));
    while (list.children.length > options.count) list.removeChild(list.lastChild);
  });
  return () => { bound.off(); offLive(); };
}

// Through the day: the heatmap species × hour of today (F-58), counting
// live detections, with a link to the same day in the statistics.
function renderHeatmap(host, ctx) {
  let element = null;
  const want = weatherEnabled() ? ["weatherToday", "state"] : ["state"];

  const bound = bind(host, ctx, { need: ["activityToday"], want }, ({ activityToday, weatherToday, state }) => {
    element = null;
    const species = activityToday.species || [];
    if (species.length === 0) return false;
    const today = dayRange(0);
    const linked = pageVisible(state, "detections");
    const open = (query) => { location.hash = detectionsHref(query); };
    element = heatmap(species, {
      sun: activityToday.sun,
      weather: weatherToday ? weatherSummary(weatherToday) : "",
      nowHour: new Date().getHours(),
      speciesHref: (sp) => speciesHref(sp, today),
      onCell: linked
        ? (sp, fromHour, toHour) => open({ species: speciesKey(sp), name: speciesName(sp), from: hourOfToday(fromHour), to: hourOfToday(toHour) })
        : null,
    });
    host.appendChild(element);
    element.update(); // attached now: its width decides the columns
    if (pageVisible(state, "statistics")) {
      host.appendChild(h("a", {
        class: "home-show-all", href: "#/statistics?view=day&day=" + localDate(), text: t("home.heatmap.whole_day"),
      }));
    }
    return true;
  });

  const offLive = ctx.onDetection(() => {
    if (element && element.isConnected) element.update();
    else bound.redraw();
  });
  return () => { bound.off(); offLive(); };
}

// Last heard: the newest detection, opened to its player (projector).
function renderLatest(host, ctx) {
  let station = "";
  const frame = (card) => h("div", { class: "detection-list home-latest" }, card);

  const bound = bind(host, ctx, { need: ["recent"], want: ["state"] }, ({ recent, state }) => {
    station = stationLocation(state);
    const det = (recent.detections || [])[0];
    if (!det) return false;
    host.appendChild(frame(createDetectionCard(det, {
      location: station,
      open: true,
      onRemoved: () => {
        for (const name of ["recent", "summary", "activityToday"]) ctx.reload(name).catch(() => {});
      },
      onBlocked: () => ctx.reloadAll(),
    })));
    return true;
  });

  const offLive = ctx.onDetection((det) => {
    setEmpty(host, false);
    clear(host).appendChild(frame(createDetectionCard(det, { location: station, live: true })));
  });
  return () => { bound.off(); offLive(); };
}

// Most active species: the first rows of the activity list (F-20) for today
// or the last seven days. Only today's list counts live detections.
function renderTopSpecies(host, ctx, options) {
  const week = options.range === "week";
  const dataset = week ? "activityWeek" : "activityToday";

  const bound = bind(host, ctx, { need: [dataset] }, (data) => {
    const species = (data[dataset].species || []).slice(0, TOP_SPECIES_ROWS);
    if (species.length === 0) return false;
    const range = { from: dayRange(week ? -6 : 0).from, to: dayRange(0).to };
    host.appendChild(h("div", { class: "activity-list" },
      species.map((sp) => activityRow(sp, species[0].count, data[dataset].sun, speciesHref(sp, range)))));
    return true;
  });

  const offLive = week ? () => {} : ctx.onDetection(() => bound.redraw());
  return () => { bound.off(); offLive(); };
}

// Station calendar (F-77): the last weeks, a cell per day; a day opens its
// heatmap in the statistics. The numbers follow live detections with the
// reload after the batch flush.
function renderCalendar(host, ctx) {
  let element = null;
  let focused = false;

  return bind(host, ctx, {
    need: ["dailyStats"], want: ["state"],
    before: () => { focused = Boolean(element && element.contains(document.activeElement)); },
  }, ({ dailyStats, state }) => {
    const buckets = dailyStats.buckets || [];
    element = null;
    if (buckets.length === 0) return false;
    const linked = pageVisible(state, "statistics");
    element = calendarGrid(buckets, {
      metric: "detections",
      weeks: CALENDAR_WEEKS,
      onDay: linked ? (day) => { location.hash = "#/statistics?view=day&day=" + day; } : null,
    });
    host.appendChild(element);
    element.update(); // attached now: its width decides the weeks
    if (focused) {
      const cell = element.querySelector('[tabindex="0"]');
      if (cell) cell.focus({ preventScroll: true });
    }
    if (linked) {
      host.appendChild(h("a", { class: "home-show-all", href: "#/statistics?view=calendar", text: t("home.calendar.whole_year") }));
    }
    return true;
  }).off;
}

// Dawn chorus (F-76): which species was heard first this morning. A species
// heard for the first time while the page is open joins the list.
function renderFirstSong(host, ctx) {
  let live = null; // { species, window, element }; element is null while hidden

  const bound = bind(host, ctx, { need: ["firstSongToday"] }, ({ firstSongToday }) => {
    const { species, window: win } = firstSongToday;
    live = { species, window: win, element: null };
    if (species.length === 0) return false;
    live.element = firstSongList(species, {
      ...win,
      href: (sp) => speciesHref(sp, { from: win.start, to: win.end }),
    });
    host.appendChild(live.element);
    return true;
  });

  const offLive = ctx.onDetection((det) => {
    if (!live || !noteFirstSong(live.species, det, live.window)) return;
    if (live.element && live.element.isConnected) live.element.update();
    else bound.redraw(); // hidden so far: the first species brings it up
  });
  return () => { bound.off(); offLive(); };
}

// Records and streaks (F-78): the station's best values as tiles. A record's
// day opens its heatmap in the statistics. An empty station says so instead
// of showing zeros.
function renderRecords(host, ctx) {
  return bind(host, ctx, { need: ["records"], want: ["state"] }, ({ records, state }) => {
    if (!records.daysActive) {
      host.appendChild(emptyState(t("records.empty_title"), t("records.empty_hint")));
      return true;
    }
    // Without charts the statistics have no day view to link to.
    const linked = pageVisible(state, "statistics") && flag(FLAGS.showCharts);
    host.appendChild(recordTiles(records, { dayHref: linked ? (day) => "#/statistics?view=day&day=" + day : null }));
    return true;
  }).off;
}

// --- Registry ------------------------------------------------------------------

export const WIDGETS = [
  { id: "today", title: () => t("home.today_title"), render: renderToday },
  { id: "hours", title: () => t("home.hours.title"), size: "compact", flags: [FLAGS.showCharts], render: renderHours },
  { id: "weather", title: () => t("home.weather_title"), size: "compact", available: weatherEnabled, render: renderWeather },
  {
    id: "recent", title: () => t("home.recent_title"),
    options: { count: { values: RECENT_COUNTS, default: 5, label: () => t("home.option.count"), text: (n) => String(n) } },
    render: renderRecent,
  },
  { id: "heatmap", title: () => t("home.heatmap.title"), flags: [FLAGS.showCharts], render: renderHeatmap },
  { id: "latest", title: () => t("home.latest"), size: "compact", render: renderLatest },
  {
    id: "top_species", title: () => t("home.top_species.title"), flags: [FLAGS.showCharts],
    options: {
      range: {
        values: ["today", "week"], default: "today", label: () => t("home.option.range"),
        text: (range) => (range === "week" ? t("home.option.range_week") : t("home.option.range_today")),
      },
    },
    render: renderTopSpecies,
  },
  { id: "calendar", title: () => t("home.calendar.title"), size: "compact", flags: [FLAGS.showCharts], render: renderCalendar },
  { id: "first_song", title: () => t("home.first_song.title"), flags: [FLAGS.showCharts], render: renderFirstSong },
  { id: "records", title: () => t("records.title"), render: renderRecords },
];

// usableWidgets are the registry entries the overview can show right now:
// their preset flags are on and they are available. The edit mode (F-69)
// lists only these.
export function usableWidgets() {
  return WIDGETS.filter((def) => !(def.flags || []).some((name) => !flag(name)) && (!def.available || def.available()));
}

// widgetOptions are a layout entry's options, limited to the values the
// widget knows; anything else falls back to the default.
function widgetOptions(def, given = {}) {
  const out = {};
  for (const [name, spec] of Object.entries(def.options || {})) {
    out[name] = spec.values.includes(given[name]) ? given[name] : spec.default;
  }
  return out;
}

// mountWidgets puts the layout's widgets into grid, in layout order: those
// that are visible, whose preset flags are on and that are available. Wide
// widgets take a line of their own; compact ones that follow each other in
// the layout share a line, as many as fit, and a compact one alone fills the
// line (F-81, home.css). A widget renders (and loads its data) only when it
// comes within 200 px of the viewport; until then its tile holds the place.
// Returns the cleanup.
export function mountWidgets(grid, layout, ctx) {
  const cleanups = [];
  const waiting = new Map(); // tile → start
  const observer = typeof IntersectionObserver === "function"
    ? new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        observer.unobserve(entry.target);
        const start = waiting.get(entry.target);
        waiting.delete(entry.target);
        if (start) start();
      }
    }, { rootMargin: "200px" })
    : null;

  const flow = h("div", { class: "home-flow" });
  grid.appendChild(flow);

  const usable = usableWidgets();
  for (const item of layout.widgets) {
    const def = usable.find((w) => w.id === item.id);
    if (!def || !item.visible) continue;

    const host = h("div", { class: "home-widget-body" }, spinner(t("common.loading")));
    const size = def.size === "compact" ? "is-compact" : "is-wide";
    const tileEl = panel(def.title(), host, { class: `home-widget ${size} is-pending` });
    tileEl.dataset.widget = def.id;
    flow.appendChild(tileEl);
    const start = () => {
      tileEl.classList.remove("is-pending");
      const cleanup = def.render(host, ctx, widgetOptions(def, item.options));
      if (typeof cleanup === "function") cleanups.push(cleanup);
    };
    if (observer) {
      waiting.set(tileEl, start);
      observer.observe(tileEl);
    } else {
      start();
    }
  }

  return () => {
    if (observer) observer.disconnect();
    waiting.clear();
    for (const fn of cleanups) {
      try { fn(); } catch (_) {}
    }
  };
}
