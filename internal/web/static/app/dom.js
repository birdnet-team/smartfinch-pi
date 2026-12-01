// dom.js — tiny DOM + formatting helpers shared by all UI components.
// Building nodes directly (instead of innerHTML) lets list pages update in
// place and avoids re-parsing large HTML strings on every render.

import { t, tf, currentLanguage, formatRegion } from "./i18n.js";

// SVG elements must be created in the SVG namespace: document.createElement
// ("svg") yields an inert HTML element, so every icon rendered blank.
const SVG_NS = "http://www.w3.org/2000/svg";
const SVG_TAGS = new Set(["svg", "path", "circle", "rect", "g", "line", "polyline", "polygon", "text"]);

export function h(tag, attrs, children) {
  const el = SVG_TAGS.has(tag) ? document.createElementNS(SVG_NS, tag) : document.createElement(tag);
  if (attrs) {
    for (const [k, v] of Object.entries(attrs)) {
      if (v == null || v === false) continue;
      // setAttribute works for HTML and SVG alike (SVG className is read-only).
      if (k === "class") el.setAttribute("class", v);
      else if (k === "html") el.innerHTML = v;
      else if (k === "text") el.textContent = v;
      else if (k.startsWith("on") && typeof v === "function") {
        el.addEventListener(k.slice(2).toLowerCase(), v);
      } else if (k === "dataset") {
        for (const [dk, dv] of Object.entries(v)) el.dataset[dk] = dv;
      } else if (v === true) {
        el.setAttribute(k, "");
      } else {
        el.setAttribute(k, v);
      }
    }
  }
  appendChildren(el, children);
  return el;
}

export function appendChildren(el, children) {
  if (children == null || children === false) return;
  if (Array.isArray(children)) {
    for (const c of children) appendChildren(el, c); // flatten nested arrays
    return;
  }
  el.appendChild(
    typeof children === "string" || typeof children === "number"
      ? document.createTextNode(String(children))
      : children
  );
}

export function clear(el) {
  while (el.firstChild) el.removeChild(el.firstChild);
  return el;
}

// Formats follow the device settings, not the browser locale, so everyone
// sees the same format on every device. Words (month names, relative times)
// follow the UI language (F-30); numbers, numeric dates, clock times and
// units follow the format region (F-49: "de" = 31.12.2026, 14:05, 1,5, °C;
// "us" = 12/31/2026, 2:05 PM, 1.5, °F). The region defaults to the UI
// language, so an English UI gets US formats, and one page never mixes two.
const LOCALES = { de: "de-DE", en: "en-US" };
const REGION_LOCALES = { de: "de-DE", us: "en-US" };
const uiLocale = () => LOCALES[currentLanguage()] || "de-DE";
const regionLocale = () => REGION_LOCALES[formatRegion()] || "de-DE";
const isUS = () => formatRegion() === "us";
// US dates and clocks drop leading zeros ("9/7/2026", "2:05 PM"), German
// ones keep them ("07.09.2026", "09:05").
const digits = () => (isUS() ? "numeric" : "2-digit");

// currentLocale is the BCP 47 locale for Intl/toLocale* calls in pages that
// render words (month names); numeric formats go through the helpers below.
export function currentLocale() {
  return uiLocale();
}

function validDate(value) {
  const d = new Date(value);
  return isNaN(d.getTime()) || d.getFullYear() <= 1970 ? null : d;
}

export function fmtDateTime(value) {
  const d = validDate(value);
  if (!d) return "—";
  return d.toLocaleString(regionLocale(), {
    year: "numeric", month: digits(), day: digits(),
    hour: digits(), minute: "2-digit", second: "2-digit",
  });
}

// fmtTime is the short clock time ("17:22" / "5:22 PM") used next to
// relative times.
export function fmtTime(value) {
  const d = validDate(value);
  return d ? d.toLocaleTimeString(regionLocale(), { hour: digits(), minute: "2-digit" }) : "—";
}

// fmtHour is a compact hour label for chart axes: "6" / "6a", "18" / "6p";
// 24 is the end of the day ("24" / "12a").
export function fmtHour(hour) {
  if (!isUS()) return String(hour);
  const hr = hour % 24;
  return `${hr % 12 || 12}${hr < 12 ? "a" : "p"}`;
}

// fmtDate is a calendar date ("07.09.2026" / "9/7/2026").
export function fmtDate(value) {
  const d = validDate(value);
  return d ? d.toLocaleDateString(regionLocale(), { year: "numeric", month: digits(), day: digits() }) : "—";
}

// fmtDayMonth is a date without year ("07.09." / "9/7") for chart labels.
export function fmtDayMonth(value) {
  const d = validDate(value);
  return d ? d.toLocaleDateString(regionLocale(), { day: digits(), month: digits() }) : "—";
}

// weekStartsSunday: US weeks start on Sunday, German (ISO) weeks on Monday.
export function weekStartsSunday() {
  return isUS();
}

// isoWeek is the ISO 8601 calendar week of a date ({ week, year }; the year
// is the week's year, e.g. 2027-01-01 is week 53 of 2026).
export function isoWeek(value) {
  const d = new Date(value);
  // The Thursday of the date's week decides the week and its year.
  const thursday = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 3 - ((d.getDay() + 6) % 7));
  const jan1 = new Date(thursday.getFullYear(), 0, 1);
  const dayOfYear = Math.round((thursday - jan1) / 86400000);
  return { week: Math.floor(dayOfYear / 7) + 1, year: thursday.getFullYear() };
}

export function fmtRelative(value) {
  const d = validDate(value);
  if (!d) return "";
  const secs = Math.round((Date.now() - d.getTime()) / 1000);
  if (secs < 60) return t("time.just_now");
  const mins = Math.round(secs / 60);
  if (mins < 60) return tf("time.minutes_ago", { n: mins });
  const hours = Math.round(mins / 60);
  if (hours < 24) return tf("time.hours_ago", { n: hours });
  const days = Math.round(hours / 24);
  return days === 1 ? t("time.day_ago") : tf("time.days_ago", { n: days });
}

// fmtDuration renders an uptime like "3 Std. 12 Min." / "2 Tg. 4 Std.".
export function fmtDuration(seconds) {
  const mins = Math.floor(seconds / 60);
  const hours = Math.floor(mins / 60);
  const days = Math.floor(hours / 24);
  if (days > 0) return tf("time.duration_days", { d: days, h: hours % 24 });
  if (hours > 0) return tf("time.duration_hours", { h: hours, m: mins % 60 });
  return tf("time.duration_minutes", { m: mins });
}

// localMidnight is the start of today in the viewer's time zone (unix s).
export function localMidnight() {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  return Math.floor(d.getTime() / 1000);
}

// fmtNumber formats with the format region's decimal separator ("2,5" / "2.5").
export function fmtNumber(value, digits = 0) {
  return Number(value).toLocaleString(regionLocale(), { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

// parseNumber reads a number typed in either style ("2,5" or "2.5"); NaN
// when the input is not a number.
export function parseNumber(raw) {
  const v = String(raw).trim().replace(",", ".");
  return v === "" ? NaN : Number(v);
}

// Temperatures are stored in °C (F-47); US formats show and take °F
// (F-49). Conversion happens only here, in the presentation layer.
export function tempUnit() {
  return isUS() ? "°F" : "°C";
}

export function toDisplayTemp(celsius) {
  return isUS() ? celsius * 9 / 5 + 32 : celsius;
}

export function fromDisplayTemp(value) {
  return isUS() ? (value - 32) * 5 / 9 : value;
}

// roundTemp is a °C value in the display unit, rounded to one decimal.
export function roundTemp(celsius) {
  return Math.round(toDisplayTemp(celsius) * 10) / 10;
}

// fmtTempValue renders a °C value in the display unit without the unit
// ("18" / "64,4"): one decimal, none for whole numbers, or exactly digits.
export function fmtTempValue(celsius, digits) {
  if (digits != null) return fmtNumber(toDisplayTemp(celsius), digits);
  const v = roundTemp(celsius);
  return fmtNumber(v, Number.isInteger(v) ? 0 : 1);
}

// fmtTemp renders a °C value with the display unit ("18 °C" / "64.4 °F").
export function fmtTemp(celsius, digits) {
  return fmtTempValue(celsius, digits) + " " + tempUnit();
}

// fmtBytes renders a size like the SD card tools do: "18,2 GB", "820 MB".
export function fmtBytes(bytes) {
  const mb = Number(bytes) / 1048576;
  if (mb < 1024) return fmtNumber(mb, 0) + " MB";
  const gb = mb / 1024;
  return fmtNumber(gb, gb < 100 ? 1 : 0) + " GB";
}

// CONFIDENCE_MIN are the lower bounds of the confidence classes; the
// detection filter (F-65) uses the same ones as the card's badge.
export const CONFIDENCE_MIN = { high: 0.9, medium: 0.75 };

export function confidenceClass(c) {
  if (c >= CONFIDENCE_MIN.high) return "high";
  if (c >= CONFIDENCE_MIN.medium) return "medium";
  return "low";
}

// copyText puts text on the clipboard and reports whether that worked. The
// Clipboard API needs a secure context, which http://<name>.local is not,
// so the old execCommand route through a hidden textarea comes second.
export async function copyText(text) {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch (_) {
      // fall through
    }
  }
  const area = h("textarea", { readonly: true, class: "visually-hidden", "aria-hidden": "true" });
  area.value = text;
  document.body.appendChild(area);
  area.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch (_) {
    ok = false;
  }
  area.remove();
  return ok;
}
