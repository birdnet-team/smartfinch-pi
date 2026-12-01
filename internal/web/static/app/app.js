// app.js — bootstrap + router. Owns navigation state and the content host,
// resolves the active hash route to a page module, and runs a single lightweight
// header-status poller. Page modules expose render(container) and may return a
// cleanup function (e.g. to stop their own pollers or audio).
//
// Bootstrap order: i18n bundle + state load FIRST, then the route table is
// built from config.ui.visiblePages (data-driven navigation, F-45 groundwork)
// and the first route renders. The router BLOCKS direct URLs to pages that are
// not in the visible set — it rewrites the hash to the default route, so
// hidden pages are unreachable both via menu and via deep link. An address
// may carry a path after the page ("#/species/Turdus%20merula", F-66); the
// page gets it decoded as render(container, { path }).

import { buildRoutes, initRoutes, DEFAULT_ROUTE, renderNav, renderShortcut } from "./nav.js";
import { h, clear } from "./dom.js";
import { api, setUnauthorizedHandler } from "./api.js";
import { initI18n, t } from "./i18n.js";
import { initAuth, requireLogin, markSignedOut, renderAuthIndicator, setRerenderHandler } from "./auth.js";
import { initPreset } from "./preset.js";
import { initWeather } from "./weather.js";
import { loadPortalNotice } from "./portal.js";
import { startPage } from "./home-layout.js";
import { installErrorLog } from "./errors.js";

import * as home from "./pages/home.js";
import * as statistics from "./pages/statistics.js";
import * as detections from "./pages/detections.js";
import * as species from "./pages/species.js";
import * as settings from "./pages/settings.js";

const PAGES = { home, detections, species, statistics, settings };

// Script errors of this tab, for the tester report (F-84, memory only).
installErrorLog();

const sidebar = document.getElementById("sidebar");
const bottomNav = document.getElementById("bottomNav");
const content = document.getElementById("content");
const navToggle = document.getElementById("navToggle");
const scrim = document.getElementById("navScrim");
const appStatus = document.getElementById("appStatus");
const appAuth = document.getElementById("appAuth");
const appShortcut = document.getElementById("appShortcut");

let routes = buildRoutes(null);
let cleanup = null;
// "Done" for phones in the hotspot's login window (F-02), above every page.
let portalNotice = null;

// hashParts splits the address into the page id and the path after it
// ("#/species/Turdus%20merula?x=1" → species, "Turdus merula"); a query
// after them ("#/detections?species=…") is the page's own. The path is
// decoded; a browser may hand over spaces or umlauts encoded or not.
function hashParts() {
  const raw = (location.hash || "").replace(/^#\/?/, "").split("?")[0];
  const slash = raw.indexOf("/");
  if (slash < 0) return { id: raw, path: "" };
  let path = raw.slice(slash + 1);
  try { path = decodeURIComponent(path); } catch (_) {}
  return { id: raw.slice(0, slash), path };
}

function hashRoute() {
  return hashParts().id;
}

function currentRoute() {
  const id = hashRoute();
  if (routes.some((r) => r.id === id)) return id;
  // Lockout protection (F-45): the settings page stays reachable even when
  // the active preset hides it from the menu (the app bar's shortcut leads
  // here, nav.js renderShortcut) — otherwise the "display" preset could
  // never be switched back. Its real protection is the settings password
  // (F-41), not the menu.
  if (id === "settings") return "settings";
  return null;
}

function closeDrawer() {
  document.body.classList.remove("nav-open");
  navToggle.setAttribute("aria-expanded", "false");
  scrim.hidden = true;
}

async function renderRoute() {
  const route = currentRoute();
  if (route === null) {
    // Unknown or hidden page: enforce the visible set by rewriting the hash.
    // replace() keeps the blocked URL out of the history stack. An address
    // without a page opens this device's start page.
    location.replace("#/" + (hashRoute() === "" ? startRoute() : defaultRoute()));
    return;
  }
  renderNav(routes, sidebar, bottomNav, route, closeDrawer);
  renderShortcut(appShortcut, routes, route);
  closeDrawer();

  if (typeof cleanup === "function") {
    try { cleanup(); } catch (_) {}
    cleanup = null;
  }
  clear(content);
  // The window scrolls, not #content: start every page at the top.
  window.scrollTo(0, 0);

  const page = PAGES[route];
  try {
    cleanup = await page.render(content, { path: hashParts().path });
  } catch (err) {
    clear(content);
    content.appendChild(h("div", { class: "panel error-panel", text: t("app.load_error") + ": " + err.message }));
  }
  if (portalNotice) content.prepend(portalNotice);
  content.focus({ preventScroll: true });
}

function defaultRoute() {
  return routes.some((r) => r.id === DEFAULT_ROUTE) ? DEFAULT_ROUTE : routes[0].id;
}

// startRoute is the page an address without a page opens: the one this
// device chose in the overview's editor (F-69, kept in its browser) while the
// preset shows that page, otherwise the default.
function startRoute() {
  const start = startPage();
  return routes.some((r) => r.id === start) ? start : defaultRoute();
}

// applyChromeI18n localises the static shell (served as a Go template string
// pre-i18n; see internal/web/ui.go) once the bundle is loaded.
function applyChromeI18n() {
  const skipLink = document.querySelector(".skip-link");
  if (skipLink) skipLink.textContent = t("app.skip_to_content");
  navToggle.setAttribute("aria-label", t("app.toggle_nav"));
  sidebar.setAttribute("aria-label", t("app.main_nav"));
  bottomNav.setAttribute("aria-label", t("app.main_nav"));
}

// --- Header status chip: one poller for the whole app -----------------------
async function refreshStatus() {
  try {
    // Background polls: they do not keep a session alive (F-72).
    const [health, status] = await Promise.all([
      api.birdnetHealth(true).catch(() => null),
      api.birdnetStatus(true).catch(() => null),
    ]);
    let cls = "stopped", label = t("app.status.stopped");
    if (status && status.enabled && health) {
      if (health.ready) { cls = "running"; label = t("app.status.active"); }
      else if (health.lastError || health.hasError) { cls = "error"; label = t("app.status.error"); }
      else { cls = "loading"; label = t("app.status.starting"); }
    } else if (status && !status.enabled) {
      cls = "stopped"; label = t("app.status.paused");
    }
    clear(appStatus).appendChild(
      h("span", { class: "status-chip " + cls }, [h("span", { class: "dot" }), h("span", { text: label })])
    );
  } catch (_) {}
}

navToggle.addEventListener("click", () => {
  const open = document.body.classList.toggle("nav-open");
  navToggle.setAttribute("aria-expanded", String(open));
  scrim.hidden = !open;
});
scrim.addEventListener("click", closeDrawer);

window.addEventListener("hashchange", renderRoute);

if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/service-worker.js").catch(() => {});
}

async function bootstrap() {
  // i18n bundle, auth state (restores CSRF for an existing session) and UI
  // state load before the first render.
  await initI18n();
  await initAuth();
  // A 401 on a write pops the shared login dialog (F-41): the session ended
  // in the meantime. Locked reads are not fetched (auth.js can()).
  setUnauthorizedHandler(() => { markSignedOut(); requireLogin(); });
  // Sign-in, sign-out and an expired session change what the page may show.
  setRerenderHandler(renderRoute);
  renderAuthIndicator(appAuth);
  try {
    const state = await api.state();
    const ui = (state && state.config && state.config.ui) || {};
    routes = initRoutes(ui.visiblePages);
    initPreset(ui.preset);
    initWeather(state.config.runtime && state.config.runtime.weatherEnabled);
  } catch (_) {
    // State unavailable: keep the defensive full route set so the shell
    // remains usable; pages surface their own errors.
  }
  applyChromeI18n();
  // A single visible page (e.g. the projector preset) needs no navigation:
  // menu button, sidebar and bottom bar would only take space. The app bar's
  // shortcut keeps the settings in reach.
  document.body.classList.toggle("single-page", routes.length === 1);
  // An address without a page opens this device's start page. replaceState
  // fires no hashchange (the page would render twice, the first time with a
  // live connection nobody closes) and leaves no page-less entry in the
  // history.
  if (hashRoute() === "") history.replaceState(null, "", "#/" + startRoute());
  renderRoute();
  loadPortalNotice().then((notice) => {
    portalNotice = notice;
    if (notice) content.prepend(notice);
  });
  refreshStatus();
  setInterval(refreshStatus, 7000);
}

bootstrap();
