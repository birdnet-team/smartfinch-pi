// portal.js — "Unlock the normal browser" in the hotspot's captive portal
// (F-02). A phone that joins the hotspot opens this page in its login window, and as long as the
// station answers the phone's internet check with that window, the phone
// treats the hotspot as "no internet": iOS keeps other apps off it, Android
// sends them over mobile data, so the normal browser does not reach the app.
// "Unlock the normal browser" tells the station to answer "online" for this
// phone from now on. The button is secondary and named after its effect: it
// sits above every wizard step, and a primary "Done" there read as "finish
// the setup".
// Shared by the wizard and the app shell; shown only to hotspot clients.

import { h } from "./dom.js";
import { api } from "./api.js";
import { t, tf, errorText } from "./i18n.js";

// Set right before the reload that follows the unlock, so the reloaded page
// shows the confirmation once.
const DONE_KEY = "sf_portal_done";

// loadPortalNotice resolves to the notice for this browser, or null when it
// is not connected through the hotspot or is already done.
export async function loadPortalNotice() {
  let st;
  try {
    st = await api.portal();
  } catch (_) {
    return null;
  }
  if (!st || !st.hotspot) return null;
  if (st.accepted) return takeDone() ? doneNotice(st.address) : null;
  return acceptNotice(st.address);
}

function acceptNotice(url) {
  const msg = h("div", { class: "form-msg", role: "status" });
  const btn = h("button", { class: "btn-secondary", type: "button", text: t("portal.accept") });
  btn.addEventListener("click", async () => {
    btn.disabled = true;
    msg.className = "form-msg";
    msg.textContent = "";
    try {
      await api.acceptPortal();
      markDone();
      // A new page load makes the login window check again: iOS then shows
      // "Done", Android closes the window.
      location.reload();
    } catch (err) {
      btn.disabled = false;
      msg.className = "form-msg err";
      msg.textContent = errorText(err);
    }
  });
  return h("section", { class: "portal-notice", "aria-labelledby": "portalNoticeTitle" }, [
    h("h2", { class: "portal-notice-title", id: "portalNoticeTitle", text: t("portal.title") }),
    h("p", { text: tf("portal.hint", { url }) }),
    h("p", { class: "field-hint", text: t("portal.tradeoff") }),
    h("div", { class: "form-actions" }, btn),
    msg,
  ]);
}

function doneNotice(url) {
  return h("section", { class: "portal-notice done", role: "status" }, [
    h("h2", { class: "portal-notice-title", text: t("portal.done_title") }),
    h("p", { text: tf("portal.done", { url }) }),
  ]);
}

function markDone() {
  try {
    sessionStorage.setItem(DONE_KEY, "1");
  } catch (_) {}
}

function takeDone() {
  try {
    const done = sessionStorage.getItem(DONE_KEY) === "1";
    sessionStorage.removeItem(DONE_KEY);
    return done;
  } catch (_) {
    return false;
  }
}
