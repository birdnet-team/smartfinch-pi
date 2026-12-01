package web

// Mirrors the page background token (--color-background-primary /
// --color-background-header in static/styles): the browser and PWA title
// bar blend into the app bar instead of framing it in a second color. The
// dark value is the one from themes/theme-dark.css; the manifest takes a
// single color, so it keeps the light one (color_contrast_test.go checks
// both against the CSS).
const (
	colorManifestBackground = "#f6f4ee"
	colorThemeBar           = "#f6f4ee"
	colorThemeBarDark       = "#15120f"
	colorIconInk            = "#17201c"
	colorIconWave           = "#0b7189"
)
