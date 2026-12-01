package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// The server filters visible pages by config.KnownPages, the client builds
// its menu and router from ROUTE_DEFS in nav.js: a page missing on one side
// is either dropped from every preset or shown although no preset names it.
// The menu order is the canonical order of visible_pages.
func TestKnownPagesMatchNavRoutes(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/nav.js")
	if err != nil {
		t.Fatal(err)
	}
	defs := regexp.MustCompile(`(?s)const ROUTE_DEFS = \[(.*?)\n\];`).FindSubmatch(src)
	if defs == nil {
		t.Fatal("ROUTE_DEFS not found in nav.js")
	}
	var ids []string
	for _, m := range regexp.MustCompile(`\{ id: "([a-z]+)"`).FindAllSubmatch(defs[1], -1) {
		ids = append(ids, string(m[1]))
	}
	if got, want := strings.Join(ids, ","), strings.Join(config.KnownPages(), ","); got != want {
		t.Fatalf("nav.js routes %s, config.KnownPages %s", got, want)
	}
}

// preset.js mirrors the preset flags of schema v1.
func TestPresetJSMatchesKnownFlags(t *testing.T) {
	src, err := fs.ReadFile(appAssets, "static/app/preset.js")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)export const FLAGS = \{(.*?)\};`).FindSubmatch(src)
	if block == nil {
		t.Fatal("FLAGS not found in preset.js")
	}
	got := map[string]bool{}
	for _, m := range regexp.MustCompile(`:\s*"([a-z_]+)"`).FindAllSubmatch(block[1], -1) {
		got[string(m[1])] = true
	}
	want := config.KnownPresetFlags()
	if len(got) != len(want) {
		t.Fatalf("preset.js FLAGS %v, config flags %v", got, want)
	}
	for _, flag := range want {
		if !got[flag] {
			t.Fatalf("preset.js FLAGS lacks %q", flag)
		}
	}
}
