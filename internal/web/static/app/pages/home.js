// home.js — the station's overview: is the station listening (with a one-tap
// start when it is paused), a hint when stored detections fall outside the
// animal-group filter, and below that the widgets of the layout (F-68:
// home-layout.js says which, home-widgets.js draws them and shares their data
// and the live detections, F-33). The status is not a widget: it stays on
// top. "Customize" swaps the widgets for the editor (F-69, home-edit.js);
// what a device changes stays in its browser. The projector preset
// ("display") always shows its standard layout and has no editor. Fully
// i18n-driven (F-30).

import { h, clear, appendChildren, fmtNumber } from "../dom.js";
import { api } from "../api.js";
import { t, tf, errorText } from "../i18n.js";
import { withLogin, can, AREAS } from "../auth.js";
import { flag, FLAGS, presetName } from "../preset.js";
import { pageHeader, emptyState } from "../widgets.js";
import { buildRoutes } from "../nav.js";
import { defaultLayout, loadLayout, saveLayout, resetLayout } from "../home-layout.js";
import { createHomeContext, mountWidgets, usableWidgets } from "../home-widgets.js";
import { openEditor } from "../home-edit.js";

const STATUS_POLL_MS = 10000;

export async function render(container) {
  const header = pageHeader(t("home.title"), t("home.subtitle"));
  header.classList.add("home-header");

  const statusHost = h("div", { class: "home-status", "aria-live": "polite" });
  const cleanupHost = h("div", { class: "home-status" });
  const noticeHost = h("div", { class: "home-status", role: "status" });
  const grid = h("div", { class: "home-grid" });
  const editHost = h("div", { hidden: true });
  appendChildren(container, [header, statusHost, cleanupHost, noticeHost, grid, editHost]);

  let state = null;
  try {
    state = await api.state();
  } catch (_) {}

  async function loadStatus() {
    try {
      const [status, health] = await Promise.all([api.birdnetStatus(true), api.birdnetHealth(true)]);
      renderStatus(statusHost, status, health, state, loadStatus);
    } catch (_) {
      clear(statusHost);
    }
  }

  // Detections the animal-group filter now excludes (e.g. sirens stored
  // before the filter existed) are pointed out once, with a way to clean up.
  async function loadCleanupHint() {
    if (!flag(FLAGS.allowInputs) || !can(AREAS.detectionDelete)) return;
    try {
      const data = await api.excludedDetections();
      if (data.total > 0) {
        cleanupHost.appendChild(h("div", { class: "home-banner info" }, [
          h("p", { text: tf("home.status.excluded", { n: fmtNumber(data.total) }) }),
          h("a", { href: "#/settings?tab=analysis", text: t("home.status.cleanup") }),
        ]));
      }
    } catch (_) {}
  }

  // Nothing is awaited from here on: the router gets the cleanup right away,
  // so leaving the page early still closes the live connection.
  const ctx = createHomeContext(state);
  const preset = presetName();
  const customizable = preset !== "display";
  let unmount = () => {};
  let closeEditor = null;

  function showWidgets() {
    const layout = customizable ? loadLayout(preset) : defaultLayout(preset);
    if (layout.replaced) {
      noticeHost.appendChild(h("div", { class: "home-banner info" }, h("p", { text: t("home.layout_replaced") })));
    }
    if (!layout.widgets.some((w) => w.visible)) {
      grid.appendChild(emptyState(t("home.all_hidden_title"), t("home.all_hidden_hint")));
    }
    unmount = mountWidgets(grid, layout, ctx);
  }

  // The editor takes the place of the widgets; they come back from the
  // stored layout with "Done". The context stays: data loaded once is reused
  // and the live connection is the same.
  const customizeBtn = customizable
    ? h("button", { class: "btn-secondary home-customize", type: "button", text: t("home.customize"), onClick: edit })
    : null;

  function edit() {
    unmount();
    unmount = () => {};
    clear(grid).hidden = true;
    clear(noticeHost);
    customizeBtn.hidden = true;
    editHost.hidden = false;
    const visiblePages = state && state.config && state.config.ui && state.config.ui.visiblePages;
    closeEditor = openEditor(editHost, loadLayout(preset), usableWidgets(), {
      pages: buildRoutes(visiblePages).filter((r) => r.id !== "settings").map((r) => ({ id: r.id, label: t(r.labelKey) })),
      onChange: saveLayout,
      onReset: () => {
        resetLayout();
        return loadLayout(preset);
      },
      onDone: () => {
        closeEditor = null;
        clear(editHost).hidden = true;
        grid.hidden = false;
        customizeBtn.hidden = false;
        showWidgets();
        customizeBtn.focus();
      },
    });
  }

  if (customizeBtn) header.appendChild(customizeBtn);
  showWidgets();
  loadStatus();
  loadCleanupHint();
  const statusTimer = setInterval(loadStatus, STATUS_POLL_MS);

  return () => {
    if (closeEditor) closeEditor();
    unmount();
    ctx.close();
    clearInterval(statusTimer);
  };
}

// renderStatus shows a banner only when something needs attention: paused,
// no microphone, an error, or safe mode. A listening station gets a quiet line.
function renderStatus(host, status, health, state, reload) {
  clear(host);
  const banner = (kind, text, extra) =>
    host.appendChild(h("div", { class: "home-banner " + kind }, [h("p", { text }), extra || null]));

  if (state && state.adapterMode === "safe") {
    banner("info", t("home.status.safe_mode"));
  }
  if (!status.enabled) {
    let action = null;
    if (flag(FLAGS.allowInputs) && can(AREAS.analysis)) {
      action = h("button", {
        class: "btn-primary", type: "button", text: t("home.status.start"),
        onClick: async (e) => {
          const btn = e.currentTarget;
          btn.disabled = true;
          try {
            await withLogin(() => api.startAnalysis());
            await reload();
          } catch (err) {
            btn.disabled = false;
            if (err.status !== 401) alert(errorText(err));
          }
        },
      });
    }
    banner("warn", t("home.status.paused"), action);
    return;
  }
  // Running needs no banner: the header status chip already says so.
  if (health.ready) return;
  const settingsLink = (tab) => h("a", { href: "#/settings?tab=" + tab, text: t("home.status.to_settings") });
  if (state && state.adapterMode === "real" && !health.microphoneReady) {
    banner("error", t("home.status.no_mic"), settingsLink("device"));
  } else if (health.lastError) {
    banner("error", tf("home.status.error", { message: health.lastError }), settingsLink("analysis"));
  } else if (health.hasError) {
    // Visitors without the device check see that, not the text (F-72).
    banner("error", t("home.status.error_hidden"), settingsLink("analysis"));
  } else if (!(state && state.adapterMode === "safe")) {
    banner("info", t("home.status.starting"));
  }
}
