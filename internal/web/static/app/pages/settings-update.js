// settings-update.js — "Software update" in settings → Device (F-39).
// Nothing contacts the release server until "Check for updates" is pressed
// (privacy.md P-1). "Install" lets the Pi download and check the new
// version; a separate system service swaps it in, restarts the app and puts
// the previous version back if the new one does not start. The panel follows
// the download, waits through the restart and reports the outcome; after a
// successful update it reloads the page, so the new version's UI loads.

import { h, clear, fmtBytes, fmtDate, fmtDateTime } from "../dom.js";
import { api } from "../api.js";
import { t, tf, errorText } from "../i18n.js";
import { withLogin } from "../auth.js";

const PROGRESS_POLL_MS = 1000;
const RESTART_POLL_MS = 2000;
// The update service gives the new version up to 105 s, a rollback as long
// again, plus two restarts.
const RESTART_TIMEOUT_MS = 5 * 60 * 1000;

const FINAL_STATES = ["installed", "rolled_back", "failed", "interrupted"];
const KNOWN_CODES = ["offline", "clock", "no_release", "no_binary", "unavailable", "checksum", "start_failed", "busy", "not_checked"];

// buildUpdatePanel renders the panel; isActive() turns false when the page
// is left, which stops the polling.
export function buildUpdatePanel(isActive) {
  const versionLine = h("p", {});
  const lastLine = h("p", { class: "field-hint", hidden: true });
  const msg = h("div", { class: "form-msg", role: "status", "aria-live": "polite" });
  const offer = h("div", {});
  const checkBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.update.check"), onClick: () => check() });
  let last = null; // outcome of the last swap, to tell a new one apart

  function show(cls, text) {
    msg.className = "form-msg" + (cls ? " " + cls : "");
    msg.textContent = text;
  }

  function setBusy(busy) {
    checkBtn.disabled = busy;
    for (const btn of offer.querySelectorAll("button")) btn.disabled = busy;
  }

  function renderStatus(st) {
    last = st.last || null;
    versionLine.textContent = tf("settings.update.installed", { version: st.current || "—" }) +
      (st.release ? "" : " · " + t("settings.update.dev_build"));
    const text = last && last.state !== "applying" ? lastText(last) : "";
    lastLine.textContent = text;
    lastLine.hidden = !text;
  }

  // renderCheck shows the answer of the last check: up to date, an error, or
  // the newer version with its notes and the install button.
  function renderCheck(st) {
    clear(offer);
    const c = st.check;
    if (!c) return;
    if (c.code && !c.latest) { show("err", codeText(c.code, c.error)); return; }
    if (!c.available) { show("ok", tf("settings.update.up_to_date", { version: st.current })); return; }
    show("", "");
    offer.append(h("p", { text: tf("settings.update.available", { version: c.latest, date: fmtDate(c.publishedAt) }) }));
    if (c.notesUrl) {
      offer.append(h("a", { href: c.notesUrl, target: "_blank", rel: "noopener noreferrer", text: t("settings.update.notes") }));
    }
    if (c.code) { show("err", codeText(c.code, c.error)); return; }
    offer.append(
      h("p", { class: "field-hint", text: t("settings.update.install_hint") }),
      h("div", { class: "form-actions" }, [
        h("button", { class: "btn-primary", type: "button", text: tf("settings.update.install", { version: c.latest }), onClick: () => install(c.latest) }),
      ]),
    );
  }

  async function load() {
    let st;
    try {
      st = await api.updateStatus();
    } catch (err) {
      checkBtn.hidden = true;
      show("err", err.code === "update_unavailable" ? t("settings.update.unavailable") : errorText(err));
      return;
    }
    renderStatus(st);
    renderCheck(st);
    // Opened while an update runs (another browser, or the page was left).
    const running = st.install.state === "downloading" || st.install.state === "restarting" ||
      (st.last && st.last.state === "applying");
    if (running) {
      setBusy(true);
      const version = st.install.version || st.last.to;
      const before = st.last && st.last.state !== "applying" ? st.last.startedAt : "";
      follow(version, before);
    }
  }

  async function check() {
    setBusy(true);
    clear(offer);
    show("", t("settings.update.checking"));
    try {
      const st = await withLogin(api.checkUpdate);
      renderStatus(st);
      renderCheck(st);
    } catch (err) {
      if (err.status !== 401) show("err", requestErrorText(err));
      else show("", "");
    } finally {
      setBusy(false);
    }
  }

  async function install(version) {
    if (!confirm(t("settings.update.install_confirm"))) return;
    const before = last ? last.startedAt : "";
    setBusy(true);
    try {
      await withLogin(() => api.installUpdate(version));
    } catch (err) {
      if (err.status !== 401) show("err", requestErrorText(err));
      setBusy(false);
      return;
    }
    clear(offer);
    follow(version, before);
  }

  // follow polls the status through download, swap and restart until the
  // update service reports the outcome of this attempt (a swap that started
  // after `before`). Failed polls during the restart are expected.
  async function follow(version, before) {
    let restartSince = 0;
    while (isActive()) {
      let st = null;
      try { st = await api.updateStatus(); } catch (_) {}
      const downloading = st && st.install.state === "downloading";
      if (st) {
        const l = st.last;
        if (l && l.to === version && FINAL_STATES.includes(l.state) && l.startedAt !== before) {
          finish(st);
          return;
        }
        const ins = st.install;
        if (ins.state === "failed") {
          show("err", codeText(ins.code, ins.error));
          setBusy(false);
          return;
        }
        if (ins.state === "simulated") {
          show("ok", t("settings.update.simulated"));
          setBusy(false);
          return;
        }
        if (downloading) {
          show("", ins.totalBytes > 0
            ? tf("settings.update.downloading", { received: fmtBytes(ins.receivedBytes), total: fmtBytes(ins.totalBytes) })
            : t("settings.update.downloading_start"));
        }
      }
      if (!downloading) {
        show("", t("settings.update.restarting"));
        restartSince = restartSince || Date.now();
        if (Date.now() - restartSince > RESTART_TIMEOUT_MS) {
          show("err", t("settings.update.timeout"));
          setBusy(false);
          return;
        }
      }
      await new Promise((resolve) => setTimeout(resolve, downloading ? PROGRESS_POLL_MS : RESTART_POLL_MS));
    }
  }

  function finish(st) {
    renderStatus(st);
    if (st.last.state === "installed") {
      show("ok", tf("settings.update.done", { version: st.last.to }));
      setTimeout(() => { if (isActive()) location.reload(); }, 2000);
      return;
    }
    show("err", lastText(st.last));
    lastLine.hidden = true; // the message says the same
    setBusy(false);
  }

  load();
  return h("div", {}, [
    versionLine,
    lastLine,
    h("p", { class: "field-hint", text: t("settings.update.hint") }),
    h("div", { class: "form-actions" }, [checkBtn]),
    msg,
    offer,
  ]);
}

// lastText describes the outcome of the last swap.
function lastText(last) {
  const vars = { version: last.to, from: last.from, date: fmtDateTime(last.finishedAt || last.startedAt) };
  switch (last.state) {
    case "installed": return tf("settings.update.last_installed", vars);
    case "rolled_back": return tf("settings.update.last_rolled_back", vars);
    case "interrupted": return tf("settings.update.last_interrupted", vars);
    default: return tf("settings.update.last_failed", vars);
  }
}

// codeText translates the server's update error codes; unknown ones show
// the server's message.
function codeText(code, error) {
  if (KNOWN_CODES.includes(code)) return t("settings.update.code." + code);
  return tf("settings.update.code.failed", { error: error || code || "" });
}

function requestErrorText(err) {
  return KNOWN_CODES.includes(err.code) ? codeText(err.code) : errorText(err);
}
