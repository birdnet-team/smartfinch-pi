// weather.js — the station's weather log (F-47) and the weather filter of the
// overviews (F-48). One structured entry per local day: a condition from a
// closed set plus an optional temperature, stored in °C and shown and typed
// in the unit of the format region (°F for US formats, F-49). No free text,
// no names (privacy.md); the last save wins and only its time is shown.
// Entering weather is gated by the preset flag allow_weather_input (F-45).
// The settings switch runtime.weatherEnabled turns the whole feature off:
// pages then show no entry widget, no filter and no stored weather.
// The filter is shared by the statistics and detections pages and kept for
// the browser tab (sessionStorage), so switching pages keeps it.

import {
  h, clear, fmtNumber, fmtRelative, fmtDate, fmtTemp, fmtTempValue, tempUnit, toDisplayTemp, fromDisplayTemp, parseNumber,
} from "./dom.js";
import { api } from "./api.js";
import { t, tf, errorText } from "./i18n.js";

// Mirrors birdnet.WeatherConditions (internal/birdnet/weather.go).
export const CONDITIONS = ["sunny", "partly_cloudy", "cloudy", "rain", "snow", "fog", "storm"];

const ICONS = {
  sunny: "☀️", partly_cloudy: "⛅", cloudy: "☁️", rain: "🌧️", snow: "❄️", fog: "🌫️", storm: "⛈️",
};

// Mirrors MinWeatherTempC/MaxWeatherTempC.
const TEMP_MIN = -40;
const TEMP_MAX = 50;

let enabled = true;

// initWeather stores the settings switch; app.js calls it at bootstrap and
// the settings page after saving.
export function initWeather(on) {
  enabled = on !== false;
}

export function weatherEnabled() {
  return enabled;
}

// localDate is a Date's local calendar day as "YYYY-MM-DD".
export function localDate(d = new Date()) {
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

function conditionLabel(c) {
  return `${ICONS[c] || ""} ${t("weather.condition." + c)}`.trim();
}

// parseTemp reads an optional temperature in the display unit: "" → null,
// otherwise °C in the plausible range (decimal comma accepted), rounded to
// 0.01 °C — far below the 0.1° the UI shows, so a °F value survives the
// round trip. Throws on invalid input.
function parseTemp(raw) {
  if (String(raw).trim() === "") return null;
  const n = parseNumber(raw);
  if (!Number.isFinite(n) || n < toDisplayTemp(TEMP_MIN) || n > toDisplayTemp(TEMP_MAX)) {
    throw new Error(tf("weather.temp_invalid", { min: fmtTempValue(TEMP_MIN), max: fmtTempValue(TEMP_MAX), unit: tempUnit() }));
  }
  return Math.min(TEMP_MAX, Math.max(TEMP_MIN, Math.round(fromDisplayTemp(n) * 100) / 100));
}

// tempPlaceholder is an example in the display unit ("z. B. 18" / "e.g. 64").
function tempPlaceholder() {
  return tf("weather.temp_placeholder", { example: fmtNumber(Math.round(toDisplayTemp(18))) });
}

// weatherSummary is a one-line description of a stored day.
export function weatherSummary(day) {
  if (!day) return "";
  const parts = [conditionLabel(day.condition)];
  if (day.temperatureC != null) parts.push(fmtTemp(day.temperatureC));
  return parts.join(" · ");
}

// weatherPanel renders the entry widget for a day (default today).
// opts.initial is a promise of today's stored entry (or null) from a page
// that loaded it already, so the widget does not ask again;
// opts.onChange(date, entry) runs after a save or a delete (entry null).
export function weatherPanel(opts = {}) {
  const host = h("div", { class: "weather-entry" });
  let date = localDate();
  let current = null;
  let selected = "";

  const dateInput = h("input", {
    type: "date", class: "weather-date", value: date, max: localDate(),
    "aria-label": t("weather.date_label"),
    onChange: (e) => { if (e.target.value) { date = e.target.value; load(); } },
  });
  const chips = h("div", { class: "weather-chips", role: "radiogroup", "aria-label": t("weather.condition_label") });
  const tempInput = h("input", {
    type: "text", inputmode: "decimal", class: "weather-temp", placeholder: tempPlaceholder(),
    "aria-label": tf("weather.temp_label", { unit: tempUnit() }),
  });
  const saveBtn = h("button", { class: "btn-primary", type: "button", text: t("weather.save"), onClick: save });
  const deleteBtn = h("button", { class: "btn-secondary", type: "button", text: t("weather.delete"), onClick: remove });
  const status = h("p", { class: "weather-status muted", "aria-live": "polite" });

  for (const c of CONDITIONS) {
    chips.appendChild(h("button", {
      class: "weather-chip", type: "button", role: "radio", "aria-checked": "false", dataset: { condition: c },
      text: conditionLabel(c),
      onClick: () => { selected = c; markChips(); },
    }));
  }

  function markChips() {
    for (const chip of chips.children) {
      const on = chip.dataset.condition === selected;
      chip.classList.toggle("active", on);
      chip.setAttribute("aria-checked", String(on));
    }
    saveBtn.disabled = !selected;
  }

  function renderStatus() {
    deleteBtn.hidden = !current;
    status.textContent = current
      ? tf("weather.updated", { when: fmtRelative(current.updatedAt) })
      : t("weather.none_yet");
  }

  async function load(preloaded) {
    try {
      if (preloaded) {
        current = (await preloaded) || null;
      } else {
        const data = await api.weather(date, date);
        current = (data.days || []).find((d) => d.date === date) || null;
      }
    } catch (err) {
      clear(host).appendChild(h("p", { class: "muted", text: errorText(err) }));
      return;
    }
    selected = current ? current.condition : "";
    tempInput.value = current && current.temperatureC != null ? fmtTempValue(current.temperatureC) : "";
    markChips();
    renderStatus();
  }

  async function save() {
    let temp;
    try {
      temp = parseTemp(tempInput.value);
    } catch (err) {
      status.textContent = err.message;
      return;
    }
    saveBtn.disabled = true;
    try {
      current = await api.setWeather(date, selected, temp);
      renderStatus();
      status.textContent = t("weather.saved") + " " + status.textContent;
      if (opts.onChange) opts.onChange(date, current);
    } catch (err) {
      status.textContent = err.code === "weather_input_disabled" ? t("weather.disabled")
        : err.code === "weather_disabled" ? t("weather.switched_off") : errorText(err);
    } finally {
      saveBtn.disabled = !selected;
    }
  }

  async function remove() {
    if (!current || !confirm(tf("weather.delete_confirm", { date: fmtDate(date + "T00:00:00") }))) return;
    try {
      await api.deleteWeather(date);
      current = null;
      selected = "";
      tempInput.value = "";
      markChips();
      renderStatus();
      if (opts.onChange) opts.onChange(date, null);
    } catch (err) {
      status.textContent = errorText(err);
    }
  }

  host.append(
    h("label", { class: "toolbar-label" }, [t("weather.date_label"), dateInput]),
    chips,
    h("div", { class: "weather-actions" }, [
      h("label", { class: "toolbar-label" }, [tf("weather.temp_label", { unit: tempUnit() }), tempInput]),
      saveBtn, deleteBtn,
    ]),
    status,
  );
  load(opts.initial);
  return host;
}

// --- Filter (F-48) ---------------------------------------------------------

const FILTER_KEY = "smartfinch.weatherFilter";
let filter = readFilter();

function readFilter() {
  try {
    const raw = JSON.parse(sessionStorage.getItem(FILTER_KEY) || "null");
    if (raw && typeof raw === "object") {
      return {
        conditions: Array.isArray(raw.conditions) ? raw.conditions.filter((c) => CONDITIONS.includes(c)) : [],
        tempMin: typeof raw.tempMin === "number" ? raw.tempMin : null,
        tempMax: typeof raw.tempMax === "number" ? raw.tempMax : null,
      };
    }
  } catch (_) {}
  return { conditions: [], tempMin: null, tempMax: null };
}

function storeFilter() {
  try { sessionStorage.setItem(FILTER_KEY, JSON.stringify(filter)); } catch (_) {}
}

// weatherFilter is the current filter, or null while nothing is filtered or
// weather is switched off (the api helpers then send no weather parameters;
// a filter kept from before stays stored for when it is on again). The temperature bounds
// are widened by half the display step (0.05°), so a day shown as "20 °F"
// passes "from 20 °F" even when its °C value converts to 19.98 °F.
export function weatherFilter() {
  if (!enabled) return null;
  const active = filter.conditions.length > 0 || filter.tempMin != null || filter.tempMax != null;
  if (!active) return null;
  const half = fromDisplayTemp(0.05) - fromDisplayTemp(0);
  return {
    conditions: filter.conditions.slice(),
    tempMin: filter.tempMin != null ? filter.tempMin - half : null,
    tempMax: filter.tempMax != null ? filter.tempMax + half : null,
  };
}

// weatherFilterSummary names the active filter in one line ("☀️ Sonnig,
// 🌧️ Regen · ab 10 °C"), or "" while nothing is filtered: the text of its chip
// in a filter bar (F-65).
export function weatherFilterSummary() {
  if (weatherFilter() === null) return "";
  const parts = [];
  if (filter.conditions.length) parts.push(filter.conditions.map(conditionLabel).join(", "));
  if (filter.tempMin != null) parts.push(tf("weather.filter_from", { temp: fmtTemp(filter.tempMin) }));
  if (filter.tempMax != null) parts.push(tf("weather.filter_to", { temp: fmtTemp(filter.tempMax) }));
  return parts.join(" · ");
}

// weatherFilterBar renders condition chips, a temperature range and a note
// on days without weather data; onChange runs after every change. The
// returned element's reset() clears the filter like its own reset button.
export function weatherFilterBar(onChange) {
  const chips = h("div", { class: "weather-chips", role: "group", "aria-label": t("weather.filter_conditions") });
  const minInput = h("input", {
    type: "text", inputmode: "decimal", class: "weather-temp", placeholder: t("weather.filter_min_placeholder"),
    "aria-label": tf("weather.filter_min", { unit: tempUnit() }), value: filter.tempMin != null ? fmtTempValue(filter.tempMin) : "",
    onChange: () => setTemp("tempMin", minInput),
  });
  const maxInput = h("input", {
    type: "text", inputmode: "decimal", class: "weather-temp", placeholder: t("weather.filter_max_placeholder"),
    "aria-label": tf("weather.filter_max", { unit: tempUnit() }), value: filter.tempMax != null ? fmtTempValue(filter.tempMax) : "",
    onChange: () => setTemp("tempMax", maxInput),
  });
  const reset = () => {
    filter = { conditions: [], tempMin: null, tempMax: null };
    minInput.value = "";
    maxInput.value = "";
    minInput.classList.remove("invalid");
    maxInput.classList.remove("invalid");
    changed();
  };
  const resetBtn = h("button", { class: "btn-secondary", type: "button", text: t("weather.filter_reset"), onClick: reset });
  const note = h("p", { class: "weather-filter-note", "aria-live": "polite" });
  let recordedDays = null;

  for (const c of CONDITIONS) {
    chips.appendChild(h("button", {
      class: "weather-chip", type: "button", "aria-pressed": "false", dataset: { condition: c },
      text: conditionLabel(c),
      onClick: () => {
        const i = filter.conditions.indexOf(c);
        if (i >= 0) filter.conditions.splice(i, 1); else filter.conditions.push(c);
        changed();
      },
    }));
  }

  function setTemp(key, input) {
    try {
      filter[key] = parseTemp(input.value);
      input.classList.remove("invalid");
    } catch (_) {
      input.classList.add("invalid");
      return;
    }
    changed();
  }

  function render() {
    for (const chip of chips.children) {
      const on = filter.conditions.includes(chip.dataset.condition);
      chip.classList.toggle("active", on);
      chip.setAttribute("aria-pressed", String(on));
    }
    const active = weatherFilter() !== null;
    resetBtn.hidden = !active;
    note.classList.toggle("active", active);
    if (recordedDays === 0) {
      note.textContent = t("weather.filter_no_data");
    } else if (active) {
      note.textContent = filter.tempMin != null || filter.tempMax != null
        ? t("weather.filter_note_temp")
        : t("weather.filter_note");
    } else {
      note.textContent = recordedDays != null ? tf("weather.filter_recorded", { n: recordedDays }) : "";
    }
  }

  function changed() {
    storeFilter();
    render();
    onChange();
  }

  api.weather().then((data) => { recordedDays = (data.days || []).length; render(); }).catch(() => {});
  render();

  const element = h("div", { class: "weather-filter" }, [
    h("span", { class: "weather-filter-title", text: t("weather.filter_title") }),
    chips,
    h("div", { class: "weather-actions" }, [
      h("label", { class: "toolbar-label" }, [tf("weather.filter_min", { unit: tempUnit() }), minInput]),
      h("label", { class: "toolbar-label" }, [tf("weather.filter_max", { unit: tempUnit() }), maxInput]),
      resetBtn,
    ]),
    note,
  ]);
  element.reset = reset;
  return element;
}
