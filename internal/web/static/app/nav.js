// nav.js — navigation state and chrome, deliberately independent of page logic.
// The route table is DATA-DRIVEN: buildRoutes() filters the static definitions
// by the server-provided visiblePages list (config.ui.visiblePages), so preset
// flags (F-45) control both the menu AND, via the router in app.js, direct-URL
// access. Labels come from i18n (F-30) — no hard-coded UI strings here.
// The same model renders both the desktop sidebar and the mobile bottom bar so
// navigation stays persistent and consistent across breakpoints.

import { h, clear } from "./dom.js";
import { t } from "./i18n.js";

// Static route definitions: id → i18n label key + icon. Order defines menu
// order and must match knownPages in internal/config/preset.go
// (TestKnownPagesMatchNavRoutes).
const ROUTE_DEFS = [
  { id: "home", labelKey: "nav.home", icon: '<path d="M3 11l9-8 9 8"/><path d="M5 10v10h14V10"/>' },
  { id: "detections", labelKey: "nav.detections", icon: '<path d="M3 6h18"/><path d="M3 12h18"/><path d="M3 18h18"/>' },
  { id: "species", labelKey: "nav.species", icon: '<path d="M16 7h.01"/><path d="M3.4 18H12a8 8 0 0 0 8-8V7a4 4 0 0 0-7.28-2.3L2 20"/><path d="M20 7l2 .5-2 .5"/><path d="M10 18v3"/><path d="M14 17.75V21"/><path d="M7 18a6 6 0 0 0 3.84-10.61"/>' },
  { id: "statistics", labelKey: "nav.statistics", icon: '<path d="M4 19V5"/><path d="M4 19h16"/><rect x="7" y="11" width="3" height="6"/><rect x="13" y="7" width="3" height="10"/>' },
  { id: "settings", labelKey: "nav.settings", icon: '<circle cx="12" cy="12" r="3"/><path d="M19 12a7 7 0 0 0-.1-1l2-1.6-2-3.4-2.4 1a7 7 0 0 0-1.7-1l-.3-2.6h-4l-.3 2.6a7 7 0 0 0-1.7 1l-2.4-1-2 3.4 2 1.6a7 7 0 0 0 0 2l-2 1.6 2 3.4 2.4-1a7 7 0 0 0 1.7 1l.3 2.6h4l.3-2.6a7 7 0 0 0 1.7-1l2.4 1 2-3.4-2-1.6a7 7 0 0 0 .1-1z"/>' },
];

export const DEFAULT_ROUTE = "home";

// The pages the active preset shows; app.js sets them once at bootstrap
// (initRoutes). Until then every page counts as visible, like the
// navigation without a state.
let visibleIds = new Set(ROUTE_DEFS.map((r) => r.id));

// buildRoutes returns the route table filtered by the server's visiblePages
// list. An empty/missing list falls back to all pages (defensive: the shell
// must never render without navigation).
export function buildRoutes(visiblePages) {
  if (!Array.isArray(visiblePages) || visiblePages.length === 0) {
    return ROUTE_DEFS.slice();
  }
  const visible = new Set(visiblePages);
  const routes = ROUTE_DEFS.filter((r) => visible.has(r.id));
  return routes.length > 0 ? routes : ROUTE_DEFS.slice();
}

// initRoutes builds the route table from the server's visiblePages and
// remembers it for routeVisible() and speciesHref().
export function initRoutes(visiblePages) {
  const routes = buildRoutes(visiblePages);
  visibleIds = new Set(routes.map((r) => r.id));
  return routes;
}

// routeVisible: does the active preset show a page?
export function routeVisible(id) {
  return visibleIds.has(id);
}

// speciesPath is the address of a species page (F-66): #/species/{key}, the
// key being the scientific name, else the common name.
export function speciesPath(key) {
  return "#/species/" + encodeURIComponent(key);
}

// speciesHref is where a species name leads, the same for every list,
// chart and card: its species page; when the preset hides that page, "All
// detections" filtered to the species (within range = { from, to } in unix
// seconds, if given); when it hides that too, nowhere (null: the name is no
// link). sp carries scientificName and/or commonName.
export function speciesHref(sp, range) {
  const key = sp.scientificName || sp.commonName;
  if (!key) return null;
  if (routeVisible("species")) return speciesPath(key);
  if (!routeVisible("detections")) return null;
  const q = new URLSearchParams({ species: key, name: sp.commonName || key });
  if (range) {
    q.set("from", String(range.from));
    q.set("to", String(range.to));
  }
  return "#/detections?" + q.toString();
}

function navItem(route, active, onNavigate) {
  return h("a", {
    class: "nav-item" + (route.id === active ? " active" : ""),
    href: "#/" + route.id,
    "aria-current": route.id === active ? "page" : null,
    onClick: onNavigate ? () => onNavigate(route.id) : null,
  }, [
    h("svg", { class: "nav-icon", viewBox: "0 0 24 24", "aria-hidden": "true", html: route.icon }),
    h("span", { class: "nav-label", text: t(route.labelKey) }),
  ]);
}

export function renderNav(routes, sidebar, bottomNav, active, onNavigate) {
  clear(sidebar);
  sidebar.appendChild(h("div", { class: "nav-section-title", text: t("nav.title") }));
  for (const route of routes) sidebar.appendChild(navItem(route, active, onNavigate));

  clear(bottomNav);
  for (const route of routes) bottomNav.appendChild(navItem(route, active, onNavigate));
}

// renderShortcut fills the icon link in the app bar for presets that hide
// the settings from the menu (the projector preset, F-45): a gear to the
// settings and, on the settings page of a preset without a menu, the way
// back to its only page. Without it the settings were reachable only by
// typing their address. It finds the page, it does not open it: the
// settings stay behind their password (F-41).
export function renderShortcut(host, routes, active) {
  clear(host);
  host.hidden = true;
  if (routes.some((r) => r.id === "settings")) return;
  let target = ROUTE_DEFS.find((r) => r.id === "settings");
  if (active === "settings") {
    if (routes.length !== 1) return; // the menu leads back
    target = routes[0];
  }
  const label = t(target.labelKey);
  host.appendChild(h("a", { href: "#/" + target.id, title: label, "aria-label": label }, [
    h("svg", { class: "nav-icon", viewBox: "0 0 24 24", "aria-hidden": "true", html: target.icon }),
  ]));
  host.hidden = false;
}
