// settings-species.js — "Species lists" in settings → Analysis (F-26). Two lists
// by scientific name: the species list (allow; only stored in the mode
// "allowlist") and the blocked species (never stored; a block wins over the
// species list). Stored detections of affected species are hidden, not
// deleted; deleting them is a separate step with its own area
// (detection_delete). Species are added by search, from the species the
// station heard ("Heard, but not on the list" / "Heard, but not blocked")
// or by importing a BirdNET species list; both lists offer all three and
// export in the same format.
// The panel's frame (search fields, folded sections) is built once, so focus
// and typed text survive a reload of the lists; only the parts that depend on
// the data are drawn again.

import { h, clear, appendChildren, fmtDateTime, fmtNumber } from "../dom.js";
import { api } from "../api.js";
import { t, tf, errorText } from "../i18n.js";
import { withLogin, can, AREAS } from "../auth.js";
import { spinner, errorPanel, choiceDialog, emptyState } from "../widgets.js";

const SEARCH_DELAY_MS = 250;
const SEARCH_MIN_CHARS = 2;
const IMPORT_MAX_BYTES = 64 * 1024;
const IMPORT_PREVIEW_LINES = 10;
const DELETED_NOTE_MS = 5000;
const ERROR_CODES = ["allowlist_empty", "too_many", "unknown_species", "never_stored", "invalid_species", "labels_unavailable", "too_large"];

// speciesError is the text for a failed list request: the list's own codes
// get an explanation, anything else the general error text.
function speciesError(err) {
  return ERROR_CODES.includes(err && err.code) ? t("settings.species.error." + err.code) : errorText(err);
}

// validTime: droppedSince is the zero time without a running detection.
function validTime(value) {
  const d = new Date(value);
  return !isNaN(d.getTime()) && d.getFullYear() > 1970;
}

function speciesNames(sp) {
  const name = sp.commonName || sp.scientificName;
  return h("span", { class: "species-entry-main" }, [
    h("strong", { text: name }),
    name !== sp.scientificName ? h("i", { text: sp.scientificName }) : null,
  ]);
}

function badge(text, cls) {
  return h("span", { class: "species-badge" + (cls ? " " + cls : ""), text });
}

// buildSpeciesLists returns the panel; loading starts right away.
export function buildSpeciesLists() {
  let data = null; // last answer of GET or POST /api/species-lists
  let busy = false;
  let mounted = false;
  let deletedTimer = 0;

  const host = h("div", { class: "species-lists" }, spinner(t("common.loading")));
  const errorLine = h("p", { class: "species-error", role: "alert" });

  function showError(text) {
    errorLine.textContent = text;
  }

  // change runs one edit (behind the login dialog when the device is
  // protected). With payload the answer is the full list payload; otherwise
  // the lists are loaded again. Resolves true on success.
  async function change(fn, payload) {
    if (busy) return false;
    busy = true;
    try {
      const res = await withLogin(fn);
      showError("");
      if (payload) {
        data = res;
        render();
      } else {
        await load();
      }
      return true;
    } catch (err) {
      if (err.status !== 401) showError(speciesError(err));
      if (data) render(); // e.g. puts the mode back
      return false;
    } finally {
      busy = false;
    }
  }

  // --- Mode ----------------------------------------------------------------------
  const modeRadios = {};
  const needsEntries = h("p", { class: "field-hint", text: t("settings.species.mode_allowlist_needs_entries") });
  const modeOption = (id, label, hint, extra) => {
    modeRadios[id] = h("input", { type: "radio", name: "species-mode", value: id, onChange: () => pickMode(id) });
    return h("label", { class: "preset-option" }, [
      modeRadios[id],
      h("div", { class: "preset-text" }, [
        h("strong", { text: label }),
        h("div", { class: "field-hint", text: hint }),
        extra,
      ]),
    ]);
  };
  const modeSet = h("fieldset", { class: "species-mode" }, [
    h("legend", { text: t("settings.species.mode_legend") }),
    h("div", { class: "preset-list" }, [
      modeOption("all", t("settings.species.mode_all"), t("settings.species.mode_all_hint")),
      modeOption("allowlist", t("settings.species.mode_allowlist"), t("settings.species.mode_allowlist_hint"), needsEntries),
    ]),
  ]);

  function syncMode() {
    const empty = data.allow.length === 0;
    modeRadios.all.checked = data.mode !== "allowlist";
    modeRadios.allowlist.checked = data.mode === "allowlist";
    // An empty species list cannot be the only list (allowlist_empty).
    modeRadios.allowlist.disabled = empty && data.mode !== "allowlist";
    needsEntries.hidden = !empty;
  }

  async function pickMode(mode) {
    if (!data || mode === data.mode) return;
    if (mode === "allowlist") {
      const choice = await choiceDialog({
        title: t("settings.species.mode_confirm_title"),
        text: data.allow.length === 1 ? t("settings.species.mode_confirm_text_one")
          : tf("settings.species.mode_confirm_text", { n: fmtNumber(data.allow.length) }),
        choices: [{
          id: "switch",
          label: t("settings.species.mode_confirm_switch"),
          hint: tf("settings.species.mode_confirm_switch_hint", { hidden: fmtNumber(data.wouldHide.detections) }),
        }],
      });
      if (choice !== "switch") {
        syncMode();
        return;
      }
    }
    // Back to "all" needs no question: it only shows more.
    await change(() => api.updateSpeciesLists({ mode }), true);
  }

  // --- Search (one per list) --------------------------------------------------------
  function searchBox(list) {
    const id = "species-search-" + list;
    const input = h("input", {
      type: "search", id, autocomplete: "off", placeholder: t("settings.species.search_placeholder"),
    });
    const status = h("p", { class: "field-hint", "aria-live": "polite" });
    const results = h("ul", { class: "species-results" });
    let seq = 0; // drops answers to an older query
    let timer = 0;

    async function run() {
      const q = input.value.trim();
      const mine = ++seq;
      if (q.length < SEARCH_MIN_CHARS) {
        clear(results);
        status.textContent = t("settings.species.search_min");
        return;
      }
      let res;
      try {
        res = await api.speciesCatalog(q);
      } catch (err) {
        if (mine !== seq) return;
        clear(results);
        if (err.code === "labels_unavailable") unavailable();
        else status.textContent = speciesError(err);
        return;
      }
      if (mine !== seq) return;
      const found = res.species || [];
      status.textContent = found.length ? tf("settings.species.search_count", { n: fmtNumber(found.length) }) : t("settings.species.search_none");
      clear(results).append(...found.map((sp) => resultRow(sp)));
    }

    function resultRow(sp) {
      const name = sp.commonName || sp.scientificName;
      const listed = list === "allow" ? sp.allowed : sp.blocked;
      let action;
      if (listed) {
        action = list === "allow" ? badge(t("settings.species.on_list")) : badge(t("settings.species.badge_blocked"), "danger");
      } else {
        action = h("button", {
          class: "btn-secondary", type: "button",
          text: list === "allow" ? t("settings.species.add") : t("settings.species.block"),
          "aria-label": list === "allow" ? tf("settings.species.add_label", { name }) : tf("settings.species.block_label", { name }),
          onClick: async () => {
            if (await change(() => api.addSpeciesListEntry(list, sp.scientificName, "manual"))) {
              input.value = "";
              run();
            }
            input.focus();
          },
        });
      }
      // In the species list search a blocked species says so first: the
      // block wins over the list.
      const blocked = list === "allow" && sp.blocked ? badge(t("settings.species.badge_blocked"), "danger") : null;
      return h("li", { class: "species-entry" }, [speciesNames(sp), blocked, action]);
    }

    function unavailable() {
      input.disabled = true;
      clear(results);
      status.textContent = t("settings.species.search_unavailable");
    }

    input.addEventListener("input", () => {
      clearTimeout(timer);
      timer = setTimeout(run, SEARCH_DELAY_MS);
    });
    status.textContent = t("settings.species.search_min");

    return {
      input,
      element: h("div", { class: "species-search" }, [
        h("label", { for: id, text: t("settings.species.search_label") }),
        input, status, results,
      ]),
      // refresh asks again after the lists changed (on list / blocked marks).
      refresh() {
        if (data && !data.labelsAvailable) unavailable();
        else if (input.value.trim().length >= SEARCH_MIN_CHARS) run();
      },
    };
  }

  // --- Species list (allow) -------------------------------------------------------
  const allowSearch = searchBox("allow");
  const allowCount = h("span", { class: "field-hint" });
  const allowNote = h("p", { class: "species-note", text: t("settings.species.allow_inactive") });
  const allowEntries = h("div", {});
  const allowExport = h("a", {
    class: "btn-ghost", href: api.speciesListExportURL("allow"), download: true, text: t("settings.species.export"),
  });
  const allowCandidates = buildCandidates("allow");
  const allowImport = buildImport("allow");
  const allowSection = h("section", { class: "species-section" }, [
    h("div", { class: "species-section-head" }, [h("h3", { text: t("settings.species.allow_title") }), allowCount]),
    allowNote,
    allowSearch.element,
    allowEntries,
    allowCandidates.element,
    allowImport.element,
    allowExport,
  ]);

  function renderAllow() {
    const allow = data.allow;
    allowCount.textContent = tf("settings.species.allow_count", { n: fmtNumber(allow.length), max: fmtNumber(data.maxEntries) });
    allowNote.hidden = !(data.mode !== "allowlist" && allow.length > 0);
    allowExport.hidden = allow.length === 0;
    clear(allowEntries);
    if (!allow.length) {
      allowEntries.appendChild(emptyState(t("settings.species.allow_empty"), null));
      return;
    }
    // The species list must not run empty while it is the only list.
    const lastLocked = data.mode === "allowlist" && allow.length === 1;
    allowEntries.appendChild(h("ul", { class: "species-entries" }, allow.map((e) => {
      const name = e.commonName || e.scientificName;
      return h("li", { class: "species-entry" }, [
        speciesNames(e),
        h("span", { class: "species-entry-meta" }, [
          e.blocked ? badge(t("settings.species.badge_blocked"), "danger") : null,
          e.groupOff ? badge(t("settings.species.badge_group_off"), "warn") : null,
          e.expected === false ? badge(t("settings.species.badge_not_expected"), "warn") : null,
          e.unknown ? badge(t("settings.species.badge_unknown"), "warn") : null,
          h("span", {
            text: tf("settings.species.entry_meta", { date: fmtDateTime(e.addedAt), source: t("settings.species.source." + e.source) }) +
              " · " + tf("settings.species.entry_stored", { n: fmtNumber(e.stored) }),
          }),
        ]),
        h("button", {
          class: "btn-ghost", type: "button", disabled: lastLocked,
          text: t("settings.species.remove"),
          "aria-label": tf("settings.species.remove_label", { name }),
          onClick: async () => {
            await change(() => api.removeSpeciesListEntry("allow", e.scientificName));
            allowSearch.input.focus();
          },
        }),
        lastLocked ? h("p", { class: "species-note", text: t("settings.species.remove_last") }) : null,
      ]);
    })));
  }

  // buildCandidates: species the station heard that are not on the list
  // ("allow": on neither list, "block": not blocked). render() draws them
  // from the current data.
  function buildCandidates(list) {
    const isAllow = list === "allow";
    const details = h("details", { class: "species-candidates" });

    function render() {
      const items = (isAllow ? data.candidates : data.blockCandidates) || [];
      const boxes = [];
      const addBtn = h("button", {
        class: "btn-primary", type: "button", disabled: true,
        text: isAllow ? t("settings.species.candidates_add") : t("settings.species.block_candidates_add"),
        onClick: () => {
          const names = boxes.filter((b) => b.checked).map((b) => b.value);
          if (!names.length) return;
          // Blocking needs no question: it hides, deletes nothing and can be
          // undone (the hint says so).
          change(() => api.updateSpeciesLists(isAllow ? { allow: names, merge: true } : { block: names, merge: true }), true);
        },
      });
      const sync = () => { addBtn.disabled = !boxes.some((b) => b.checked); };
      clear(details).append(
        h("summary", {
          text: isAllow ? tf("settings.species.candidates_title", { n: fmtNumber(items.length) })
            : tf("settings.species.block_candidates_title", { n: fmtNumber(items.length) }),
        }),
        h("p", { class: "field-hint", text: isAllow ? t("settings.species.candidates_hint") : t("settings.species.block_candidates_hint") }),
      );
      if (!items.length) {
        details.appendChild(h("p", { class: "species-note", text: t("settings.species.candidates_empty") }));
        return;
      }
      const meta = (c) => {
        const values = { stored: fmtNumber(c.stored), dropped: fmtNumber(c.dropped), when: fmtDateTime(c.lastHeard) };
        // In the mode "all" nothing is dropped as not allowed; a 0 is noise.
        return c.dropped > 0 ? tf("settings.species.candidate_meta", values) : tf("settings.species.candidate_meta_stored", values);
      };
      details.append(
        h("ul", { class: "species-entries" }, items.map((c) => {
          const box = h("input", { type: "checkbox", value: c.scientificName, onChange: sync });
          boxes.push(box);
          return h("li", {}, h("label", { class: "species-entry" }, [
            box,
            speciesNames(c),
            h("span", { class: "species-entry-meta" }, [
              c.allowed ? badge(t("settings.species.badge_allowed")) : null,
              h("span", { text: meta(c) }),
            ]),
          ]));
        })),
        // No "select all" for blocking: blocking everything heard is a trap,
        // and blocks can only be lifted one by one.
        h("div", { class: "form-actions" }, [
          isAllow ? h("button", {
            class: "btn-ghost", type: "button", text: t("settings.species.candidates_all"),
            onClick: () => {
              const all = boxes.every((b) => b.checked);
              for (const b of boxes) b.checked = !all;
              sync();
            },
          }) : null,
          addBtn,
        ]),
      );
    }

    return { element: details, render };
  }

  // buildImport: paste or load a list, check it on the server, then add it
  // to the list ("allow" or "block") or replace the list with it.
  function buildImport(list) {
    const isAllow = list === "allow";
    const textId = "species-import-text-" + list;
    const fileId = "species-import-file-" + list;
    const details = h("details", { class: "species-import" });
    const text = h("textarea", { id: textId, rows: 6 });
    const file = h("input", { type: "file", id: fileId, accept: ".txt,.csv,text/plain" });
    const preview = h("div", { class: "species-import-preview", "aria-live": "polite" });

    function reset() {
      text.value = "";
      file.value = "";
      clear(preview);
      details.open = false;
    }

    file.addEventListener("change", () => {
      const f = file.files && file.files[0];
      if (!f) return;
      if (f.size > IMPORT_MAX_BYTES) {
        file.value = "";
        showError(t("settings.species.import_too_large"));
        return;
      }
      const reader = new FileReader();
      reader.onload = () => {
        text.value = String(reader.result || "");
        showError("");
      };
      reader.readAsText(f, "UTF-8");
    });

    async function check() {
      clear(preview);
      if (!text.value.trim()) return;
      let res;
      try {
        res = await withLogin(() => api.resolveSpeciesText(text.value));
      } catch (err) {
        if (err.status !== 401) showError(speciesError(err));
        return;
      }
      showError("");
      showPreview(res);
    }

    function showPreview(res) {
      const found = res.species || [];
      const unknown = res.unknown || [];
      const ignored = res.ignored || [];
      const names = found.map((sp) => sp.scientificName);
      // The import adds to the list; say how many are not on it yet.
      const fresh = found.filter((sp) => !(isAllow ? sp.allowed : sp.blocked)).length;
      const send = (merge) => {
        const body = { source: "import" };
        body[list] = names;
        if (merge) body.merge = true;
        return api.updateSpeciesLists(body);
      };
      const lines = (items, fmt) => items.slice(0, IMPORT_PREVIEW_LINES).map(fmt).join(", ") +
        (items.length > IMPORT_PREVIEW_LINES ? ", …" : "");
      const merge = h("button", {
        class: "btn-primary", type: "button", disabled: !names.length,
        text: isAllow ? t("settings.species.import_merge") : t("settings.species.import_merge_block"),
        onClick: async () => {
          if (await change(() => send(true), true)) reset();
        },
      });
      const replace = h("button", {
        class: "btn-secondary", type: "button", disabled: !names.length, text: t("settings.species.import_replace"),
        onClick: async () => {
          const keep = new Set(names);
          const removed = data[list].filter((e) => !keep.has(e.scientificName)).length;
          if (removed > 0) {
            const counts = { n: fmtNumber(names.length), removed: fmtNumber(removed) };
            const kept = isAllow
              ? (names.length === 1 ? t("settings.species.import_replace_confirm_text_one") : tf("settings.species.import_replace_confirm_text", counts))
              : (names.length === 1 ? t("settings.species.import_replace_block_confirm_text_one") : tf("settings.species.import_replace_block_confirm_text", counts));
            const dropped = isAllow
              ? (removed === 1 ? t("settings.species.import_replace_confirm_removed_one") : tf("settings.species.import_replace_confirm_removed", counts))
              : (removed === 1 ? t("settings.species.import_replace_block_confirm_removed_one") : tf("settings.species.import_replace_block_confirm_removed", counts));
            const choice = await choiceDialog({
              title: isAllow ? t("settings.species.import_replace_confirm_title") : t("settings.species.import_replace_block_confirm_title"),
              text: kept + " " + dropped,
              choices: [{
                id: "replace",
                label: t("settings.species.import_replace_confirm_ok"),
                hint: isAllow ? t("settings.species.import_replace_confirm_hint") : t("settings.species.import_replace_block_confirm_hint"),
              }],
            });
            if (choice !== "replace") return;
          }
          if (await change(() => send(false), true)) reset();
        },
      });
      // appendChildren skips the parts that do not apply (null); the native
      // append() would print them as "null".
      appendChildren(clear(preview), [
        h("p", {
          text: found.length === 1 ? t("settings.species.import_result_one") : tf("settings.species.import_result", { n: fmtNumber(found.length) }),
        }),
        found.length ? h("p", {
          text: isAllow
            ? (fresh ? tf("settings.species.import_new", { n: fmtNumber(fresh) }) : t("settings.species.import_new_none"))
            : (fresh ? tf("settings.species.import_new_block", { n: fmtNumber(fresh) }) : t("settings.species.import_new_block_none")),
        }) : null,
        unknown.length ? h("p", {
          class: "field-hint",
          text: tf("settings.species.import_unknown", { n: fmtNumber(unknown.length), lines: lines(unknown, (u) => u.input) }),
        }) : null,
        ignored.length ? h("p", {
          class: "field-hint",
          text: tf("settings.species.import_ignored", {
            n: fmtNumber(ignored.length),
            lines: lines(ignored, (i) => `${i.input} (${t("settings.species.import_reason." + i.reason)})`),
          }),
        }) : null,
        res.labelsAvailable === false ? h("p", { class: "species-note", text: t("settings.species.import_unchecked") }) : null,
        h("div", { class: "form-actions" }, [merge, replace]),
      ]);
    }

    details.append(
      h("summary", { text: t("settings.species.import_title") }),
      h("div", { class: "field" }, [h("label", { for: textId, text: t("settings.species.import_label") }), text]),
      h("div", { class: "field" }, [h("label", { for: fileId, text: t("settings.species.import_file") }), file]),
      h("div", { class: "form-actions" }, [
        h("button", { class: "btn-secondary", type: "button", text: t("settings.species.import_check"), onClick: check }),
      ]),
      preview,
    );
    return { element: details };
  }

  // --- Blocked species ------------------------------------------------------------
  const blockSearch = searchBox("block");
  const blockCount = h("span", { class: "field-hint" });
  const blockEntries = h("div", {});
  const blockExport = h("a", {
    class: "btn-ghost", href: api.speciesListExportURL("block"), download: true, text: t("settings.species.export"),
  });
  const blockCandidates = buildCandidates("block");
  const blockImport = buildImport("block");
  const blockSection = h("section", { class: "species-section" }, [
    h("div", { class: "species-section-head" }, [h("h3", { text: t("settings.species.block_title") }), blockCount]),
    h("p", { class: "field-hint", text: t("settings.species.block_hint") }),
    blockSearch.element,
    blockEntries,
    blockCandidates.element,
    blockImport.element,
    blockExport,
  ]);

  function renderBlock() {
    const block = data.block;
    blockCount.textContent = tf("settings.species.allow_count", { n: fmtNumber(block.length), max: fmtNumber(data.maxEntries) });
    blockExport.hidden = block.length === 0;
    clear(blockEntries);
    if (!block.length) {
      blockEntries.appendChild(emptyState(t("settings.species.block_empty"), null));
      return;
    }
    blockEntries.appendChild(h("ul", { class: "species-entries" }, block.map((e) => {
      const name = e.commonName || e.scientificName;
      return h("li", { class: "species-entry" }, [
        speciesNames(e),
        h("span", { class: "species-entry-meta" }, [
          e.groupOff ? badge(t("settings.species.badge_group_off"), "warn") : null,
          e.unknown ? badge(t("settings.species.badge_unknown"), "warn") : null,
          h("span", {
            text: [
              tf("settings.species.entry_meta", { date: fmtDateTime(e.addedAt), source: t("settings.species.source." + e.source) }),
              tf("settings.species.entry_dropped", { n: fmtNumber(e.dropped) }),
              tf("settings.species.entry_hidden", { n: fmtNumber(e.stored) }),
            ].join(" · "),
          }),
        ]),
        h("button", {
          class: "btn-ghost", type: "button",
          text: t("settings.species.unblock"),
          "aria-label": tf("settings.species.unblock_label", { name }),
          onClick: async () => {
            await change(() => api.removeSpeciesListEntry("block", e.scientificName));
            blockSearch.input.focus();
          },
        }),
      ]);
    })));
  }

  // --- Hidden detections and footer -------------------------------------------------
  const hiddenBox = h("div", { class: "species-hidden" });
  const hiddenStatus = h("p", { class: "form-msg ok", role: "status" });
  const footer = h("p", { class: "species-note" });

  function renderHidden() {
    const hidden = data.hidden || { detections: 0, species: 0 };
    clear(hiddenBox);
    hiddenBox.hidden = !(hidden.detections > 0);
    if (hiddenBox.hidden) return;
    const counts = { detections: fmtNumber(hidden.detections), species: fmtNumber(hidden.species) };
    hiddenBox.appendChild(h("p", {
      text: hidden.detections === 1 ? t("settings.species.hidden_text_one")
        : hidden.species === 1 ? tf("settings.species.hidden_text_species_one", counts)
          : tf("settings.species.hidden_text", counts),
    }));
    // Deleting is its own area (F-72): the analysis area alone only hides.
    if (!can(AREAS.detectionDelete)) return;
    hiddenBox.appendChild(h("button", {
      class: "btn-ghost danger-ghost", type: "button", text: t("settings.species.hidden_delete"),
      onClick: async () => {
        const choice = await choiceDialog({
          title: t("settings.species.hidden_delete_title"),
          text: tf("settings.species.hidden_delete_text", { n: fmtNumber(hidden.detections) }),
          choices: [{
            id: "delete", danger: true,
            label: t("settings.species.hidden_delete_ok"),
            hint: t("settings.species.hidden_delete_hint"),
          }],
        });
        if (choice !== "delete") return;
        let deleted = 0;
        const ok = await change(async () => {
          const res = await api.deleteSpeciesListHidden();
          deleted = (res && res.deleted) || 0;
          return res;
        });
        if (!ok) return;
        hiddenStatus.textContent = tf("settings.species.hidden_deleted", { n: fmtNumber(deleted) });
        clearTimeout(deletedTimer);
        deletedTimer = setTimeout(() => { hiddenStatus.textContent = ""; }, DELETED_NOTE_MS);
      },
    }));
  }

  function render() {
    if (!mounted) {
      clear(host).append(errorLine, modeSet, allowSection, blockSection, hiddenBox, hiddenStatus, footer);
      mounted = true;
    }
    data.allow = data.allow || [];
    data.block = data.block || [];
    syncMode();
    renderAllow();
    allowCandidates.render();
    renderBlock();
    blockCandidates.render();
    renderHidden();
    allowSearch.refresh();
    blockSearch.refresh();
    // Without a running detection there is no start time to count from.
    footer.hidden = !validTime(data.droppedSince);
    footer.textContent = footer.hidden ? "" : tf("settings.species.since", { date: fmtDateTime(data.droppedSince) });
  }

  async function load() {
    try {
      data = await api.speciesLists();
    } catch (err) {
      if (mounted) showError(speciesError(err));
      else clear(host).appendChild(errorPanel(err, load));
      return;
    }
    render();
  }

  load();
  return host;
}
