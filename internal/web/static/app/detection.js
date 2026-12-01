// detection.js — the reusable Detection component used by Home, All Detections,
// and the species page. Returns a self-contained DOM node with lazy audio
// and lazy spectrogram so a list of rows costs almost nothing until the user
// interacts or scrolls a row into view.
//
// Layout (F-81): one compact row per detection — play, species, a small
// spectrogram preview, how sure BirdNET is (three bars and the percentage),
// the time and a button that opens the row. Open, the row shows the
// spectrogram player (the image is the seek bar), the technical details in
// one line and the actions. The active preset can hide the species link
// (research preset) and the actions (projector preset). The species name
// leads to the species page (F-66) through speciesHref().

import { h, fmtDateTime, fmtRelative, fmtTime, fmtDayMonth, fmtNumber, confidenceClass } from "./dom.js";
import { api } from "./api.js";
import { t, tf, currentLanguage, errorText } from "./i18n.js";
import { withLogin, can, AREAS } from "./auth.js";
import { flag, FLAGS } from "./preset.js";
import { speciesHref } from "./nav.js";
import { choiceDialog } from "./widgets.js";

const PLAY_ICON = '<path d="M8 5v14l11-7z"></path>';
const TRASH_ICON = '<path d="M4 7h16M10 11v6M14 11v6M5 7l1 12a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2l1-12M9 7V4h6v3"></path>';
const PAUSE_ICON = '<path d="M7 5h4v14H7zM13 5h4v14h-4z"></path>';
const CHEVRON_ICON = '<path d="M6 9l6 6 6-6"></path>';
// Clips are the 3-s analysis window (birdnet-pipeline.md); the real length
// replaces this once the audio's metadata is in.
const DEFAULT_CLIP_SECONDS = 3;

// One shared IntersectionObserver loads spectrograms only when a row scrolls
// into view, so a long list never asks the Pi to render images it can't see.
const spectroObserver = new IntersectionObserver(
  (entries, obs) => {
    for (const e of entries) {
      if (e.isIntersecting) {
        enqueueSpectrogram(e.target);
        obs.unobserve(e.target);
      }
    }
  },
  { rootMargin: "150px" }
);

// Spectrogram rendering is CPU-heavy on the Pi Zero 2 W. Even though loads are
// already limited to on-screen rows, fast scrolling can reveal several at once;
// cap how many render concurrently so the device is never flooded. Subsequent
// views are served from the server-side cache, and the player of an opened
// row shows the same image from the browser cache.
const MAX_CONCURRENT_SPECTROGRAMS = 2;
let activeSpectrograms = 0;
const spectroQueue = [];

function enqueueSpectrogram(holder) {
  if (holder.dataset.loaded) return;
  holder.dataset.loaded = "1";
  spectroQueue.push(holder);
  pumpSpectrograms();
}

function pumpSpectrograms() {
  while (activeSpectrograms < MAX_CONCURRENT_SPECTROGRAMS && spectroQueue.length) {
    loadSpectrogram(spectroQueue.shift());
  }
}

// The preview is decoration next to the name: without an image it goes away.
function loadSpectrogram(holder) {
  activeSpectrograms++;
  const done = () => { activeSpectrograms--; pumpSpectrograms(); };
  const img = spectrogramImage(holder.dataset.id, "");
  img.addEventListener("load", done);
  img.addEventListener("error", () => {
    holder.remove();
    done();
  });
  holder.replaceChildren(img);
}

function spectrogramImage(id, alt) {
  return h("img", { class: "spectrogram-img", alt, loading: "lazy", src: api.spectrogramURL(id) });
}

function icon(cls, paths) {
  return h("svg", { class: cls, viewBox: "0 0 24 24", "aria-hidden": "true", html: paths });
}

// confidenceWord turns BirdNET's score into words everyone understands; the
// percentage stays visible next to it.
function confidenceWord(confidence) {
  return t("detection.confidence." + confidenceClass(confidence));
}

// confidenceMeter: three bars, as many filled as the level (low, medium,
// high); the word is there for screen readers and in the tooltip.
function confidenceMeter(confidence) {
  const cls = confidenceClass(confidence);
  const level = { low: 1, medium: 2, high: 3 }[cls] || 1;
  const word = confidenceWord(confidence);
  const percent = Math.round(confidence * 100);
  return h("span", {
    class: "detection-confidence level-" + level,
    title: tf("detection.confidence_chip", { word, percent }) + " – " + t("detection.confidence_hint"),
  }, [
    h("span", { class: "confidence-bars", "aria-hidden": "true" }, [h("span"), h("span"), h("span")]),
    h("span", { class: "visually-hidden", text: word }),
    h("span", { class: "confidence-percent", text: percent + " %" }),
  ]);
}

// shortWhen is the time of day for today's detections, else day and time.
function shortWhen(timestamp) {
  const d = new Date(timestamp);
  const now = new Date();
  const today = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
  return today ? fmtTime(timestamp) : fmtDayMonth(timestamp) + " " + fmtTime(timestamp);
}

// speciesInfoURL links to the species article in the UI language. Opening it
// is a user action in the visitor's own browser; the Pi itself sends nothing
// (privacy.md P-1). The species page links it too.
export function speciesInfoURL(scientificName) {
  const lang = currentLanguage() === "en" ? "en" : "de";
  return `https://${lang}.wikipedia.org/wiki/${encodeURIComponent(scientificName.replace(/ /g, "_"))}`;
}

let rowSeq = 0;

// opts: onRemoved (after a delete), onBlocked (after blocking the species,
// F-26; without it onRemoved), location (the station's place for the
// details), live (F-33), speciesLink (false on the species' own page, where
// its name would only link to itself) and open (the row starts opened).
export function createDetectionCard(det, opts = {}) {
  const onRemoved = opts.onRemoved || (() => {});
  // live (F-33): the detection arrived via SSE and has no DB row id yet —
  // media and delete actions would hit /api/detections/0/*, so they are
  // replaced by a "live" note until the list refreshes from the API.
  const isLive = !!opts.live;
  const withAudio = !isLive && !!det.hasAudio;
  const speciesName = det.commonName || det.scientificName || t("detection.unknown");
  const confidence = det.confidence || 0;
  const card = h("article", { class: "detection-card" + (isLive ? " live" : ""), dataset: { id: det.id } });
  const nameHref = opts.speciesLink === false ? null : speciesHref(det);
  const panelId = "detection-panel-" + (++rowSeq);
  let player = null;

  // --- Row ------------------------------------------------------------------
  const playBtn = withAudio
    ? h("button", {
        class: "detection-play", type: "button",
        "aria-label": tf("detection.play_label", { name: speciesName }),
        onClick: () => {
          setOpen(true);
          player.toggle();
        },
      }, icon("detection-play-icon", PLAY_ICON))
    : h("span", { class: "detection-play is-empty", "aria-hidden": "true" });

  const title = h("div", { class: "detection-title" }, [
    h("h3", { class: "detection-name" }, nameHref
      ? h("a", { class: "detection-name-link", href: nameHref, text: speciesName })
      : speciesName),
    h("span", { class: "detection-sub" }, [
      isLive ? h("span", { class: "live-badge", text: t("detection.live") }) : null,
      det.scientificName ? h("span", { class: "detection-latin", text: det.scientificName }) : null,
      // Non-bird animal groups (opt-in in the settings) carry a label so the
      // class never mistakes a frog for a bird.
      det.group && det.group !== "bird" ? h("span", { class: "group-badge", text: t("detection.group." + det.group) }) : null,
    ]),
  ]);

  const preview = withAudio
    ? h("div", { class: "detection-preview spectrogram-holder", dataset: { id: det.id }, "aria-hidden": "true" })
    : null;

  const toggleBtn = h("button", {
    class: "detection-expand", type: "button",
    "aria-expanded": "false", "aria-controls": panelId,
    "aria-label": tf("detection.toggle_details", { name: speciesName }),
    onClick: () => setOpen(!open),
  }, icon("detection-expand-icon", CHEVRON_ICON));

  const row = h("div", { class: "detection-row" }, [
    playBtn,
    title,
    preview,
    confidenceMeter(confidence),
    h("time", { class: "detection-time", datetime: det.timestamp, title: fmtDateTime(det.timestamp), text: shortWhen(det.timestamp) }),
    toggleBtn,
  ]);

  // --- Opened part: player, details, actions --------------------------------
  const media = h("div", { class: "detection-media" });
  if (isLive) {
    media.appendChild(h("p", { class: "detection-noaudio", text: t("detection.live_pending") }));
  } else if (withAudio) {
    player = createPlayer(det, speciesName, (playing) => {
      playBtn.replaceChildren(icon("detection-play-icon", playing ? PAUSE_ICON : PLAY_ICON));
      playBtn.setAttribute("aria-label", tf(playing ? "detection.pause_label" : "detection.play_label", { name: speciesName }));
      card.classList.toggle("is-playing", playing);
    });
    media.appendChild(player.element);
  } else {
    // Say why there is no recording: removed by the storage limit, or never kept.
    media.appendChild(h("p", { class: "detection-noaudio", text: t(det.audioEvicted ? "detection.audio_evicted" : "detection.no_audio") }));
  }

  const panelEl = h("div", { class: "detection-panel", id: panelId, hidden: true }, [
    media,
    buildFooter(det, card, opts, onRemoved, confidence, isLive),
  ]);

  let open = false;
  function setOpen(value) {
    if (value === open) return;
    open = value;
    panelEl.hidden = !open;
    card.classList.toggle("is-open", open);
    toggleBtn.setAttribute("aria-expanded", String(open));
    if (player) {
      if (open) player.show();
      else player.pause();
    }
  }

  card.append(row, panelEl);
  if (preview) spectroObserver.observe(preview);
  if (opts.open) setOpen(true);
  // Deleting the audio rebuilds the row without player and preview.
  card.rebuild = () => card.replaceWith(createDetectionCard(det, { ...opts, open }));
  card.stopPlayback = () => { if (player) player.pause(); };
  return card;
}

// buildFooter is the line of technical details and, when the preset allows,
// the species link and the trash button (behind the settings password, F-41).
function buildFooter(det, card, opts, onRemoved, confidence, isLive) {
  const windowSecs = det.windowSeconds || DEFAULT_CLIP_SECONDS;
  const facts = [
    [t("detection.confidence"), tf("detection.confidence_chip", { word: confidenceWord(confidence), percent: Math.round(confidence * 100) })],
    [t("detection.detail.time"), fmtRelative(det.timestamp) + " · " + fmtDateTime(det.timestamp)],
    [t("detection.detail.window"), tf("detection.detail.window_value", { seconds: fmtNumber(windowSecs, 1), start: fmtTime(det.timestamp) })],
    [t("detection.detail.overlap"), fmtNumber(det.overlapUsed || 0, 1) + " s"],
    det.sourceId ? [t("detection.detail.source"), det.sourceId] : null,
    opts.location ? [t("detection.detail.location"), opts.location] : null,
  ].filter(Boolean);

  const meta = h("dl", { class: "detection-meta" }, facts.map(([label, value]) =>
    h("div", { class: "detection-meta-item" }, [h("dt", { text: label }), h("dd", { text: value })])));

  // Species link: hidden by the research preset, where users look the
  // species up themselves (F-50).
  const actions = h("div", { class: "detection-actions" });
  if (det.scientificName && flag(FLAGS.showSpeciesInfo)) {
    actions.appendChild(h("a", {
      class: "detection-info-link", href: speciesInfoURL(det.scientificName),
      target: "_blank", rel: "noopener noreferrer", text: t("detection.species_info"),
    }));
  }
  // One trash button for everything that takes a detection out of view
  // (F-07, F-26): delete the recording or the detection (detection_delete)
  // or block the species (analysis). It shows when one of them is allowed;
  // the preset must allow inputs and the protection level open the area
  // (F-72), so a public device keeps its recordings.
  const canDelete = can(AREAS.detectionDelete);
  const canBlock = !!det.scientificName && can(AREAS.analysis);
  if (!isLive && flag(FLAGS.allowInputs) && (canDelete || canBlock)) {
    actions.appendChild(deleteOrBlockButton(det, card, { canDelete, canBlock }, opts.onBlocked || onRemoved, onRemoved));
  }
  return h("div", { class: "detection-footer" }, [meta, actions.firstChild ? actions : null]);
}

// removeCard fades the card out, removes it and then calls done.
function removeCard(card, done) {
  card.stopPlayback();
  card.classList.add("removing");
  setTimeout(() => {
    card.remove();
    done();
  }, 150);
}

// showActionError puts a message under the card's actions (no native alert).
function showActionError(btn, message) {
  const actions = btn.closest(".detection-actions");
  if (!actions) return;
  let box = actions.querySelector(".detection-action-error");
  if (!box) {
    box = h("p", { class: "detection-action-error", role: "alert" });
    actions.appendChild(box);
  }
  box.textContent = message;
}

// deleteOrBlockButton is the one trash button of a detection. A dialog asks
// what should happen: delete only the recording, block the species (F-26:
// a wrong detection, e.g. a squeaking door) or delete the detection.
// Choosing there is the confirmation, so there is no second question.
function deleteOrBlockButton(det, card, allowed, onBlocked, onRemoved) {
  const name = det.commonName || det.scientificName || t("detection.unknown");
  const { canDelete, canBlock } = allowed;
  const title = canBlock ? t("detection.action_title") : t("detection.delete_title");
  const label = canDelete && canBlock
    ? tf("detection.action_label", { name })
    : canBlock ? tf("detection.block_label", { name }) : tf("detection.delete_label", { name });
  return h("button", {
    class: "btn-ghost danger-ghost detection-delete",
    type: "button",
    title,
    "aria-label": label,
    "aria-haspopup": "dialog",
    onClick: async (e) => {
      const btn = e.currentTarget;
      const choice = await choiceDialog({
        title,
        text: tf("detection.delete_text", { name, time: fmtDateTime(det.timestamp) }),
        // Least to most destructive; the red choice comes last.
        choices: [
          canDelete && det.hasAudio ? { id: "audio", label: t("detection.delete_audio"), hint: t("detection.delete_audio_hint") } : null,
          canBlock ? { id: "block", label: tf("detection.block", { name }), hint: t("detection.block_hint") } : null,
          canDelete ? { id: "detection", label: t("detection.delete"), hint: t("detection.delete_hint"), danger: true } : null,
        ],
      });
      if (!choice) return;
      btn.disabled = true;
      try {
        // Deleting (F-41) and blocking are protected: sign in via the
        // dialog, then retry.
        if (choice === "audio") {
          await withLogin(() => api.deleteDetectionAudio(det.id));
          det.hasAudio = false;
          card.stopPlayback();
          card.rebuild();
          return;
        }
        if (choice === "block") {
          await withLogin(() => api.addSpeciesListEntry("block", det.scientificName, "detection"));
          removeCard(card, () => onBlocked(det));
          return;
        }
        await withLogin(() => api.deleteDetection(det.id));
        removeCard(card, () => onRemoved(det));
      } catch (err) {
        btn.disabled = false;
        if (err.status !== 401) showActionError(btn, errorText(err));
      }
    },
  }, icon("detection-delete-icon", TRASH_ICON));
}

// --- Spectrogram player (F-81) ------------------------------------------------
// The spectrogram is the seek bar: a playhead runs over the image, a click or
// drag on it jumps there. The control on the image is a real range input
// (transparent, covering the image), so keyboards step through the clip in
// tenths of a second and screen readers hear "1,2 s von 3,0 s". The <audio>
// element is created on the first play and is the only source of time; only
// one clip plays at a time on the page.

let current = null; // the player whose audio runs

function createPlayer(det, speciesName, onState) {
  let audio = null;
  let duration = det.windowSeconds || DEFAULT_CLIP_SECONDS;
  let pending = 0; // position (0..1) chosen before the audio existed
  let frame = 0;
  let imageShown = false;

  const toggleBtn = h("button", {
    class: "player-toggle", type: "button",
    "aria-label": tf("detection.play_label", { name: speciesName }),
    onClick: () => self.toggle(),
  }, icon("player-icon", PLAY_ICON));
  const clock = h("span", { class: "player-clock" });
  const played = h("div", { class: "player-played", "aria-hidden": "true" });
  const head = h("div", { class: "player-head", "aria-hidden": "true" });
  const seek = h("input", {
    class: "player-seek", type: "range", min: "0", max: String(steps()), step: "1", value: "0",
    "aria-label": t("detection.player.position"),
  });
  const image = h("div", { class: "player-image" });
  const scale = h("div", { class: "player-scale", "aria-hidden": "true" });
  const element = h("div", { class: "player" }, [
    h("div", { class: "player-controls" }, [toggleBtn, clock]),
    h("div", { class: "player-track" }, [
      h("div", { class: "player-stage" }, [
        image,
        h("span", { class: "player-khz", "aria-hidden": "true", text: t("detection.player.top_frequency") }),
        played, head, seek,
      ]),
      scale,
    ]),
  ]);

  function steps() { return Math.max(1, Math.round(duration * 10)); }
  function secondsText(s) { return fmtNumber(s, 1) + " s"; }

  // Whole seconds under the image; the first and last carry the unit.
  function drawScale() {
    const whole = Math.floor(duration);
    const marks = [];
    for (let s = 0; s <= whole; s++) {
      marks.push(h("span", { text: fmtNumber(s) + (s === 0 || s === whole ? " s" : "") }));
    }
    scale.replaceChildren(...marks);
  }

  function position() {
    if (!audio || !audio.duration) return pending;
    return Math.min(1, audio.currentTime / audio.duration);
  }

  function draw() {
    const pos = position();
    const pct = (pos * 100).toFixed(2) + "%";
    played.style.width = pct;
    head.style.left = pct;
    seek.value = String(Math.round(pos * steps()));
    const now = secondsText(pos * duration);
    clock.textContent = now;
    seek.setAttribute("aria-valuetext", tf("detection.player.position_value", { current: now, total: secondsText(duration) }));
  }

  function tick() {
    draw();
    // A row that left the page (navigation, a reloaded list) stops.
    if (!element.isConnected) { self.pause(); return; }
    if (audio && !audio.paused) frame = requestAnimationFrame(tick);
  }

  function setPlaying(isPlaying) {
    toggleBtn.replaceChildren(icon("player-icon", isPlaying ? PAUSE_ICON : PLAY_ICON));
    toggleBtn.setAttribute("aria-label", tf(isPlaying ? "detection.pause_label" : "detection.play_label", { name: speciesName }));
    element.classList.toggle("is-playing", isPlaying);
    onState(isPlaying);
  }

  function ensureAudio() {
    if (audio) return audio;
    audio = h("audio", { preload: "auto", src: api.audioURL(det.id) });
    audio.addEventListener("loadedmetadata", () => {
      if (Number.isFinite(audio.duration) && audio.duration > 0) {
        duration = audio.duration;
        seek.max = String(steps());
        drawScale();
      }
      if (pending > 0) audio.currentTime = pending * audio.duration;
      draw();
    });
    audio.addEventListener("play", () => {
      if (current && current !== self) current.pause();
      current = self;
      setPlaying(true);
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(tick);
    });
    audio.addEventListener("pause", () => {
      if (current === self) current = null;
      setPlaying(false);
      draw();
    });
    return audio;
  }

  seek.addEventListener("input", () => {
    const pos = Number(seek.value) / steps();
    if (audio && audio.duration) audio.currentTime = pos * audio.duration;
    else pending = pos;
    draw();
  });

  const self = {
    element,
    // show loads the large image the first time the row opens; the preview
    // has usually fetched it already, so it comes from the browser cache.
    show() {
      if (imageShown) return;
      imageShown = true;
      const img = spectrogramImage(det.id, t("detection.spectrogram_alt"));
      img.addEventListener("error", () => {
        image.replaceChildren(h("span", { class: "spectrogram-fallback", text: t("detection.spectrogram_unavailable") }));
      });
      image.replaceChildren(img);
    },
    toggle() {
      const a = ensureAudio();
      if (a.paused) {
        if (a.ended || position() >= 1) a.currentTime = 0;
        a.play().catch(() => setPlaying(false));
      } else {
        a.pause();
      }
    },
    pause() {
      if (audio && !audio.paused) audio.pause();
    },
  };

  drawScale();
  draw();
  return self;
}
