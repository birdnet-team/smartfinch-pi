// home-edit.js — the edit mode of the overview (F-69): one compact row per
// widget with a drag handle, its title, its options, ↑ / ↓ and an on/off
// switch; a switched-off widget keeps its row and place, dimmed. One list in
// page order (F-81): every row says whether its widget is compact (side by
// side) or wide (whole width), and visible compact widgets that will share a
// line on the page are marked together. The editor keeps nothing itself:
// every change goes to onChange(layout) at once, and the caller stores it.
//
// Keyboard and screen readers use ↑ / ↓: the focus stays on the button and a
// live region says the new position. The handle is for mouse and finger only
// (aria-hidden, not focusable) and the only part of a row that does not
// scroll the page (touch-action: none in home.css).

import { h, clear } from "./dom.js";
import { t, tf } from "./i18n.js";
import { panel } from "./widgets.js";

// While dragging, a pointer closer than this to the top or bottom edge
// scrolls the page, faster the closer it gets.
const EDGE_PX = 60;
const SCROLL_MAX_PX = 16; // per frame

const isCompact = (def) => def.size === "compact";

const GRIP_ICON = '<circle cx="9" cy="6" r="1.7"/><circle cx="15" cy="6" r="1.7"/><circle cx="9" cy="12" r="1.7"/>'
  + '<circle cx="15" cy="12" r="1.7"/><circle cx="9" cy="18" r="1.7"/><circle cx="15" cy="18" r="1.7"/>';

// The sticky app bar and, on small screens, the fixed bottom bar cover the
// edges of the window: the page scrolls before the pointer goes under them.
function visibleEdges() {
  const bar = document.querySelector(".app-bar");
  const nav = document.querySelector(".bottom-nav");
  const navBox = nav ? nav.getBoundingClientRect() : null;
  return {
    top: bar ? Math.max(0, bar.getBoundingClientRect().bottom) : 0,
    bottom: navBox && navBox.height > 0 ? navBox.top : window.innerHeight,
  };
}

// openEditor puts the editor for layout into host. registry: the widgets
// that get a row; layout entries without one (off in this preset) keep their
// place. opts:
//   pages      [{ id, label }] to choose the start page from (fewer than
//              two: no choice)
//   onChange   (layout) after every change; false means "could not be
//              stored" and shows a warning
//   onReset    () → the standard layout, after the caller forgot its own
//   onDone     () after "Done"; the caller removes the editor
// Returns a function that ends a drag in progress; call it before removing
// the editor.
export function openEditor(host, layout, registry, opts = {}) {
  const { pages = [], onChange, onReset, onDone } = opts;
  const defs = new Map(registry.map((def) => [def.id, def]));
  const copy = (from) => ({ ...from, widgets: from.widgets.map((w) => ({ ...w, options: { ...w.options } })) });
  let model = copy(layout);
  let drag = null; // { row, pointerId, y, frame, edges, order }

  const list = h("ol", { class: "home-edit-list", "aria-label": t("home.edit.list_label") });
  const allRows = () => [...list.children];
  const warning = h("p", { class: "field-warn home-edit-warning", role: "alert", hidden: true });
  const live = h("p", { class: "home-edit-live", "aria-live": "polite" });
  const startSelect = pages.length > 1
    ? h("select", { id: "homeStart", onChange: (e) => { model.start = e.target.value; commit(); } },
      pages.map((page) => h("option", { value: page.id, text: page.label })))
    : null;

  const entry = (id) => model.widgets.find((w) => w.id === id);
  const order = () => allRows().map((row) => row.dataset.widget).join(" ");

  // Twice the same text in a row is announced only if the region changes
  // in between.
  function announce(text) {
    live.textContent = "";
    setTimeout(() => { live.textContent = text; }, 50);
  }

  function announcePosition(row) {
    const def = defs.get(row.dataset.widget);
    const rows = allRows();
    announce(tf("home.edit.moved", { title: def.title(), pos: rows.indexOf(row) + 1, total: rows.length }));
  }

  // markRows runs after every change of order or visibility. The first row
  // cannot go up, the last not down; aria-disabled instead of disabled: a
  // disabled button would drop the focus the moment a row arrives at the top
  // or bottom. Visible compact widgets that follow each other share a line
  // on the page (switched-off rows in between do not count, the page leaves
  // them out): from the first to the last of them every row gets "is-paired".
  function markRows() {
    const rows = allRows();
    let first = -1; // index of the first visible compact row of the run
    let last = -1;
    let count = 0;
    const closeRun = () => {
      if (count > 1) rows.slice(first, last + 1).forEach((row) => row.classList.add("is-paired"));
      first = last = -1;
      count = 0;
    };
    rows.forEach((row, i) => {
      row.querySelector('[data-move="up"]').setAttribute("aria-disabled", String(i === 0));
      row.querySelector('[data-move="down"]').setAttribute("aria-disabled", String(i === rows.length - 1));
      row.classList.remove("is-paired");
      if (!entry(row.dataset.widget).visible) return;
      if (!isCompact(defs.get(row.dataset.widget))) {
        closeRun();
        return;
      }
      if (first < 0) first = i;
      last = i;
      count++;
    });
    closeRun();
  }

  // commit reads the order from the page and hands the layout to the caller.
  // Entries without a row keep their slot.
  function commit() {
    const ordered = allRows().map((row) => entry(row.dataset.widget));
    let next = 0;
    model.widgets = model.widgets.map((item) => (defs.has(item.id) ? ordered[next++] : item));
    const stored = !onChange || onChange(model) !== false;
    warning.textContent = stored ? "" : t("home.edit.not_saved");
    warning.hidden = stored;
  }

  // --- Rows ------------------------------------------------------------------

  function optionControls(item, def, title) {
    const names = Object.keys(def.options || {});
    if (names.length === 0) return null;
    return h("span", { class: "home-edit-options" }, names.map((name) => {
      const spec = def.options[name];
      const label = spec.label ? spec.label() : name;
      return h("label", { class: "home-edit-option" }, [
        h("span", { text: label }),
        h("select", {
          "aria-label": tf("home.edit.option_of", { title, option: label }),
          onChange: (e) => { item.options[name] = spec.values[e.target.selectedIndex]; commit(); },
        }, spec.values.map((value) => h("option", {
          selected: value === item.options[name], text: spec.text ? spec.text(value) : String(value),
        }))),
      ]);
    }));
  }

  // A switched-off widget keeps its row and its place; the row is dimmed.
  function widgetRow(item, def) {
    const title = def.title();
    const row = h("li", { class: item.visible ? "home-edit-row" : "home-edit-row is-off", dataset: { widget: def.id } });
    row.append(
      h("span", {
        class: "home-edit-handle", "aria-hidden": "true", tabindex: "-1", title: t("home.edit.drag"),
        onPointerdown: (e) => startDrag(e, row),
      }, h("svg", { viewBox: "0 0 24 24", html: GRIP_ICON })),
      h("span", { class: "home-edit-label" }, [
        h("span", { class: "home-edit-title", text: title }),
        h("span", {
          class: "home-edit-size",
          text: isCompact(def) ? t("home.edit.size_compact") : t("home.edit.size_wide"),
        }),
      ]),
    );
    const options = optionControls(item, def, title);
    if (options) row.appendChild(options);
    row.appendChild(h("span", { class: "home-edit-controls" }, [
      h("button", {
        class: "btn-icon", type: "button", text: "↑", dataset: { move: "up" },
        "aria-label": tf("home.edit.move_up", { title }), title: tf("home.edit.move_up", { title }),
        onClick: () => move(row, -1),
      }),
      h("button", {
        class: "btn-icon", type: "button", text: "↓", dataset: { move: "down" },
        "aria-label": tf("home.edit.move_down", { title }), title: tf("home.edit.move_down", { title }),
        onClick: () => move(row, 1),
      }),
      h("label", { class: "check-row home-edit-switch", title: tf("home.edit.visible", { title }) },
        h("input", {
          type: "checkbox", role: "switch", checked: item.visible, "aria-label": tf("home.edit.visible", { title }),
          onChange: (e) => setVisible(item, row, e.target.checked),
        })),
    ]));
    return row;
  }

  function renderRows() {
    clear(list);
    for (const item of model.widgets) {
      const def = defs.get(item.id);
      if (def) list.appendChild(widgetRow(item, def));
    }
    markRows();
    if (startSelect) {
      startSelect.value = pages.some((page) => page.id === model.start) ? model.start : pages[0].id;
    }
  }

  // --- Changes -----------------------------------------------------------------

  // move swaps a row with its neighbour. The neighbour is the one that
  // moves: the row stays in the document, so the pressed button keeps the
  // focus.
  function move(row, delta) {
    const title = defs.get(row.dataset.widget).title();
    const other = delta < 0 ? row.previousElementSibling : row.nextElementSibling;
    if (!other) {
      announce(delta < 0 ? tf("home.edit.at_top", { title }) : tf("home.edit.at_bottom", { title }));
      return;
    }
    if (delta < 0) row.after(other);
    else row.before(other);
    markRows();
    commit();
    row.scrollIntoView({ block: "nearest" });
    announcePosition(row);
  }

  // setVisible switches a widget on or off in place; the row and the focus
  // stay where they are.
  function setVisible(item, row, visible) {
    item.visible = visible;
    row.classList.toggle("is-off", !visible);
    markRows();
    commit();
    const title = defs.get(item.id).title();
    announce(visible ? tf("home.edit.now_shown", { title }) : tf("home.edit.now_hidden", { title }));
  }

  // --- Drag & drop (pointer events, mouse and touch alike) ---------------------

  // placeBefore puts row before target (null: at the end). The rows in
  // between move, not the row itself: a row taken out of the document would
  // lose the pointer capture of its handle.
  function placeBefore(row, target) {
    const rows = [...list.children];
    const from = rows.indexOf(row);
    const to = target ? rows.indexOf(target) : rows.length;
    if (to > from) {
      for (const other of rows.slice(from + 1, to)) list.insertBefore(other, row);
    } else {
      for (const other of rows.slice(to, from).reverse()) list.insertBefore(other, row.nextSibling);
    }
  }

  // place puts the dragged row before the first row whose middle lies below
  // the pointer.
  function place() {
    const { row, y } = drag;
    const target = [...list.children].find((other) => {
      if (other === row) return false;
      const box = other.getBoundingClientRect();
      return y < box.top + box.height / 2;
    }) || null;
    if (target === row.nextElementSibling) return; // it is there already
    placeBefore(row, target);
    markRows();
  }

  function autoScroll() {
    if (!drag) return;
    const { top, bottom } = drag.edges;
    const depth = Math.max(top + EDGE_PX - drag.y, drag.y - (bottom - EDGE_PX));
    if (depth > 0) {
      const step = Math.ceil(Math.min(1, depth / EDGE_PX) * SCROLL_MAX_PX);
      const before = window.scrollY;
      window.scrollBy(0, drag.y < top + EDGE_PX ? -step : step);
      // The rows moved under a pointer that may be resting.
      if (window.scrollY !== before) place();
    }
    drag.frame = requestAnimationFrame(autoScroll);
  }

  function onDragMove(e) {
    if (!drag || e.pointerId !== drag.pointerId) return;
    drag.y = e.clientY;
    place();
  }

  // endDrag: the order on the page is the result, after pointerup and after
  // pointercancel alike. Without an event it ends whatever drag is running.
  function endDrag(e) {
    if (!drag || (e && e.pointerId !== drag.pointerId)) return;
    const { row, frame, order: before } = drag;
    drag = null;
    cancelAnimationFrame(frame);
    window.removeEventListener("pointermove", onDragMove);
    window.removeEventListener("pointerup", endDrag);
    window.removeEventListener("pointercancel", endDrag);
    row.classList.remove("is-dragging");
    document.body.classList.remove("home-dragging");
    if (order() !== before) {
      commit();
      announcePosition(row);
    }
  }

  function startDrag(e, row) {
    if (drag || !e.isPrimary || (e.pointerType === "mouse" && e.button !== 0)) return;
    e.preventDefault(); // no text selection, no focus on the handle
    // The capture keeps the events coming when the pointer leaves the
    // handle; the listeners sit on the window in case a browser refuses it.
    try { e.currentTarget.setPointerCapture(e.pointerId); } catch (_) {}
    drag = { row, pointerId: e.pointerId, y: e.clientY, frame: 0, edges: visibleEdges(), order: order() };
    row.classList.add("is-dragging");
    document.body.classList.add("home-dragging");
    window.addEventListener("pointermove", onDragMove);
    window.addEventListener("pointerup", endDrag);
    window.addEventListener("pointercancel", endDrag);
    drag.frame = requestAnimationFrame(autoScroll);
  }

  // --- Page --------------------------------------------------------------------

  const close = () => endDrag();

  const heading = panel(t("home.edit.title"), [
    warning,
    h("p", { class: "field-hint home-edit-hint", text: t("home.edit.size_hint") }),
    list,
  ], { subtitle: t("home.edit.subtitle") });

  clear(host).append(h("div", { class: "home-edit" }, [
    heading,
    startSelect
      ? panel(t("home.edit.start_title"), h("div", { class: "field" }, [
        h("label", { for: "homeStart", text: t("home.edit.start_label") }),
        startSelect,
        h("span", { class: "field-hint", text: t("home.edit.start_hint") }),
      ]))
      : null,
    h("div", { class: "form-actions home-edit-actions" }, [
      h("button", {
        class: "btn-primary", type: "button", text: t("home.edit.done"),
        onClick: () => { close(); if (onDone) onDone(); },
      }),
      onReset ? h("button", {
        class: "btn-ghost", type: "button", text: t("home.edit.reset"),
        onClick: () => {
          if (!confirm(t("home.edit.reset_confirm"))) return;
          close();
          model = copy(onReset());
          warning.hidden = true;
          renderRows();
          announce(t("home.edit.reset_done"));
        },
      }) : null,
    ]),
    live,
  ]));
  renderRows();

  // Keyboard and screen reader users land at the start of the editor.
  const title = heading.querySelector(".panel-title");
  title.setAttribute("tabindex", "-1");
  title.focus({ preventScroll: true });

  return close;
}
