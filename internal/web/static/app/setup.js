// setup.js — the onboarding wizard, served while setup_completed is false.
// Replaces the former inline script in ui.go (architecture.md §9.1): it uses
// the same ES modules as the app — i18n for every text, api.js for every
// request, and the device/WLAN/hotspot panels from settings-network.js, so
// onboarding and the settings page share one implementation.
//
// Steps: welcome (language) → device name → location → emergency hotspot →
// WLAN → finish (summary, microphone check, identify device, "start
// detection" switch). The location comes before the network steps: joining
// a WLAN can cut the visitor's connection to the hotspot.

import { h, clear } from "./dom.js";
import { api, setUnauthorizedHandler } from "./api.js";
import { initI18n, t, tf, currentLanguage, availableLanguages, errorText } from "./i18n.js";
import { buildNetworkPanels, originFor } from "./pages/settings-network.js";
import { buildLocationPicker, formatPoint } from "./location-picker.js";
import { saveRuntimePatch } from "./runtime.js";
import { panel, spinner, errorPanel, lockedPanel } from "./widgets.js";
import { buildIdentify } from "./identify.js";
import { loadPortalNotice } from "./portal.js";
import { initAuth, fullAccess, signIn, renderAuthIndicator, setRerenderHandler, markSignedOut, requireLogin } from "./auth.js";

const root = document.getElementById("setup");
const STEPS = ["welcome", "device", "location", "hotspot", "wifi", "finish"];

let step = 0;
let state = null;
let panels = null; // persistent step panels, so typed input survives navigation
let locationStep = null; // { element, dirty(), save() }
// "Done" for phones in the hotspot's login window (F-02), above every step.
let portalNotice = null;

async function bootstrap() {
  await initI18n();
  document.title = t("setup.page_title");
  // Setup with protection on (a reset kept the password, F-72): every step
  // changes the device, so the wizard needs a session like the settings.
  await initAuth();
  renderAuthIndicator(document.getElementById("appAuth"));
  setUnauthorizedHandler(() => { markSignedOut(); requireLogin(); });
  // Sign-in, sign-out and an expired session start the wizard afresh.
  setRerenderHandler(() => location.reload());
  try {
    state = await api.state();
  } catch (err) {
    clear(root).appendChild(h("div", { class: "panel error-panel", text: errorText(err) }));
    return;
  }
  if (!state.setupMode) {
    location.replace("/");
    return;
  }
  if (!fullAccess()) {
    clear(root).appendChild(lockedPanel(null, () => signIn(), t("setup.locked_hint")));
    return;
  }
  syncClockIfNeeded();
  const [device, wifi, hotspot] = buildNetworkPanels({ onboarding: true, level: 3 });
  locationStep = buildLocationStep(state.config.runtime);
  panels = { device, wifi, hotspot, location: locationStep.element };
  render();
  loadPortalNotice().then((notice) => {
    portalNotice = notice;
    if (notice) root.prepend(notice);
  });
}

// syncClockIfNeeded (F-37): the Pi has no RTC. During setup the visitor's
// clock is adopted silently when the Pi is more than 2 minutes off and NTP has
// not synchronized it yet — otherwise the first detections get wrong dates.
async function syncClockIfNeeded() {
  try {
    const ts = await api.systemTime();
    if (ts && !ts.ntpSynced && Math.abs(Date.now() - ts.epochMs) > 120000) {
      await api.setSystemTime(Date.now());
    }
  } catch (_) {}
}

function render() {
  const name = STEPS[step];
  const heading = h("h2", { class: "setup-step-title", tabindex: "-1", text: t("setup.step." + name) });
  const body = h("div", { class: "setup-body" });
  const nav = h("div", { class: "setup-nav" });

  if (name === "welcome") {
    renderWelcome(body, nav);
  } else if (name === "finish") {
    renderFinish(body, nav);
  } else {
    body.append(h("p", { class: "setup-intro", text: t("setup.intro." + name) }), panels[name]);
    nav.append(backButton(), nextButton());
  }

  clear(root).append(
    ...(portalNotice ? [portalNotice] : []),
    progress(),
    ...(state.adapterMode === "safe" ? [h("p", { class: "setup-safe-mode", text: t("setup.safe_mode") })] : []),
    h("section", { class: "panel setup-panel", "aria-labelledby": "setupStepTitle" }, [
      Object.assign(heading, { id: "setupStepTitle" }),
      body,
      nav,
    ]),
  );
  heading.focus({ preventScroll: true });
  window.scrollTo({ top: 0 });
}

function progress() {
  return h("ol", { class: "setup-steps", "aria-label": t("setup.progress_label") }, STEPS.map((name, i) =>
    h("li", {
      class: "setup-step" + (i === step ? " current" : i < step ? " done" : ""),
      "aria-current": i === step ? "step" : null,
    }, [h("span", { class: "setup-step-number", text: String(i + 1) }), h("span", { class: "setup-step-label", text: t("setup.step." + name) })])
  ));
}

async function go(delta) {
  // Leaving the location step saves it: a tap on the map plus "Next" is all
  // the step should take. A failed save keeps the step open with the error.
  if (STEPS[step] === "location" && locationStep.dirty() && !(await locationStep.save())) return;
  if (!confirmUnsaved()) return;
  step = Math.max(0, Math.min(STEPS.length - 1, step + delta));
  render();
}

// confirmUnsaved warns before leaving a step whose form still holds input
// that was never saved (the panels clear their forms after a save).
function confirmUnsaved() {
  const name = STEPS[step];
  const value = (id) => {
    const el = document.getElementById(id);
    return el ? el.value.trim() : "";
  };
  if (name === "wifi" && (value("wifiPassword") || (value("wifiSsid") && !document.getElementById("wifiSsid").readOnly))) {
    return confirm(t("setup.unsaved_wifi"));
  }
  if (name === "hotspot" && value("hotspotPassword")) {
    return confirm(t("setup.unsaved_hotspot"));
  }
  return true;
}

function backButton() {
  return h("button", { class: "btn-secondary", type: "button", text: t("setup.back"), onClick: () => go(-1) });
}

function nextButton() {
  return h("button", { class: "btn-primary", type: "button", text: t("setup.next"), onClick: () => go(1) });
}

// --- Welcome ---------------------------------------------------------------------

function renderWelcome(body, nav) {
  body.append(
    h("p", { class: "setup-intro", text: t("setup.intro.welcome") }),
    h("ol", { class: "setup-overview" }, ["device", "location", "hotspot", "wifi", "finish"].map((name) =>
      h("li", { text: t("setup.overview." + name) }))),
  );
  const languages = availableLanguages();
  if (languages.length > 1) {
    const select = h("select", { id: "setupLanguage" }, languages.map((code) =>
      h("option", { value: code, selected: code === currentLanguage() }, languageName(code))));
    select.addEventListener("change", async () => {
      select.disabled = true;
      try {
        await api.saveLanguage(select.value);
        location.reload();
      } catch (err) {
        select.disabled = false;
        alert(errorText(err));
      }
    });
    body.appendChild(h("div", { class: "field setup-language" }, [
      h("label", { for: "setupLanguage", text: t("settings.language.label") }),
      select,
    ]));
  }
  nav.appendChild(h("button", { class: "btn-primary", type: "button", text: t("setup.start"), onClick: () => go(1) }));
}

function languageName(code) {
  const key = "lang." + code;
  const name = t(key);
  return name === key ? code : name;
}

// --- Location ----------------------------------------------------------------------

// buildLocationStep: site name and the place on the map (F-32), so the range
// filter works from the first detection. Skipping keeps every species until
// a location is set in the settings.
function buildLocationStep(rt) {
  const name = h("input", {
    type: "text", id: "location", maxlength: "120", value: rt.location || "",
    placeholder: t("settings.location.placeholder"),
  });
  const picker = buildLocationPicker({ latitude: rt.latitude, longitude: rt.longitude });
  const msg = h("div", { class: "form-msg", role: "status" });
  const btn = h("button", { class: "btn-primary", type: "submit", text: t("common.save") });
  let savedName = name.value.trim();

  async function save() {
    btn.disabled = true;
    msg.className = "form-msg";
    msg.textContent = "";
    try {
      const next = await saveRuntimePatch({ location: name.value.trim(), ...picker.read() });
      const saved = next.config.runtime;
      picker.set(saved.latitude, saved.longitude);
      savedName = (saved.location || "").trim();
      msg.className = "form-msg ok";
      msg.textContent = t("common.saved");
      return true;
    } catch (err) {
      if (err.status !== 401) {
        msg.className = "form-msg err";
        msg.textContent = errorText(err);
      }
      return false;
    } finally {
      btn.disabled = false;
    }
  }

  const form = h("form", {
    class: "settings-form",
    onSubmit: (e) => {
      e.preventDefault();
      save();
    },
  }, [
    h("div", { class: "field" }, [
      h("label", { for: "location", text: t("settings.location.label") }),
      name,
      h("span", { class: "field-hint", text: t("settings.location.hint") }),
    ]),
    h("h4", { class: "form-subhead", text: t("settings.location.coords_title") }),
    picker.element,
    msg,
    h("div", { class: "form-actions" }, btn),
  ]);
  return {
    element: panel(null, form),
    dirty: () => picker.isDirty() || name.value.trim() !== savedName,
    save,
  };
}

// --- Finish -----------------------------------------------------------------------

function renderFinish(body, nav) {
  const summary = h("div", {}, spinner(t("common.loading")));
  const micResult = h("p", { class: "setup-mic-result", "aria-live": "polite" });
  const micBtn = h("button", {
    class: "btn-secondary", type: "button", text: t("settings.mic.run"),
    onClick: async () => {
      micBtn.disabled = true;
      micResult.textContent = t("settings.mic.testing");
      try {
        micResult.textContent = micVerdictText(await api.audioLevelTest());
      } catch (err) {
        micResult.textContent = errorText(err);
      } finally {
        micBtn.disabled = false;
      }
    },
  });
  const startAnalysis = h("input", { type: "checkbox", id: "startAnalysis", checked: true });
  const msg = h("div", { class: "form-msg", role: "status" });
  const completeBtn = h("button", { class: "btn-primary", type: "button", text: t("setup.complete") });
  completeBtn.addEventListener("click", async () => {
    completeBtn.disabled = true;
    try {
      const done = await api.completeSetup(startAnalysis.checked);
      // Follow the new .local name when the wizard was opened via the old one;
      // an IP address keeps working as it is.
      const host = done.config.device.hostname;
      const here = location.hostname.toLowerCase();
      location.href = here.endsWith(".local") && here !== host + ".local" ? done.config.device.localUrl + "/" : "/";
    } catch (err) {
      completeBtn.disabled = false;
      msg.className = "form-msg err";
      msg.textContent = errorText(err);
    }
  });

  body.append(
    summary,
    h("div", { class: "setup-mic" }, [
      h("h3", { class: "form-subhead", text: t("settings.mic.title") }),
      h("p", { class: "field-hint", text: t("setup.mic_hint") }),
      micBtn,
      micResult,
    ]),
    h("div", { class: "setup-identify" }, [
      h("h3", { class: "form-subhead", text: t("identify.title") }),
      buildIdentify(api.identify),
    ]),
    h("label", { class: "check-row setup-start" }, [startAnalysis, h("span", { text: t("setup.start_analysis") })]),
  );
  nav.append(backButton(), completeBtn);
  body.appendChild(msg);

  // The summary reads fresh state: the panels may have saved since bootstrap.
  api.state().then((fresh) => {
    state = fresh;
    const c = fresh.config;
    const wifiNames = (c.network.profiles || []).map((p) => p.ssid);
    const rt = c.runtime;
    clear(summary).appendChild(h("ul", { class: "list" }, [
      row(t("setup.summary.name"), c.device.hostname),
      row(t("setup.summary.address"), originFor(c.device, c.device.hostname + ".local")),
      row(t("setup.summary.location"), rt.latitude != null ? formatPoint(rt.latitude, rt.longitude) : t("setup.summary.location_none")),
      row(t("setup.summary.hotspot"), tf(c.network.hotspot.passwordConfigured ? "setup.summary.hotspot_protected" : "setup.summary.hotspot_open", { ssid: c.network.hotspot.ssid })),
      row(t("setup.summary.wifi"), wifiNames.length ? wifiNames.join(", ") : t("setup.summary.wifi_none")),
    ]));
  }, (err) => {
    clear(summary).appendChild(errorPanel(err));
  });
}

function row(label, value) {
  return h("li", {}, [h("span", { text: label }), h("strong", { text: value })]);
}

function micVerdictText(data) {
  if (data.status === "no_microphone") return t("settings.mic.none");
  if (data.status === "busy") return t("settings.mic.busy");
  const verdict = data.verdict || "silent";
  let text = t("settings.mic.verdict." + verdict);
  if (verdict === "silent") text += " — " + t("settings.mic.hint.silent");
  if (verdict === "low") text += " — " + t("settings.mic.hint.low");
  if (data.simulated) text += " (" + t("settings.mic.simulated") + ")";
  return text;
}

bootstrap();
