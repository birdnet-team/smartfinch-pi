// settings-network.js — device name, saved WLANs and the emergency hotspot
// inside the app. These settings used to live only in the setup wizard and its
// second dashboard (removed); after setup the app is the single UI. Each panel
// renders from /api/state and re-renders from the state a save returns, so
// typing in one panel is never wiped by a save in another. Every write runs
// through withLogin: with the settings password on, the login dialog opens
// and the action is retried afterwards.

import { h, clear } from "../dom.js";
import { api } from "../api.js";
import { t, tf, errorText } from "../i18n.js";
import { withLogin } from "../auth.js";
import { panel, spinner, errorPanel, qrCode, chipGroup } from "../widgets.js";

// buildNetworkPanels returns the device, WLAN and hotspot panels and, outside
// the wizard, the QR codes for joining the hotspot (F-55); they fill
// themselves once /api/state has loaded. opts.level is passed through to the
// panel titles. opts.onboarding adapts the device panel for the setup wizard
// (setup.js): the name is only stored until the setup completes, so there is
// no rename warning, no web name and no "restart setup" action, and leaving
// the field saves.
export function buildNetworkPanels(opts = {}) {
  const onboarding = !!opts.onboarding;
  const hosts = {
    device: h("div", {}, spinner(t("common.loading"))),
    wifi: h("div", {}, spinner(t("common.loading"))),
    hotspot: h("div", {}, spinner(t("common.loading"))),
  };
  if (!onboarding) hosts.qr = h("div", {}, spinner(t("common.loading")));
  // A new web name changes the address in the QR panel as well.
  const onState = (next) => { if (hosts.qr) renderQR(hosts.qr, next); };
  api.state().then(
    (state) => {
      renderDevice(hosts.device, state, { onboarding, onState });
      renderWiFi(hosts.wifi, state);
      renderHotspot(hosts.hotspot, state);
      if (hosts.qr) renderQR(hosts.qr, state);
    },
    (err) => {
      for (const host of Object.values(hosts)) {
        clear(host).appendChild(errorPanel(err));
      }
    }
  );
  const panels = [
    panel(t("settings.device.title"), hosts.device, { subtitle: t("settings.device.subtitle"), level: opts.level }),
    panel(t("settings.wifi.title"), hosts.wifi, { subtitle: t("settings.wifi.subtitle"), level: opts.level }),
    panel(t("settings.hotspot.title"), hosts.hotspot, { subtitle: t("settings.hotspot.subtitle"), level: opts.level }),
  ];
  if (hosts.qr) panels.push(panel(t("settings.qr.title"), hosts.qr, { subtitle: t("settings.qr.subtitle"), level: opts.level }));
  return panels;
}

// originFor returns the address of host on the device's web port: without a
// port when the app is served on port 80 (F-55), else with ":8080".
export function originFor(device, host) {
  const port = Number(device && device.httpPort) || 8080;
  return port === 80 ? `http://${host}` : `http://${host}:${port}`;
}

// --- Device name ------------------------------------------------------------

// normalizeName mirrors config.NormalizeHostname so the preview shows exactly
// the name the server will apply (umlauts are spelled out, ü → ue).
const UMLAUTS = { "ä": "ae", "ö": "oe", "ü": "ue", "ß": "ss" };

function normalizeName(raw) {
  const s = String(raw).trim().toLowerCase().replace(/[äöüß]/g, (c) => UMLAUTS[c]);
  let out = "";
  let lastDash = false;
  for (const ch of s) {
    if (/[a-z0-9]/.test(ch)) {
      out += ch;
      lastDash = false;
    } else if ("-_ .".includes(ch) && out && !lastDash) {
      out += "-";
      lastDash = true;
    }
    if (out.length >= 63) break;
  }
  return out.slice(0, 63).replace(/^-+|-+$/g, "");
}

// renderDevice draws the device panel. opts: onboarding (wizard mode), flash
// and webFlash (messages under the name and web name forms), onState (called
// with the state a web name save returns).
function renderDevice(host, state, opts = {}) {
  const { flash, onboarding } = opts;
  const device = state.config.device;
  const ips = (state.status && state.status.ipAddresses) || [];
  const urlFor = (name) => originFor(device, name + ".local");

  const input = h("input", {
    type: "text", id: "deviceName", value: device.hostname,
    maxlength: "63", autocomplete: "off", spellcheck: "false",
  });
  const preview = h("span", { class: "field-hint" });
  const updatePreview = () => {
    const name = normalizeName(input.value);
    if (onboarding) {
      // Applied on completion: always show where the device will be reachable.
      preview.textContent = name ? tf("settings.device.preview_onboarding", { url: urlFor(name) }) : "";
    } else {
      preview.textContent = name && name !== device.hostname ? tf("settings.device.preview", { url: urlFor(name) }) : "";
    }
  };
  input.addEventListener("input", updatePreview);
  updatePreview();

  const msg = h("div", { class: "form-msg", role: "status" });
  const saveBtn = h("button", { class: "btn-primary", type: "submit", text: t("settings.device.save") });

  async function save() {
    const name = normalizeName(input.value);
    if (!name) return setMsg(msg, "err", t("settings.device.invalid"));
    if (name === device.hostname) return onboarding ? undefined : setMsg(msg, "ok", t("settings.device.unchanged"));
    if (!onboarding && !confirm(tf("settings.device.confirm", { url: urlFor(name) }))) return;
    saveBtn.disabled = true;
    try {
      const next = await withLogin(() => api.saveDevice(name));
      const notice = onboarding
        ? h("div", { class: "form-msg ok", role: "status", text: tf("settings.device.saved_onboarding", { name: next.config.device.hostname }) })
        : deviceSavedNotice(next.config.device);
      renderDevice(host, next, { ...opts, flash: notice, webFlash: null });
    } catch (err) {
      saveBtn.disabled = false;
      if (err.status !== 401) setMsg(msg, "err", errorText(err));
    }
  }
  // In the wizard, moving on ("Next") blurs the field: save it then, so a
  // typed name is never lost.
  if (onboarding) input.addEventListener("change", save);

  const form = h("form", {
    class: "settings-form",
    onSubmit: (e) => { e.preventDefault(); save(); },
  }, [
    h("ul", { class: "list" }, [
      h("li", {}, [h("span", { text: t(onboarding ? "settings.device.address_current" : "settings.device.address") }), addressLink(device.localUrl)]),
      device.hostnameUrl && device.hostnameUrl !== device.localUrl
        ? h("li", {}, [h("span", { text: t("settings.device.address_hostname") }), addressLink(device.hostnameUrl)])
        : null,
      device.routerUrl
        ? h("li", {}, [h("span", { text: t("settings.device.address_router") }), addressLink(device.routerUrl)])
        : null,
      ...ips.map((ip) => h("li", {}, [h("span", { text: t("settings.device.address_ip") }), addressLink(originFor(device, ip))])),
    ]),
    h("div", { class: "field" }, [
      h("label", { for: "deviceName", text: t("settings.device.name") }),
      input,
      h("span", { class: "field-hint", text: t("settings.device.name_hint") }),
      preview,
    ]),
    flash || null,
    msg,
    h("div", { class: "form-actions" }, saveBtn),
  ]);

  const resetBtn = h("button", {
    class: "btn-ghost danger-ghost", type: "button", text: t("settings.device.reset_title"),
    onClick: async () => {
      if (!confirm(t("settings.device.reset_confirm"))) return;
      resetBtn.disabled = true;
      try {
        await withLogin(() => api.resetSetup());
        location.href = "/setup";
      } catch (err) {
        resetBtn.disabled = false;
        if (err.status !== 401) alert(errorText(err));
      }
    },
  });

  if (onboarding) {
    clear(host).appendChild(form);
    return;
  }
  clear(host).append(
    form,
    buildWebName(state, opts.webFlash, (next, notice) => {
      renderDevice(host, next, { ...opts, flash: null, webFlash: notice });
      if (opts.onState) opts.onState(next);
    }),
    h("div", { class: "network-danger" }, [
      resetBtn,
      h("p", { class: "field-hint", text: t("settings.device.reset_hint") }),
    ]),
  );
}

// deviceSavedNotice confirms a rename. When this page was opened through the
// old .local name, that address stops resolving once mDNS announces the new
// one, so the notice links to the new address. IP access keeps working.
function deviceSavedNotice(device) {
  const here = location.hostname.toLowerCase();
  // The web name (F-55) keeps its address across a rename.
  const stays = here === device.hostname + ".local" || (device.webName && here === device.webName + ".local");
  if (here.endsWith(".local") && !stays) {
    return h("div", { class: "network-notice warn", role: "status" }, [
      h("p", { text: tf("settings.device.moved", { name: device.hostname }) }),
      h("a", { class: "btn-primary network-link-btn", href: device.localUrl + "/#/settings", text: t("settings.device.go_new") }),
    ]);
  }
  return h("div", { class: "form-msg ok", role: "status", text: tf("settings.device.saved", { name: device.hostname }) });
}

function addressLink(url) {
  return h("a", { href: url, class: "network-address", text: url });
}

// --- Web name (F-55) ----------------------------------------------------------

// buildWebName is the form for the second .local name. It is announced right
// away; whether the name is free on the network shows a moment later, so the
// status is fetched again a few times while avahi still checks it. onSaved
// receives the new state and the confirmation to show.
function buildWebName(state, flash, onSaved) {
  const device = state.config.device;
  const input = h("input", {
    type: "text", id: "webName", value: device.webName || "", placeholder: device.hostname,
    maxlength: "63", autocomplete: "off", spellcheck: "false",
  });
  const preview = h("span", { class: "field-hint" });
  const updatePreview = () => {
    const name = normalizeName(input.value) || device.hostname;
    preview.textContent = tf("settings.webname.preview", { url: originFor(device, name + ".local") });
  };
  input.addEventListener("input", updatePreview);
  updatePreview();

  const status = h("div", { class: "form-msg", role: "status", "aria-live": "polite" });
  const msg = h("div", { class: "form-msg", role: "status" });
  const saveBtn = h("button", { class: "btn-secondary", type: "submit", text: t("settings.webname.save") });
  const current = state.status && state.status.webName;
  showWebNameStatus(status, current, device);

  let checks = 0;
  async function recheck() {
    let next;
    try {
      next = await api.state();
    } catch (_) {
      return;
    }
    const st = next.status && next.status.webName;
    showWebNameStatus(status, st, next.config.device);
    if (st && st.state === "starting" && ++checks < 5) setTimeout(recheck, 2000);
  }
  if (current && current.state === "starting") setTimeout(recheck, 2000);

  return h("form", {
    class: "settings-form network-webname",
    onSubmit: async (e) => {
      e.preventDefault();
      const raw = input.value.trim();
      const name = normalizeName(raw);
      if (raw && !name) return setMsg(msg, "err", t("settings.device.invalid"));
      saveBtn.disabled = true;
      try {
        const next = await withLogin(() => api.saveWebName(name));
        const saved = next.config.device.webName;
        onSaved(next, okMsg(saved ? tf("settings.webname.saved", { name: saved }) : t("settings.webname.cleared")));
      } catch (err) {
        saveBtn.disabled = false;
        if (err.status !== 401) setMsg(msg, "err", errorText(err));
      }
    },
  }, [
    h("h4", { class: "form-subhead", text: t("settings.webname.title") }),
    h("div", { class: "field" }, [
      h("label", { for: "webName", text: t("settings.webname.label") }),
      input,
      h("span", { class: "field-hint", text: t("settings.webname.hint") }),
      preview,
    ]),
    status,
    flash || null,
    msg,
    h("div", { class: "form-actions" }, saveBtn),
  ]);
}

// WEB_NAME_STATES maps the announcement state to its style and message.
const WEB_NAME_STATES = {
  starting: ["", "settings.webname.state_starting"],
  published: ["ok", "settings.webname.state_published"],
  conflict: ["err", "settings.webname.state_conflict"],
  "no-address": ["", "settings.webname.state_no_address"],
  unavailable: ["err", "settings.webname.state_unavailable"],
  error: ["err", "settings.webname.state_error"],
};

function showWebNameStatus(el, st, device) {
  const entry = st && WEB_NAME_STATES[st.state];
  if (!entry) return setMsg(el, "", "");
  if (st.simulated) return setMsg(el, "", t("settings.webname.state_simulated"));
  setMsg(el, entry[0], tf(entry[1], { name: st.name, url: originFor(device, st.name + ".local") }));
}

// --- QR codes for the hotspot (F-55) ----------------------------------------------

// renderQR shows two codes, for a printout or the projector: the Wi-Fi code
// joins a phone to the hotspot, the address code then opens the app. Step 1
// says which network the phone must be in, after the station's current one:
// its Wi-Fi (named; there is never a code for it, see F-55) with the hotspot
// as the fallback, or its hotspot. The address is the one that works right
// now: in the hotspot the device's hotspot address, else its IP address. The
// .local name is only an option, because many phones cannot resolve it (mDNS;
// see settings.qr.local_why). The Wi-Fi code contains the hotspot password, so
// it is fetched (behind the settings login) only on request.
function renderQR(host, state) {
  const hotspot = state.config.network.hotspot;
  const network = stationNetwork(state);

  const wifiBody = h("div", { class: "qr-card-body" });
  const msg = h("div", { class: "form-msg", role: "status" });
  const showBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.qr.wifi_show") });
  const hideBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.qr.wifi_hide") });

  function hide() {
    const hint = hotspot.passwordConfigured ? "settings.qr.wifi_hint" : "settings.qr.wifi_hint_open";
    clear(wifiBody).appendChild(h("p", { class: "field-hint", text: tf(hint, { ssid: hotspot.ssid }) }));
    showBtn.hidden = false;
    hideBtn.hidden = true;
  }

  showBtn.addEventListener("click", async () => {
    showBtn.disabled = true;
    setMsg(msg, "", "");
    try {
      const creds = await withLogin(() => api.hotspotCredentials());
      clear(wifiBody).append(...[
        qrCode(creds.wifi, tf("settings.qr.wifi_label", { ssid: creds.ssid })),
        h("ul", { class: "list qr-facts" }, [
          h("li", {}, [h("span", { text: t("settings.qr.ssid") }), h("strong", { text: creds.ssid })]),
          h("li", {}, [
            h("span", { text: t("settings.qr.password") }),
            creds.open ? h("span", { text: t("settings.qr.no_password") }) : h("strong", { class: "qr-secret", text: creds.password }),
          ]),
        ]),
        creds.open ? null : h("p", { class: "field-hint", text: t("settings.qr.wifi_secret_hint") }),
        creds.simulated && !creds.open ? h("p", { class: "field-hint", text: t("settings.qr.simulated") }) : null,
      ].filter(Boolean));
      showBtn.hidden = true;
      hideBtn.hidden = false;
    } catch (err) {
      if (err.status !== 401) setMsg(msg, "err", errorText(err));
    } finally {
      showBtn.disabled = false;
    }
  });
  hideBtn.addEventListener("click", hide);
  hide();

  clear(host).appendChild(h("div", { class: "qr-grid" }, [
    h("figure", { class: "qr-card" }, [
      h("figcaption", { class: "form-subhead", text: t(`settings.qr.${network.kind}_title`) }),
      ...networkHints(network, hotspot, state.config.device),
      wifiBody,
      msg,
      h("div", { class: "form-actions" }, [showBtn, hideBtn]),
    ]),
    h("figure", { class: "qr-card" }, [
      h("figcaption", { class: "form-subhead", text: t("settings.qr.url_title") }),
      buildAddressQR(host, state),
    ]),
  ]));
}

// stationNetwork tells which network the station is in right now: its
// hotspot, a Wi-Fi (named) or unknown (Ethernet, no connection, no status).
function stationNetwork(state) {
  const connected = (state.status && state.status.connectedSsid) || "";
  if (!connected) return { kind: "net" };
  if (connected === state.config.network.hotspot.ssid) return { kind: "hotspot" };
  return { kind: "lan", wifi: connected };
}

// networkHints says which network a phone must join before the address code
// opens anything, for the station's current network.
function networkHints(network, hotspot, device) {
  const hint = (key, vars) => h("p", { class: "field-hint", text: tf(key, vars) });
  if (network.kind === "hotspot") return [hint("settings.qr.hotspot_hint", { ssid: hotspot.ssid })];
  if (network.kind === "lan") {
    return [
      hint("settings.qr.lan_hint", { wifi: network.wifi }),
      hint("settings.qr.lan_fallback", { ssid: hotspot.ssid, url: device.hotspotUrl }),
    ];
  }
  return [hint("settings.qr.net_hint", { ssid: hotspot.ssid, url: device.hotspotUrl })];
}

// buildAddressQR is the body of the address card. In the hotspot it names the
// hotspot address. In a Wi-Fi it names the IP address by default and offers
// the name in the router's DNS (once the device confirmed it) and the .local
// name as choices; the choice survives a re-render (new web name) in
// host.dataset.qrAddress. Without an IP address only the .local name is left.
function buildAddressQR(host, state) {
  const device = state.config.device;
  if (stationNetwork(state).kind === "hotspot") {
    return addressCode(device.hotspotUrl, t("settings.qr.url_hint_hotspot"));
  }
  if (!device.ipUrl) {
    return addressCode(device.localUrl, t("settings.qr.url_hint_local"));
  }

  const codes = {
    ip: () => addressCode(device.ipUrl, t("settings.qr.url_hint_ip")),
    router: () => addressCode(device.routerUrl, t("settings.qr.url_hint_router")),
    local: () => addressCode(device.localUrl, t("settings.qr.url_hint_local")),
  };
  const options = [
    { id: "ip", text: t("settings.qr.url_ip") },
    device.routerUrl ? { id: "router", text: t("settings.qr.url_router") } : null,
    { id: "local", text: t("settings.qr.url_local") },
  ].filter(Boolean);
  const body = h("div", { class: "qr-card-body" });
  const draw = (choice) => {
    clear(body).append(...codes[choice]().childNodes);
  };
  const choice = options.some((o) => o.id === host.dataset.qrAddress) ? host.dataset.qrAddress : "ip";
  const picker = chipGroup(options, choice, (id) => {
    host.dataset.qrAddress = id;
    draw(id);
  });
  picker.element.setAttribute("aria-label", t("settings.qr.url_choice"));
  draw(choice);
  return h("div", { class: "qr-card-body" }, [
    picker.element,
    body,
    h("details", { class: "qr-why" }, [
      h("summary", { text: t("settings.qr.local_why_title") }),
      h("p", { class: "field-hint", text: t("settings.qr.local_why") }),
    ]),
  ]);
}

// addressCode is a QR code for url with the address as a link and a hint.
function addressCode(url, hint) {
  return h("div", { class: "qr-card-body" }, [
    qrCode(url, tf("settings.qr.url_label", { url })),
    addressLink(url),
    h("p", { class: "field-hint", text: hint }),
  ]);
}

// --- WLAN profiles ------------------------------------------------------------

function renderWiFi(host, state, flash) {
  const network = state.config.network;
  const profiles = network.profiles || [];
  const connected = (state.status && state.status.connectedSsid) || "";
  const bySSID = new Map(profiles.map((p) => [p.ssid, p]));

  // The server lists profiles by priority, highest first: that is the order
  // NetworkManager tries them in. Reordering assigns priorities 10, 9, …
  const original = profiles.map((p) => p.ssid);
  let order = original.slice();

  const msg = h("div", { class: "form-msg", role: "status" });
  const list = h("ol", { class: "network-list" });
  const saveOrderBtn = h("button", {
    class: "btn-secondary", type: "button", text: t("settings.wifi.save_order"),
    onClick: async () => {
      saveOrderBtn.disabled = true;
      try {
        const next = await withLogin(() => api.saveWiFiOrder(order, network.hotspot.priority || 0));
        renderWiFi(host, next, okMsg(t("settings.wifi.order_saved")));
      } catch (err) {
        saveOrderBtn.disabled = false;
        if (err.status !== 401) setMsg(msg, "err", errorText(err));
      }
    },
  });

  function move(index, delta) {
    const target = index + delta;
    if (target < 0 || target >= order.length) return;
    [order[index], order[target]] = [order[target], order[index]];
    drawList();
    // Keep keyboard focus on the moved entry's button.
    const row = list.children[target];
    const btn = row && row.querySelector(delta < 0 ? "[data-move=up]" : "[data-move=down]");
    if (btn && !btn.disabled) btn.focus();
  }

  function drawList() {
    clear(list);
    order.forEach((ssid, i) => {
      const p = bySSID.get(ssid) || {};
      const badges = [];
      if (ssid === connected) badges.push(t("settings.wifi.badge_connected"));
      badges.push(p.passwordConfigured ? t("settings.wifi.badge_password") : t("settings.wifi.badge_open"));
      if (p.hidden) badges.push(t("settings.wifi.badge_hidden"));
      list.appendChild(h("li", { class: "network-row" + (ssid === connected ? " connected" : "") }, [
        h("div", { class: "network-row-main" }, [
          h("strong", { text: ssid }),
          h("span", { class: "field-hint", text: badges.join(" · ") }),
        ]),
        h("div", { class: "network-row-actions" }, [
          h("button", {
            class: "btn-icon", type: "button", text: "↑", dataset: { move: "up" },
            "aria-label": tf("settings.wifi.move_up", { ssid }), title: tf("settings.wifi.move_up", { ssid }),
            disabled: i === 0, onClick: () => move(i, -1),
          }),
          h("button", {
            class: "btn-icon", type: "button", text: "↓", dataset: { move: "down" },
            "aria-label": tf("settings.wifi.move_down", { ssid }), title: tf("settings.wifi.move_down", { ssid }),
            disabled: i === order.length - 1, onClick: () => move(i, 1),
          }),
          h("button", { class: "btn-secondary", type: "button", text: t("settings.wifi.edit"), onClick: () => editor.edit(p) }),
        ]),
      ]));
    });
    saveOrderBtn.disabled = order.join("\n") === original.join("\n");
  }

  const editor = buildWiFiEditor((next, ssid) => renderWiFi(host, next, okMsg(tf("settings.wifi.saved", { ssid }))));

  // In access-point mode the radio reports the hotspot's own SSID.
  let connectedText = t("settings.wifi.not_connected");
  if (connected && connected === network.hotspot.ssid) connectedText = t("settings.wifi.hotspot_active");
  else if (connected) connectedText = tf("settings.wifi.connected_to", { ssid: connected });
  const parts = [h("p", { class: "network-connected", text: connectedText })];
  if (profiles.length === 0) {
    parts.push(h("p", { class: "muted", text: t("settings.wifi.empty") }));
  } else {
    drawList();
    parts.push(list, h("div", { class: "form-actions" }, saveOrderBtn));
  }
  parts.push(flash || null, msg, editor.node);
  clear(host).append(...parts.filter(Boolean));
}

// buildWiFiEditor is the add/edit form with network scan. onSaved receives
// the fresh state and the saved SSID.
function buildWiFiEditor(onSaved) {
  let editing = null; // profile whose password is being changed, or null

  const title = h("h4", { class: "form-subhead" });
  const ssid = h("input", { type: "text", id: "wifiSsid", maxlength: "32", autocomplete: "off", spellcheck: "false" });
  const scanBtn = h("button", { class: "btn-secondary", type: "button", text: t("settings.wifi.scan") });
  const scanResults = h("div", { class: "network-scan", "aria-live": "polite" });
  const password = h("input", { type: "password", id: "wifiPassword", autocomplete: "off" });
  const passwordHint = h("span", { class: "field-hint" });
  const showPassword = h("input", { type: "checkbox", id: "wifiShowPassword" });
  const hidden = h("input", { type: "checkbox", id: "wifiHidden" });
  const msg = h("div", { class: "form-msg", role: "status" });
  const saveBtn = h("button", { class: "btn-primary", type: "submit", text: t("settings.wifi.save") });
  const cancelBtn = h("button", { class: "btn-secondary", type: "button", text: t("common.cancel"), onClick: () => setMode(null) });

  showPassword.addEventListener("change", () => { password.type = showPassword.checked ? "text" : "password"; });

  function setMode(profile) {
    editing = profile;
    title.textContent = profile ? tf("settings.wifi.edit_title", { ssid: profile.ssid }) : t("settings.wifi.add_title");
    ssid.value = profile ? profile.ssid : "";
    ssid.readOnly = !!profile;
    scanBtn.hidden = !!profile;
    cancelBtn.hidden = !profile;
    hidden.checked = !!(profile && profile.hidden);
    password.value = "";
    passwordHint.textContent = profile && profile.passwordConfigured ? t("settings.wifi.password_keep") : t("settings.wifi.password_hint");
    clear(scanResults);
    setMsg(msg, "", "");
  }

  scanBtn.addEventListener("click", async () => {
    scanBtn.disabled = true;
    clear(scanResults).appendChild(spinner(t("settings.wifi.scanning")));
    try {
      const data = await api.wifiScan();
      const networks = ((data && data.networks) || []).filter((n) => n.ssid);
      clear(scanResults);
      if (networks.length === 0) {
        scanResults.appendChild(h("p", { class: "muted", text: t("settings.wifi.scan_empty") }));
        return;
      }
      scanResults.appendChild(h("p", { class: "field-hint", text: t("settings.wifi.scan_pick") }));
      for (const n of networks) {
        const details = [tf("settings.wifi.signal", { percent: n.signal })];
        details.push(n.security && n.security !== "--" ? t("settings.wifi.secured") : t("settings.wifi.open"));
        if (n.known) details.push(t("settings.wifi.known"));
        scanResults.appendChild(h("button", {
          class: "network-scan-item", type: "button",
          onClick: () => { ssid.value = n.ssid; hidden.checked = false; clear(scanResults); password.focus(); },
        }, [h("strong", { text: n.ssid }), h("span", { class: "field-hint", text: details.join(" · ") })]));
      }
    } catch (err) {
      clear(scanResults).appendChild(errorPanel(err));
    } finally {
      scanBtn.disabled = false;
    }
  });

  const form = h("form", {
    class: "settings-form network-editor",
    onSubmit: async (e) => {
      e.preventDefault();
      const name = ssid.value.trim();
      if (!name) return setMsg(msg, "err", t("settings.wifi.ssid_required"));
      if (password.value && password.value.length < 8) return setMsg(msg, "err", t("settings.wifi.password_short"));
      saveBtn.disabled = true;
      saveBtn.textContent = t("settings.wifi.saving");
      try {
        const res = await withLogin(() => api.saveWiFi({ ssid: name, password: password.value, hidden: hidden.checked }));
        onSaved(res.state, name);
      } catch (err) {
        saveBtn.disabled = false;
        saveBtn.textContent = t("settings.wifi.save");
        if (err.status !== 401) setMsg(msg, "err", errorText(err));
      }
    },
  }, [
    title,
    h("div", { class: "field" }, [
      h("label", { for: "wifiSsid", text: t("settings.wifi.ssid") }),
      h("div", { class: "network-input-row" }, [ssid, scanBtn]),
      h("span", { class: "field-hint", text: t("settings.wifi.scan_hint") }),
    ]),
    scanResults,
    h("div", { class: "field" }, [
      h("label", { for: "wifiPassword", text: t("settings.wifi.password") }),
      password,
      passwordHint,
    ]),
    h("label", { class: "check-row" }, [showPassword, h("span", { text: t("settings.wifi.show_password") })]),
    h("label", { class: "check-row" }, [hidden, h("span", { text: t("settings.wifi.hidden") })]),
    msg,
    h("div", { class: "form-actions network-actions" }, [saveBtn, cancelBtn]),
  ]);

  setMode(null);
  return {
    node: form,
    edit(profile) {
      setMode(profile);
      form.scrollIntoView({ behavior: "smooth", block: "start" });
      password.focus({ preventScroll: true });
    },
  };
}

// --- Emergency hotspot --------------------------------------------------------

function renderHotspot(host, state, flash) {
  const hotspot = state.config.network.hotspot;
  const name = h("input", { type: "text", id: "hotspotName", value: hotspot.ssid, maxlength: "32", autocomplete: "off" });
  const password = h("input", { type: "password", id: "hotspotPassword", autocomplete: "new-password" });
  const confirmPw = h("input", { type: "password", id: "hotspotPasswordConfirm", autocomplete: "new-password" });
  const show = h("input", { type: "checkbox", id: "hotspotShowPassword" });
  show.addEventListener("change", () => {
    password.type = confirmPw.type = show.checked ? "text" : "password";
  });
  const msg = h("div", { class: "form-msg", role: "status" });
  const saveBtn = h("button", { class: "btn-primary", type: "submit", text: t("settings.hotspot.save") });

  const form = h("form", {
    class: "settings-form",
    onSubmit: async (e) => {
      e.preventDefault();
      const ssid = name.value.trim();
      if (!ssid) return setMsg(msg, "err", t("settings.wifi.ssid_required"));
      if (password.value !== confirmPw.value) return setMsg(msg, "err", t("settings.hotspot.mismatch"));
      if (password.value && password.value.length < 8) return setMsg(msg, "err", t("settings.wifi.password_short"));
      // The password is never stored or shown, so saving without retyping it
      // would turn a protected hotspot into an open one.
      if (!password.value && hotspot.passwordConfigured) return setMsg(msg, "err", t("settings.hotspot.reenter_password"));
      if (!password.value && !confirm(t("settings.hotspot.confirm_open"))) return;
      saveBtn.disabled = true;
      try {
        const next = await withLogin(() => api.saveHotspot({ ssid, password: password.value, passwordConfirm: confirmPw.value }));
        renderHotspot(host, next, okMsg(t("settings.hotspot.saved")));
      } catch (err) {
        saveBtn.disabled = false;
        if (err.status !== 401) setMsg(msg, "err", errorText(err));
      }
    },
  }, [
    h("div", { class: "security-state" + (hotspot.passwordConfigured ? " on" : " warn") }, [
      h("span", { class: "dot" }),
      h("span", { text: hotspot.passwordConfigured ? t("settings.hotspot.protected") : t("settings.hotspot.open_warning") }),
    ]),
    hotspot.lastApplyStatus === "failed"
      ? h("div", { class: "error-panel", text: tf("settings.hotspot.last_failed", { message: hotspot.lastApplyMessage }) })
      : null,
    h("div", { class: "field" }, [h("label", { for: "hotspotName", text: t("settings.hotspot.name") }), name]),
    h("div", { class: "field" }, [
      h("label", { for: "hotspotPassword", text: t("settings.hotspot.password") }),
      password,
      h("span", { class: "field-hint", text: t("settings.hotspot.password_hint") }),
    ]),
    h("div", { class: "field" }, [h("label", { for: "hotspotPasswordConfirm", text: t("settings.hotspot.password_confirm") }), confirmPw]),
    h("label", { class: "check-row" }, [show, h("span", { text: t("settings.wifi.show_password") })]),
    h("p", { class: "field-hint", text: t("settings.hotspot.disconnect_hint") }),
    flash || null,
    msg,
    h("div", { class: "form-actions" }, saveBtn),
  ]);
  clear(host).appendChild(form);
}

// --- helpers --------------------------------------------------------------------

function setMsg(el, kind, text) {
  el.className = "form-msg" + (kind ? " " + kind : "");
  el.textContent = text;
}

function okMsg(text) {
  return h("div", { class: "form-msg ok", role: "status", text });
}
