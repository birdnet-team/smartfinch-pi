package web

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed static/styles/*.css static/styles/tokens/*.css static/styles/themes/*.css static/styles/components/*.css static/styles/fonts/*.woff2 static/styles/fonts/OFL-*.txt static/icons/*.svg
var styleAssets embed.FS

//go:embed static/app/*.js static/app/pages/*.js
var appAssets embed.FS

// fontHeaders sets the heading webfont's media type, which Go's mime table
// does not know on every system (Windows, Pi images without /etc/mime.types),
// and lets browsers keep the files for a week: embedded files carry no
// modification time, so without it every page load would fetch them again.
func fontHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			w.Header().Set("Content-Type", "font/woff2")
			w.Header().Set("Cache-Control", "public, max-age=604800")
		}
		next.ServeHTTP(w, r)
	})
}

var captivePortalPaths = []string{
	"/generate_204",
	"/gen_204",
	"/hotspot-detect.html",
	"/library/test/success.html",
	"/ncsi.txt",
	"/connecttest.txt",
	"/redirect",
	"/success.txt",
}

const manifestJSON = `{
  "name": "Smartfinch Pi",
  "short_name": "Smartfinch",
  "start_url": "/",
  "scope": "/",
  "display": "standalone",
  "background_color": "` + colorManifestBackground + `",
  "theme_color": "` + colorThemeBar + `",
  "icons": [{"src": "/icons/app-icon.svg", "sizes": "any", "type": "image/svg+xml"}]
}`

const serviceWorkerJS = `const CACHE = 'smartfinch-app-v4';
const CORE = ['/', '/manifest.webmanifest', '/icons/app-icon.svg', '/styles/main.css'];
self.addEventListener('install', function(event) {
  event.waitUntil(caches.open(CACHE).then(function(cache) { return cache.addAll(CORE); }));
});
self.addEventListener('activate', function(event) {
  event.waitUntil(caches.keys().then(function(keys) {
    return Promise.all(keys.filter(function(key) { return key !== CACHE; }).map(function(key) { return caches.delete(key); }));
  }));
});
self.addEventListener('fetch', function(event) {
  if (event.request.method === 'GET') {
    event.respondWith(fetch(event.request).catch(function() { return caches.match(event.request); }));
  }
});`

// themeCookieName holds the color scheme a browser chose in the settings
// (F-57): "light" or "dark"; without it the app follows the device setting.
// The cookie lives in the browser only; the server reads it to render the
// shell in that scheme from the first frame, with no flash of the other one.
const themeCookieName = "sf_theme"

// themeHeadMarker is where shellHTML inserts themeHead, after main.css: the
// dark stylesheet overrides the light role tokens only when it comes later.
const themeHeadMarker = "<!-- theme -->"

// themeHead returns the head tags that pick the color scheme: color-scheme
// (the first frame before the CSS has loaded), the browser and PWA title-bar
// color per scheme, and the dark stylesheet. "system" (any other value)
// leaves both to prefers-color-scheme; "light" and "dark" switch them with
// "all" / "not all". static/app/theme.js sets the same media attributes (the
// elements carry data-theme-scheme) when the choice changes, without a reload.
func themeHead(theme string) string {
	light, dark, scheme := "(prefers-color-scheme: light)", "(prefers-color-scheme: dark)", "light dark"
	switch theme {
	case "light":
		light, dark, scheme = "all", "not all", "light"
	case "dark":
		light, dark, scheme = "not all", "all", "dark"
	}
	return `<meta name="color-scheme" content="` + scheme + `">
  <meta name="theme-color" media="` + light + `" content="` + colorThemeBar + `" data-theme-scheme="light">
  <meta name="theme-color" media="` + dark + `" content="` + colorThemeBarDark + `" data-theme-scheme="dark">
  <link rel="stylesheet" href="/styles/themes/theme-dark.css" media="` + dark + `" data-theme-scheme="dark">`
}

// Font choice of a browser (F-82): heading and body face, each kept in a
// cookie of its own like the color scheme. The first entry of each list is
// the default; static/app/fonts.js holds the same lists.
const (
	headingFontCookieName = "sf_heading_font"
	bodyFontCookieName    = "sf_body_font"
)

var (
	headingFonts = []string{"fraunces", "comfortaa"}
	bodyFonts    = []string{"lexend", "system", "atkinson", "andika", "noto"}
)

// fontAttrsMarker is the attribute placeholder on <html> that shellHTML
// replaces with fontAttrs.
const fontAttrsMarker = "data-font-choice"

// pickFont returns value if it is one of the allowed fonts, else the default
// (first) one, so a stale or forged cookie never reaches the markup.
func pickFont(value string, allowed []string) string {
	for _, f := range allowed {
		if value == f {
			return f
		}
	}
	return allowed[0]
}

// fontAttrs returns the <html> attributes the font tokens in foundation.css
// key on. Rendering them in the shell shows the chosen faces from the first
// frame.
func fontAttrs(heading, body string) string {
	return `data-heading-font="` + pickFont(heading, headingFonts) + `" data-body-font="` + pickFont(body, bodyFonts) + `"`
}

// appearance is what a browser chose for itself in the settings: color
// scheme (F-57) and fonts (F-82). Empty fields mean the defaults.
type appearance struct {
	theme, headingFont, bodyFont string
}

// appearanceFrom reads the appearance cookies of a request.
func appearanceFrom(r *http.Request) appearance {
	value := func(name string) string {
		if c, err := r.Cookie(name); err == nil {
			return c.Value
		}
		return ""
	}
	return appearance{
		theme:       value(themeCookieName),
		headingFont: value(headingFontCookieName),
		bodyFont:    value(bodyFontCookieName),
	}
}

// shellHTML renders a shell in the given appearance: color scheme ("light",
// "dark", or anything else for the device setting) and fonts.
func shellHTML(shell string, a appearance) string {
	shell = strings.Replace(shell, fontAttrsMarker, fontAttrs(a.headingFont, a.bodyFont), 1)
	return strings.Replace(shell, themeHeadMarker, themeHead(a.theme), 1)
}

// appShellHTML is the normal-mode single-page app shell. It carries only the
// navigation chrome and an empty content host; pages, the reusable detection
// component, the API layer, and nav state are loaded as ES modules from /app
// (see static/app/). Served once setup is complete.
const appShellHTML = `<!doctype html>
<html lang="de" ` + fontAttrsMarker + `>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <link rel="manifest" href="/manifest.webmanifest">
  <link rel="icon" href="/icons/app-icon.svg">
  <link rel="stylesheet" href="/styles/main.css">
  ` + themeHeadMarker + `
  <title>Smartfinch Pi</title>
</head>
<body class="app-body">
  <a class="skip-link" href="#content">Zum Inhalt springen</a>
  <header class="app-bar">
    <button class="nav-toggle" id="navToggle" aria-label="Navigation umschalten" aria-expanded="false">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h16"/><path d="M4 12h16"/><path d="M4 18h16"/></svg>
    </button>
    <div class="brand"><img src="/icons/app-icon.svg" alt=""><span>Smartfinch&nbsp;Pi</span></div>
    <div class="app-bar-status" id="appStatus" aria-live="polite"></div>
    <div class="app-bar-auth" id="appAuth"></div>
    <div class="app-bar-shortcut" id="appShortcut" hidden></div>
  </header>
  <div class="app-scrim" id="navScrim" hidden></div>
  <nav class="sidebar" id="sidebar" aria-label="Hauptnavigation"></nav>
  <main class="content" id="content" tabindex="-1"></main>
  <nav class="bottom-nav" id="bottomNav" aria-label="Hauptnavigation"></nav>
  <script type="module" src="/app/app.js"></script>
</body>
</html>`

// setupShellHTML is the onboarding shell, served until setup is complete. Like
// the app shell it only hosts an empty container; the wizard itself is the ES
// module static/app/setup.js (i18n, api.js, shared network panels) — no inline
// script, no hard-coded texts.
const setupShellHTML = `<!doctype html>
<html lang="de" ` + fontAttrsMarker + `>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <link rel="manifest" href="/manifest.webmanifest">
  <link rel="icon" href="/icons/app-icon.svg">
  <link rel="stylesheet" href="/styles/main.css">
  ` + themeHeadMarker + `
  <title>Smartfinch Pi</title>
</head>
<body class="app-body setup-body-shell">
  <header class="app-bar">
    <div class="brand"><img src="/icons/app-icon.svg" alt=""><span>Smartfinch&nbsp;Pi</span></div>
    <div class="app-bar-auth setup-bar-auth" id="appAuth"></div>
  </header>
  <main class="content setup-content" id="setup" tabindex="-1"></main>
  <script type="module" src="/app/setup.js"></script>
</body>
</html>`
