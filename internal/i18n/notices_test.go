package i18n

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every device notice code (F-83) raised in the Go sources needs a text,
// else the settings page shows the bare code. The codes are read from the
// sources, so a new notice without a translation fails here.
func TestNoticeCodesAreTranslated(t *testing.T) {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`(?:"(?:info|warning|error)"|Notice(?:Info|Warning|Error)), "([a-z_]+)"`),
		regexp.MustCompile(`Code: "([a-z_]+)"`),
		regexp.MustCompile(`\{"(wifi_watchdog_[a-z_]+)", Notice`),
		regexp.MustCompile(`return "(update_[a-z_]+)"`),
	}
	var files []string
	for _, dir := range []string{"../system", "../birdnet", "../update"} {
		matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	files = append(files, "../../main.go")

	codes := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range patterns {
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				codes[m[1]] = true
			}
		}
	}
	if len(codes) < 20 {
		t.Fatalf("found only %d notice codes, the patterns no longer match the sources: %v", len(codes), codes)
	}
	tr := New(log.New(io.Discard, "", 0))
	for code := range codes {
		key := "settings.notices." + code
		if _, ok := tr.languages["de"][key]; !ok {
			t.Errorf("notice code %q has no text (%s)", code, key)
		}
	}
}
