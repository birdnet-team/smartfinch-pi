// settings-feedback.js — the "Feedback" tab in the settings (F-84): a link
// to the project's GitHub issues (plus a tester survey, if one is set) and a
// report to copy or save, with what the developers need to evaluate
// feedback (device, network,
// services, microphone, settings, detections, storage, this browser, the
// device notices). The text is built here and shown before it is copied;
// the tester can delete any part of it in the preview, and it leaves the
// device only when the tester pastes it somewhere. The
// description field stays in this tab's memory (never sent to the Pi).

import { h, fmtDateTime, fmtDuration, fmtBytes, fmtTemp, fmtNumber, copyText } from "../dom.js";
import { api } from "../api.js";
import { t, tf, currentLanguage, errorText } from "../i18n.js";
import { currentTheme } from "../theme.js";
import { recentErrors } from "../errors.js";
import { noticeText, noticeLevelText, timesByDay } from "./settings-notices.js";

// ISSUES_URL lets the user pick the "Problem report" issue form
// (.github/ISSUE_TEMPLATE/problem-report.yml, with a field for the report
// below) or a blank issue for ideas. The repository is update.DefaultRepo
// (TestFeedbackLinksToRepoIssues).
const ISSUES_URL = "https://github.com/birdnet-team/smartfinch-pi/issues/new/choose";

// SURVEY_URLS is an optional tester survey per UI language (for a test
// phase); "" leaves it out.
const SURVEY_URLS = { de: "", en: "" };

// REPORT_FORMAT goes into the first line, so reports of different app
// versions can be told apart when they are evaluated.
const REPORT_FORMAT = 2;

// buildIssuePanel links to GitHub issues and, if set, to the tester survey.
// Both open in a new tab (they need internet on the user's device; the Pi
// sends nothing).
export function buildIssuePanel() {
  const body = [
    h("p", { text: t("settings.feedback.issue_text") }),
    externalLink("btn-primary", ISSUES_URL, t("settings.feedback.issue_open")),
    h("p", { class: "field-hint", text: t("settings.feedback.issue_hint") }),
  ];
  const survey = SURVEY_URLS[currentLanguage()] || SURVEY_URLS.de;
  if (survey) {
    body.push(
      h("p", { text: t("settings.feedback.survey_text") }),
      externalLink("btn-secondary", survey, t("settings.feedback.survey_open")),
      h("p", { class: "field-hint", text: t("settings.feedback.survey_hint") }),
    );
  }
  return h("div", {}, body);
}

function externalLink(cls, href, text) {
  return h("a", { class: cls, href, target: "_blank", rel: "noopener noreferrer", text });
}

// buildFeedbackReport returns { node, activate }: activate() loads the
// report the first time the tab is shown (the report asks systemd and iw,
// so it is not fetched with every settings page).
export function buildFeedbackReport() {
  let data = null;
  let loading = false;
  const description = h("textarea", { id: "feedbackDescription", rows: "5", placeholder: t("settings.feedback.description_placeholder") });
  const options = {
    latitude: checkbox("feedbackLatitude", t("settings.feedback.option_latitude")),
    species: checkbox("feedbackSpecies", t("settings.feedback.option_species")),
    browser: checkbox("feedbackBrowser", t("settings.feedback.option_browser")),
  };
  // The preview is editable: testers may delete any line or section they
  // do not want to pass on. Changing the fields above rebuilds the text.
  const preview = h("textarea", { id: "feedbackReport", class: "report-text", rows: "16", spellcheck: "false" });
  const msg = h("div", { class: "form-msg", role: "status", "aria-live": "polite" });
  const copyBtn = h("button", { class: "btn-primary", type: "button", text: t("settings.feedback.copy"), disabled: true, onClick: () => copy() });
  const saveBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.feedback.save"), disabled: true, onClick: () => save() });
  const reloadBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.feedback.reload"), onClick: () => load() });

  const update = () => {
    if (!data) return;
    preview.value = reportText(data, {
      description: description.value,
      latitude: options.latitude.input.checked,
      species: options.species.input.checked,
      browser: options.browser.input.checked,
    });
  };
  description.addEventListener("input", update);
  for (const o of Object.values(options)) o.input.addEventListener("change", update);

  async function load() {
    if (loading) return;
    loading = true;
    reloadBtn.disabled = true;
    setMsg("", t("settings.feedback.loading"));
    try {
      const [report, notices] = await Promise.all([api.systemReport(), api.systemNotices()]);
      data = { report, notices: (notices && notices.notices) || [] };
      update();
      copyBtn.disabled = false;
      saveBtn.disabled = false;
      setMsg("", "");
    } catch (err) {
      setMsg("err", errorText(err));
    } finally {
      loading = false;
      reloadBtn.disabled = false;
    }
  }

  async function copy() {
    if (await copyText(preview.value)) {
      setMsg("ok", t("settings.feedback.copied"));
    } else {
      // No clipboard (e.g. blocked by the browser): select the preview so
      // the tester can copy it by hand.
      preview.focus();
      preview.select();
      setMsg("", t("settings.report.manual"));
    }
  }

  // save offers the text as a file; the name carries the date only, not
  // the device name.
  function save() {
    const blob = new Blob([preview.value], { type: "text/plain;charset=utf-8" });
    const href = URL.createObjectURL(blob);
    const a = h("a", { href, download: "smartfinch-report-" + new Date().toISOString().slice(0, 10) + ".txt", hidden: true });
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(href), 1000);
  }

  function setMsg(kind, text) {
    msg.className = "form-msg" + (kind ? " " + kind : "");
    msg.textContent = text;
  }

  const node = h("div", { class: "feedback-report" }, [
    h("label", { for: "feedbackDescription", text: t("settings.feedback.description") }),
    h("p", { class: "field-hint", text: t("settings.feedback.description_hint") }),
    description,
    h("fieldset", { class: "feedback-options" }, [
      h("legend", { text: t("settings.feedback.options") }),
      ...Object.values(options).map((o) => o.row),
    ]),
    h("label", { for: "feedbackReport", text: t("settings.feedback.preview") }),
    contentsHint(),
    preview,
    h("div", { class: "notice-actions" }, [copyBtn, saveBtn, reloadBtn]),
    msg,
  ]);
  return {
    node,
    activate: () => { if (!data && !loading) load(); },
  };
}

// contentsHint tells the tester what the report holds (in the order of its
// sections), what it never holds and how to leave parts out before passing
// it on.
function contentsHint() {
  const contents = [
    t("settings.feedback.contents_description"),
    t("settings.feedback.contents_device"),
    t("settings.feedback.contents_network"),
    t("settings.feedback.contents_analysis"),
    t("settings.feedback.contents_settings"),
    t("settings.feedback.contents_detections"),
    t("settings.feedback.contents_browser"),
    t("settings.feedback.contents_notices"),
  ];
  return h("div", { class: "field-hint feedback-contents" }, [
    h("p", { text: t("settings.feedback.contents_intro") }),
    h("ul", {}, contents.map((text) => h("li", { text }))),
    h("p", { text: t("settings.feedback.contents_never") }),
    h("p", { text: t("settings.feedback.contents_leave_out") }),
  ]);
}

function checkbox(id, label) {
  const input = h("input", { type: "checkbox", id, checked: true });
  return { input, row: h("label", { class: "check-row" }, [input, h("span", { text: label })]) };
}

// --- Report text ---------------------------------------------------------------

const L = (key) => t("settings.report." + key);
const yesNo = (v) => L(v ? "yes" : "no");
const onOff = (v) => L(v ? "on" : "off");
const num = (v, digits) => fmtNumber(v || 0, digits || 0);
const mb = (v) => num(v) + " MB";
const pct = (v) => num((v || 0) * 100) + " %";
const isSet = (v) => v !== "" && v != null;
// dt formats a timestamp; Go's zero time ("0001-01-01…") counts as unset.
const dt = (v) => (v && !String(v).startsWith("0001-") ? fmtDateTime(v) : "");

// reportWriter collects the lines: section() starts a block, line() writes
// "Label: value" ("—" when empty), raw() writes a line as it is.
function reportWriter() {
  const lines = [];
  return {
    lines,
    raw: (text) => lines.push(text),
    section: (key) => lines.push("", "== " + L("section_" + key) + " =="),
    line: (key, value) => lines.push(L(key) + ": " + (isSet(value) ? value : "—")),
  };
}

// reportText is the plain-text report: description, then one block per
// area, then every notice. The server leaves out names, addresses, Wi-Fi
// names and the exact place; opts decide the optional parts.
export function reportText(data, opts) {
  const { report, notices } = data;
  const w = reportWriter();
  w.raw(tf("settings.report.heading_v2", { format: REPORT_FORMAT, time: fmtDateTime(Date.now()) }));
  w.raw(t("settings.report.note"));

  w.section("description");
  w.raw((opts.description || "").trim() || t("settings.feedback.description_template"));

  deviceLines(w, report);
  serviceLines(w, (report.device || {}).services);
  networkLines(w, (report.device || {}).network || {});
  microphoneLines(w, report.microphone);
  analysisLines(w, report.analysis);
  settingsLines(w, report.settings, opts);
  detectionLines(w, report.detections, opts);
  storageLines(w, report);
  if (opts.browser) browserLines(w);

  w.raw("");
  w.raw("== " + tf("settings.report.notices", { n: notices.length }) + " ==");
  if (notices.length === 0) w.raw(t("settings.notices.empty"));
  for (const n of notices) {
    w.raw(fmtDateTime(n.at) + " " + noticeLevelText(n) + " " + noticeText(n));
    if ((n.count || 1) > 1) {
      w.raw("  " + tf("settings.report.repeated", { n: fmtNumber(n.count), first: fmtDateTime(n.first) }));
      for (const d of timesByDay(n.times || [])) w.raw("    " + d.day + ": " + d.times.join(", "));
    }
  }
  return w.lines.join("\n") + "\n";
}

function deviceLines(w, report) {
  const d = report.device || {};
  w.section("device");
  w.line("version", report.version);
  w.line("model", d.model);
  w.line("os", [d.os, d.kernel, d.arch].filter(Boolean).join(" · "));
  w.line("cpus", d.cpus);
  w.line("memory", d.memTotalMb ? tf("settings.report.memory_value", { total: mb(d.memTotalMb), free: mb(d.memAvailableMb) }) : "");
  if (d.swapTotalMb) w.line("swap", tf("settings.report.swap_value", { used: mb(d.swapUsedMb), total: mb(d.swapTotalMb) }));
  w.line("load", d.loadAvg ? d.loadAvg.map((v) => num(v, 2)).join(" · ") : "");
  w.line("app_memory", d.appRssMb ? mb(d.appRssMb) : "");
  w.line("uptime", tf("settings.report.uptime_value", {
    system: d.systemUptimeSeconds ? fmtDuration(d.systemUptimeSeconds) : "—",
    app: fmtDuration(d.appUptimeSeconds || 0),
  }));
  w.line("temperature", typeof d.temperatureC === "number" ? fmtTemp(d.temperatureC, 0) : "");
  const flags = (d.throttleFlags || []).map((f) => L("throttle_" + f)).join(", ");
  w.line("throttled", d.throttled ? d.throttled + " (" + (flags || L("none")) + ")" : "");
  w.line("clock", yesNo(d.ntpSynced) + (d.timezone ? " · " + d.timezone : ""));
}

function serviceLines(w, services) {
  if (!services || services.length === 0) return;
  w.section("services");
  for (const s of services) {
    const parts = [s.active || "—"];
    if (dt(s.since)) parts.push(tf("settings.report.since", { time: dt(s.since) }));
    parts.push(tf("settings.report.restarts", { n: num(s.restarts) }));
    if (s.rssMb) parts.push(mb(s.rssMb));
    w.raw(s.name + ": " + parts.join(", "));
  }
}

function networkLines(w, n) {
  w.section("network");
  const kinds = [];
  if (n.wifiMode) kinds.push(L("wifi_" + n.wifiMode));
  if (n.ethernet) kinds.push(L("ethernet"));
  w.line("connection", kinds.join(" + ") || L("connection_unknown"));
  if (n.wifiMode === "client") {
    const parts = [];
    if (typeof n.signalDbm === "number") parts.push(n.signalDbm + " dBm");
    if (n.frequencyMhz) parts.push((n.frequencyMhz >= 5000 ? "5" : fmtNumber(2.4, 1)) + " GHz (" + n.frequencyMhz + " MHz)");
    if (n.bitrateMbps) parts.push(num(n.bitrateMbps, 1) + " MBit/s");
    w.line("signal", parts.join(", "));
  }
  w.line("power_save", n.powerSave ? onOff(n.powerSave === "on") : "");
  w.line("driver", n.driver);
}

function microphoneLines(w, m) {
  if (!m) return;
  w.section("microphone");
  w.line("microphone", m.present
    ? [m.name, m.device, m.type].filter(Boolean).join(" · ") + (m.available ? "" : " (" + L("unavailable") + ")")
    : L("microphone_none"));
  if (m.error) w.line("microphone_error", m.error);
}

function analysisLines(w, a) {
  if (!a) return;
  w.section("analysis");
  w.line("analysis", tf("settings.report.analysis_value", {
    state: onOff(a.enabled),
    windows: num(a.processedWindows),
    dropped: num(a.droppedJobs),
  }));
  w.line("queue", tf("settings.report.queue_value", { depth: num(a.queueDepth), capacity: num(a.queueCapacity) }));
  w.line("filtered", tf("settings.report.filtered_value", {
    groups: num(a.filteredDetections),
    range: num(a.rangeFilteredDetections),
    lists: num(a.speciesListFilteredDetections),
    merged: num(a.mergedDetections),
  }));
  w.line("last_capture", dt(a.lastCaptureAt) + (a.lastCaptureRms ? " · RMS " + num(a.lastCaptureRms, 4) : ""));
  w.line("last_inference", dt(a.lastInferenceAt));
  if (a.lastError) w.line("last_error", a.lastError);
}

function settingsLines(w, s, opts) {
  if (!s) return;
  w.section("settings");
  w.line("capture", tf("settings.report.capture_value", {
    record: num(s.recordSeconds), pause: num(s.pauseSeconds), overlap: num(s.overlapSeconds, 1),
  }));
  w.line("threshold", pct(s.confidenceThreshold));
  w.line("cooldown", num(s.repeatCooldownSeconds) + " s");
  const groups = [L("group_birds")];
  if (s.includeMammals) groups.push(L("group_mammals"));
  if (s.includeInsects) groups.push(L("group_insects"));
  if (s.includeAmphibians) groups.push(L("group_amphibians"));
  w.line("groups", groups.join(", "));
  const r = s.rangeFilter || {};
  w.line("range", r.state === "active"
    ? tf("settings.report.range_value", { week: num(r.week), species: num(r.species), threshold: pct(r.threshold) })
    : (r.state || "off"));
  if (opts.latitude && typeof s.latitudeRounded === "number") w.line("latitude", s.latitudeRounded + "°");
  w.line("species_lists", tf("settings.report.species_lists_value", {
    mode: s.speciesListMode || "all", allow: num(s.speciesAllowed), block: num(s.speciesBlocked),
  }));
  w.line("retention", s.retainAudio
    ? tf("settings.report.retention_value", {
      days: num(s.audioRetentionDays), clips: num(s.audioMaxClips), reserve: num(s.audioMinFreePercent), strategy: s.audioCleanupStrategy || "—",
    })
    : L("off"));
  w.line("usage", tf("settings.report.usage_value", {
    preset: s.preset || "—",
    language: [s.uiLanguage, s.speciesLanguage, s.formatRegion].map((v) => v || "—").join("/"),
    weather: onOff(s.weatherEnabled),
  }));
  w.line("protection", s.protectionEnabled ? L("on") + " (" + (s.protectionLevel || "standard") + ")" : L("off"));
  w.line("config_created", dt(s.configCreatedAt));
}

function detectionLines(w, d, opts) {
  if (!d) return;
  w.section("detections");
  w.line("detections_total", num(d.total) + (dt(d.first) ? " · " + tf("settings.report.since", { time: dt(d.first) }) : ""));
  w.line("detections_recent", tf("settings.report.detections_recent_value", {
    day: num(d.last24h), week: num(d.last7d), species: num(d.species7d),
  }));
  w.line("last_detection", dt(d.latest));
  if (!opts.species || !d.top7d || d.top7d.length === 0) return;
  w.raw(L("top_species") + ":");
  for (const sp of d.top7d) {
    w.raw("  " + tf("settings.report.top_species_value", {
      name: sp.commonName,
      scientific: sp.scientificName || "—",
      n: num(sp.count),
      mean: num(sp.meanConfidence, 2),
      max: num(sp.maxConfidence, 2),
    }));
  }
}

function storageLines(w, report) {
  const a = report.analysis;
  const s = report.storage || {};
  const d = report.detections;
  const m = (report.device || {}).medium;
  w.section("storage");
  w.line("medium", m ? mediumText(m) : "");
  if (a) {
    const reserve = a.reserveBytes ? " · " + tf("settings.report.reserve_value", { reserve: fmtBytes(a.reserveBytes) }) : "";
    w.line("storage", a.totalBytes
      ? tf("settings.report.storage_value", { free: fmtBytes(a.freeBytes), total: fmtBytes(a.totalBytes) }) + reserve
      : "");
    w.line("clips", tf("settings.report.files_value", { n: num(a.clipCount), size: fmtBytes(a.clipBytes) }));
  }
  if (d) w.line("database", fmtBytes(d.databaseBytes));
  w.line("spectrograms", tf("settings.report.files_value", { n: num(s.spectrogramFiles), size: fmtBytes(s.spectrogramBytes) }));
}

// mediumText describes the SD card or drive the station runs from: kind and
// product name, the IDs an SD card reports, size, month of manufacture and
// speed classes as printed on cards (C10 U3 V30 A2). The server never sends
// serial numbers.
function mediumText(m) {
  const speed = [["C", m.speedClass], ["U", m.uhsSpeedGrade], ["V", m.videoSpeedClass], ["A", m.appPerfClass]]
    .filter(([, v]) => v)
    .map(([prefix, v]) => prefix + v)
    .join(" ");
  return [
    [m.kind ? L("medium_" + m.kind) : "", m.vendor, m.name].filter(Boolean).join(" "),
    m.manufacturerId || m.oemId
      ? tf("settings.report.medium_ids", { manufacturer: m.manufacturerId || "—", oem: m.oemId || "—" })
      : "",
    m.sizeBytes ? fmtBytes(m.sizeBytes) : "",
    m.date ? tf("settings.report.medium_date", { date: m.date }) : "",
    speed,
  ].filter(Boolean).join(" · ");
}

// browserLines describe the tester's own browser (read here, never sent to
// the Pi) and the script errors of this tab (errors.js).
function browserLines(w) {
  w.section("browser");
  w.line("browser", navigator.userAgent);
  w.line("browser_language", navigator.language);
  w.line("window", tf("settings.report.window_value", {
    width: window.innerWidth, height: window.innerHeight, ratio: num(window.devicePixelRatio || 1, 1),
  }));
  const dark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  w.line("theme", currentTheme() + (dark ? " · " + L("system_dark") : ""));
  const standalone = (window.matchMedia && window.matchMedia("(display-mode: standalone)").matches) || navigator.standalone === true;
  w.line("installed_app", yesNo(standalone));
  w.line("secure_context", yesNo(window.isSecureContext));
  const errors = recentErrors();
  w.raw(tf("settings.report.ui_errors", { n: errors.length }));
  for (const e of errors) w.raw("  " + fmtDateTime(e.at) + " " + e.text);
}
