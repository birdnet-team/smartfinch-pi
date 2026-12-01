// fonts.js — heading and body face per browser (F-82). Like the color scheme
// (theme.js) the choice lives in cookies only this browser keeps; the server
// reads them to render data-heading-font / data-body-font on <html> from the
// first frame (fontAttrs in ui.go), and setFont switches the same attribute
// at once. The first entry of each list is the default and clears the cookie.

const MAX_AGE = 365 * 24 * 60 * 60;

export const FONT_CHOICES = {
  heading: { cookie: "sf_heading_font", attr: "headingFont", options: ["fraunces", "comfortaa"] },
  body: { cookie: "sf_body_font", attr: "bodyFont", options: ["lexend", "system", "atkinson", "andika", "noto"] },
};

export function currentFont(kind) {
  const choice = FONT_CHOICES[kind];
  const m = document.cookie.match(new RegExp("(?:^|;\\s*)" + choice.cookie + "=([a-z]+)(?:;|$)"));
  return m && choice.options.includes(m[1]) ? m[1] : choice.options[0];
}

export function setFont(kind, value) {
  const choice = FONT_CHOICES[kind];
  if (!choice.options.includes(value)) value = choice.options[0];
  document.cookie = value === choice.options[0]
    ? choice.cookie + "=; Path=/; Max-Age=0; SameSite=Lax"
    : choice.cookie + "=" + value + "; Path=/; Max-Age=" + MAX_AGE + "; SameSite=Lax";
  document.documentElement.dataset[choice.attr] = value;
}
