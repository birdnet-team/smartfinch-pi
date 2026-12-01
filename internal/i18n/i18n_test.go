package i18n

import (
	"io"
	"log"
	"sort"
	"testing"
)

// Every shipped language must define exactly the same keys; a key missing in
// one language shows up as the raw key in that UI.
func TestLocalesDefineTheSameKeys(t *testing.T) {
	tr := New(log.New(io.Discard, "", 0))
	de, en := tr.languages["de"], tr.languages["en"]
	if len(de) == 0 || len(en) == 0 {
		t.Fatalf("locales not loaded: de=%d en=%d", len(de), len(en))
	}
	var onlyDE, onlyEN []string
	for k := range de {
		if _, ok := en[k]; !ok {
			onlyDE = append(onlyDE, k)
		}
	}
	for k := range en {
		if _, ok := de[k]; !ok {
			onlyEN = append(onlyEN, k)
		}
	}
	sort.Strings(onlyDE)
	sort.Strings(onlyEN)
	if len(onlyDE) > 0 || len(onlyEN) > 0 {
		t.Fatalf("locale keys differ: only in de=%v, only in en=%v", onlyDE, onlyEN)
	}
}
