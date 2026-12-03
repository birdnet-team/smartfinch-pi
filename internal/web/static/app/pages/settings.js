// settings.js — the settings page, split into tabs (one visible at a time):
//   • General: appearance (this browser only), language and formats,
//     preset, weather on/off, location, time & date.
//   • Device: system status, microphone test, recording storage, identify
//     device (LED), software update, reboot and shutdown.
//   • Network: name & address, WLAN, emergency hotspot.
//   • Security: settings password and protection level.
//   • Analysis: detection on/off, animal groups, species lists (F-26), tuning,
//     range filter, error log.
//   • Feedback: survey link and the tester report (F-84).
// With protection on and no session, sections outside the open areas are
// neither built nor fetched; each tab shows them as one lock tile (F-72).
// The active tab lives in the hash ("#/settings?tab=network"), so links and
// bookmarks open the right tab; switching tabs only rewrites the URL, it does
// not re-render, so unsaved input in another tab survives. Polling stays light
// on the Pi: detection state and logs only while the analysis tab is shown,
// system status only while the device tab is shown. render() returns a
// cleanup that stops the poller when the user navigates away.

import { h, clear, fmtDateTime, fmtNumber, fmtDuration, fmtBytes, fmtTemp, currentLocale } from "../dom.js";
import { api } from "../api.js";
import { t, tf, currentLanguage, availableLanguages, errorText } from "../i18n.js";
import {
  authState, onAuthChange, logout, markAuthenticated, withLogin, signIn, can, fullAccess, passwordWarning,
  AREAS, AREA_LIST, LEVELS,
} from "../auth.js";
import { pageHeader, panel, spinner, errorPanel, lockedPanel, tabBar } from "../widgets.js";
import { saveRuntimePatch, saveAnalysisPatch } from "../runtime.js";
import { buildLocationPicker } from "../location-picker.js";
import { buildNetworkPanels } from "./settings-network.js";
import { buildIdentify } from "../identify.js";
import { buildUpdatePanel } from "./settings-update.js";
import { buildNoticesPanel } from "./settings-notices.js";
import { buildIssuePanel, buildFeedbackReport } from "./settings-feedback.js";
import { buildSpeciesLists } from "./settings-species.js";
import { THEMES, currentTheme, setTheme } from "../theme.js";
import { FONT_CHOICES, currentFont, setFont } from "../fonts.js";
import { initWeather } from "../weather.js";

const POLL_MS = 5000;

export async function render(container) {
  container.appendChild(pageHeader(t("settings.title"), t("settings.subtitle")));

  const tabs = buildTabs(container);
  const full = fullAccess();

  // Sections the protection level keeps closed are collected per tab and
  // shown there as one lock tile, without their content; they are not even
  // fetched (F-72). section() returns the built content or null.
  const locked = {};
  function section(tab, allowed, title, build, opts) {
    if (!allowed) {
      (locked[tab] = locked[tab] || []).push(title);
      return null;
    }
    const content = build();
    tabs[tab].append(panel(title, content, opts));
    return content;
  }
  const host = (cls) => h("div", cls ? { class: cls } : {}, spinner(t("common.loading")));

  // --- Tab: general ------------------------------------------------------------
  section("general", true, t("settings.theme.title"), buildAppearance, { subtitle: t("settings.theme.subtitle") });
  const languageHost = section("general", full, t("settings.language.title"), () => host(), { subtitle: t("settings.language.subtitle") });
  const presetHost = section("general", full, t("settings.preset.title"), () => host(), { subtitle: t("settings.preset.subtitle") });
  const weatherHost = section("general", full, t("settings.weather.title"), () => host(), { subtitle: t("settings.weather.subtitle") });
  const locationHost = section("general", full, t("settings.location.title"), () => host(), { subtitle: t("settings.location.subtitle") });
  const timeHost = section("general", full, t("settings.time.title"), () => host(), { subtitle: t("settings.time.subtitle") });
  if (presetHost) loadPresetPanel(presetHost);
  if (timeHost) loadTimePanel(timeHost);

  // --- Tab: device ---------------------------------------------------------------
  let disposed = false;
  const deviceCheck = can(AREAS.deviceCheck);
  const statusGrid = section("device", deviceCheck, t("settings.status.title"), () => host("status-grid"));
  let notices = null;
  section("device", deviceCheck, t("settings.notices.title"), () => {
    notices = buildNoticesPanel();
    return notices.node;
  }, { subtitle: t("settings.notices.subtitle") });
  section("device", deviceCheck, t("settings.mic.title"), buildMicTestPanel, { subtitle: t("settings.mic.subtitle") });
  const storageHost = section("device", full, t("settings.storage.title"), () => host(), { subtitle: t("settings.storage.subtitle") });
  section("device", full, t("identify.title"), () => buildIdentify(() => withLogin(api.identify)));
  section("device", full, t("settings.update.title"), () => buildUpdatePanel(() => !disposed), { subtitle: t("settings.update.subtitle") });
  section("device", full, t("settings.power.title"), () => buildPowerPanel(() => !disposed), { subtitle: t("settings.power.subtitle") });

  // --- Tab: network --------------------------------------------------------------
  if (full) tabs.network.append(...buildNetworkPanels());
  else locked.network = [t("settings.tab.network")];

  // --- Tab: security -------------------------------------------------------------
  // With protection off the panel is open: switching it on locks the device.
  let unsubscribe = () => {};
  section("security", full, t("settings.security.title"), () => {
    const securityHost = h("div", {}, renderSecurity());
    unsubscribe = onAuthChange(() => { clear(securityHost).appendChild(renderSecurity()); });
    return securityHost;
  }, { subtitle: t("settings.security.subtitle") });

  // --- Tab: analysis -------------------------------------------------------------
  const analysis = can(AREAS.analysis);
  const controlState = h("div", { class: "control-indicator", "aria-live": "polite" });
  const toggleBtn = h("button", { class: "btn-primary", type: "button", onClick: () => toggleAnalysis() });
  let analysisEnabled = false;
  const control = section("analysis", analysis, t("settings.control.title"),
    () => [controlState, h("div", { class: "control-buttons" }, toggleBtn)], { subtitle: t("settings.control.subtitle") });
  const groupsHost = section("analysis", analysis, t("settings.groups.title"), () => host(), { subtitle: t("settings.groups.subtitle") });
  section("analysis", analysis, t("settings.species.title"), () => buildSpeciesLists(), { subtitle: t("settings.species.subtitle") });
  const tuningHost = section("analysis", analysis, t("settings.tuning.title"), () => host(), { subtitle: t("settings.tuning.subtitle") });
  const rangeHost = section("analysis", analysis, t("settings.range.title"), () => host(), { subtitle: t("settings.range.subtitle") });
  const logsHost = section("analysis", full, t("settings.logs.title"), () => host("logs-host"), { subtitle: t("settings.logs.subtitle") });

  // --- Tab: feedback ------------------------------------------------------------
  // The issue link is open to everyone; the report needs the device check
  // area like the notices (F-84).
  section("feedback", true, t("settings.feedback.issue_title"), buildIssuePanel);
  let feedback = null;
  section("feedback", deviceCheck, t("settings.feedback.report_title"), () => {
    feedback = buildFeedbackReport();
    return feedback.node;
  }, { subtitle: t("settings.feedback.report_subtitle") });

  for (const tab of TAB_IDS) {
    if (locked[tab]) tabs[tab].append(lockedPanel(locked[tab], () => signIn()));
  }

  // Runtime forms render once from the state; each save re-reads the fresh
  // state first (saveRuntimePatch), so forms never overwrite each other.
  const hosts = [languageHost, weatherHost, locationHost, groupsHost, tuningHost, rangeHost, storageHost].filter(Boolean);
  if (hosts.length) {
    try {
      const state = await api.state();
      const rt = state.config.runtime;
      let range = null;
      if (languageHost) renderLanguage(languageHost, state.config.ui || {});
      if (weatherHost) renderWeather(weatherHost, rt);
      if (rangeHost) range = renderRangeFilter(rangeHost, rt);
      if (locationHost) renderLocation(locationHost, rt, (saved) => { if (range) range.locationSaved(saved); });
      if (groupsHost) renderGroups(groupsHost, rt);
      if (tuningHost) renderTuning(tuningHost, rt);
      if (storageHost) renderStorage(storageHost, rt);
    } catch (err) {
      for (const el of hosts) clear(el).appendChild(errorPanel(err));
    }
  }

  // The pollers below are background polls: they do not keep a session
  // alive (F-72).
  async function refreshControl() {
    if (!control || tabs.active() !== "analysis") return;
    try {
      const [status, health] = await Promise.all([api.birdnetStatus(true), api.birdnetHealth(true)]);
      analysisEnabled = !!status.enabled;
      renderControl(controlState, toggleBtn, status, health);
    } catch (err) {
      clear(controlState).appendChild(errorPanel(err));
    }
  }

  async function toggleAnalysis() {
    toggleBtn.disabled = true;
    try {
      await withLogin(analysisEnabled ? api.stopAnalysis : api.startAnalysis);
      await refreshControl();
    } catch (err) {
      if (err.status !== 401) alert(errorText(err));
    } finally {
      toggleBtn.disabled = false;
    }
  }

  // refreshStatus polls /api/state (which asks NetworkManager for WLAN
  // profiles) only while someone actually looks at the device tab.
  async function refreshStatus() {
    if (!statusGrid || tabs.active() !== "device") return;
    try {
      const [state, health, status, audio] = await Promise.all([
        api.state(true),
        api.birdnetHealth(true).catch(() => null),
        api.birdnetStatus(true).catch(() => null),
        api.audioStatus(true).catch(() => null),
      ]);
      renderStatus(statusGrid, state, health, status, audio);
    } catch (err) {
      clear(statusGrid).appendChild(errorPanel(err));
    }
  }

  function refreshNotices() {
    if (!notices || tabs.active() !== "device") return;
    notices.refresh();
  }

  async function refreshLogs() {
    if (!logsHost || tabs.active() !== "analysis") return;
    renderLogs(logsHost, await api.birdnetLogs().catch(() => ({ errors: [] })));
  }

  // The report loads once, when the feedback tab is first shown; after that
  // only its own button reloads it.
  function activateFeedback() {
    if (feedback && tabs.active() === "feedback") feedback.activate();
  }

  function refreshVisible() {
    activateFeedback();
    refreshControl();
    refreshLogs();
    refreshStatus();
    refreshNotices();
  }

  tabs.onChange(refreshVisible);
  refreshVisible();
  const timer = setInterval(refreshVisible, POLL_MS);
  return () => { disposed = true; clearInterval(timer); unsubscribe(); };
}

// securityNotice is the i18n key of the result shown after the security
// panel re-rendered itself (any change re-renders it via onAuthChange):
// after switching protection on, "you are signed in on this device" (F-72).
let securityNotice = "";

// renderSecurity draws the settings-protection controls (F-41, F-72):
// protection off → password, protection level, switch on; protection on →
// level, change password, switch off, sign out.
function renderSecurity() {
  const st = authState();
  const wrap = h("div", {});
  wrap.appendChild(h("div", { class: "security-state" + (st.authRequired ? " on" : "") }, [
    h("span", { class: "dot" }),
    h("span", { text: st.authRequired ? t("settings.security.on") : t("settings.security.off") }),
  ]));
  if (st.authRequired && securityNotice) {
    wrap.appendChild(h("p", { class: "security-notice", role: "status", text: t(securityNotice) }));
  }

  const pwLabel = st.authRequired ? t("settings.security.new_password") : t("settings.security.password");
  const pw = h("input", { type: "password", id: "settingsPassword", autocomplete: "new-password" });
  const warning = h("p", { class: "password-warning", role: "status" });
  const msg = h("div", { class: "form-msg" });
  let deviceNames = [];
  api.state().then((s) => {
    const c = s.config || {};
    deviceNames = [c.device && c.device.hostname, c.device && c.device.webName, c.network && c.network.hotspot && c.network.hotspot.ssid];
  }).catch(() => {});
  const warnKey = () => passwordWarning(pw.value, deviceNames);
  pw.addEventListener("input", () => {
    const key = warnKey();
    warning.textContent = key ? t(key) : "";
  });
  // A weak password is a warning, not a rule: the user may keep it.
  const acceptable = () => !warnKey() || confirm(t("settings.security.weak_confirm"));

  const levels = buildLevelChoice(st.protectionLevel, st.customAreas);

  function fail(err) {
    msg.className = "form-msg err";
    msg.textContent = errorText(err);
  }

  async function savePassword(enabled, password, protection) {
    msg.className = "form-msg"; msg.textContent = "";
    try {
      const res = await withLogin(() => api.savePassword({ enabled, newPassword: password || "", ...(protection || {}) }));
      securityNotice = !enabled ? "" : st.authRequired ? "settings.security.changed" : "settings.security.enabled_notice";
      markAuthenticated(res); // re-renders this panel via onAuthChange
      return true;
    } catch (err) {
      if (err.status !== 401) fail(err);
      return false;
    }
  }

  const pwField = h("div", { class: "field" }, [
    h("label", { for: "settingsPassword", text: pwLabel }), pw,
    !st.authRequired ? h("span", { class: "field-hint", text: t("settings.security.enable_hint") }) : null,
    warning,
  ]);

  if (!st.authRequired) {
    // Protection off: password and level, then switch on.
    const enableBtn = h("button", {
      class: "btn-primary", type: "button", text: t("settings.security.enable"),
      onClick: async () => {
        if (!pw.value) { msg.className = "form-msg err"; msg.textContent = t("settings.security.password_required"); return; }
        if (!acceptable()) return;
        enableBtn.disabled = true;
        const ok = await savePassword(true, pw.value, levels.value());
        if (!ok) enableBtn.disabled = false;
      },
    });
    wrap.append(pwField, levels.element, msg, h("div", { class: "security-actions" }, enableBtn));
    return wrap;
  }

  // Protection on: level, change password, switch off, sign out.
  const levelMsg = h("div", { class: "form-msg", role: "status" });
  const levelBtn = h("button", {
    class: "btn-primary", type: "button", text: t("settings.protection.save"),
    onClick: async () => {
      levelBtn.disabled = true;
      levelMsg.className = "form-msg"; levelMsg.textContent = "";
      try {
        const res = await withLogin(() => api.saveProtection(levels.value()));
        securityNotice = "settings.protection.saved";
        markAuthenticated(res);
      } catch (err) {
        levelBtn.disabled = false;
        if (err.status !== 401) { levelMsg.className = "form-msg err"; levelMsg.textContent = errorText(err); }
      }
    },
  });
  const changeBtn = h("button", {
    class: "btn-primary", type: "button", text: t("settings.security.change"),
    onClick: async () => {
      if (!pw.value) { msg.className = "form-msg err"; msg.textContent = t("settings.security.password_required"); return; }
      if (!acceptable()) return;
      changeBtn.disabled = true;
      if (await savePassword(true, pw.value)) return;
      changeBtn.disabled = false;
    },
  });
  const disableBtn = h("button", {
    class: "btn-secondary", type: "button", text: t("settings.security.disable"),
    onClick: async () => {
      if (!confirm(t("settings.security.disable_confirm"))) return;
      disableBtn.disabled = true;
      if (!(await savePassword(false, ""))) disableBtn.disabled = false;
    },
  });
  const logoutBtn = h("button", {
    class: "btn-secondary", type: "button", text: t("settings.security.logout"),
    onClick: () => { securityNotice = ""; logout(); },
  });
  wrap.append(
    levels.element, levelMsg, h("div", { class: "security-actions" }, levelBtn),
    h("h4", { class: "form-subhead", text: t("settings.security.password_title") }),
    pwField, msg,
    h("div", { class: "security-actions" }, [changeBtn, disableBtn, logoutBtn]),
    h("p", { class: "field-hint", text: t("settings.security.session_hint") }),
  );
  return wrap;
}

// buildLevelChoice: the protection levels as radio cards, with one switch per
// area for "custom" (F-72). value() returns { level, customAreas }.
function buildLevelChoice(level, customAreas) {
  const name = "protectionLevel";
  const radios = {};
  const areaBoxes = {};
  const areaList = h("div", { class: "protection-areas" }, AREA_LIST.map((area) => {
    areaBoxes[area] = h("input", { type: "checkbox", id: "area-" + area, checked: customAreas.includes(area) });
    return h("label", { class: "check-row" }, [areaBoxes[area], h("span", { text: t("settings.protection.area." + area) })]);
  }));
  const sync = () => {
    const custom = radios.custom.checked;
    areaList.hidden = !custom;
    for (const box of Object.values(areaBoxes)) box.disabled = !custom;
  };
  // The area switches follow the "custom" card instead of sitting inside it:
  // a label must not contain another label.
  const options = LEVELS.flatMap((id) => {
    radios[id] = h("input", { type: "radio", name, value: id, checked: id === level, onChange: sync });
    const card = h("label", { class: "preset-option" }, [
      radios[id],
      h("div", { class: "preset-text" }, [
        h("strong", { text: t("settings.protection.level." + id) }),
        h("div", { class: "field-hint", text: t("settings.protection.level." + id + "_hint") }),
      ]),
    ]);
    return id === "custom" ? [card, areaList] : [card];
  });
  sync();
  return {
    element: h("div", { class: "protection-choice" }, [
      h("h4", { class: "form-subhead", text: t("settings.protection.title") }),
      previewNote(),
      h("div", { class: "preset-list", role: "radiogroup", "aria-label": t("settings.protection.title") }, options),
      h("p", { class: "field-hint", text: t("settings.protection.always") }),
    ]),
    value: () => {
      const chosen = LEVELS.find((id) => radios[id].checked) || "standard";
      return { level: chosen, customAreas: AREA_LIST.filter((area) => areaBoxes[area].checked) };
    },
  };
}

// previewNote marks an option whose behaviour may still change (protection
// levels, presets) and asks for feedback on it, with a link to the Feedback tab.
function previewNote() {
  return h("p", { class: "preview-note" }, [
    t("settings.preview.note") + " ",
    h("a", { href: "#/settings?tab=feedback", text: t("settings.preview.link") }),
  ]);
}

const TAB_IDS = ["general", "device", "network", "security", "analysis", "feedback"];

// buildTabs appends the tab bar and one panel section per tab to container
// and returns the sections by id, plus active() and onChange(fn). The tab
// comes from "?tab=" in the hash; switching rewrites the hash with
// replaceState, which fires no hashchange, so the router does not re-render.
// The bar itself is tabBar() from widgets.js.
function buildTabs(container) {
  const requested = new URLSearchParams(location.hash.split("?")[1] || "").get("tab");
  const listeners = [];
  const sections = {};

  const bar = tabBar(TAB_IDS, {
    label: t("settings.tabs_label"),
    text: (id) => t("settings.tab." + id),
    idPrefix: "settings-tab-",
    controls: (id) => "settings-" + id,
    active: requested,
    onSelect: (id) => {
      history.replaceState(null, "", "#/settings?tab=" + id);
      show();
      for (const fn of listeners) fn(id);
    },
  });
  for (const id of TAB_IDS) {
    sections[id] = h("section", {
      class: "settings-tabpanel", role: "tabpanel", id: "settings-" + id,
      "aria-labelledby": "settings-tab-" + id,
    }, h("p", { class: "settings-tab-hint", text: t("settings.tab." + id + "_hint") }));
  }
  container.append(bar.element, ...TAB_IDS.map((id) => sections[id]));

  function show() {
    for (const id of TAB_IDS) sections[id].hidden = id !== bar.active();
  }

  // Attached now: on a narrow phone the row scrolls to the active chip (a
  // direct link to a later tab).
  bar.select(bar.active());
  show();
  return {
    ...sections,
    active: bar.active,
    onChange: (fn) => listeners.push(fn),
  };
}

// buildAppearance renders the per-browser look as labelled segmented
// controls: color scheme System / Light / Dark (F-57, F-81), heading face and
// body face (F-82). The choices belong to this browser only, so they apply at
// once without a save button or the settings password.
function buildAppearance() {
  const fontOptions = (kind) => FONT_CHOICES[kind].options.map((value) => ({
    value, label: t("settings.font." + value), cls: "font-sample-" + value,
  }));
  return h("div", { class: "appearance" }, [
    appearanceRow("scheme", t("settings.theme.scheme_label"),
      THEMES.map((value) => ({ value, label: t("settings.theme." + value) })),
      currentTheme(), setTheme),
    appearanceRow("heading-font", t("settings.font.heading_label"), fontOptions("heading"),
      currentFont("heading"), (value) => setFont("heading", value)),
    appearanceRow("body-font", t("settings.font.body_label"), fontOptions("body"),
      currentFont("body"), (value) => setFont("body", value)),
  ]);
}

// appearanceRow is one labelled segmented control; a font option shows its
// label in its own face (cls), so the choice previews itself.
function appearanceRow(id, label, options, active, apply) {
  const labelId = "appearance-" + id;
  const group = h("div", { class: "segmented", role: "group", "aria-labelledby": labelId });
  const mark = (value) => {
    for (const btn of group.children) {
      const on = btn.dataset.value === value;
      btn.classList.toggle("active", on);
      btn.setAttribute("aria-pressed", String(on));
    }
  };
  for (const opt of options) {
    group.appendChild(h("button", {
      class: "segment" + (opt.cls ? " " + opt.cls : ""), type: "button", dataset: { value: opt.value }, text: opt.label,
      onClick: () => { apply(opt.value); mark(opt.value); },
    }));
  }
  mark(active);
  return h("div", { class: "appearance-row" }, [
    h("span", { class: "appearance-label", id: labelId, text: label }),
    group,
  ]);
}

// runtimeForm wires a form whose submit saves a runtime patch with the shared
// busy/saved/error handling; onSaved (optional) runs after a successful save
// with the returned state. buildPatch may throw to report invalid input.
// save is saveRuntimePatch, or saveAnalysisPatch for the analysis area.
function runtimeForm(children, buildPatch, onSaved, save = saveRuntimePatch) {
  const msg = h("div", { class: "form-msg", role: "status" });
  const btn = h("button", { class: "btn-primary", type: "submit", text: t("common.save") });
  const form = h("form", {
    class: "settings-form",
    onSubmit: async (e) => {
      e.preventDefault();
      btn.disabled = true;
      msg.className = "form-msg";
      msg.textContent = "";
      try {
        const state = await save(buildPatch());
        msg.className = "form-msg ok";
        msg.textContent = t("common.saved");
        if (onSaved) onSaved(state);
      } catch (err) {
        // A dismissed login dialog (401) needs no extra error text.
        if (err.status !== 401) {
          msg.className = "form-msg err";
          msg.textContent = errorText(err);
        }
      } finally {
        btn.disabled = false;
      }
    },
  }, [...children, msg, h("div", { class: "form-actions" }, btn)]);
  return form;
}

// renderWeather: one switch for the whole weather feature (F-47/F-48) —
// entry widget, filter and display. Stored entries stay when it is off.
function renderWeather(host, rt) {
  const on = h("input", { type: "checkbox", id: "weatherEnabled", checked: rt.weatherEnabled !== false });
  const form = runtimeForm([
    h("label", { class: "check-row" }, [on, h("span", { text: t("settings.weather.enabled") })]),
    h("p", { class: "field-hint", text: t("settings.weather.hint") }),
  ], () => ({ weatherEnabled: on.checked }), (state) => initWeather(state.config.runtime.weatherEnabled));
  clear(host).appendChild(form);
}

// renderLocation: site name plus the place on the map (F-32). onSaved gets
// the saved state, so the range filter (analysis tab) can refresh its list.
function renderLocation(host, rt, onSaved) {
  const name = h("input", {
    type: "text", id: "location", maxlength: "120", value: rt.location || "",
    placeholder: t("settings.location.placeholder"),
  });
  const picker = buildLocationPicker({ latitude: rt.latitude, longitude: rt.longitude });
  const form = runtimeForm([
    labeled(t("settings.location.label"), name, t("settings.location.hint")),
    h("h4", { class: "form-subhead", text: t("settings.location.coords_title") }),
    picker.element,
  ], () => ({ location: name.value.trim(), ...picker.read() }), (state) => {
    const saved = state && state.config ? state.config.runtime : null;
    // Show what was stored (rounded to ~1 km).
    if (saved) picker.set(saved.latitude, saved.longitude);
    if (onSaved && state) onSaved(state);
  });
  clear(host).appendChild(form);
}

// renderRangeFilter: with coordinates the BirdNET range filter keeps only
// birds expected here at this time of year; the expected list doubles as
// "what can we hear this week". It belongs to the analysis area (F-72), the
// coordinates themselves do not: the state only says whether there are any.
// Returns { locationSaved(state) } for the location form.
function renderRangeFilter(host, rt) {
  const filterOn = h("input", { type: "checkbox", id: "rangeFilter", checked: rt.rangeFilterEnabled });
  // Opt-in: the filter normally only affects new detections.
  const hideStored = h("input", { type: "checkbox", id: "rangeHideStored", checked: rt.rangeFilterHideStored });
  const syncHideStored = () => { hideStored.disabled = !filterOn.checked; };
  filterOn.addEventListener("change", syncHideStored);
  syncHideStored();
  let hidingStored = !!rt.rangeFilterHideStored;
  const threshold = numberInput("rangeThreshold", Math.round(rt.rangeFilterThreshold * 100), { min: 1, max: 99, step: 1 });
  const filterState = h("div", { class: "range-state", "aria-live": "polite" });
  const listHost = h("div", { class: "expected-species", "aria-live": "polite" });
  let hasCoords = !!rt.hasCoordinates;

  const listBtn = h("button", {
    class: "btn-secondary", type: "button", text: t("settings.range.list_show"),
    onClick: async () => {
      if (!hasCoords) {
        clear(listHost).appendChild(h("p", { class: "field-hint", text: t("settings.range.list_needs_coords") }));
        return;
      }
      listBtn.disabled = true;
      clear(listHost).appendChild(spinner(t("settings.range.list_loading")));
      try {
        renderExpectedSpecies(listHost, await api.expectedSpecies(Number(threshold.value) / 100), hidingStored);
      } catch (err) {
        clear(listHost).appendChild(h("p", {
          class: "form-msg err",
          text: err.code === "range_model_unavailable" ? t("settings.range.unavailable_hint") : errorText(err),
        }));
      } finally {
        listBtn.disabled = false;
      }
    },
  });

  // The server judges the stored detections and loads the species list in
  // the background after a save; on a Pi Zero that can take a few seconds.
  const refresh = () => { clear(listHost); loadRangeState(filterState, 12); };

  const form = runtimeForm([
    h("label", { class: "check-row" }, [filterOn, h("span", { text: t("settings.range.enable") })]),
    h("p", { class: "field-hint", text: t("settings.range.hint") }),
    h("label", { class: "check-row range-hide-stored" }, [hideStored, h("span", { text: t("settings.range.hide_stored") })]),
    h("p", { class: "field-hint", text: t("settings.range.hide_stored_hint") }),
    labeled(t("settings.range.threshold"), threshold, t("settings.range.threshold_hint")),
    filterState,
  ], () => ({
    rangeFilterEnabled: filterOn.checked,
    rangeFilterThreshold: Number(threshold.value) / 100,
    rangeFilterHideStored: hideStored.checked,
  }), (state) => {
    const saved = state && state.config ? state.config.runtime : null;
    if (saved) hidingStored = !!saved.rangeFilterHideStored;
    refresh();
  }, saveAnalysisPatch);

  clear(host).append(form, h("div", { class: "form-actions range-list-actions" }, listBtn), listHost);
  // A first status read after a restart starts loading the list.
  loadRangeState(filterState, 12);
  return {
    locationSaved(state) {
      hasCoords = !!(state.config && state.config.runtime && state.config.runtime.hasCoordinates);
      refresh();
    },
  };
}

// formatBirdNETWeek names BirdNET's week of the year (1–48, four per month):
// 38 → "week 2 of October".
function formatBirdNETWeek(week) {
  if (!week) return "";
  const month = new Date(2000, Math.ceil(week / 4) - 1, 1).toLocaleDateString(currentLocale(), { month: "long" });
  return tf("settings.range.week", { n: ((week - 1) % 4) + 1, month });
}

// loadRangeState shows the range filter's state from /api/birdnet/status.
// While the list is still loading ("pending") it re-checks up to `retries`
// times, so a save shows the result without a reload.
async function loadRangeState(host, retries) {
  let status;
  try {
    status = await api.birdnetStatus();
  } catch (_) {
    clear(host);
    return;
  }
  const rf = (status && status.rangeFilter) || { state: "off" };
  const text = {
    off: t("settings.range.state.off"),
    no_location: t("settings.range.state.no_location"),
    pending: t("settings.range.state.pending"),
    active: tf("settings.range.state.active", { n: fmtNumber(rf.species || 0), week: formatBirdNETWeek(rf.week) }),
    unavailable: t("settings.range.state.unavailable"),
  }[rf.state] || rf.state;
  const cls = rf.state === "active" ? "running" : rf.state === "unavailable" ? "error" : rf.state === "pending" ? "loading" : "stopped";
  clear(host).appendChild(h("div", { class: "control-state " + cls }, [h("span", { class: "dot" }), h("span", { text })]));
  if (rf.state === "unavailable") {
    host.appendChild(h("p", {
      class: "field-hint",
      text: rf.noRangeModel ? t("settings.range.unavailable_hint") : tf("settings.range.retry_hint", { error: rf.error || "" }),
    }));
  }
  if (rf.hiddenDetections > 0) {
    host.appendChild(h("p", { class: "field-hint", text: tf("settings.range.hidden", {
      n: fmtNumber(rf.hiddenDetections),
      species: fmtNumber(rf.hiddenSpecies || 0),
    }) }));
  }
  if (rf.state === "pending" && retries > 0) {
    setTimeout(() => { if (host.isConnected) loadRangeState(host, retries - 1); }, 1500);
  }
}

// renderExpectedSpecies lists the range model's species for this week, most
// likely first, marking the ones the station already heard — and names the
// stored birds the list does not expect (new ones are not stored; stored ones
// stay visible unless hidingStored).
function renderExpectedSpecies(host, data, hidingStored) {
  const species = data.species || [];
  const heard = species.filter((sp) => sp.detections > 0).length;
  clear(host).appendChild(h("p", { class: "expected-summary", text: tf("settings.range.list_summary", {
    n: fmtNumber(species.length),
    heard: fmtNumber(heard),
    percent: fmtNumber(Math.round(data.threshold * 100)),
    week: formatBirdNETWeek(data.week),
  }) }));
  if (species.length) {
    host.appendChild(h("ul", { class: "list expected-list" }, species.map((sp) =>
      h("li", {}, [
        h("span", { class: "expected-name" }, [
          h("strong", { text: sp.commonName || sp.scientificName }),
          h("span", { class: "expected-sci", text: sp.scientificName }),
        ]),
        h("span", { class: "expected-meta" }, [
          sp.detections > 0 ? h("span", { class: "expected-heard", text: tf("settings.range.heard", { n: fmtNumber(sp.detections) }) }) : null,
          h("span", { class: "expected-score", text: fmtNumber(Math.round(sp.score * 100)) + " %" }),
        ]),
      ])
    )));
  }
  const missing = data.notExpected || [];
  if (missing.length) {
    host.append(
      h("p", { class: "groups-excluded", text: tf("settings.range.not_expected", { n: fmtNumber(missing.length) }) }),
      h("p", { class: "field-hint", text: missing.slice(0, 10)
        .map((sp) => tf("settings.groups.excluded_item", { count: fmtNumber(sp.count), name: sp.commonName || sp.scientificName }))
        .join(" · ") }),
      h("p", { class: "field-hint", text: t(hidingStored ? "settings.range.not_expected_hint_hidden" : "settings.range.not_expected_hint") }),
    );
  }
}

// renderTuning: how sure BirdNET must be, and how the microphone alternates
// between listening and pausing — with the resulting listening share live.
function renderTuning(host, rt) {
  const confidence = h("input", {
    type: "range", id: "threshold", min: "10", max: "99", step: "1",
    value: String(Math.round(rt.confidenceThreshold * 100)),
  });
  const confidenceValue = h("output", { class: "range-value", for: "threshold" });
  const record = numberInput("record", rt.recordSeconds, { min: 5, max: 60, step: 1 });
  const pause = numberInput("pause", rt.pauseSeconds, { min: 0, max: 3600, step: 1 });
  const coverage = h("p", { class: "coverage-hint", "aria-live": "polite" });
  const cooldown = numberInput("cooldown", rt.repeatCooldownSeconds, { min: 0, max: 3600, step: 10 });
  const overlap = buildOverlapControl(rt.overlapSeconds);

  const update = () => {
    confidenceValue.textContent = confidence.value + " %";
    const rec = Math.max(0, Number(record.value) || 0);
    const pau = Math.max(0, Number(pause.value) || 0);
    const share = rec + pau > 0 ? Math.round((rec / (rec + pau)) * 100) : 0;
    coverage.textContent = tf("settings.tuning.coverage", { percent: share, record: rec, pause: pau });
  };
  for (const el of [confidence, record, pause]) el.addEventListener("input", update);
  update();

  clear(host).appendChild(runtimeForm([
    h("div", { class: "field" }, [
      h("label", { for: "threshold", text: t("settings.tuning.confidence") }),
      h("div", { class: "range-row" }, [confidence, confidenceValue]),
      h("span", { class: "field-hint", text: t("settings.tuning.confidence_hint") }),
    ]),
    h("div", { class: "field-grid" }, [
      labeled(t("settings.tuning.record"), record),
      labeled(t("settings.tuning.pause"), pause, t("settings.tuning.pause_hint")),
    ]),
    coverage,
    labeled(t("settings.tuning.cooldown"), cooldown, t("settings.tuning.cooldown_hint")),
    h("h4", { class: "form-subhead", text: t("settings.tuning.overlap_title") }),
    h("p", { class: "field-hint", text: t("settings.tuning.overlap_hint") }),
    overlap.node,
  ], () => ({
    confidenceThreshold: Number(confidence.value) / 100,
    recordSeconds: Number(record.value),
    pauseSeconds: Number(pause.value),
    repeatCooldownSeconds: Number(cooldown.value),
    overlapSeconds: overlap.value(),
  }), null, saveAnalysisPatch));
}

// renderGroups: which animal groups besides birds are stored, plus a cleanup
// for detections stored earlier that the filter now excludes (e.g. a night of
// "Siren" detections recorded before the filter existed).
function renderGroups(host, rt) {
  const box = (id, checked, label, disabled) => {
    const input = h("input", { type: "checkbox", id, checked, disabled });
    return { input, row: h("label", { class: "check-row" }, [input, h("span", { text: label })]) };
  };
  const birds = box("groupBirds", true, t("settings.groups.birds"), true);
  const mammals = box("groupMammals", rt.includeMammals, t("settings.groups.mammals"));
  const insects = box("groupInsects", rt.includeInsects, t("settings.groups.insects"));
  const amphibians = box("groupAmphibians", rt.includeAmphibians, t("settings.groups.amphibians"));
  const cleanupHost = h("div", { class: "groups-cleanup", "aria-live": "polite" });

  const form = runtimeForm([
    birds.row, mammals.row, insects.row, amphibians.row,
    h("p", { class: "field-hint", text: t("settings.groups.hint") }),
    h("p", { class: "field-hint", text: t("settings.groups.never") }),
  ], () => ({
    includeMammals: mammals.input.checked,
    includeInsects: insects.input.checked,
    includeAmphibians: amphibians.input.checked,
  }), () => loadExcluded(cleanupHost), saveAnalysisPatch); // the excluded set depends on the switches
  clear(host).append(form, cleanupHost);
  loadExcluded(cleanupHost);
}

async function loadExcluded(host) {
  let data;
  try {
    data = await api.excludedDetections();
  } catch (_) {
    clear(host);
    return;
  }
  clear(host);
  if (!data.total) return;
  const top = data.species
    .slice()
    .sort((a, b) => b.count - a.count)
    .slice(0, 5)
    .map((sp) => tf("settings.groups.excluded_item", { count: fmtNumber(sp.count), name: sp.commonName || sp.scientificName }));
  const btn = h("button", {
    class: "btn-ghost danger-ghost", type: "button",
    text: tf("settings.groups.delete_excluded", { n: fmtNumber(data.total) }),
    onClick: async () => {
      if (!confirm(tf("settings.groups.delete_confirm", { n: fmtNumber(data.total) }))) return;
      btn.disabled = true;
      try {
        await withLogin(() => api.deleteExcludedDetections());
        loadExcluded(host);
      } catch (err) {
        btn.disabled = false;
        if (err.status !== 401) alert(errorText(err));
      }
    },
  });
  // Deleting is its own area (F-72): the analysis area alone only shows them.
  host.append(
    h("p", { class: "groups-excluded", text: tf("settings.groups.excluded", { n: fmtNumber(data.total) }) }),
    h("p", { class: "field-hint", text: top.join(" · ") }),
  );
  if (can(AREAS.detectionDelete)) host.appendChild(btn);
}

function renderStorage(host, rt) {
  const retain = h("input", { type: "checkbox", id: "retain", checked: rt.retainAudio });
  const reserve = numberInput("reserve", rt.audioMinFreePercent, { min: 5, max: 50, step: 1 });
  const days = numberInput("days", rt.audioRetentionDays, { min: 0, max: 365, step: 1 });
  const clips = numberInput("clips", rt.audioMaxClips, { min: 0, max: 100000, step: 10 });
  const strategy = h("select", { id: "strategy" }, [
    h("option", { value: "oldest", selected: rt.audioCleanupStrategy !== "lowest_confidence" }, t("settings.storage.strategy_oldest")),
    h("option", { value: "lowest_confidence", selected: rt.audioCleanupStrategy === "lowest_confidence" }, t("settings.storage.strategy_lowest")),
  ]);
  clear(host).appendChild(runtimeForm([
    h("label", { class: "check-row" }, [retain, h("span", { text: t("settings.storage.retain") })]),
    h("p", { class: "field-hint", text: t("settings.storage.retain_hint") }),
    h("div", { class: "field-grid" }, [
      labeled(t("settings.storage.reserve"), reserve, t("settings.storage.reserve_hint")),
      labeled(t("settings.storage.days"), days, t("settings.storage.days_hint")),
      labeled(t("settings.storage.clips"), clips, t("settings.storage.clips_hint")),
      labeled(t("settings.storage.strategy"), strategy, t("settings.storage.strategy_hint")),
    ]),
  ], () => ({
    retainAudio: retain.checked,
    audioMinFreePercent: Number(reserve.value),
    audioRetentionDays: Number(days.value),
    audioMaxClips: Number(clips.value),
    audioCleanupStrategy: strategy.value,
  })));
}

function renderStatus(host, state, health, status, audio) {
  const st = state.status || {};
  const detection = birdnetState(status, health);
  const mic = audio && audio.hasMicrophone;
  clear(host).append(
    statusCard(t("settings.status.detection"), detection.label, detection.cls, detection.detail),
    statusCard(t("settings.status.microphone"), mic ? t("settings.status.mic_ok") : t("settings.status.mic_none"),
      mic ? "running" : "error", mic && audio.activeSource ? audio.activeSource.name : ""),
    statusCard(t("settings.status.temperature"),
      typeof st.temperatureC === "number" ? fmtTemp(st.temperatureC, 0) : "—", "info"),
    statusCard(t("settings.status.uptime"), fmtDuration(st.uptimeSeconds || 0), "info"),
    statusCard(t("settings.status.memory"), (st.memoryAllocMb != null ? st.memoryAllocMb : "—") + " MB", "info"),
    storageCard(status && status.storage),
    statusCard(t("settings.status.clips"),
      status && status.storage ? fmtBytes(status.storage.clipBytes) : "—", "info",
      status && status.storage ? tf("settings.status.clips_detail", { n: fmtNumber(status.storage.clipCount) }) : ""),
    statusCard(t("settings.status.version"), state.version || "—", "info"),
    statusCard(t("settings.status.filtered"), fmtNumber((status && status.filteredDetections) || 0), "info", t("settings.status.filtered_hint")),
    statusCard(t("settings.status.merged"), fmtNumber((status && status.mergedDetections) || 0), "info", t("settings.status.merged_hint")),
    rangeCard(status),
    speciesListsCard(status),
  );
}

// rangeCard: the range filter (F-32) and how many birds it dropped.
function rangeCard(status) {
  const rf = (status && status.rangeFilter) || { state: "off" };
  const value = rf.state === "active"
    ? tf("settings.status.range_active", { n: fmtNumber(rf.species || 0) })
    : t("settings.range.short." + rf.state);
  const cls = { active: "running", unavailable: "error", pending: "loading" }[rf.state] || "stopped";
  const dropped = fmtNumber((status && status.rangeFilteredDetections) || 0);
  return statusCard(t("settings.status.range"), value, cls, rf.hiddenDetections > 0
    ? tf("settings.status.range_detail_hidden", { n: dropped, hidden: fmtNumber(rf.hiddenDetections) })
    : tf("settings.status.range_detail", { n: dropped }));
}

// speciesListsCard: the species lists (F-26) and how many detections they dropped.
function speciesListsCard(status) {
  const sl = status && status.speciesLists;
  if (!sl) return statusCard(t("settings.status.species"), "—", "stopped");
  const dropped = fmtNumber((status && status.speciesListFilteredDetections) || 0);
  let value = t("settings.status.species_off");
  let cls = "stopped";
  if (sl.mode === "allowlist") {
    value = tf("settings.status.species_allowlist", { n: fmtNumber(sl.allow) });
    cls = "running";
  } else if (sl.block > 0) {
    value = tf("settings.status.species_blocked", { n: fmtNumber(sl.block) });
    cls = "running";
  }
  return statusCard(t("settings.status.species"), value, cls, tf("settings.status.species_detail", { n: dropped }));
}

// storageCard shows the free space on the SD card; red once less than the
// reserve is free (the janitor then deletes older recordings).
function storageCard(st) {
  if (!st || !st.available) return statusCard(t("settings.status.storage"), "—", "stopped");
  const reserve = fmtBytes(st.reserveBytes);
  return statusCard(t("settings.status.storage"),
    tf("settings.status.storage_free", { free: fmtBytes(st.freeBytes) }),
    st.low ? "error" : "running",
    st.low
      ? tf("settings.status.storage_low", { reserve })
      : tf("settings.status.storage_detail", { total: fmtBytes(st.totalBytes), reserve }));
}

function statusCard(label, value, cls, detail) {
  return h("div", { class: "status-card" }, [
    h("div", { class: "status-dot " + cls }),
    h("div", { class: "status-body" }, [
      h("div", { class: "status-label", text: label }),
      h("div", { class: "status-value", text: value }),
      detail ? h("div", { class: "status-detail", text: detail }) : null,
    ]),
  ]);
}

function birdnetState(status, health) {
  if (status && !status.enabled) return { label: t("settings.control.state.paused"), cls: "stopped", detail: t("settings.control.detail.paused") };
  if (health && health.ready) return { label: t("settings.control.state.running"), cls: "running", detail: t("settings.control.detail.running") };
  if (health && health.lastError) return { label: t("settings.control.state.error"), cls: "error", detail: health.lastError };
  if (health && health.runnerConfigured) return { label: t("settings.control.state.starting"), cls: "loading", detail: t("settings.control.detail.starting") };
  return { label: t("settings.control.state.unavailable"), cls: "error", detail: t("settings.control.detail.unavailable") };
}

function renderControl(host, btn, status, health) {
  const s = birdnetState(status, health);
  clear(host).appendChild(h("div", { class: "control-state " + s.cls }, [
    h("span", { class: "dot" }),
    h("span", { class: "control-text", text: s.label }),
    h("span", { class: "control-detail", text: s.detail }),
  ]));
  const enabled = !!(status && status.enabled);
  btn.textContent = enabled ? t("settings.control.pause") : t("settings.control.start");
  btn.className = enabled ? "btn-secondary" : "btn-primary";
}

// loadTimePanel renders the time & date panel (F-37): Pi clock vs. device
// clock, drift, and a "set time from this device" action. The Pi has no RTC,
// so after an offline power cycle the client is the only reliable source.
async function loadTimePanel(host) {
  let status;
  try {
    status = await api.systemTime();
  } catch (err) {
    clear(host).appendChild(errorPanel(err));
    return;
  }

  const deviceNow = Date.now();
  const driftSec = Math.round(Math.abs(status.epochMs - deviceNow) / 1000);
  const msg = h("div", { class: "form-msg" });

  const rows = h("ul", { class: "list" }, [
    h("li", {}, [h("span", { text: t("settings.time.pi") }), h("strong", { text: fmtDateTime(status.epochMs) })]),
    h("li", {}, [h("span", { text: t("settings.time.device") }), h("strong", { text: fmtDateTime(deviceNow) })]),
    h("li", {}, [h("span", { text: t("settings.time.drift") }), h("strong", { text: driftSec + " s" })]),
  ]);

  const parts = [rows];
  if (status.ntpSynced) {
    parts.push(h("p", { class: "field-hint", text: t("settings.time.ntp") }));
  } else {
    const syncBtn = h("button", {
      class: "btn-primary", type: "button", text: t("settings.time.sync"),
      onClick: async () => {
        syncBtn.disabled = true;
        try {
          await api.setSystemTime(Date.now());
          msg.className = "form-msg ok";
          msg.textContent = t("settings.time.synced");
          loadTimePanel(host); // re-render with fresh values
        } catch (err) {
          if (err.status === 401) {
            const ok = await requireLogin();
            if (ok) {
              try {
                await api.setSystemTime(Date.now());
                loadTimePanel(host);
                return;
              } catch (retryErr) { err = retryErr; }
            }
          }
          msg.className = "form-msg err";
          msg.textContent = errorText(err);
          syncBtn.disabled = false;
        }
      },
    });
    parts.push(msg, h("div", { class: "form-actions" }, syncBtn));
  }
  clear(host).append(...parts);
}

// loadPresetPanel renders the preset selection (F-45): the three shipped
// presets as radio cards; applying one persists it and reloads the page so
// navigation, router gating, and flags rebuild from the new state.
async function loadPresetPanel(host) {
  let data;
  try {
    data = await api.presets();
  } catch (err) {
    clear(host).appendChild(errorPanel(err));
    return;
  }

  const activeName = (data.active && data.active.name) || "full";
  const options = (data.presets || []).map((p) => {
    const input = h("input", {
      type: "radio", name: "preset", value: p.name, id: "preset-" + p.name,
      checked: p.name === activeName,
    });
    const label = h("label", { class: "preset-option", for: "preset-" + p.name }, [
      input,
      h("div", { class: "preset-text" }, [
        h("strong", { text: presetDisplayName(p.name) }),
        h("div", { class: "field-hint", text: presetDescription(p.name) }),
      ]),
      p.name === activeName ? h("span", { class: "preset-active-chip", text: t("settings.preset.active") }) : null,
    ]);
    return { input, label };
  });

  const msg = h("div", { class: "form-msg" });
  const applyBtn = h("button", {
    class: "btn-primary", type: "button", text: t("settings.preset.apply"),
    onClick: async () => {
      const chosen = options.find((o) => o.input.checked);
      if (!chosen || chosen.input.value === activeName) return;
      applyBtn.disabled = true;
      try {
        await api.savePreset({ name: chosen.input.value });
        // Reload so nav, router gating, and flags rebuild from fresh state.
        location.reload();
      } catch (err) {
        if (err.status === 401) {
          const ok = await requireLogin();
          if (ok) {
            try {
              await api.savePreset({ name: chosen.input.value });
              location.reload();
              return;
            } catch (retryErr) { err = retryErr; }
          }
        }
        msg.className = "form-msg err";
        msg.textContent = t("common.error") + ": " + (err.code === "preset_too_new" ? t("settings.preset.too_new") : err.message);
        applyBtn.disabled = false;
      }
    },
  });

  clear(host).append(
    previewNote(),
    h("div", { class: "preset-list" }, options.map((o) => o.label)),
    msg,
    h("div", { class: "form-actions" }, applyBtn),
  );
}

// presetDisplayName resolves the localized name for built-in preset IDs;
// custom presets show their raw name.
function presetDisplayName(name) {
  const key = "preset." + name;
  const localized = t(key);
  return localized === key ? name : localized;
}

function presetDescription(name) {
  const key = "preset." + name + ".desc";
  const localized = t(key);
  return localized === key ? "" : localized;
}

// buildMicTestPanel renders the microphone level test (F-35): one button
// runs a short measurement; the result shows a verdict (silent/low/ok), a
// log-scaled level bar, and — for a silent input — the amixer hint that
// fixes the most common field problem.
function buildMicTestPanel() {
  const result = h("div", { class: "mic-result" });
  const runBtn = h("button", {
    class: "btn-primary", type: "button", text: t("settings.mic.run"),
    onClick: async () => {
      runBtn.disabled = true;
      clear(result).appendChild(spinner(t("settings.mic.testing")));
      try {
        const data = await api.audioLevelTest();
        renderMicResult(result, data);
      } catch (err) {
        if (err.status === 401) {
          const ok = await requireLogin();
          if (ok) {
            try {
              renderMicResult(result, await api.audioLevelTest());
              return;
            } catch (retryErr) { err = retryErr; }
          }
        }
        clear(result).appendChild(errorPanel(err));
      } finally {
        runBtn.disabled = false;
      }
    },
  });
  return h("div", {}, [
    h("div", { class: "form-actions", style: "margin-top:0" }, runBtn),
    result,
  ]);
}

function renderMicResult(host, data) {
  clear(host);
  if (data.status === "busy") {
    host.appendChild(h("div", { class: "field-hint", text: t("settings.mic.busy") }));
    return;
  }
  if (data.status === "no_microphone") {
    host.appendChild(h("div", { class: "error-panel", text: t("settings.mic.none") }));
    return;
  }

  const verdict = data.verdict || "silent";
  const chip = h("div", { class: "mic-verdict " + verdict, text: t("settings.mic.verdict." + verdict) });

  // Log-scaled meter: 0.0001 RMS = 0 %, 0.1 RMS = 100 %.
  const rms = Math.max(data.rms || 0, 0.00005);
  const pct = Math.max(0, Math.min(100, Math.round(((Math.log10(rms) + 4) / 3) * 100)));
  const meter = h("div", { class: "level-meter" },
    h("div", { class: "level-fill " + verdict, style: "width:" + pct + "%" }));

  const details = [];
  details.push("RMS " + (Math.round((data.rms || 0) * 10000) / 10000));
  details.push(t(data.source === "cycle" ? "settings.mic.source.cycle" : "settings.mic.source.test"));
  if (data.simulated) details.push(t("settings.mic.simulated"));

  host.append(chip, meter, h("div", { class: "field-hint", text: details.join(" · ") }));
  if (verdict === "silent") host.appendChild(h("div", { class: "mic-hint", text: t("settings.mic.hint.silent") }));
  if (verdict === "low") host.appendChild(h("div", { class: "mic-hint", text: t("settings.mic.hint.low") }));
}

// Reboot/shutdown connection tracking (F-40): poll /healthz this often, wait
// this long for the station to go offline, and this long for it to come back
// (a Pi Zero 2 W boots in one to two minutes).
const POWER_POLL_MS = 2000;
const POWER_DOWN_TIMEOUT_MS = 60 * 1000;
const POWER_UP_TIMEOUT_MS = 5 * 60 * 1000;

// buildPowerPanel offers reboot and shutdown (F-40), each only after a
// confirm. Afterwards the panel follows the connection: a reboot waits until
// the station has gone offline and answers again, then reloads the page; a
// shutdown reports once the station is gone. Safe mode only says that nothing
// happened. isActive() turns false when the page is left, which stops the
// polling.
function buildPowerPanel(isActive) {
  const msg = h("div", { class: "form-msg", role: "status", "aria-live": "polite" });
  const rebootBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.power.reboot"), onClick: () => run("reboot") });
  const shutdownBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.power.shutdown"), onClick: () => run("shutdown") });

  function show(cls, text) {
    msg.className = "form-msg" + (cls ? " " + cls : "");
    msg.textContent = text;
  }
  function setBusy(busy) {
    rebootBtn.disabled = shutdownBtn.disabled = busy;
  }

  async function run(action) {
    if (!confirm(t(`settings.power.${action}_confirm`))) return;
    setBusy(true);
    show("", "");
    let res;
    try {
      res = await withLogin(action === "reboot" ? api.reboot : api.shutdown);
    } catch (err) {
      if (err.status !== 401) show("err", errorText(err));
      setBusy(false);
      return;
    }
    if (res && res.simulated) {
      show("ok", t("settings.power.simulated"));
      setBusy(false);
      return;
    }

    show("", t(`settings.power.${action}_started`));
    if (!(await waitForHealth(false, POWER_DOWN_TIMEOUT_MS))) {
      if (isActive()) { show("err", t("settings.power.still_online")); setBusy(false); }
      return;
    }
    if (action === "shutdown") { show("ok", t("settings.power.off")); return; }
    show("", t("settings.power.offline"));
    if (await waitForHealth(true, POWER_UP_TIMEOUT_MS)) location.reload();
    else if (isActive()) show("err", t("settings.power.timeout"));
  }

  // waitForHealth polls until the station's reachability equals up; false on
  // timeout or when the page was left.
  async function waitForHealth(up, timeoutMs) {
    const deadline = Date.now() + timeoutMs;
    while (isActive() && Date.now() < deadline) {
      await new Promise((resolve) => setTimeout(resolve, POWER_POLL_MS));
      const reachable = await api.health().then(() => true, () => false);
      if (reachable === up) return isActive();
    }
    return false;
  }

  return h("div", {}, [
    h("p", { class: "field-hint", text: t("settings.power.hint") }),
    msg,
    h("div", { class: "form-actions" }, [rebootBtn, shutdownBtn]),
  ]);
}

// renderLanguage renders the device-wide UI language (F-30), the language
// of the species names (F-31) and the units and formats (F-49); "" in the
// last two follows the UI language. Saving persists via
// /api/settings/language and reloads the page so the whole shell
// re-bootstraps with the new bundle and formats.
function renderLanguage(host, ui) {
  const select = h("select", { id: "uiLanguage" }, availableLanguages().map((code) =>
    h("option", { value: code, selected: code === currentLanguage() }, languageName(code))
  ));
  const species = h("select", { id: "speciesLanguage" }, ["", "de", "en"].map((code) =>
    h("option", { value: code, selected: code === (ui.speciesLanguage || "") }, t("settings.language.species_option." + (code || "auto")))
  ));
  const formats = h("select", { id: "formatRegion" }, ["", "de", "us"].map((code) =>
    h("option", { value: code, selected: code === (ui.formatRegion || "") }, t("settings.language.formats_option." + (code || "auto")))
  ));
  // A Pi whose sidecar lacks a label file shows the stored names instead.
  const missing = h("div", { class: "field-hint field-warn", "aria-live": "polite" });
  function checkNames() {
    const lang = species.value || select.value;
    const installed = !ui.speciesNames || ui.speciesNames[lang] !== false;
    missing.hidden = installed;
    missing.textContent = installed ? "" : t("settings.language.species_missing." + lang);
  }
  select.addEventListener("change", checkNames);
  species.addEventListener("change", checkNames);
  checkNames();

  const msg = h("div", { class: "form-msg" });
  const btn = h("button", {
    class: "btn-primary",
    type: "button",
    text: t("settings.language.save"),
    onClick: async () => {
      btn.disabled = true;
      try {
        await api.saveLanguage(select.value, { speciesLanguage: species.value, formatRegion: formats.value });
        location.reload();
      } catch (err) {
        msg.className = "form-msg err";
        msg.textContent = errorText(err);
        btn.disabled = false;
      }
    },
  });
  clear(host).append(h("div", { class: "language-form" }, [
    h("div", { class: "field" }, [
      h("label", { for: "uiLanguage", text: t("settings.language.label") }),
      select,
      h("span", { class: "field-hint", text: t("settings.language.hint") }),
    ]),
    h("div", { class: "field" }, [
      h("label", { for: "speciesLanguage", text: t("settings.language.species_label") }),
      species,
      h("span", { class: "field-hint", text: t("settings.language.species_hint") }),
      missing,
    ]),
    h("div", { class: "field" }, [
      h("label", { for: "formatRegion", text: t("settings.language.formats_label") }),
      formats,
      h("span", { class: "field-hint", text: t("settings.language.formats_hint") }),
    ]),
    msg,
    h("div", { class: "form-actions" }, btn),
  ]));
}

// languageName resolves a display name for a language code via the bundle
// (keys lang.de, lang.en, …); unknown codes fall back to the code itself.
function languageName(code) {
  const key = "lang." + code;
  const name = t(key);
  return name === key ? code : name;
}

function renderLogs(host, logs) {
  const errors = (logs && logs.errors) || [];
  clear(host);
  if (errors.length === 0) {
    host.appendChild(h("div", { class: "muted", text: t("settings.logs.empty") }));
    return;
  }
  host.appendChild(h("ul", { class: "log-list" }, errors.map((e) =>
    h("li", { class: "log-item" }, [
      h("span", { class: "log-time", text: fmtDateTime(e.at) }),
      h("span", { class: "log-msg", text: e.message }),
    ])
  )));
}

// buildOverlapControl returns a two-way-synced slider + numeric input for the
// window overlap (0.0-2.5s), with a live step-size preview and a high-overlap
// warning. value() returns the current overlap.
function buildOverlapControl(initial) {
  const clamp = (v) => Math.min(2.5, Math.max(0, Math.round((Number(v) || 0) * 10) / 10));
  let current = clamp(initial);

  const slider = h("input", { type: "range", min: "0", max: "2.5", step: "0.1", value: String(current), id: "overlapSlider", "aria-label": t("settings.tuning.overlap_title") });
  const number = h("input", { type: "number", min: "0", max: "2.5", step: "0.1", value: String(current), id: "overlap", "aria-label": t("settings.tuning.overlap_title") });
  const preview = h("div", { class: "overlap-preview" });
  const warn = h("div", { class: "overlap-warn" });

  function update(v, from) {
    current = clamp(v);
    if (from !== "slider") slider.value = String(current);
    if (from !== "number") number.value = String(current);
    preview.replaceChildren(
      h("span", { class: "overlap-chip", text: tf("settings.tuning.window", { seconds: fmtNumber(3, 1) }) }),
      h("span", { class: "overlap-chip", text: tf("settings.tuning.step", { seconds: fmtNumber(3.0 - current, 1) }) }),
    );
    warn.textContent = current > 1.5 ? t("settings.tuning.overlap_warn") : "";
    warn.style.display = current > 1.5 ? "block" : "none";
  }
  slider.addEventListener("input", (e) => update(e.target.value, "slider"));
  number.addEventListener("input", (e) => update(e.target.value, "number"));
  number.addEventListener("change", (e) => update(e.target.value, "number")); // re-clamp on blur
  update(current, "init");

  const node = h("div", { class: "overlap-control" }, [
    h("div", { class: "overlap-row" }, [slider, h("div", { class: "overlap-number" }, [number, h("span", { class: "overlap-unit", text: "s" })])]),
    preview,
    warn,
  ]);
  return { node, value: () => current };
}

function numberInput(id, value, attrs) {
  return h("input", Object.assign({ type: "number", id, value: String(value) }, attrs));
}

function labeled(label, input, hint) {
  return h("div", { class: "field" }, [
    h("label", { for: input.id, text: label }),
    input,
    hint ? h("span", { class: "field-hint", text: hint }) : null,
  ]);
}
