// auth.js — client side of the settings protection (F-41, F-72). Keeps a
// small in-memory view of the auth state: whether protection is on, whether
// this browser is signed in, and which areas the protection level opens to
// visitors (can()). Pages ask can()/fullAccess() before they show or fetch
// a section, so a locked section never asks the server; the server enforces
// the same rules on its own. Shows the shared login dialog, the sign-in
// state in the app bar (renderAuthIndicator), and notices an expired session
// (30 min without activity) with a light background poll. The session lives
// in an HttpOnly cookie; api.js holds the CSRF token.

import { h, clear } from "./dom.js";
import { api } from "./api.js";
import { t, tf } from "./i18n.js";

// Areas a protection level can open (internal/config/protection.go).
export const AREAS = Object.freeze({
  weather: "weather",
  deviceCheck: "device_check",
  analysis: "analysis",
  detectionDelete: "detection_delete",
});
export const AREA_LIST = [AREAS.weather, AREAS.deviceCheck, AREAS.analysis, AREAS.detectionDelete];
export const LEVELS = ["view_only", "standard", "research", "custom"];

// How often a signed-in browser checks that its session still exists. The
// check is a poll and does not extend the session.
const SESSION_CHECK_MS = 60000;

let state = {
  authRequired: false,
  authenticated: false,
  protectionLevel: "standard",
  openAreas: [],
  customAreas: [],
};
let listeners = [];
let dialogEl = null;
let pendingResolve = null;
let rerender = null;
let watchTimer = null;

// applyStatus takes an auth status answer (status, login, password and
// protection endpoints all answer in this shape).
function applyStatus(status) {
  if (!status) return;
  setState({
    authRequired: !!status.authRequired,
    authenticated: !!status.authenticated,
    protectionLevel: status.protectionLevel || "standard",
    openAreas: Array.isArray(status.openAreas) ? status.openAreas : [],
    customAreas: Array.isArray(status.customAreas) ? status.customAreas : [],
  });
}

// initAuth loads the current auth state at bootstrap and, when a valid
// session already exists, restores the CSRF token (via api.authStatus).
export async function initAuth() {
  try {
    applyStatus(await api.authStatus());
  } catch (_) {
    // Endpoint unreachable: assume open; requests surface their own errors.
  }
  startSessionWatch();
  return authState();
}

export function authState() {
  return Object.assign({}, state, { openAreas: state.openAreas.slice(), customAreas: state.customAreas.slice() });
}

// fullAccess: protection off, or signed in.
export function fullAccess() {
  return !state.authRequired || state.authenticated;
}

// can reports whether this browser may use area (one of AREAS).
export function can(area) {
  return fullAccess() || state.openAreas.includes(area);
}

// onAuthChange subscribes to auth-state changes (login/logout/expiry).
// Returns an unsubscribe function.
export function onAuthChange(fn) {
  listeners.push(fn);
  return () => { listeners = listeners.filter((l) => l !== fn); };
}

// setRerenderHandler registers how the app redraws the current page after
// the access changed (sign-in from the app bar or a lock tile, sign-out,
// expired session).
export function setRerenderHandler(fn) {
  rerender = fn;
}

function redraw() {
  if (rerender) {
    try { rerender(); } catch (_) {}
  }
}

function setState(next) {
  state = Object.assign({}, state, next);
  for (const fn of listeners) {
    try { fn(authState()); } catch (_) {}
  }
}

// markSignedOut is called when the server rejected a write with 401: the
// session is gone (expired, other address, password changed elsewhere).
export function markSignedOut() {
  if (state.authenticated) setState({ authenticated: false });
}

// startSessionWatch notices an expired session (F-72: 30 min without
// activity) so the page stops showing what is now locked.
function startSessionWatch() {
  if (watchTimer) return;
  watchTimer = setInterval(async () => {
    if (!state.authRequired || !state.authenticated || dialogEl) return;
    try {
      const status = await api.authStatus(true);
      if (!status.authenticated) {
        applyStatus(status);
        redraw();
      }
    } catch (_) {}
  }, SESSION_CHECK_MS);
}

// requireLogin opens the login dialog and resolves true once the user is
// authenticated, or false if they dismiss it. Multiple concurrent 401s share
// the same dialog and resolve together.
export function requireLogin() {
  if (state.authenticated) return Promise.resolve(true);
  if (dialogEl) {
    return new Promise((resolve) => { chain(resolve); });
  }
  return new Promise((resolve) => {
    chain(resolve);
    openDialog();
  });
}

// signIn is the explicit sign-in (app bar, lock tile): after a successful
// login the current page is drawn again with the newly opened sections.
export async function signIn() {
  const ok = await requireLogin();
  if (ok) redraw();
  return ok;
}

// withLogin runs a state-changing call and, when it is rejected with 401
// (protection on, no session), waits for the shared login dialog and retries
// once. If the dialog is dismissed the 401 is rethrown, so callers can stay
// silent instead of showing "authentication required" next to the dialog.
export async function withLogin(fn) {
  try {
    return await fn();
  } catch (err) {
    if (err.status !== 401) throw err;
    markSignedOut();
    if (!(await requireLogin())) throw err;
    return fn();
  }
}

function chain(resolve) {
  const prev = pendingResolve;
  pendingResolve = (ok) => { if (prev) prev(ok); resolve(ok); };
}

function settle(ok) {
  const resolve = pendingResolve;
  pendingResolve = null;
  if (resolve) resolve(ok);
}

function closeDialog(ok) {
  if (dialogEl) {
    dialogEl.remove();
    dialogEl = null;
    document.body.style.overflow = "";
  }
  settle(ok);
}

// loginErrorText explains a failed login: wrong password, the per-address
// limit, or the shared brake with its wait.
function loginErrorText(err) {
  if (err.status !== 429) return t("auth.invalid_password");
  if (err.code === "login_wait" && err.retryAfter) return tf("auth.wait", { seconds: err.retryAfter });
  return t("auth.too_many_attempts");
}

function openDialog() {
  const input = h("input", {
    type: "password", id: "authPassword", autocomplete: "current-password",
    "aria-label": t("auth.password"),
  });
  const msg = h("div", { class: "form-msg", role: "alert" });
  const submit = h("button", { class: "btn-primary", type: "submit", text: t("auth.sign_in") });

  const form = h("form", {
    class: "auth-form",
    onSubmit: async (e) => {
      e.preventDefault();
      submit.disabled = true;
      msg.className = "form-msg";
      msg.textContent = "";
      try {
        applyStatus(await api.login(input.value));
        closeDialog(true);
      } catch (err) {
        msg.className = "form-msg err";
        msg.textContent = loginErrorText(err);
        submit.disabled = false;
        input.value = "";
        input.focus();
      }
    },
  }, [
    h("label", { for: "authPassword", text: t("auth.password") }),
    input,
    msg,
    h("div", { class: "auth-actions" }, [
      h("button", { class: "btn-secondary", type: "button", text: t("common.cancel"), onClick: () => closeDialog(false) }),
      submit,
    ]),
  ]);

  const card = h("div", { class: "auth-card", role: "dialog", "aria-modal": "true", "aria-labelledby": "authTitle" }, [
    h("h2", { id: "authTitle", class: "auth-title", text: t("auth.required") }),
    h("p", { class: "muted", text: t("auth.hint") }),
    form,
  ]);

  dialogEl = h("div", { class: "auth-overlay visible" }, card);
  document.body.appendChild(dialogEl);
  document.body.style.overflow = "hidden";
  input.focus();
}

// logout ends the session, notifies subscribers and redraws the page with
// the visitor's view.
export async function logout() {
  try { await api.logout(); } catch (_) {}
  setState({ authenticated: false });
  redraw();
}

// markAuthenticated is called with the answer of an out-of-band login (the
// password and protection endpoints) so the UI reflects it immediately.
export function markAuthenticated(status) {
  applyStatus(status);
}

// renderAuthIndicator keeps host (app bar) showing the sign-in state while
// protection is on: "Sign in", or "Signed in · Sign out" (F-72).
export function renderAuthIndicator(host) {
  const draw = () => {
    clear(host);
    if (!state.authRequired) return;
    if (state.authenticated) {
      host.append(
        h("span", { class: "auth-indicator-state" }, [h("span", { class: "auth-lock open", "aria-hidden": "true" }), h("span", { text: t("auth.signed_in") })]),
        h("span", { class: "auth-indicator-sep", "aria-hidden": "true", text: "·" }),
        h("button", { class: "auth-indicator-btn", type: "button", text: t("auth.sign_out"), onClick: () => logout() }),
      );
      return;
    }
    host.append(h("button", { class: "auth-indicator-btn", type: "button", onClick: () => signIn() }, [
      h("span", { class: "auth-lock", "aria-hidden": "true" }),
      h("span", { text: t("auth.sign_in") }),
    ]));
  };
  draw();
  return onAuthChange(draw);
}

// Weak password warning (F-72): passwords someone near the device would try
// first. A warning, not a rule; the server only enforces 8 characters.
const COMMON_WORDS = [
  "passwort", "password", "kennwort", "smartfinch", "birdnet", "vogel", "voegel", "vögel", "amsel", "meise",
  "schule", "lehrer", "klasse", "admin", "raspberry", "qwertz", "qwerty", "hallo", "geheim", "letmein",
];

// passwordWarning returns the i18n key of a warning for pw, or "" when it
// looks fine. names are the device's own names (hostname, web name, hotspot).
export function passwordWarning(pw, names = []) {
  const lower = String(pw || "").toLowerCase();
  if (lower.length < 8) return "";
  if (/^\d+$/.test(lower) || /^(.)\1+$/.test(lower) || isSequence(lower)) return "settings.security.weak.sequence";
  for (const name of names) {
    const n = String(name || "").toLowerCase().replace(/[^a-z0-9äöüß]/g, "");
    if (n.length >= 4 && lower.replace(/[^a-z0-9äöüß]/g, "").includes(n)) return "settings.security.weak.device_name";
  }
  const letters = lower.replace(/[^a-zäöüß]/g, "");
  if (COMMON_WORDS.some((w) => letters === w || (lower.includes(w) && lower.length - w.length <= 4))) {
    return "settings.security.weak.common";
  }
  return "";
}

// isSequence: ascending or descending runs like "12345678" or "abcdefgh".
function isSequence(s) {
  let up = true, down = true;
  for (let i = 1; i < s.length; i++) {
    const d = s.charCodeAt(i) - s.charCodeAt(i - 1);
    if (d !== 1) up = false;
    if (d !== -1) down = false;
  }
  return up || down;
}
