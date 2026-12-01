// widgets.js — small shared UI building blocks used across pages.

import { h, clear, fmtTime, fmtHour, fmtDate, currentLocale, weekStartsSunday } from "./dom.js";
import { t, tf, errorText } from "./i18n.js";
import { encodeQR } from "./qr.js";

// qrCode renders text as a QR code (F-55): an SVG with the four-module quiet
// zone, dark on light in both themes (scanners expect that), one path of
// horizontal runs. label names the code for screen readers.
export function qrCode(text, label) {
  const { size, modules } = encodeQR(text);
  const quiet = 4;
  const dim = size + 2 * quiet;
  let d = "";
  modules.forEach((row, y) => {
    for (let x = 0; x < size; ) {
      if (!row[x]) {
        x++;
        continue;
      }
      const start = x;
      while (x < size && row[x]) x++;
      d += `M${start + quiet} ${y + quiet}h${x - start}v1h-${x - start}z`;
    }
  });
  return h("svg", { class: "qr-code", viewBox: `0 0 ${dim} ${dim}`, role: "img", "aria-label": label, "shape-rendering": "crispEdges" }, [
    h("rect", { class: "qr-code-bg", width: String(dim), height: String(dim) }),
    h("path", { class: "qr-code-fg", d }),
  ]);
}

// panel renders a card section. opts.level sets the title's heading level
// (default 2; 3 inside a grouped page such as the settings).
export function panel(title, children, opts = {}) {
  return h("section", { class: "panel" + (opts.class ? " " + opts.class : "") }, [
    title ? h("h" + (opts.level || 2), { class: "panel-title", text: title }) : null,
    opts.subtitle ? h("p", { class: "panel-subtitle", text: opts.subtitle }) : null,
    children,
  ]);
}

// lockedPanel is the tile for sections the protection level keeps closed
// (F-72): a lock, which sections are locked, "Sign in to open" — and none
// of their content. onSignIn opens the login; hint replaces the default text.
export function lockedPanel(titles, onSignIn, hint) {
  return h("section", { class: "panel locked-panel" }, [
    h("div", { class: "locked-head" }, [
      h("svg", { class: "locked-icon", viewBox: "0 0 24 24", "aria-hidden": "true", html: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>' }),
      h("h2", { class: "panel-title", text: t("lock.title") }),
    ]),
    h("p", { class: "panel-subtitle", text: hint || t("lock.hint") }),
    titles && titles.length ? h("ul", { class: "locked-list" }, titles.map((title) => h("li", { text: title }))) : null,
    h("button", { class: "btn-primary", type: "button", text: t("lock.sign_in"), onClick: onSignIn }),
  ]);
}

export function pageHeader(title, subtitle) {
  return h("div", { class: "page-header" }, [
    h("h1", { class: "page-title", text: title }),
    subtitle ? h("p", { class: "page-subtitle", text: subtitle }) : null,
  ]);
}

// tabBar is a row of tabs (role="tablist") with one selected: for the
// settings and the statistics (F-67). opts: label (aria-label), text(id),
// idPrefix (tab id = idPrefix + id), controls(id) (id of the tab's panel),
// active, onSelect(id). Arrow keys, Home and End move focus and selection
// together. Returns { element, active(), select(id) }; select() only marks
// the tab (and scrolls it into the row on a narrow phone), it does not call
// onSelect.
export function tabBar(ids, opts) {
  let active = ids.includes(opts.active) ? opts.active : ids[0];
  const buttons = {};
  const element = h("div", { class: "segmented tab-bar", role: "tablist", "aria-label": opts.label });

  function mark(id) {
    active = id;
    for (const tab of ids) {
      const on = tab === active;
      buttons[tab].classList.toggle("active", on);
      buttons[tab].setAttribute("aria-selected", String(on));
      buttons[tab].tabIndex = on ? 0 : -1;
    }
    const btn = buttons[active];
    if (btn.offsetLeft < element.scrollLeft || btn.offsetLeft + btn.offsetWidth > element.scrollLeft + element.clientWidth) {
      element.scrollLeft = btn.offsetLeft - (element.clientWidth - btn.offsetWidth) / 2;
    }
  }

  function pick(id) {
    if (id === active) return;
    mark(id);
    opts.onSelect(id);
  }

  for (const id of ids) {
    buttons[id] = h("button", {
      class: "segment", type: "button", role: "tab", id: opts.idPrefix + id,
      "aria-controls": opts.controls(id), text: opts.text(id),
      onClick: () => pick(id),
      onKeydown: (e) => {
        const at = ids.indexOf(id);
        const to = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: ids.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        const next = ids[(to + ids.length) % ids.length];
        pick(next);
        buttons[next].focus();
      },
    });
    element.appendChild(buttons[id]);
  }
  mark(active);
  return { element, active: () => active, select: mark };
}

// filterBar is the filter area above a list (F-65; "All detections", the
// species page). opts: label (aria-label of the region), fields (the main
// fields, always in one wrapping row, e.g. filterField()), more (optional:
// the less used fields, folded behind "More filters (n)" on every width),
// active() → [{ text, onRemove, more }] (the filters in effect right now;
// more marks the ones that count for the toggle), onReset(). Below the row
// stand the active filters as chips that remove them, and "reset filters".
// The page owns the state: after changing it, it calls the returned
// update(), which redraws chips and count. Returns { element, update }.
let filterBarSeq = 0;

export function filterBar(opts) {
  const moreFields = (opts.more || []).filter(Boolean);
  const bodyId = "filter-body-" + ++filterBarSeq;
  const body = moreFields.length ? h("div", { class: "filter-body", id: bodyId }, moreFields) : null;
  const toggleText = h("span");
  const toggle = body ? h("button", {
    class: "btn-ghost filter-toggle", type: "button", "aria-expanded": "false", "aria-controls": bodyId,
    onClick: () => {
      body.hidden = !body.hidden;
      toggle.setAttribute("aria-expanded", String(!body.hidden));
    },
  }, [toggleText, h("span", { class: "filter-toggle-icon", "aria-hidden": "true" })]) : null;
  if (body) body.hidden = true;
  const chips = h("div", { class: "filter-active", role: "group", "aria-label": t("filter.active") });
  const resetBtn = h("button", { class: "btn-ghost filter-reset", type: "button", text: t("filter.reset"), onClick: () => opts.onReset() });
  const main = h("div", { class: "filter-main" }, opts.fields);
  const head = h("div", { class: "filter-head" }, [toggle, chips, resetBtn]);
  // tabindex -1: where the focus goes when its chip is gone and nothing else
  // of the head is left to take it.
  const element = h("div", { class: "filter-bar", role: "group", "aria-label": opts.label, tabindex: "-1" }, [main, head, body]);

  function update() {
    const active = opts.active();
    const hadFocus = head.contains(document.activeElement) && document.activeElement !== toggle;
    const more = active.filter((item) => item.more).length;
    toggleText.textContent = more ? tf("filter.more_count", { n: more }) : t("filter.more");
    clear(chips);
    for (const item of active) {
      chips.appendChild(h("button", {
        class: "filter-active-chip", type: "button", "aria-label": tf("filter.remove", { name: item.text }),
        onClick: () => item.onRemove(),
      }, [h("span", { text: item.text }), h("span", { "aria-hidden": "true", text: "✕" })]));
    }
    resetBtn.hidden = active.length === 0;
    head.classList.toggle("is-empty", active.length === 0 && !toggle);
    // The chip or button that was just used is gone: keep the keyboard in the bar.
    if (hadFocus && !head.contains(document.activeElement)) {
      for (const target of [chips.firstChild, toggle, element]) {
        if (!target) continue;
        target.focus({ preventScroll: true });
        if (document.activeElement === target) break;
      }
    }
  }

  update();
  return { element, update };
}

// filterField is a labelled field of a filter bar: label names control (an
// input, a select or a group of chips) for screen readers too.
export function filterField(label, control, extra) {
  const id = "filter-field-" + ++filterBarSeq;
  if (!control.getAttribute("aria-label")) control.setAttribute("aria-labelledby", id);
  return h("div", { class: "filter-field" }, [h("span", { class: "filter-field-label", id, text: label }), control, extra]);
}

// chipGroup is a choice of one among items ([{ id, text }]) as a segmented
// control (F-81); the chosen one is pressed. onPick(id) runs when another one is chosen. Returns
// { element, set(id) }; set() only marks the chip.
export function chipGroup(items, active, onPick) {
  const element = h("div", { class: "segmented", role: "group" });
  let current = active;
  const set = (id) => {
    current = id;
    for (const btn of element.children) {
      const on = btn.dataset.id === id;
      btn.classList.toggle("active", on);
      btn.setAttribute("aria-pressed", String(on));
    }
  };
  for (const item of items) {
    element.appendChild(h("button", {
      class: "segment", type: "button", dataset: { id: item.id }, text: item.text,
      onClick: () => {
        if (item.id === current) return;
        set(item.id);
        onPick(item.id);
      },
    }));
  }
  set(active);
  return { element, set };
}

// toggleChip is a chip that is on or off (aria-pressed). onChange(on) runs
// after a tap. Returns { element, set(on) }; set() only marks the chip.
export function toggleChip(text, on, onChange) {
  const element = h("button", { class: "filter-chip", type: "button", text });
  const set = (value) => {
    on = !!value;
    element.classList.toggle("active", on);
    element.setAttribute("aria-pressed", String(on));
  };
  element.addEventListener("click", () => {
    set(!on);
    onChange(on);
  });
  set(on);
  return { element, set };
}

// choiceDialog asks which of a few actions to take, in a modal <dialog>
// (focus stays inside, Esc and a tap beside the card cancel). opts: title,
// text (optional), choices ([{ id, label, hint, danger }], falsy entries are
// skipped). Each choice is a large button with its consequence below the
// label; danger marks the irreversible one. The focus starts on "Cancel",
// so a stray Enter changes nothing. Resolves with the chosen id or null.
let dialogSeq = 0;

export function choiceDialog(opts) {
  return new Promise((resolve) => {
    const opener = document.activeElement;
    const titleId = "choice-dialog-title-" + ++dialogSeq;
    let result = null;
    const dialog = h("dialog", { class: "choice-dialog", "aria-labelledby": titleId });
    const close = (id) => {
      result = id;
      dialog.close();
    };
    const choices = (opts.choices || []).filter(Boolean).map((c) => h("button", {
      class: "choice-option" + (c.danger ? " is-danger" : ""), type: "button",
      onClick: () => close(c.id),
    }, [
      h("span", { class: "choice-option-label", text: c.label }),
      c.hint ? h("span", { class: "choice-option-hint", text: c.hint }) : null,
    ]));
    dialog.appendChild(h("div", { class: "choice-dialog-card" }, [
      h("h2", { class: "choice-dialog-title", id: titleId, text: opts.title }),
      opts.text ? h("p", { class: "choice-dialog-text", text: opts.text }) : null,
      h("div", { class: "choice-options" }, choices),
      h("div", { class: "choice-dialog-actions" }, [
        h("button", { class: "btn-secondary", type: "button", autofocus: true, text: t("common.cancel"), onClick: () => close(null) }),
      ]),
    ]));
    // The dialog box itself is only hit beside the card (it has no padding).
    dialog.addEventListener("click", (e) => { if (e.target === dialog) close(null); });
    dialog.addEventListener("close", () => {
      dialog.remove();
      document.body.style.overflow = "";
      if (opener && opener.isConnected) opener.focus({ preventScroll: true });
      resolve(result);
    });
    document.body.appendChild(dialog);
    document.body.style.overflow = "hidden";
    dialog.showModal();
  });
}

export function emptyState(title, hint) {
  return h("div", { class: "empty-state" }, [
    h("strong", { text: title }),
    hint ? h("div", { class: "muted", text: hint }) : null,
  ]);
}

export function spinner(label) {
  return h("div", { class: "loading-row" }, [
    h("div", { class: "spinner" }),
    label ? h("span", { text: label }) : null,
  ]);
}

// pager renders Previous/Next + "x–y of total" and calls onChange(newOffset).
export function pager(total, limit, offset, onChange) {
  const from = total === 0 ? 0 : offset + 1;
  const to = Math.min(offset + limit, total);
  const prevDisabled = offset <= 0;
  const nextDisabled = offset + limit >= total;
  return h("div", { class: "pager" }, [
    h("button", {
      class: "btn-secondary", type: "button", disabled: prevDisabled,
      onClick: () => onChange(Math.max(0, offset - limit)),
      text: t("pager.prev"),
    }),
    h("span", { class: "pager-info", text: tf("pager.range", { from, to, total }) }),
    h("button", {
      class: "btn-secondary", type: "button", disabled: nextDisabled,
      onClick: () => onChange(offset + limit),
      text: t("pager.next"),
    }),
  ]);
}

// sparkline draws 24 hour cells (hours[0..23]), each with a bar centred on
// the cell's middle line and scaled to the species' busiest hour, without
// axes or numbers (F-20). sun ({sunrise, sunset} in minutes after local
// midnight) tints the cells by day or night and marks ☼ at sunrise, ☽ at
// sunset. The SVG stretches to the row width; the marks are HTML above it so
// the glyphs keep their shape. Decorative: callers give the row an
// accessible summary.
const SPARK_W = 240, SPARK_H = 40, SPARK_GAP = 1;

// hourIsDay: an hour counts as day when its middle lies between sunrise and
// sunset (a span crossing midnight in odd time zones included).
function hourIsDay(sun, hour) {
  if (!sun) return false;
  const m = hour * 60 + 30;
  return sun.sunset > sun.sunrise ? m >= sun.sunrise && m < sun.sunset : m >= sun.sunrise || m < sun.sunset;
}

export function sparkline(hours, sun) {
  const max = Math.max(...hours, 1);
  const slot = SPARK_W / 24;
  const cellW = slot - 2 * SPARK_GAP;
  const isDay = (i) => hourIsDay(sun, i);
  const parts = [];
  hours.forEach((n, i) => {
    const x = i * slot + SPARK_GAP;
    parts.push(h("rect", { class: isDay(i) ? "spark-cell spark-cell-day" : "spark-cell", x, y: 0, width: cellW, height: SPARK_H }));
    if (!n) return;
    const height = Math.max(3, (n / max) * (SPARK_H - 4));
    parts.push(h("rect", { class: "spark-bar", x, y: (SPARK_H - height) / 2, width: cellW, height }));
  });
  const mark = (minutes, glyph) =>
    h("span", { class: "spark-mark", style: `left:${((minutes / 1440) * 100).toFixed(2)}%`, text: glyph });
  return h("div", { class: "sparkline", "aria-hidden": "true" }, [
    sun ? h("div", { class: "spark-marks" }, [mark(sun.sunrise, "☼"), mark(sun.sunset, "☽")]) : null,
    h("svg", { class: "spark-svg", viewBox: `0 0 ${SPARK_W} ${SPARK_H}`, preserveAspectRatio: "none", focusable: "false" }, parts),
  ]);
}

// activityRow is one species of the activity list (F-20): placeholder
// picture, names, count, a frequency bar relative to top (the most active
// species' count) and the hourly sparkline. With href (speciesHref) the row
// is a link; without it a plain row.
export function activityRow(sp, top, sun, href) {
  const name = sp.commonName || sp.scientificName;
  const hours = sp.hours || [];
  const peak = hours.indexOf(Math.max(...hours));
  const label = tf("stats.activity.row_label", { name, n: sp.count, hour: peak });
  const attrs = href
    ? { class: "activity-row", href, "aria-label": label }
    : { class: "activity-row", role: "group", "aria-label": label };
  return h(href ? "a" : "div", attrs, [
    h("span", { class: "activity-avatar", "aria-hidden": "true", text: name.charAt(0).toUpperCase() }),
    h("span", { class: "activity-main" }, [
      h("span", { class: "activity-head" }, [
        h("span", { class: "species-names" }, [
          h("span", { class: "species-common", text: name }),
          sp.scientificName ? h("span", { class: "species-latin", text: sp.scientificName }) : null,
        ]),
        h("span", { class: "species-count", text: String(sp.count) }),
      ]),
      h("span", { class: "freq-track", "aria-hidden": "true" },
        h("span", { class: "freq-fill", style: `width:${Math.max(1, Math.round((sp.count / (top || 1)) * 100))}%` })),
      sparkline(hours, sun),
    ]),
  ]);
}

// hourBars draws one day's detections per hour (F-79): 24 bars, hours[0..23],
// and opts.compare (another day's 24 counts) as a step line on the same
// scale, so the two days differ by shape, not only by colour. opts.sun
// ({sunrise, sunset} in minutes after local midnight) tints the columns by
// day or night like the sparkline; opts.nowHour (0–23) marks the current
// hour. The axis names 0, 6, 12 and 18 o'clock; only the busiest hour carries
// its number. With opts.onBar(hour, el) an hour with detections is a button
// (the whole column, not just the bar). The returned element's update()
// redraws it after hours, compare or opts changed in place (live detections).
export function hourBars(hours, opts = {}) {
  const root = h("div", { class: "hour-bars" });
  const columns = () => [...root.querySelectorAll(".hour-col")];
  root.update = () => {
    // A redraw must not take the keyboard focus away from a bar.
    const focused = columns().indexOf(document.activeElement);
    clear(root);
    for (const part of hourBarsParts(hours, opts)) root.appendChild(part);
    const again = focused >= 0 ? columns()[focused] : null;
    if (again && again.tagName === "BUTTON") again.focus({ preventScroll: true });
  };
  root.update();
  return root;
}

function hourBarsParts(hours, opts) {
  const compare = opts.compare || null;
  const max = Math.max(1, ...hours, ...(compare || []));
  const peak = Math.max(...hours);
  const peakHour = peak > 0 ? hours.indexOf(peak) : -1;
  const percent = (n) => (n ? Math.max(3, Math.round((n / max) * 100)) : 0);

  const cols = hours.map((n, hour) => {
    const range = hourRange(hour, hour + 1);
    const label = compare
      ? tf("chart.hours.bar_compare", { range, n, compare: compare[hour] || 0 })
      : tf("chart.hours.bar", { range, n });
    const cls = "hour-col"
      + (opts.sun ? (hourIsDay(opts.sun, hour) ? " is-day" : " is-night") : "")
      + (hour === opts.nowHour ? " is-now" : "");
    const fill = n ? h("span", { class: "hour-fill", style: `height:${percent(n)}%` }) : null;
    // The number sits right above its bar; at the edges it stays inside the plot.
    const value = hour === peakHour
      ? h("span", {
        class: "hour-value" + (hour < 2 ? " at-start" : hour > 21 ? " at-end" : ""),
        style: `bottom:${percent(n)}%`, "aria-hidden": "true", text: String(n),
      })
      : null;
    if (n && opts.onBar) {
      return h("button", {
        class: cls, type: "button", title: label, "aria-label": label,
        onClick: (e) => opts.onBar(hour, e.currentTarget),
      }, [fill, value]);
    }
    return h("div", { class: cls, title: label, "aria-hidden": n ? null : "true" }, [fill, value]);
  });

  // The step line: one horizontal stretch per hour, in a 24 × 100 box that
  // stretches with the plot (the stroke keeps its width).
  let line = null;
  if (compare) {
    const points = compare.map((n, hour) => {
      const y = (100 - ((n || 0) / max) * 100).toFixed(1);
      return `${hour},${y} ${hour + 1},${y}`;
    }).join(" ");
    line = h("svg", { class: "hour-compare", viewBox: "0 0 24 100", preserveAspectRatio: "none", "aria-hidden": "true", focusable: "false" }, [
      h("polyline", { class: "hour-compare-halo", points }),
      h("polyline", { class: "hour-compare-line", points }),
    ]);
  }

  const axis = h("div", { class: "hour-axis", "aria-hidden": "true" },
    hours.map((_, hour) => h("span", { text: hour % 6 === 0 ? fmtHour(hour) : "" })));
  const legend = h("div", { class: "hour-legend" }, [
    h("span", { class: "hour-legend-item" }, [h("span", { class: "hour-swatch-bar" }), t("chart.hours.legend_today")]),
    compare ? h("span", { class: "hour-legend-item" }, [h("span", { class: "hour-swatch-line" }), t("chart.hours.legend_compare")]) : null,
  ]);
  return [h("div", { class: "hour-plot" }, [h("div", { class: "hour-cols" }, cols), line]), axis, legend];
}

// countLiveDetection adds a live detection (F-33) to a species × hour list as
// the activity endpoint returns it ([{commonName, scientificName, count,
// hours}]): finds or adds the species, raises its count and its local hour,
// and keeps the list sorted by count. The caller decides whether the
// detection belongs to the list's day. False for an unusable timestamp.
export function countLiveDetection(species, det) {
  const at = new Date(det.timestamp);
  if (isNaN(at.getTime())) return false;
  const key = det.scientificName || det.commonName;
  let sp = species.find((s) => (s.scientificName || s.commonName) === key);
  if (!sp) {
    sp = { commonName: det.commonName, scientificName: det.scientificName, count: 0, hours: new Array(24).fill(0) };
    species.push(sp);
  }
  sp.count++;
  sp.hours[at.getHours()]++;
  species.sort((a, b) => b.count - a.count);
  return true;
}

// heatmap draws species × hour of one day (F-58): a row per species (in the
// given order), a column per hour, coloured on a scale shared by all
// species. It picks 24, 12 or 4 columns (1, 2 or 6 hours each) from its own
// width and redraws when that changes. Above the hours sit an optional
// weather row (opts.weather, a one-line summary) and the daylight row (from
// opts.sun, omitted without it); opts.nowHour (0–23 or null) highlights the
// current column. opts.onCell(sp, fromHour, toHour, el) handles taps on a
// cell; opts.speciesHref(sp) (a link or null) makes a name a link. opts.totals adds the day's summary
// (F-80): a first row with all species summed per column, on a colour scale
// of its own so it does not flatten the species' scale, and a column after
// the name with each row's sum; opts.onTotalCell(fromHour, toHour, el) and
// opts.onSum(sp, el) make them buttons. The returned element's update() draws
// it: the caller calls it once the element is attached (its width decides
// the columns) and again after changing species in place (live detections).
const HEAT_STEPS = 6;
const HEAT_MODES = [{ cols: 24, minWidth: 620 }, { cols: 12, minWidth: 400 }, { cols: 4, minWidth: 0 }];
const SUN_KEYS = { day: "stats.heatmap.sun_day", night: "stats.heatmap.sun_night", dawn: "stats.heatmap.sun_dawn" };

export function heatmap(species, opts = {}) {
  const root = h("div", { class: "heatmap" });
  let cols = 0;
  const draw = () => {
    const width = root.clientWidth;
    const mode = HEAT_MODES.find((m) => width >= m.minWidth) || HEAT_MODES[HEAT_MODES.length - 1];
    cols = mode.cols;
    clear(root).appendChild(heatGrid(species, cols, opts));
  };
  root.update = draw;
  if (typeof ResizeObserver === "function") {
    new ResizeObserver(() => {
      const mode = HEAT_MODES.find((m) => root.clientWidth >= m.minWidth);
      if (root.clientWidth > 0 && mode && mode.cols !== cols) draw();
    }).observe(root);
  }
  return root;
}

// heatLevel maps a count to a colour step 1..HEAT_STEPS on a log scale up to
// max (0 = empty), so a few busy cells do not wash out the rest.
function heatLevel(n, max) {
  if (!n) return 0;
  if (max <= 1) return HEAT_STEPS;
  return Math.min(HEAT_STEPS, 1 + Math.floor((HEAT_STEPS * Math.log(n)) / Math.log(max + 1)));
}

// hourRange names a span of full hours as clock times ("06:00–07:00").
export function hourRange(from, to) {
  const at = (hour) => { const d = new Date(); d.setHours(hour, 0, 0, 0); return fmtTime(d); };
  return `${at(from)}–${at(to % 24)}`;
}

// statTile is a number with its label and an optional line below it (a text
// or a node, e.g. a link).
export function statTile(label, value, sub) {
  return h("div", { class: "home-tile" }, [
    h("span", { class: "home-tile-label", text: label }),
    h("strong", { class: "home-tile-value", text: value }),
    typeof sub === "string" ? h("span", { class: "home-tile-sub", text: sub }) : sub || null,
  ]);
}

// recordTiles shows the station's records (F-78, the answer of
// /api/statistics/records with at least one active day) as a row of tiles.
// opts.dayHref(date) links a record's day ("YYYY-MM-DD"; null: plain text);
// opts.onDay(date) replaces following the link.
export function recordTiles(records, opts = {}) {
  const dayLine = (date) => {
    const [y, m, d] = date.split("-").map(Number);
    const text = fmtDate(new Date(y, m - 1, d));
    const href = opts.dayHref ? opts.dayHref(date) : null;
    if (!href) return text;
    return h("a", {
      class: "home-tile-sub", href, text, "aria-label": tf("records.open_day", { date: text }),
      onClick: opts.onDay ? (e) => { e.preventDefault(); opts.onDay(date); } : null,
    });
  };
  const { busiestDay, richestDay, busiestHour } = records;
  return h("div", { class: "home-tiles record-tiles", role: "group", "aria-label": t("records.title") }, [
    statTile(t("records.species_total"), String(records.speciesTotal), tf("records.days_active", { n: records.daysActive })),
    busiestDay ? statTile(t("records.busiest_day"), String(busiestDay.count), dayLine(busiestDay.date)) : null,
    richestDay ? statTile(t("records.richest_day"), String(richestDay.species), dayLine(richestDay.date)) : null,
    statTile(t("records.current_streak"), String(records.currentStreak), t("records.streak_unit")),
    statTile(t("records.longest_streak"), String(records.longestStreak), t("records.streak_unit")),
    busiestHour
      ? statTile(t("records.busiest_hour"), `${fmtHour(busiestHour.hour)}–${fmtHour(busiestHour.hour + 1)}`,
        tf("records.busiest_hour_sub", { range: hourRange(busiestHour.hour, busiestHour.hour + 1), n: busiestHour.count }))
      : null,
  ]);
}

// daylight is the share of [from, to) minutes between sunrise and sunset
// (a span crossing midnight included).
function daylight(sun, from, to) {
  const spans = sun.sunset > sun.sunrise ? [[sun.sunrise, sun.sunset]] : [[0, sun.sunset], [sun.sunrise, 1440]];
  let lit = 0;
  for (const [a, b] of spans) lit += Math.max(0, Math.min(to, b) - Math.max(from, a));
  return lit / (to - from);
}

function heatGrid(species, cols, opts) {
  const span = 24 / cols;
  const sums = species.map((sp) => {
    const out = new Array(cols).fill(0);
    (sp.hours || []).forEach((n, hour) => { out[Math.floor(hour / span)] += n; });
    return out;
  });
  const max = Math.max(1, ...sums.flat());
  const nowCol = opts.nowHour == null ? -1 : Math.floor(opts.nowHour / span);
  const now = (i) => (i === nowCol ? " is-now" : "");
  const label = (text, cls) => h("div", { class: "heat-label" + (cls ? " " + cls : ""), text });
  const totals = !!opts.totals;
  const grid = h("div", { class: `heat-grid heat-cols-${cols}${totals ? " heat-totals" : ""}`, style: `--heat-cols:${cols}` });
  const rowSum = (cells) => cells.reduce((sum, n) => sum + n, 0);
  // sumCell is the cell between the name and the hours: the row's sum.
  const sumCell = (n, text, onClick) => (onClick
    ? h("button", { class: "heat-sum", type: "button", "aria-label": text, title: text, onClick, text: String(n) })
    : h("span", { class: "heat-sum", "aria-label": text, title: text, text: String(n) }));

  if (opts.weather) {
    grid.appendChild(label(t("stats.heatmap.weather")));
    grid.appendChild(h("div", { class: "heat-weather", text: opts.weather }));
  }
  if (opts.sun) {
    grid.appendChild(label(t("stats.heatmap.daylight")));
    if (totals) grid.appendChild(h("div", { "aria-hidden": "true" }));
    for (let i = 0; i < cols; i++) {
      const from = i * span * 60, to = (i + 1) * span * 60;
      const share = daylight(opts.sun, from, to);
      const kind = share >= 1 ? "day" : share <= 0 ? "night" : "dawn";
      const marks = [];
      if (opts.sun.sunrise >= from && opts.sun.sunrise < to) marks.push("☼");
      if (opts.sun.sunset >= from && opts.sun.sunset < to) marks.push("☽");
      // A sunset-only cell turns from day to night: day on the left.
      const dusk = kind === "dawn" && marks.length === 1 && marks[0] === "☽" ? " heat-sun-dusk" : "";
      grid.appendChild(h("div", {
        class: `heat-sun heat-sun-${kind}${dusk}${now(i)}`,
        title: `${hourRange(i * span, (i + 1) * span)}: ${t(SUN_KEYS[kind])}`,
        text: marks.join(""),
      }));
    }
  }
  grid.appendChild(h("div", { class: "heat-corner" }));
  if (totals) grid.appendChild(h("div", { class: "heat-sum-head", "aria-hidden": "true", title: t("stats.heatmap.sum_column"), text: "Σ" }));
  // Hour labels: every third hour, every second double hour, every range.
  const every = cols === 24 ? 3 : cols === 12 ? 2 : 1;
  for (let i = 0; i < cols; i++) {
    const text = i % every ? "" : cols === 4 ? `${fmtHour(i * span)}–${fmtHour((i + 1) * span)}` : fmtHour(i * span);
    grid.appendChild(h("div", { class: "heat-hour" + now(i), "aria-hidden": "true", text }));
  }

  if (totals) {
    const all = new Array(cols).fill(0);
    for (const cells of sums) cells.forEach((n, i) => { all[i] += n; });
    const allMax = Math.max(1, ...all);
    const allName = t("stats.heatmap.total_all");
    const title = species.length === 1 ? t("stats.heatmap.total_name_one") : tf("stats.heatmap.total_name", { n: species.length });
    grid.appendChild(h("div", { class: "heat-name heat-total-name", title }, [h("span", { class: "heat-common", text: title })]));
    grid.appendChild(sumCell(rowSum(all), tf("stats.heatmap.sum_label", { name: allName, n: rowSum(all) }), null));
    all.forEach((n, i) => {
      const cls = `heat-cell heat-total-cell heat-${heatLevel(n, allMax)}${now(i)}`;
      const fromHour = i * span, toHour = (i + 1) * span;
      const text = tf("stats.heatmap.cell_label", { name: allName, range: hourRange(fromHour, toHour), n });
      if (!n) {
        grid.appendChild(h("span", { class: cls, "aria-hidden": "true" }));
      } else if (opts.onTotalCell) {
        grid.appendChild(h("button", {
          class: cls, type: "button", "aria-label": text, title: `${allName}, ${hourRange(fromHour, toHour)}: ${n}`,
          onClick: (e) => opts.onTotalCell(fromHour, toHour, e.currentTarget),
          text: String(n),
        }));
      } else {
        grid.appendChild(h("span", { class: cls, "aria-label": text, text: String(n) }));
      }
    });
  }

  species.forEach((sp, row) => {
    const name = sp.commonName || sp.scientificName;
    const href = opts.speciesHref ? opts.speciesHref(sp) : null;
    grid.appendChild(h(href ? "a" : "span", { class: "heat-name", href, title: name }, [
      h("span", { class: "heat-common", text: name }),
      sp.scientificName && sp.scientificName !== name ? h("span", { class: "heat-latin", text: shortLatin(sp.scientificName) }) : null,
    ]));
    if (totals) {
      const n = rowSum(sums[row]);
      grid.appendChild(sumCell(n, tf("stats.heatmap.sum_label", { name, n }), opts.onSum ? (e) => opts.onSum(sp, e.currentTarget) : null));
    }
    sums[row].forEach((n, i) => {
      const level = heatLevel(n, max);
      const cls = `heat-cell heat-${level}${now(i)}`;
      if (!n) {
        grid.appendChild(h("span", { class: cls, "aria-hidden": "true" }));
        return;
      }
      const fromHour = i * span, toHour = (i + 1) * span;
      grid.appendChild(h("button", {
        class: cls, type: "button",
        "aria-label": tf("stats.heatmap.cell_label", { name, range: hourRange(fromHour, toHour), n }),
        title: `${name}, ${hourRange(fromHour, toHour)}: ${n}`,
        onClick: (e) => opts.onCell && opts.onCell(sp, fromHour, toHour, e.currentTarget),
        text: String(n),
      }));
    });
  });

  const legend = h("div", { class: "heat-legend", "aria-hidden": "true" }, [
    h("span", { text: t("stats.heatmap.legend_low") }),
    ...Array.from({ length: HEAT_STEPS }, (_, i) => h("span", { class: `heat-swatch heat-${i + 1}` })),
    h("span", { text: t("stats.heatmap.legend_high") }),
  ]);
  return h("div", null, [grid, legend]);
}

// calendarGrid draws the station's days (F-77): a column per week, a row per
// weekday, the cell coloured by the day's detections or species (opts.metric
// "detections" | "species") on the heatmap's scale, log over the weeks on
// screen. days are the daily buckets of /api/statistics ([{label:
// "YYYY-MM-DD", count, species}]). The last column is the current week; days
// to come are left out. The number of weeks follows the element's own width
// (14 px cells, 2 px gaps, at most 53 and at most opts.weeks) and is redrawn
// when it changes. The grid is one tab stop (role="grid"): arrow keys, Home
// and End move the focus from day to day; Enter, Space or a tap on a day with
// detections calls opts.onDay(day, el). The returned element's update() draws
// it: the caller calls it once the element is attached.
const CAL_CELL = 14, CAL_GAP = 2, CAL_LABEL = 30, CAL_MAX_WEEKS = 53;

const isoDay = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

export function calendarGrid(days, opts = {}) {
  const root = h("div", { class: "calendar" });
  const limit = Math.max(1, Math.min(CAL_MAX_WEEKS, opts.weeks || CAL_MAX_WEEKS));
  const weeksFor = (width) => Math.max(1, Math.min(limit, Math.floor((width - CAL_LABEL) / (CAL_CELL + CAL_GAP))));
  const byDay = new Map(days.map((d) => [d.label, d]));
  let weeks = 0;
  let current = null; // the day that holds the tab stop

  const cellOf = (day) => root.querySelector(`[data-day="${day}"]`);
  // moveTo hands the tab stop (and, when asked, the focus) to a day's cell.
  function moveTo(day, focus) {
    const next = cellOf(day);
    if (!next) return;
    const prev = current && cellOf(current);
    if (prev) prev.tabIndex = -1;
    next.tabIndex = 0;
    current = day;
    if (focus) next.focus();
  }

  function onKeydown(e) {
    const cell = e.target.closest("[data-day]");
    if (!cell) return;
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      cell.click();
      return;
    }
    const row = cell.parentNode;
    const cells = [...row.querySelectorAll("[data-day]")];
    let target = null;
    if (e.key === "ArrowLeft") target = cells[cells.indexOf(cell) - 1];
    else if (e.key === "ArrowRight") target = cells[cells.indexOf(cell) + 1];
    else if (e.key === "Home") target = cells[0];
    else if (e.key === "End") target = cells[cells.length - 1];
    else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
      const other = e.key === "ArrowUp" ? row.previousElementSibling : row.nextElementSibling;
      target = other && other.querySelector(`[data-week="${cell.dataset.week}"]`);
    } else return;
    e.preventDefault(); // the arrows must not scroll the page
    if (target) moveTo(target.dataset.day, true);
  }

  const draw = () => {
    const focused = root.contains(document.activeElement);
    weeks = weeksFor(root.clientWidth);
    clear(root).appendChild(calendarParts(byDay, weeks, opts, onKeydown, (day) => moveTo(day, false)));
    const all = [...root.querySelectorAll("[data-day]")].map((cell) => cell.dataset.day).sort();
    if (all.length === 0) return;
    // The tab stop stays on its day; a day that left the grid hands it to
    // the oldest one on screen, a fresh grid starts on today.
    if (!current) current = all[all.length - 1];
    if (!cellOf(current)) current = all[0];
    moveTo(current, focused);
  };
  root.update = draw;
  if (typeof ResizeObserver === "function") {
    new ResizeObserver(() => {
      if (root.clientWidth > 0 && weeks && weeksFor(root.clientWidth) !== weeks) draw();
    }).observe(root);
  }
  return root;
}

function calendarParts(byDay, weeks, opts, onKeydown, onPick) {
  const species = opts.metric === "species";
  const value = (d) => (d ? (species ? d.species : d.count) || 0 : 0);
  const locale = currentLocale();
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  // The first day of the current week, then back to the first week on screen.
  const offset = (today.getDay() - (weekStartsSunday() ? 0 : 1) + 7) % 7;
  const first = new Date(today.getFullYear(), today.getMonth(), today.getDate() - offset - (weeks - 1) * 7);
  const dateAt = (week, weekday) => new Date(first.getFullYear(), first.getMonth(), first.getDate() + week * 7 + weekday);

  let max = 1;
  for (let week = 0; week < weeks; week++) {
    for (let weekday = 0; weekday < 7; weekday++) max = Math.max(max, value(byDay.get(isoDay(dateAt(week, weekday)))));
  }

  const columns = `--cal-weeks:${weeks}`;
  // A month is named above the week that holds its 1st; the month the grid
  // starts in only when the next name is far enough away. The last column
  // has no room for a name.
  const holdsFirst = (week) => week < weeks && dateAt(week, 6).getDate() <= 7;
  const monthName = (date) => date.toLocaleDateString(locale, { month: "short" });
  const months = h("div", { class: "cal-row cal-months", style: columns, "aria-hidden": "true" }, [h("span")]);
  for (let week = 0; week < weeks; week++) {
    let text = "";
    if (week < weeks - 1 || weeks === 1) {
      if (holdsFirst(week)) text = monthName(dateAt(week, 6));
      else if (week === 0 && !holdsFirst(1) && !holdsFirst(2)) text = monthName(dateAt(0, 0));
    }
    months.appendChild(h("span", { class: "cal-month", text }));
  }

  const rows = [];
  for (let weekday = 0; weekday < 7; weekday++) {
    const sample = dateAt(0, weekday);
    const row = h("div", { class: "cal-row", role: "row", style: columns }, [
      h("span", {
        class: "cal-weekday", role: "rowheader",
        "aria-label": sample.toLocaleDateString(locale, { weekday: "long" }),
        text: weekday % 2 === 0 ? sample.toLocaleDateString(locale, { weekday: "short" }) : "",
      }),
    ]);
    for (let week = 0; week < weeks; week++) {
      const date = dateAt(week, weekday);
      if (date > today) {
        row.appendChild(h("span", { class: "cal-gap", "aria-hidden": "true" }));
        continue;
      }
      const day = isoDay(date);
      const entry = byDay.get(day);
      const long = date.toLocaleDateString(locale, { day: "numeric", month: "long", year: "numeric" });
      const label = entry && entry.count
        ? tf("calendar.cell", { date: long, n: entry.count, species: entry.species })
        : tf("calendar.cell_empty", { date: long });
      const open = entry && entry.count && opts.onDay;
      row.appendChild(h("span", {
        class: `cal-cell heat-${heatLevel(value(entry), max)}` + (open ? " is-link" : "") + (date.getTime() === today.getTime() ? " is-today" : ""),
        role: "gridcell", tabindex: "-1", title: label, "aria-label": label,
        dataset: { day, week: String(week) },
        // A tap moves the tab stop along, so Tab comes back to this day.
        onClick: (e) => {
          onPick(day);
          if (open) opts.onDay(day, e.currentTarget);
        },
      }));
    }
    rows.push(row);
  }

  const grid = h("div", {
    class: "cal-grid", role: "grid",
    "aria-label": species ? t("calendar.label_species") : t("calendar.label_detections"),
    onKeydown,
  }, rows);
  const legend = h("div", { class: "heat-legend cal-legend", "aria-hidden": "true" }, [
    h("span", { text: t("stats.heatmap.legend_low") }),
    ...Array.from({ length: HEAT_STEPS }, (_, i) => h("span", { class: `heat-swatch heat-${i + 1}` })),
    h("span", { text: t("stats.heatmap.legend_high") }),
  ]);
  return h("div", { class: "cal-body" }, [months, grid, legend]);
}

// morningWindow is the dawn chorus window of a day (F-76) in unix seconds:
// 120 minutes before to 240 minutes after sunrise, or 03:00–10:00 local time
// without sun times (no location). dayStart is the day's local midnight,
// utcOffset (minutes east of UTC) the offset the day's activity was asked
// with, sun its answer's {sunrise} in minutes after that midnight.
const FIRST_SONG_BEFORE_MIN = 120, FIRST_SONG_AFTER_MIN = 240;

export function morningWindow(dayStart, utcOffset, sun) {
  const y = dayStart.getFullYear(), m = dayStart.getMonth(), d = dayStart.getDate();
  if (!sun) {
    return { start: new Date(y, m, d, 3).getTime() / 1000, end: new Date(y, m, d, 10).getTime() / 1000, sunrise: null };
  }
  // The server counts sunrise from midnight at utcOffset, which on the day
  // of a DST change is not the device's own midnight.
  const sunrise = Date.UTC(y, m, d) / 1000 - utcOffset * 60 + sun.sunrise * 60;
  return { start: sunrise - FIRST_SONG_BEFORE_MIN * 60, end: sunrise + FIRST_SONG_AFTER_MIN * 60, sunrise };
}

// noteFirstSong adds a live detection (F-33) to a first-song list: a species
// heard for the first time inside the window joins it. True when the list
// changed. (A species already listed was heard earlier.)
export function noteFirstSong(species, det, win) {
  const at = new Date(det.timestamp).getTime() / 1000;
  if (!(at >= win.start && at < win.end)) return false;
  const key = det.scientificName || det.commonName;
  if (species.some((sp) => (sp.scientificName || sp.commonName) === key)) return false;
  species.push({ commonName: det.commonName, scientificName: det.scientificName, count: 1, first: det.timestamp });
  return true;
}

// firstSongList ranks the species of a morning by their first detection
// (F-76). species are those of the activity endpoint for the window, each
// with first (a timestamp); opts.start, opts.end and opts.sunrise (unix
// seconds, sunrise null without a location) are the window, see
// morningWindow(). The ordered list carries the content: rank, name, clock
// time and the distance to sunrise in words. The timeline beside it (a dot
// per species, ☼ at sunrise) is decoration. The first FIRST_SONG_INITIAL
// species show at once, the rest on request. With opts.href(sp) the name
// links to the species' detections. The returned element's update() redraws
// it after species changed in place (live detections).
const FIRST_SONG_INITIAL = 10;

export function firstSongList(species, opts) {
  const root = h("div", { class: "first-song" });
  let all = false;
  const span = opts.end - opts.start;
  const at = (seconds) => `left:${Math.min(100, Math.max(0, ((seconds - opts.start) / span) * 100)).toFixed(2)}%`;
  const seconds = (sp) => new Date(sp.first).getTime() / 1000;
  const key = (sp) => sp.scientificName || sp.commonName;
  const links = () => [...root.querySelectorAll("a.first-song-name")];

  function relation(sp) {
    if (opts.sunrise == null) return null;
    const minutes = Math.round((seconds(sp) - opts.sunrise) / 60);
    if (minutes === 0) return t("first_song.at_sunrise");
    const n = Math.abs(minutes);
    const duration = n < 60
      ? tf("first_song.minutes", { n })
      : n % 60 === 0 ? tf("first_song.full_hours", { h: n / 60 }) : tf("first_song.hours", { h: Math.floor(n / 60), m: n % 60 });
    return minutes < 0 ? tf("first_song.before", { duration }) : tf("first_song.after", { duration });
  }

  root.update = () => {
    const focused = root.contains(document.activeElement) ? document.activeElement.dataset.species : null;
    const sorted = species.slice().sort((a, b) => seconds(a) - seconds(b));
    const shown = all ? sorted : sorted.slice(0, FIRST_SONG_INITIAL);
    // The axis above the timelines: where the window starts and ends, and ☼.
    const axis = h("div", { class: "first-song-row first-song-axis", "aria-hidden": "true" }, [
      h("span", { class: "first-song-scale" }, [
        h("span", { text: fmtTime(opts.start * 1000) }),
        opts.sunrise != null ? h("span", { class: "first-song-sun", style: at(opts.sunrise), text: "☼" }) : null,
        h("span", { text: fmtTime(opts.end * 1000) }),
      ]),
    ]);
    const list = h("ol", { class: "first-song-list", role: "list" }, shown.map((sp, i) => {
      const name = sp.commonName || sp.scientificName;
      const href = opts.href ? opts.href(sp) : null;
      const rel = relation(sp);
      return h("li", { class: "first-song-row" }, [
        h("span", { class: "first-song-rank", "aria-hidden": "true", text: String(i + 1) }),
        h("span", { class: "first-song-text" }, [
          href
            ? h("a", { class: "first-song-name", href, text: name, dataset: { species: key(sp) } })
            : h("span", { class: "first-song-name", text: name }),
          h("span", { class: "first-song-when" }, [
            h("span", { class: "first-song-time", text: fmtTime(sp.first) }),
            rel ? h("span", { class: "first-song-rel", text: rel }) : null,
          ]),
        ]),
        h("span", { class: "first-song-track", "aria-hidden": "true" }, [
          opts.sunrise != null ? h("span", { class: "first-song-sunline", style: at(opts.sunrise) }) : null,
          h("span", { class: "first-song-dot", style: at(seconds(sp)) }),
        ]),
      ]);
    }));
    const more = sorted.length > shown.length
      ? h("button", {
        class: "btn-secondary activity-more", type: "button",
        text: tf("stats.activity.show_all", { n: sorted.length }),
        onClick: () => {
          all = true;
          root.update();
          // The focus moves on to the first species that was added.
          const next = links()[FIRST_SONG_INITIAL];
          if (next) next.focus();
        },
      })
      : null;
    clear(root).append(axis, list);
    if (more) root.appendChild(more);
    if (focused) {
      const again = links().find((a) => a.dataset.species === focused);
      if (again) again.focus({ preventScroll: true });
    }
  };
  root.update();
  return root;
}

// shortLatin abbreviates the genus: "Turdus merula" → "T. merula".
function shortLatin(name) {
  const parts = name.split(" ");
  return parts.length > 1 ? `${parts[0].charAt(0)}. ${parts.slice(1).join(" ")}` : name;
}

// errorPanel shows a failed request; with onRetry it offers "Try again"
// (connection drops on the Pi are usually over within seconds).
export function errorPanel(err, onRetry) {
  return h("div", { class: "error-panel", role: "alert" }, [
    h("p", { text: errorText(err) }),
    onRetry ? h("button", { class: "btn-secondary", type: "button", text: t("common.retry"), onClick: onRetry }) : null,
  ]);
}
