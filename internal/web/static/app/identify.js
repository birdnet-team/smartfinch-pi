// identify.js — "identify device" (F-74): the station's green LED blinks for
// a while, so you can tell which box on the table this page talks to. Shared
// by the wizard's last step and the settings (device tab); the caller passes
// how to send the request (the settings wrap it in withLogin).

import { h } from "./dom.js";
import { t, tf, errorText } from "./i18n.js";

export function buildIdentify(send) {
  const msg = h("div", { class: "form-msg", role: "status", "aria-live": "polite" });
  const btn = h("button", { class: "btn-secondary", type: "button", text: t("identify.button"), onClick: () => run() });

  function show(cls, text) {
    msg.className = "form-msg" + (cls ? " " + cls : "");
    msg.textContent = text;
  }

  async function run() {
    btn.disabled = true;
    show("", "");
    try {
      const res = await send();
      show("ok", res.simulated ? t("identify.simulated") : tf("identify.started", { seconds: res.seconds }));
    } catch (err) {
      if (err.status !== 401) show("err", errorText(err));
    } finally {
      btn.disabled = false;
    }
  }

  return h("div", {}, [
    h("p", { class: "field-hint", text: t("identify.hint") }),
    h("div", { class: "form-actions" }, [btn]),
    msg,
  ]);
}
