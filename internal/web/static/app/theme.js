// theme.js — light or dark per browser (F-57). "system" (the default) follows
// the device setting; "light" and "dark" are stored in the sf_theme cookie,
// which only this browser keeps. The server reads it to render the shell in
// that scheme from the first frame (themeHead in ui.go); setTheme applies a
// new choice at once by switching the same media attributes: the dark
// stylesheet and the two theme-color metas carry data-theme-scheme.

const COOKIE = "sf_theme";
const MAX_AGE = 365 * 24 * 60 * 60;

export const THEMES = ["system", "light", "dark"];

// Media per scheme element and the color-scheme meta, as in themeHead (ui.go).
const MEDIA = {
  system: { light: "(prefers-color-scheme: light)", dark: "(prefers-color-scheme: dark)", colorScheme: "light dark" },
  light: { light: "all", dark: "not all", colorScheme: "light" },
  dark: { light: "not all", dark: "all", colorScheme: "dark" },
};

export function currentTheme() {
  const m = document.cookie.match(/(?:^|;\s*)sf_theme=(light|dark)(?:;|$)/);
  return m ? m[1] : "system";
}

export function setTheme(theme) {
  if (!MEDIA[theme]) theme = "system";
  document.cookie = theme === "system"
    ? COOKIE + "=; Path=/; Max-Age=0; SameSite=Lax"
    : COOKIE + "=" + theme + "; Path=/; Max-Age=" + MAX_AGE + "; SameSite=Lax";
  const media = MEDIA[theme];
  for (const el of document.querySelectorAll("[data-theme-scheme]")) {
    el.setAttribute("media", media[el.dataset.themeScheme]);
  }
  const meta = document.querySelector('meta[name="color-scheme"]');
  if (meta) meta.setAttribute("content", media.colorScheme);
}
