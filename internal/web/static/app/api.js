// api.js — the single API layer. No UI code reaches fetch() directly; pages and
// components call these typed helpers so the transport stays in one place.
// Auth (F-41): a successful login stores the CSRF token here; every
// state-changing request carries it in the X-CSRF-Token header. The session
// itself travels in an HttpOnly cookie managed by the browser.

let csrfToken = "";
let onUnauthorized = null;

// setUnauthorizedHandler registers a callback fired when a state-changing
// request is rejected with 401 (settings protection active, no session). The
// app uses it to pop the login dialog. Reads of locked areas are not fetched
// at all (pages check auth.js can()), so a 401 on a read stays silent. Auth
// endpoints are excluded so a wrong password inside the dialog does not
// re-trigger the dialog.
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn;
}

// pollOpts marks background polls (status chips, live panels): the server
// does not count them as activity, so an open tab does not keep a session
// alive beyond 30 minutes (F-72).
const pollOpts = (poll) => (poll ? { headers: { "X-Smartfinch-Poll": "1" } } : {});

// A rejected fetch ("Failed to fetch") means no connection at all: the
// service is restarting, or Wi-Fi/the hotspot dropped for a moment (the Pi
// has one radio; a WLAN scan briefly disturbs the hotspot). Reads are retried
// once after a short pause; writes never, they might have arrived. The error
// then carries code "network" so pages can say so instead of "Failed to fetch".
const NETWORK_RETRY_MS = 1500;

async function send(path, opts, method) {
  try {
    return await fetch(path, opts);
  } catch (_) {
    if (method === "GET" || method === "HEAD") {
      await new Promise((resolve) => setTimeout(resolve, NETWORK_RETRY_MS));
      try {
        return await fetch(path, opts);
      } catch (_) {}
    }
    const err = new Error("network unavailable");
    err.status = 0;
    err.code = "network";
    throw err;
  }
}

async function request(path, opts = {}) {
  const method = (opts.method || "GET").toUpperCase();
  if (method !== "GET" && method !== "HEAD" && csrfToken) {
    opts.headers = Object.assign({}, opts.headers, { "X-CSRF-Token": csrfToken });
  }
  const res = await send(path, opts, method);
  if (!res.ok) {
    let message = res.statusText;
    let code = "";
    let retryAfter = 0;
    let reason = "";
    try {
      const body = await res.json();
      if (body && body.error) message = body.error;
      if (body && body.code) code = body.code;
      // Seconds the shared login brake asks to wait (code "login_wait").
      if (body && body.retryAfter) retryAfter = body.retryAfter;
      // Why a species page is empty (code "species_hidden", F-26).
      if (body && body.reason) reason = body.reason;
    } catch (_) {}
    const err = new Error(message);
    err.status = res.status;
    err.code = code;
    err.retryAfter = retryAfter;
    err.reason = reason;
    if (res.status === 401 && onUnauthorized && method !== "GET" && method !== "HEAD" && !path.startsWith("/api/auth/")) {
      try { onUnauthorized(); } catch (_) {}
    }
    throw err;
  }
  if (res.status === 204) return null;
  const ctype = res.headers.get("content-type") || "";
  return ctype.includes("application/json") ? res.json() : res.text();
}

function postJSON(path, body) {
  return request(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

// weatherQuery appends the weather filter (F-48) of the overview endpoints:
// { conditions: ["sunny", …], tempMin, tempMax } in °C. The UTC offset tells
// the server which local day a detection belongs to.
function weatherQuery(filter, utcOffset = -new Date().getTimezoneOffset()) {
  if (!filter) return "";
  let q = "";
  if (filter.conditions && filter.conditions.length) q += `&weather=${encodeURIComponent(filter.conditions.join(","))}`;
  if (filter.tempMin != null) q += `&tempMin=${encodeURIComponent(filter.tempMin)}`;
  if (filter.tempMax != null) q += `&tempMax=${encodeURIComponent(filter.tempMax)}`;
  return q ? q + `&utcOffset=${utcOffset}` : "";
}

// listQuery narrows and orders the detection list (F-58, F-65): { species,
// from, to (unix seconds, [from, to)), minConfidence (0–1), hasAudio, sort
// ("newest" | "oldest" | "confidence") }; every field is optional.
function listQuery(query) {
  if (!query) return "";
  let q = "";
  if (query.species) q += `&species=${encodeURIComponent(query.species)}`;
  if (query.from != null && query.to != null) q += `&from=${query.from}&to=${query.to}`;
  if (query.minConfidence) q += `&minConfidence=${query.minConfidence}`;
  if (query.hasAudio) q += "&hasAudio=1";
  if (query.sort) q += `&sort=${encodeURIComponent(query.sort)}`;
  return q;
}

function rememberCsrf(data) {
  if (data && typeof data.csrfToken === "string") csrfToken = data.csrfToken;
  return data;
}

export const api = {
  // Without a session on a protected device the state is restricted
  // (state.restricted, F-72): no network, address, coordinate or storage
  // values; open areas add their own.
  state: (poll) => request("/api/state", pollOpts(poll)),
  i18n: (lang) => request("/api/i18n" + (lang ? `?lang=${encodeURIComponent(lang)}` : "")),

  // { authRequired, authenticated, protectionLevel, openAreas, customAreas,
  // csrfToken? } (F-41/F-72).
  authStatus: (poll) => request("/api/auth/status", pollOpts(poll)).then(rememberCsrf),
  login: (password) =>
    request("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ password }),
    }).then(rememberCsrf),
  logout: () =>
    request("/api/auth/logout", { method: "POST" }).then((d) => {
      csrfToken = "";
      return d;
    }),

  // Without the device check or the analysis area both answer coarsely
  // ({ enabled } and health without lastError but with hasError, F-72).
  birdnetStatus: (poll) => request("/api/birdnet/status", pollOpts(poll)),
  birdnetHealth: (poll) => request("/api/birdnet/health", pollOpts(poll)),
  birdnetLogs: () => request("/api/birdnet/logs"),
  // Range model's species list for the station and this week (F-32);
  // threshold (0.01–0.99) tries a value without saving it.
  expectedSpecies: (threshold) =>
    request("/api/birdnet/expected-species" + (threshold != null ? `?threshold=${encodeURIComponent(threshold)}` : "")),
  audioStatus: (poll) => request("/api/audio/status", pollOpts(poll)),
  audioLevelTest: () => request("/api/audio/test", { method: "POST" }),

  recentDetections: (limit = 10) => request(`/api/detections/recent?limit=${limit}`),
  // The optional filter is the weather filter (F-48), see weatherQuery; query
  // are the list's own filters and its order, see listQuery.
  detections: (limit, offset, filter, query) =>
    request(`/api/detections?limit=${limit}&offset=${offset}${weatherQuery(filter)}${listQuery(query)}`),
  // Species with count, firstSeen and lastSeen in range = { from, to } (unix
  // s, [from, to)); without a range all time (F-66).
  species: (filter, range) =>
    request("/api/species?" + ((range ? `&from=${range.from}&to=${range.to}` : "") + weatherQuery(filter)).slice(1)),
  // A species page's header (F-66): names, totals, days with a detection
  // (local days), the best recordings; 404 for a species not stored.
  speciesDetail: (key, filter) =>
    request(`/api/species/${encodeURIComponent(key)}?` +
      (weatherQuery(filter) || `&utcOffset=${-new Date().getTimezoneOffset()}`).slice(1)),
  speciesDetections: (key, limit, offset, filter) =>
    request(`/api/species/${encodeURIComponent(key)}/detections?limit=${limit}&offset=${offset}${weatherQuery(filter)}`),
  // utcOffset puts day/week boundaries at the viewer's local midnight;
  // weekStart ("monday"/"sunday") follows the format region (F-49).
  statistics: (period, filter, weekStart = "monday") =>
    request(`/api/statistics?period=${encodeURIComponent(period)}&weekStart=${encodeURIComponent(weekStart)}` +
      (weatherQuery(filter) || `&utcOffset=${-new Date().getTimezoneOffset()}`)),
  // Species activity per local hour in [from, to) (unix s), F-20. utcOffset
  // (minutes east of UTC) defaults to the current one; the heatmap (F-58)
  // passes its day's, so a day across a DST change keeps its hours.
  speciesActivity: (from, to, filter, utcOffset = -new Date().getTimezoneOffset()) =>
    request(`/api/statistics/species-activity?from=${from}&to=${to}` +
      (weatherQuery(filter, utcOffset) || `&utcOffset=${utcOffset}`)),
  // The station's records and streaks (F-78), by the viewer's local days.
  records: () => request(`/api/statistics/records?utcOffset=${-new Date().getTimezoneOffset()}`),
  // Totals in [since, until) (unix s); without until the end is open.
  summary: (since, until) => request(`/api/summary?since=${since}` + (until != null ? `&until=${until}` : "")),

  // Weather days (F-47): dates are local "YYYY-MM-DD", temperatures °C.
  weather: (from, to) =>
    request(`/api/weather?from=${encodeURIComponent(from || "")}&to=${encodeURIComponent(to || "")}`),
  setWeather: (date, condition, temperatureC) =>
    request(`/api/weather/${encodeURIComponent(date)}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ condition, temperatureC }),
    }),
  deleteWeather: (date) => request(`/api/weather/${encodeURIComponent(date)}`, { method: "DELETE" }),

  startAnalysis: () => request("/api/analysis/start", { method: "POST" }),
  stopAnalysis: () => request("/api/analysis/stop", { method: "POST" }),
  restartAnalysis: () => request("/api/analysis/restart", { method: "POST" }),

  saveRuntime: (settings) =>
    request("/api/settings/runtime", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(settings),
    }),
  // Analysis values only (F-72): animal groups, confidence, recording/pause,
  // overlap, repeat cooldown, range filter; omitted fields keep their value.
  // Open without a session when the protection level opens the analysis.
  saveAnalysis: (patch) => postJSON("/api/settings/analysis", patch),
  // { level?, customAreas? } (F-72); answers like authStatus.
  saveProtection: (payload) => postJSON("/api/settings/protection", payload).then(rememberCsrf),
  // extra: { speciesLanguage, formatRegion } (F-31/F-49; "" = follow the
  // UI language); omitted fields keep their value.
  saveLanguage: (language, extra = {}) =>
    request("/api/settings/language", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ language, ...extra }),
    }),
  presets: () => request("/api/presets"),
  savePreset: (preset) =>
    request("/api/settings/preset", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(preset),
    }),
  systemTime: () => request("/api/system/time"),
  setSystemTime: (epochMs) =>
    request("/api/system/time", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ epochMs }),
    }),
  // Reboot/shutdown (F-40): answers 202 with { action, simulated } before the
  // station goes offline; health() tells when it is reachable again.
  reboot: () => postJSON("/api/system/reboot", {}),
  shutdown: () => postJSON("/api/system/shutdown", {}),
  // Identify device (F-74): the green LED blinks; answers { seconds, simulated }.
  identify: () => postJSON("/api/system/identify", {}),
  // Device notices (F-83): { notices: [{ at, level, code, params }] }, newest first.
  systemNotices: (poll) => request("/api/system/notices", pollOpts(poll)),
  // Tester report (F-83): { version, device, analysis }, read on demand.
  systemReport: () => request("/api/system/report"),
  health: () => request("/healthz", { cache: "no-store" }),
  // Update from the UI (F-39): the status is local; checkUpdate contacts the
  // release server; installUpdate answers 202 and updateStatus follows the
  // download, the swap and its outcome (status.last).
  updateStatus: () => request("/api/system/update", { cache: "no-store" }),
  checkUpdate: () => postJSON("/api/system/update/check", {}),
  installUpdate: (version) => postJSON("/api/system/update/install", { version }),
  // Captive portal of the hotspot (F-02): { hotspot, accepted, address };
  // acceptPortal unlocks the normal browser: the phone's checks then report
  // "online".
  portal: () => request("/api/portal", { cache: "no-store" }),
  acceptPortal: () => postJSON("/api/portal/accept", {}),
  // { enabled, newPassword, level?, customAreas? }; answers like authStatus.
  savePassword: (payload) =>
    request("/api/settings/password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }).then(rememberCsrf),

  // Device & network (formerly only reachable through the setup wizard). The
  // endpoints keep their /api/setup/* names; after setup they are protected.
  wifiScan: () => request("/api/wifi/scan"),
  saveDevice: (localName) => postJSON("/api/setup/device", { localName }),
  saveWebName: (webName) => postJSON("/api/setup/web-name", { webName }),
  // Contains the hotspot password (F-55): never cached by the browser.
  hotspotCredentials: () => request("/api/setup/hotspot/credentials", { cache: "no-store" }),
  saveWiFi: ({ ssid, password, hidden }) => postJSON("/api/setup/network", { ssid, password, hidden }),
  saveWiFiOrder: (order, hotspotPriority) =>
    postJSON("/api/setup/network/priorities", {
      order,
      hotspotPriority,
      // A non-zero hotspot priority was confirmed when it was set; re-saving
      // the WLAN order must not silently reset it.
      confirmHotspotPriorityChange: hotspotPriority > 0,
    }),
  saveHotspot: ({ ssid, password, passwordConfirm }) =>
    postJSON("/api/setup/hotspot", { ssid, password, passwordConfirm }),
  resetSetup: () => postJSON("/api/setup/reset", {}),
  completeSetup: (startAnalysis) => postJSON("/api/setup/complete", { startAnalysis: !!startAnalysis }),

  // Stored detections outside the current animal-group filter (cleanup).
  excludedDetections: () => request("/api/detections/excluded"),
  deleteExcludedDetections: () => request("/api/detections/excluded", { method: "DELETE" }),

  // Species lists (F-26): the allow list ("allow") and the blocked species
  // ("block"), both by scientific name. updateSpeciesLists takes { mode,
  // allow, block, merge, source } and answers the full payload like
  // speciesLists; the entry calls answer { mode, allowCount, blockCount,
  // changed }. Deleting the hidden detections needs detection_delete.
  speciesLists: () => request("/api/species-lists"),
  updateSpeciesLists: (body) => postJSON("/api/species-lists", body),
  addSpeciesListEntry: (list, name, source) =>
    request(`/api/species-lists/${list}/${encodeURIComponent(name)}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(source ? { source } : {}),
    }),
  removeSpeciesListEntry: (list, name) =>
    request(`/api/species-lists/${list}/${encodeURIComponent(name)}`, { method: "DELETE" }),
  deleteSpeciesListHidden: () => request("/api/species-lists/hidden", { method: "DELETE" }),
  speciesCatalog: (q, limit = 20) =>
    request("/api/species-lists/catalog?" + new URLSearchParams({ q, limit: String(limit) }).toString()),
  resolveSpeciesText: (text) => postJSON("/api/species-lists/resolve", { text }),
  speciesListExportURL: (list) => "/api/species-lists/export?" + new URLSearchParams({ list }).toString(),

  deleteDetection: (id) => request(`/api/detections/${id}`, { method: "DELETE" }),
  deleteDetectionAudio: (id) => request(`/api/detections/${id}/audio`, { method: "DELETE" }),

  // Media URLs (used as element src; not fetched as JSON).
  // ?v=2: clips are served normalized since 2026-10-23; the browser must not
  // replay a cached copy at the old level.
  audioURL: (id) => `/api/detections/${id}/audio?v=2`,
  // ?v= follows spectrogramCacheSuffix (detections.go) so the browser does not
  // keep showing a cached image of an older rendering style.
  spectrogramURL: (id) => `/api/detections/${id}/spectrogram?v=4`,
};

// subscribeDetections opens the shared SSE stream (/events) and invokes
// onDetection for every live detection event (F-33). Returns a close
// function. The browser's EventSource reconnects automatically after a
// connection loss, so no manual retry logic is needed here.
export function subscribeDetections(onDetection) {
  const source = new EventSource("/events");
  source.addEventListener("detection", (e) => {
    try { onDetection(JSON.parse(e.data)); } catch (_) {}
  });
  return () => source.close();
}
