// errors.js — the last script errors of this browser tab (F-84), so a
// tester's report can show what went wrong in the UI. Held in memory only:
// nothing is stored or sent; the report text is copied by hand. The page's
// own address (it carries the device name) is cut out of every entry.

const MAX_ERRORS = 20;
const MAX_TEXT = 300;
const entries = [];

// installErrorLog listens for uncaught errors and rejected promises. Called
// once by app.js before the first render.
export function installErrorLog() {
  window.addEventListener("error", (e) => {
    const where = e.filename ? " (" + e.filename + ":" + (e.lineno || 0) + ")" : "";
    push((e.message || "error") + where);
  });
  window.addEventListener("unhandledrejection", (e) => {
    const r = e.reason;
    push("unhandled: " + (r && r.message ? r.message : String(r)));
  });
}

// recentErrors returns the logged errors, oldest first: { at, text }.
export function recentErrors() {
  return entries.slice();
}

function push(text) {
  entries.push({ at: Date.now(), text: scrub(text) });
  if (entries.length > MAX_ERRORS) entries.shift();
}

// scrub removes the page origin and host name, then shortens the text.
function scrub(text) {
  let s = String(text);
  if (location.origin) s = s.split(location.origin).join("");
  if (location.host) s = s.split(location.host).join("<host>");
  return s.length > MAX_TEXT ? s.slice(0, MAX_TEXT) + "…" : s;
}
