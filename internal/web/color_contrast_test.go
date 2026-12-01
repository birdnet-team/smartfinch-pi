package web

import (
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The light scheme is the palette plus the role files, in the order main.css
// imports them; the dark scheme adds theme-dark.css, which the shells link
// after main.css.
var (
	lightSchemeFiles = []string{"themes/theme-light.css", "tokens/color-semantic.css", "tokens/color-component-aliases.css"}
	darkSchemeFiles  = append(append([]string{}, lightSchemeFiles...), "themes/theme-dark.css")
)

// Every text role must stay readable in both schemes (WCAG AA, 4.5:1) on
// the surfaces it is drawn on; outlines, switch thumbs and status dots need
// 3:1 (non-text contrast).
func TestColorRolesMeetContrastInBothThemes(t *testing.T) {
	surfaces := []string{"--color-background-primary", "--color-background-surface", "--color-background-surface-subtle", "--color-background-surface-strong"}
	onAnySurface := []string{
		"--color-text-emphasis", "--color-text-primary", "--color-text-subtle", "--color-text-muted",
		"--color-accent", "--color-status-success", "--color-status-warning", "--color-status-danger", "--color-status-info",
	}
	type pair struct{ fg, bg string }
	var text []pair
	for _, fg := range onAnySurface {
		for _, bg := range surfaces {
			text = append(text, pair{fg, bg})
		}
	}
	text = append(text,
		pair{"--color-text-on-accent", "--color-accent"},
		pair{"--color-text-on-accent", "--color-accent-strong"},
		pair{"--color-on-accent-soft", "--color-accent-soft"},
		pair{"--color-status-success", "--color-background-success"},
		pair{"--color-text-primary", "--color-background-success"}, // connected WLAN row
		pair{"--color-text-muted", "--color-background-success"},
		pair{"--color-status-warning", "--color-background-warning"},
		pair{"--color-on-background-warning", "--color-background-warning"},
		pair{"--color-text-muted", "--color-background-warning"},
		pair{"--color-status-danger", "--color-background-danger"},
		pair{"--color-on-background-danger", "--color-background-danger"},
		pair{"--color-text-muted", "--color-background-danger"}, // log time
		pair{"--color-status-info", "--color-background-info"},
		pair{"--color-background-surface", "--color-text-primary"}, // map wheel hint (inverse)
		pair{"--color-map-label", "--color-map-land"},
		pair{"--color-text-muted", "--color-map-land"}, // map attribution
		pair{"--color-spectrogram-text", "--color-spectrogram-bg"},
		pair{"--color-on-highlight", "--color-highlight"}, // "neu", live badge (F-81)
		pair{"--color-on-highlight", "--color-highlight-soft"},
		pair{"--color-on-segment-selected", "--color-segment-selected"}, // segmented control (F-81)
		pair{"--color-on-heat-low", "--color-heat-1"},                   // heatmap counts (F-58)
		pair{"--color-on-heat-low", "--color-heat-2"},
		pair{"--color-on-heat-low", "--color-heat-3"},
		pair{"--color-on-heat-high", "--color-heat-4"},
		pair{"--color-on-heat-high", "--color-heat-5"},
		pair{"--color-on-heat-high", "--color-heat-6"},
	)
	nonText := []pair{
		{"--color-border-default", "--color-background-surface"}, // switch, segmented button
		{"--color-border-default", "--color-background-surface-strong"},
		{"--color-accent", "--color-accent-soft"}, // switch thumb on its track
		{"--color-status-warning-fill", "--color-background-surface-subtle"},
		{"--color-text-disabled", "--color-background-surface-subtle"}, // stopped dot
		{"--color-map-marker", "--color-map-land"},
		{"--color-map-marker", "--color-map-sea"},
		{"--color-qr-module", "--color-qr-background"},          // QR codes (F-55)
		{"--color-chart-compare", "--color-background-surface"}, // hour bars (F-79): step line
		{"--color-chart-compare", "--color-spark-day"},
		{"--color-chart-compare", "--color-spark-night"},
		{"--color-accent", "--color-spark-day"}, // hour bars on their day and night columns
		{"--color-accent", "--color-spark-night"},
		{"--color-playhead", "--color-spectrogram-bg"},          // player (F-81): playhead on the image
		{"--color-accent", "--color-background-surface-strong"}, // progress bars on their track
	}
	// The ring around tonal fills only shows in the dark scheme; in the light
	// one it is the fill itself.
	darkNonText := []pair{
		{"--color-accent-soft-border", "--color-background-primary"},
	}

	for _, scheme := range []struct {
		name  string
		files []string
	}{{"light", lightSchemeFiles}, {"dark", darkSchemeFiles}} {
		tokens := readCSSTokens(t, scheme.files...)
		lowest, lowestPair := math.Inf(1), pair{}
		check := func(p pair, min float64) {
			ratio := contrastRatio(t, tokens, p.fg, p.bg)
			if ratio < min {
				t.Errorf("%s: %s on %s is %.2f:1, want at least %.1f:1", scheme.name, p.fg, p.bg, ratio, min)
			}
			if min == 4.5 && ratio < lowest {
				lowest, lowestPair = ratio, p
			}
		}
		for _, p := range text {
			check(p, 4.5)
		}
		for _, p := range nonText {
			check(p, 3)
		}
		if scheme.name == "dark" {
			for _, p := range darkNonText {
				check(p, 3)
			}
		}
		t.Logf("%s: lowest text contrast %.2f:1 (%s on %s)", scheme.name, lowest, lowestPair.fg, lowestPair.bg)
	}
}

// The dark file must really be a dark scheme, win over the role files, and
// match the title-bar colors the shells announce in their theme-color meta.
func TestDarkThemeOverridesRolesAndMatchesThemeColor(t *testing.T) {
	light := readCSSTokens(t, lightSchemeFiles...)
	dark := readCSSTokens(t, darkSchemeFiles...)

	if got := resolveCSSColor(t, light, "--color-background-header"); got != colorThemeBar {
		t.Errorf("light app bar is %s, colorThemeBar is %s", got, colorThemeBar)
	}
	if got := resolveCSSColor(t, light, "--color-background-primary"); got != colorManifestBackground {
		t.Errorf("light page background is %s, colorManifestBackground is %s", got, colorManifestBackground)
	}
	if got := resolveCSSColor(t, dark, "--color-background-header"); got != colorThemeBarDark {
		t.Errorf("dark app bar is %s, colorThemeBarDark is %s", got, colorThemeBarDark)
	}
	if l := relativeLuminance(t, resolveCSSColor(t, dark, "--color-background-primary")); l > 0.02 {
		t.Errorf("dark page background has luminance %.3f; theme-dark.css does not override the surfaces", l)
	}

	// Same specificity (:root): only the later rule wins. main.css imports
	// the light files in order; the shells link the dark file after it.
	mainCSS, err := fs.ReadFile(styleAssets, "static/styles/main.css")
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, name := range lightSchemeFiles {
		i := strings.Index(string(mainCSS), name)
		if i < 0 {
			t.Fatalf("main.css does not import %s", name)
		}
		if i < last {
			t.Errorf("main.css imports %s too early", name)
		}
		last = i
	}
	if strings.Contains(string(mainCSS), "theme-dark.css") {
		t.Error("main.css imports theme-dark.css; the shells link it with a media attribute instead")
	}
	for _, shell := range []string{appShellHTML, setupShellHTML} {
		html := shellHTML(shell, appearance{})
		main, dark := strings.Index(html, `href="/styles/main.css"`), strings.Index(html, `href="/styles/themes/theme-dark.css"`)
		if main < 0 || dark < main {
			t.Errorf("shell must link theme-dark.css after main.css (main at %d, dark at %d)", main, dark)
		}
	}
}

// Components take colors from role tokens only: a hex or rgb value, or a
// palette step like --color-yellow-900, would stay the same in the dark
// scheme.
func TestComponentStylesUseRoleTokensOnly(t *testing.T) {
	forbidden := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(|var\(--color-(?:(?:gray|night|accent|sun|green|yellow|red)-\d+|white|black)\)`)
	err := fs.WalkDir(styleAssets, "static/styles/components", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(styleAssets, path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(src), "\n") {
			if m := forbidden.FindString(line); m != "" {
				t.Errorf("%s:%d uses %q; use a role token from color-semantic.css instead", path, i+1, m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// readCSSTokens collects the custom properties of the given style files;
// later files override earlier ones, as in the cascade.
func readCSSTokens(t *testing.T, files ...string) map[string]string {
	t.Helper()
	comment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	decl := regexp.MustCompile(`(--[a-z0-9-]+)\s*:\s*([^;]+);`)
	tokens := map[string]string{}
	for _, name := range files {
		src, err := fs.ReadFile(styleAssets, "static/styles/"+name)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range decl.FindAllStringSubmatch(comment.ReplaceAllString(string(src), ""), -1) {
			tokens[m[1]] = strings.TrimSpace(m[2])
		}
	}
	return tokens
}

// resolveCSSColor follows var() references down to a hex color.
func resolveCSSColor(t *testing.T, tokens map[string]string, name string) string {
	t.Helper()
	ref := regexp.MustCompile(`^var\((--[a-z0-9-]+)\)$`)
	value := name
	for depth := 0; ; depth++ {
		if depth > 10 {
			t.Fatalf("%s: var() chain too deep", name)
		}
		next, ok := tokens[value]
		if !ok {
			t.Fatalf("%s: token %s is not defined", name, value)
		}
		if m := ref.FindStringSubmatch(next); m != nil {
			value = m[1]
			continue
		}
		if !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(next) {
			t.Fatalf("%s resolves to %q, want a #rrggbb color", name, next)
		}
		return strings.ToLower(next)
	}
}

func contrastRatio(t *testing.T, tokens map[string]string, fg, bg string) float64 {
	t.Helper()
	a := relativeLuminance(t, resolveCSSColor(t, tokens, fg))
	b := relativeLuminance(t, resolveCSSColor(t, tokens, bg))
	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
}

// relativeLuminance follows WCAG 2.x for an sRGB #rrggbb color.
func relativeLuminance(t *testing.T, hex string) float64 {
	t.Helper()
	var channel [3]float64
	for i := range channel {
		v, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatal(fmt.Errorf("color %s: %w", hex, err))
		}
		c := float64(v) / 255
		if c <= 0.04045 {
			channel[i] = c / 12.92
		} else {
			channel[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*channel[0] + 0.7152*channel[1] + 0.0722*channel[2]
}
