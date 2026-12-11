package web

import (
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/birdnet-team/smartfinch-pi/internal/i18n"
	"github.com/birdnet-team/smartfinch-pi/internal/update"
)

// Both shells only host an empty container and load ES modules; texts and
// logic live in static/app (i18n-checked below). The former inline wizard
// script could not be translated or tested and hid broken function calls.
func TestShellsHaveNoInlineScript(t *testing.T) {
	inline := regexp.MustCompile(`<script(?:\s[^>]*)?>\s*[^<\s]`)
	for name, html := range map[string]string{"app": appShellHTML, "setup": setupShellHTML} {
		if inline.MatchString(html) {
			t.Errorf("%s shell contains an inline script", name)
		}
		if !strings.Contains(html, `type="module"`) {
			t.Errorf("%s shell does not load its ES module", name)
		}
	}
}

// Regression: dom.js created <svg> with document.createElement, which yields
// an inert HTML element — every navigation and play icon rendered blank.
func TestDomHelperCreatesSVGInSVGNamespace(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/dom.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "createElementNS") || !strings.Contains(string(src), "http://www.w3.org/2000/svg") {
		t.Fatal("dom.js must create SVG elements with createElementNS in the SVG namespace")
	}
}

// Regression: the global `button` rule (app.css) sets the light on-accent
// text color, so app-shell buttons whose own rule sets only a light
// background rendered white-on-white (species names, period tabs, play
// button, menu icon). Every button class used in the app shell must set its
// own text color.
func TestAppShellButtonClassesSetTextColor(t *testing.T) {
	classes := map[string]bool{}
	firstClass := func(attr string) string { return strings.Fields(attr)[0] }

	jsButton := regexp.MustCompile(`h\("button",\s*\{[^{}]*?class:\s*"([^"]+)"`)
	err := fs.WalkDir(appAssets, "static/app", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") {
			return err
		}
		src, err := fs.ReadFile(appAssets, path)
		if err != nil {
			return err
		}
		for _, m := range jsButton.FindAllStringSubmatch(string(src), -1) {
			classes[firstClass(m[1])] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`<button class="([^"]+)"`).FindAllStringSubmatch(appShellHTML, -1) {
		classes[firstClass(m[1])] = true
	}
	for _, want := range []string{"detection-play", "player-toggle", "segment", "filter-chip", "nav-toggle"} {
		if !classes[want] {
			t.Fatalf("button class %q not found in app sources; update the test", want)
		}
	}

	var css strings.Builder
	err = fs.WalkDir(styleAssets, "static/styles/components", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(styleAssets, path)
		css.Write(src)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	colorDecl := regexp.MustCompile(`(?:^|[;{\s])color\s*:`)
	for class := range classes {
		// Only rules whose selector ENDS with the class count — `.tab.active`
		// or `.tab:hover` must not hide a missing color on the base state.
		rule := regexp.MustCompile(`\.` + regexp.QuoteMeta(class) + `\s*(?:,[^{}]*)?\{([^}]*)\}`)
		found := false
		for _, m := range rule.FindAllStringSubmatch(css.String(), -1) {
			if colorDecl.MatchString(m[1]) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("button class %q has no CSS rule setting `color`; it inherits the global on-accent text color", class)
		}
	}
}

// The wizard (setup.js) is onboarding-only — no dashboard — and its last
// step offers to start the detection, sent along with /api/setup/complete.
func TestSetupWizardIsOnboardingOnlyAndOffersAnalysisStart(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/setup.js")
	if err != nil {
		t.Fatal(err)
	}
	wizard := string(src)
	for _, gone := range []string{"/api/birdnet/detections", "dashboard"} {
		if strings.Contains(strings.ToLower(wizard), gone) {
			t.Errorf("wizard still contains %q", gone)
		}
	}
	for _, want := range []string{
		`id: "startAnalysis"`, "api.completeSetup(startAnalysis.checked)", "buildNetworkPanels({ onboarding: true",
		// F-32: the location step comes before the network steps (joining a
		// WLAN can cut the hotspot connection) and uses the shared map picker.
		`"device", "location", "hotspot"`, "buildLocationPicker(",
	} {
		if !strings.Contains(wizard, want) {
			t.Errorf("wizard is missing %q", want)
		}
	}
}

// Regression: the projector preset shows one page and no menu, so the
// settings were reachable only by typing their address (F-45). The app bar
// carries a host for the shortcut, and the router fills it on every page.
func TestAppShellKeepsSettingsInReach(t *testing.T) {
	if !strings.Contains(appShellHTML, `id="appShortcut"`) {
		t.Error("app shell has no host for the settings shortcut")
	}
	files := map[string][]string{
		"static/app/app.js": {"renderShortcut(appShortcut, routes, route)"},
		"static/app/nav.js": {"export function renderShortcut(", `r.id === "settings"`},
	}
	for name, wants := range files {
		src, err := fs.ReadFile(appAssets, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(src), want) {
				t.Errorf("%s is missing %q", name, want)
			}
		}
	}
}

// Protection levels (F-72) and presets (F-45) are not final: both panels
// carry the note that asks for feedback, and the note links to that tab.
func TestUnfinishedOptionsAskForFeedback(t *testing.T) {
	raw, err := fs.ReadFile(appAssets, "static/app/pages/settings.js")
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout with core.autocrlf has CRLF line endings.
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	body := func(name string) string {
		start := strings.Index(src, "function "+name+"(")
		if start < 0 {
			t.Fatalf("settings.js has no function %s", name)
		}
		rest := src[start:]
		end := strings.Index(rest, "\n}\n")
		if end < 0 {
			t.Fatalf("function %s has no end", name)
		}
		return rest[:end]
	}
	for _, name := range []string{"buildLevelChoice", "loadPresetPanel"} {
		if !strings.Contains(body(name), "previewNote()") {
			t.Errorf("%s does not show previewNote()", name)
		}
	}
	note := body("previewNote")
	for _, want := range []string{`t("settings.preview.note")`, `t("settings.preview.link")`, `"#/settings?tab=feedback"`} {
		if !strings.Contains(note, want) {
			t.Errorf("previewNote is missing %s", want)
		}
	}
}

// The hotspot notice of the captive portal (F-02) sits above the wizard and
// above every app page, and reloads after the click so the system's login
// window checks again. Its button is secondary and does not read like
// finishing the wizard: a primary "Done" above every wizard step was tapped
// by mistake.
func TestPortalNoticeInBothShells(t *testing.T) {
	for _, name := range []string{"static/app/app.js", "static/app/setup.js"} {
		src, err := fs.ReadFile(appAssets, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`import { loadPortalNotice } from "./portal.js";`, "loadPortalNotice().then("} {
			if !strings.Contains(string(src), want) {
				t.Errorf("%s is missing %q", name, want)
			}
		}
	}
	src, err := fs.ReadFile(appAssets, "static/app/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"api.portal()", "api.acceptPortal()", "location.reload()"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("portal.js is missing %q", want)
		}
	}
	if strings.Contains(string(src), `"btn-primary"`) {
		t.Error("portal.js uses btn-primary; the notice must not compete with the wizard's own buttons")
	}
	tr := i18n.New(log.New(io.Discard, "", 0))
	for _, lang := range []string{"en", "de"} {
		accept := tr.Translate(lang, "portal.accept")
		if accept == tr.Translate(lang, "setup.step.finish") || accept == tr.Translate(lang, "setup.complete") {
			t.Errorf("%s: portal.accept %q reads like finishing the setup", lang, accept)
		}
	}
}

// The location map (F-32) must work on the station's hotspot without
// internet and must not send the station's location to a map service: no
// remote URLs in the picker or its data, and the generated data is embedded
// with every layer.
func TestLocationMapIsOffline(t *testing.T) {
	remote := regexp.MustCompile(`(?i)https?://|//[a-z0-9.-]+\.[a-z]{2,}/`)
	for _, name := range []string{"static/app/location-picker.js", "static/app/map-data.js"} {
		src, err := fs.ReadFile(appAssets, name)
		if err != nil {
			t.Fatal(err)
		}
		if m := remote.Find(src); m != nil {
			t.Errorf("%s references a remote resource: %q", name, m)
		}
	}
	data, err := fs.ReadFile(appAssets, "static/app/map-data.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"countries":[[`, `"states":["`, `"rivers":["`, `"lakes":[[`, `"cities":[[`, `"Leipzig"`, `"München","Munich"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("map-data.js is missing %s", want)
		}
	}
}

// What a device keeps for good in its browser (F-69: its own overview and
// start page) goes through home-layout.js alone: one place that catches a
// missing or blocked store, and one place to check what is stored (privacy.md).
func TestOnlyHomeLayoutUsesLocalStorage(t *testing.T) {
	const owner = "static/app/home-layout.js"
	var users []string
	err := fs.WalkDir(appAssets, "static/app", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") {
			return err
		}
		src, err := fs.ReadFile(appAssets, path)
		if err != nil {
			return err
		}
		if strings.Contains(string(src), "localStorage") {
			users = append(users, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0] != owner {
		t.Fatalf("localStorage must appear in %s only (comments count too), found in %v", owner, users)
	}
}

// The feedback tab sends people to the issues of the repository the
// updates come from, and the issue form there has a plain-text field for the
// pasted report, so its "== section ==" lines keep their line breaks (F-84).
func TestFeedbackLinksToRepoIssues(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/pages/settings-feedback.js")
	if err != nil {
		t.Fatal(err)
	}
	want := `"https://github.com/` + update.DefaultRepo + `/issues/new/choose"`
	if !strings.Contains(string(src), want) {
		t.Errorf("settings-feedback.js does not link to %s", want)
	}
	form, err := os.ReadFile(filepath.Join("..", "..", ".github", "ISSUE_TEMPLATE", "problem-report.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"id: report", "render: text"} {
		if !strings.Contains(string(form), s) {
			t.Errorf("problem-report.yml lacks %q", s)
		}
	}
}

// User-visible texts in the app modules come from the i18n bundle (F-30).
// A literal string with words in text/title/placeholder/aria-label or in
// confirm()/alert() means a hard-coded (untranslatable) UI text.
func TestAppHasNoHardcodedUIText(t *testing.T) {
	attr := regexp.MustCompile(`(?:\btext|\balt|\bplaceholder|\btitle|"aria-label")\s*:\s*"([^"]*\p{L}{3,}[^"]*)"`)
	dialog := regexp.MustCompile(`\b(?:confirm|alert)\(\s*"([^"]*)"`)
	var found []string
	err := fs.WalkDir(appAssets, "static/app", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") {
			return err
		}
		src, err := fs.ReadFile(appAssets, path)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{attr, dialog} {
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				found = append(found, path+": "+m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		sort.Strings(found)
		t.Fatalf("hard-coded UI texts (use t()/tf() and the locale files):\n%s", strings.Join(found, "\n"))
	}
}

// Every literal t("…")/tf("…") key used by the app shell must exist in the
// German bundle — otherwise the raw key is what the user reads.
func TestAppI18nKeysExist(t *testing.T) {
	bundle := i18n.New(log.New(io.Discard, "", 0)).GetAll("de")
	keyRe := regexp.MustCompile(`\btf?\("([a-z0-9_.]+)"`)
	var missing []string
	err := fs.WalkDir(appAssets, "static/app", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") {
			return err
		}
		src, err := fs.ReadFile(appAssets, path)
		if err != nil {
			return err
		}
		for _, m := range keyRe.FindAllStringSubmatch(string(src), -1) {
			if strings.HasSuffix(m[1], ".") { // dynamic key prefix, e.g. t("preset." + id)
				continue
			}
			if _, ok := bundle[m[1]]; !ok {
				missing = append(missing, path+": "+m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Keys assembled at runtime (prefix + id) are invisible to the scan above.
	for _, key := range []string{
		"detection.confidence.high", "detection.confidence.medium", "detection.confidence.low",
		"stats.period.daily", "stats.period.weekly", "stats.period.monthly", "stats.period.yearly",
		"calendar.metric.detections", "calendar.metric.species",
		"detections.range.today", "detections.range.yesterday", "detections.range.7d", "detections.range.30d",
		"detections.sort.newest", "detections.sort.oldest", "detections.sort.confidence",
		"species.range.today", "species.range.7d", "species.range.30d", "species.range.year", "species.range.all",
		"species.sort.count", "species.sort.recent", "species.sort.name", "species.sort.first",
		"setup.step.welcome", "setup.step.device", "setup.step.location", "setup.step.hotspot", "setup.step.wifi", "setup.step.finish",
		"setup.intro.device", "setup.intro.location", "setup.intro.hotspot", "setup.intro.wifi",
		"setup.overview.device", "setup.overview.location", "setup.overview.hotspot", "setup.overview.wifi", "setup.overview.finish",
		"setup.summary.hotspot_protected", "setup.summary.hotspot_open",
		"settings.mic.verdict.ok", "settings.mic.verdict.low", "settings.mic.verdict.silent",
		"settings.range.not_expected_hint", "settings.range.not_expected_hint_hidden",
		"detection.group.mammal", "detection.group.insect", "detection.group.amphibian",
		"preset.full", "preset.research", "preset.display", "lang.de", "lang.en",
		"weather.condition.sunny", "weather.condition.partly_cloudy", "weather.condition.cloudy", "weather.condition.rain",
		"weather.condition.snow", "weather.condition.fog", "weather.condition.storm",
		"settings.language.species_option.auto", "settings.language.species_option.de", "settings.language.species_option.en",
		"settings.language.formats_option.auto", "settings.language.formats_option.de", "settings.language.formats_option.us",
		"settings.language.species_missing.de", "settings.language.species_missing.en",
		"settings.theme.system", "settings.theme.light", "settings.theme.dark",
		"settings.power.reboot_confirm", "settings.power.shutdown_confirm",
		"settings.power.reboot_started", "settings.power.shutdown_started",
		"settings.webname.state_starting", "settings.webname.state_published", "settings.webname.state_conflict",
		"settings.webname.state_no_address", "settings.webname.state_unavailable", "settings.webname.state_error",
		"settings.qr.wifi_hint", "settings.qr.wifi_hint_open",
		"settings.update.code.offline", "settings.update.code.clock", "settings.update.code.no_release",
		"settings.update.code.no_binary", "settings.update.code.unavailable", "settings.update.code.checksum",
		"settings.update.code.start_failed", "settings.update.code.busy", "settings.update.code.not_checked",
		"settings.protection.level.view_only", "settings.protection.level.standard",
		"settings.protection.level.research", "settings.protection.level.custom",
		"settings.protection.level.view_only_hint", "settings.protection.level.standard_hint",
		"settings.protection.level.research_hint", "settings.protection.level.custom_hint",
		"settings.protection.area.weather", "settings.protection.area.device_check",
		"settings.protection.area.analysis", "settings.protection.area.detection_delete",
		"settings.security.enabled_notice", "settings.security.changed", "settings.protection.saved",
		"settings.security.weak.sequence", "settings.security.weak.device_name", "settings.security.weak.common",
		"settings.species.source.manual", "settings.species.source.import", "settings.species.source.detection",
		"settings.species.import_reason.never_stored", "settings.species.import_reason.group_off",
		"settings.species.import_reason.duplicate",
		"settings.species.error.allowlist_empty", "settings.species.error.too_many", "settings.species.error.unknown_species",
		"settings.species.error.never_stored", "settings.species.error.invalid_species",
		"settings.species.error.labels_unavailable", "settings.species.error.too_large",
		"settings.report.medium", "settings.report.medium_sd", "settings.report.medium_mmc",
		"settings.report.medium_usb", "settings.report.medium_nvme",
	} {
		if _, ok := bundle[key]; !ok {
			missing = append(missing, "(dynamic): "+key)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("i18n keys used by the app but missing in de.json:\n%s", strings.Join(missing, "\n"))
	}
}

// Field report: switching the statistics period showed "Fehler: Failed to
// fetch" — the browser's text for a dropped connection (service restart,
// hotspot/Wi-Fi gone for a moment). Reads are retried once and the error is
// tagged so pages explain it instead of showing the raw browser message.
func TestAPILayerRetriesReadsAndTagsNetworkErrors(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/api.js")
	if err != nil {
		t.Fatal(err)
	}
	api := string(src)
	for _, want := range []string{
		`if (method === "GET" || method === "HEAD")`,
		`err.code = "network";`,
		"const res = await send(path, opts, method);",
	} {
		if !strings.Contains(api, want) {
			t.Errorf("api.js is missing %q", want)
		}
	}
	i18nSrc, err := fs.ReadFile(appAssets, "static/app/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(i18nSrc), `err.code === "network"`) {
		t.Error("errorText must translate network errors")
	}
}

// Field report (F-26 import preview): a part that does not apply was passed
// as null to the native Element.append(), which printed "null" on the page.
// Optional children go through h() or appendChildren() (dom.js), which skip
// null; a direct argument "cond ? … : null" of .append() is the bug.
func TestNativeAppendGetsNoNullChild(t *testing.T) {
	var found []string
	err := fs.WalkDir(appAssets, "static/app", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") {
			return err
		}
		src, err := fs.ReadFile(appAssets, path)
		if err != nil {
			return err
		}
		for _, args := range nativeAppendArgs(string(src)) {
			for _, arg := range args {
				if strings.HasSuffix(strings.TrimSpace(arg), ": null") {
					found = append(found, path+": "+strings.TrimSpace(arg))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("native append() with a null child (use appendChildren or h()):\n%s", strings.Join(found, "\n"))
	}
}

// nativeAppendArgs returns the top-level arguments of every ".append(" and
// ".prepend(" call in src. Strings are skipped; brackets nest.
func nativeAppendArgs(src string) [][]string {
	var calls [][]string
	for _, name := range []string{".append(", ".prepend("} {
		for i := 0; ; {
			k := strings.Index(src[i:], name)
			if k < 0 {
				break
			}
			start := i + k + len(name)
			var args []string
			depth, from := 0, start
			for j := start; j < len(src); j++ {
				c := src[j]
				switch c {
				case '"', '\'', '`':
					for j++; j < len(src) && src[j] != c; j++ {
						if src[j] == '\\' {
							j++
						}
					}
				case '(', '[', '{':
					depth++
				case ')', ']', '}':
					if depth == 0 {
						args = append(args, src[from:j])
						j = len(src)
						continue
					}
					depth--
				case ',':
					if depth == 0 {
						args = append(args, src[from:j])
						from = j + 1
					}
				}
			}
			calls = append(calls, args)
			i = start
		}
	}
	return calls
}
