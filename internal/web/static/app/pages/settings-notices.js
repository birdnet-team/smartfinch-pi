// settings-notices.js — "Notices" in settings → Device (F-83): what the
// device noticed or fixed by itself (Wi-Fi watchdog, crashes, power loss,
// under-voltage, heat, clock, analysis, storage, database, updates). The
// report that carries them to the developers lives in the feedback tab
// (settings-feedback.js, F-84), which reuses the text helpers below.

import { h, clear, fmtDate, fmtDateTime, fmtTime, fmtNumber } from "../dom.js";
import { api } from "../api.js";
import { t, tf } from "../i18n.js";
import { errorPanel } from "../widgets.js";

const NOTICE_LEVELS = {
  info: "settings.notices.level_info",
  warning: "settings.notices.level_warning",
  error: "settings.notices.level_error",
};

// noticeLevel falls back to "info" for levels a newer server might send.
const noticeLevel = (n) => (NOTICE_LEVELS[n.level] ? n.level : "info");

// noticeLevelText is the translated level label ("Warning:").
export const noticeLevelText = (n) => t(NOTICE_LEVELS[noticeLevel(n)]);

// noticeText comes from the bundle (settings.notices.<code>); unknown codes
// show as they are.
export function noticeText(n) {
  const key = "settings.notices." + n.code;
  const text = tf(key, n.params || {});
  return text === key ? n.code : text;
}

// buildNoticesPanel returns { node, refresh }: refresh() re-reads the list
// (a background poll, it keeps no session alive). The report for feedback
// is one link away, in the feedback tab.
export function buildNoticesPanel() {
  const list = h("div", {});
  const openKeys = new Set();

  async function refresh() {
    try {
      renderList(list, await api.systemNotices(true), openKeys);
    } catch (err) {
      clear(list).appendChild(errorPanel(err));
    }
  }

  refresh();
  const node = h("div", {}, [
    list,
    h("p", { class: "field-hint notice-actions" }, [
      t("settings.notices.feedback_hint") + " ",
      h("a", { href: "#/settings?tab=feedback", text: t("settings.notices.feedback_link") }),
    ]),
  ]);
  return { node, refresh };
}

// renderList shows one line per kind of notice: repeats (an hourly
// watchdog) carry "n times, first on …" and fold out every time, grouped by
// day. openKeys keeps folded-out groups open across the background polls.
function renderList(host, data, openKeys) {
  const notices = (data && data.notices) || [];
  clear(host);
  if (notices.length === 0) {
    host.appendChild(h("div", { class: "muted", text: t("settings.notices.empty") }));
    return;
  }
  host.appendChild(h("ul", { class: "log-list" }, notices.map((n) => {
    const level = noticeLevel(n);
    const count = n.count || 1;
    let times = null;
    if (count > 1) {
      const key = groupKey(n);
      times = h("details", { class: "notice-times", open: openKeys.has(key) }, [
        h("summary", { text: tf("settings.notices.repeated", { n: fmtNumber(count), first: fmtDateTime(n.first) }) }),
        h("ul", { class: "notice-days" }, timesByDay(n.times || []).map((d) =>
          h("li", {}, [h("span", { class: "notice-day", text: d.day }), " ", d.times.join(", ")]))),
      ]);
      times.addEventListener("toggle", () => {
        if (times.open) openKeys.add(key);
        else openKeys.delete(key);
      });
    }
    return h("li", { class: "log-item notice-" + level }, [
      h("span", { class: "log-time", text: fmtDateTime(n.at) }),
      h("div", { class: "log-msg" }, [
        h("strong", { class: "notice-level", text: t(NOTICE_LEVELS[level]) }),
        " ",
        noticeText(n),
        times,
      ]),
    ]);
  })));
}

// groupKey matches the server's grouping (code plus interface or update
// versions), so a folded-out group stays open when the list refreshes.
function groupKey(n) {
  const p = n.params || {};
  return [n.code, p.iface, p.version, p.from, p.to].join("|");
}

// timesByDay turns the times (newest first) into [{ day, times }] with
// clock times per calendar day: "22.11.2026: 14:03, 13:02, …".
export function timesByDay(times) {
  const days = [];
  for (const at of times) {
    const day = fmtDate(at);
    if (!days.length || days[days.length - 1].day !== day) days.push({ day, times: [] });
    days[days.length - 1].times.push(fmtTime(at));
  }
  return days;
}
