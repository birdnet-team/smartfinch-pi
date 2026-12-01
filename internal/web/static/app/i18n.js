// i18n.js — client-side translation layer (F-30). Loads the bundle for the
// device language once at bootstrap; pages call t(key) for every user-facing
// string. New modules must not hard-code UI strings (architecture.md §4.5).

import { api } from "./api.js";

let strings = {};
let language = "de";
let languages = ["de", "en"];
// Unit and format profile (F-49): "de" or "us", derived from the language
// on the server unless set in the settings.
let region = "de";

// initI18n loads the translation bundle. Must resolve before the first
// render; on failure the app still works, t() then returns the key itself.
export async function initI18n() {
  try {
    const data = await api.i18n();
    strings = (data && data.strings) || {};
    language = (data && data.language) || "de";
    languages = (data && data.languages) || languages;
    region = (data && data.formatRegion) || (language === "en" ? "us" : "de");
    document.documentElement.lang = language;
  } catch (_) {
    // Offline/error: keep defaults; keys render as fallback.
  }
}

// t returns the translation for key; missing keys fall back to the key
// itself so untranslated strings are visible during development.
export function t(key) {
  return Object.prototype.hasOwnProperty.call(strings, key) ? strings[key] : key;
}

// tf is t with {placeholder} substitution: tf("settings.wifi.saved", { ssid: "Zuhause" }).
// Unknown placeholders stay visible, like missing keys in t().
export function tf(key, vars) {
  return t(key).replace(/\{(\w+)\}/g, (match, name) =>
    vars && Object.prototype.hasOwnProperty.call(vars, name) ? String(vars[name]) : match
  );
}

// errorText is the user-facing text for a failed request: a lost connection
// gets an explanation (api.js code "network"), anything else the server's
// message.
export function errorText(err) {
  if (err && err.code === "network") return t("common.network_error");
  return t("common.error") + ": " + (err && err.message ? err.message : String(err));
}

export function currentLanguage() {
  return language;
}

export function availableLanguages() {
  return languages.slice();
}

export function formatRegion() {
  return region;
}
