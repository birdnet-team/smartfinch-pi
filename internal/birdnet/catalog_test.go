package birdnet

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeCatalogLabels writes the label files the F-26 tests share.
func writeCatalogLabels(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	de := strings.Join([]string{
		"Turdus merula_Amsel", "Parus major_Kohlmeise", "Cyanistes caeruleus_Blaumeise",
		"Luscinia svecica_Blaukehlchen", "Erithacus rubecula_Rotkehlchen", "Canis lupus_Wolf",
		"Human vocal_Menschliche Stimme", "Engine_Motor",
	}, "\n")
	en := strings.Join([]string{
		"Turdus merula_Eurasian Blackbird", "Parus major_Great Tit", "Cyanistes caeruleus_Eurasian Blue Tit",
		"Luscinia svecica_Bluethroat", "Erithacus rubecula_European Robin", "Canis lupus_Gray Wolf",
		"Human vocal_Human vocal", "Engine_Engine",
	}, "\n")
	for name, body := range map[string]string{"de.txt": de, "en_us.txt": en} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	c := NewSpeciesNames(writeCatalogLabels(t), log.New(io.Discard, "", 0)).Catalog()
	if c == nil {
		t.Fatal("catalog is nil")
	}
	return c
}

func sciNames(entries []CatalogEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.ScientificName)
	}
	return out
}

func TestFoldSpeciesName(t *testing.T) {
	for in, want := range map[string]string{
		"Grünfink":          "gruenfink",
		" Rotkehlchen ":     "rotkehlchen",
		"Weißstorch":        "weissstorch",
		"Cetti's Warbler":   "cettis warbler",
		"Black-headed Gull": "black headed gull",
		"Turdus  merula":    "turdus merula",
		"Rüppell's Warbler": "rueppells warbler",
		"Pájaro":            "pajaro",
	} {
		if got := FoldSpeciesName(in); got != want {
			t.Errorf("FoldSpeciesName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCatalogBuildsUnionSortedWithGroups(t *testing.T) {
	c := testCatalog(t)
	if c.Len() != 8 {
		t.Fatalf("len = %d, want 8", c.Len())
	}
	names := sciNames(c.Entries)
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("entries not sorted: %v", names)
		}
	}
	e, ok := c.Lookup("Canis lupus")
	if !ok || e.Group != GroupMammal || e.NameDE != "Wolf" || e.NameEN != "Gray Wolf" {
		t.Fatalf("Canis lupus = %+v, %v", e, ok)
	}
	var nilCatalog *Catalog
	if nilCatalog.Len() != 0 {
		t.Fatal("nil catalog must have length 0")
	}
	if (*SpeciesNames)(nil).Catalog() != nil {
		t.Fatal("nil SpeciesNames must return a nil catalog")
	}
	if NewSpeciesNames(t.TempDir(), log.New(io.Discard, "", 0)).Catalog() != nil {
		t.Fatal("no label files must return a nil catalog")
	}
}

func TestCatalogSearchRanking(t *testing.T) {
	c := testCatalog(t)
	birdsOnly := func(g TaxonGroup) bool { return GroupFilter{}.Keeps(g) }
	withMammals := func(g TaxonGroup) bool { return GroupFilter{Mammals: true}.Keeps(g) }
	for _, tc := range []struct {
		q     string
		limit int
		keep  func(TaxonGroup) bool
		want  []string
	}{
		{"a", 20, birdsOnly, nil},
		{"amsel", 20, birdsOnly, []string{"Turdus merula"}},
		{"blau", 20, birdsOnly, []string{"Luscinia svecica", "Cyanistes caeruleus"}},
		{"parus", 20, birdsOnly, []string{"Parus major"}},
		{"meise", 20, birdsOnly, []string{"Cyanistes caeruleus", "Parus major"}},
		{"wolf", 20, birdsOnly, nil},
		{"wolf", 20, withMammals, []string{"Canis lupus"}},
		{"motor", 20, withMammals, nil},
		{"blau", 1, birdsOnly, []string{"Luscinia svecica"}},
	} {
		got := sciNames(c.Search(tc.q, "de", tc.limit, tc.keep))
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Search(%q, limit %d) = %v, want %v", tc.q, tc.limit, got, tc.want)
		}
	}
	// English ordering and names.
	if got := sciNames(c.Search("tit", "en", 20, birdsOnly)); !reflect.DeepEqual(got, []string{"Cyanistes caeruleus", "Parus major"}) {
		t.Errorf("Search(tit, en) = %v", got)
	}
}

func TestCatalogLookup(t *testing.T) {
	c := testCatalog(t)
	if e, ok := c.Lookup("Turdus merula"); !ok || e.ScientificName != "Turdus merula" {
		t.Fatalf("exact lookup = %+v, %v", e, ok)
	}
	if e, ok := c.Lookup("turdus  MERULA"); !ok || e.ScientificName != "Turdus merula" {
		t.Fatalf("folded lookup = %+v, %v", e, ok)
	}
	if _, ok := c.Lookup("Amsel"); ok {
		t.Fatal("Lookup must not match common names")
	}
}

func TestResolveSpeciesLines(t *testing.T) {
	c := testCatalog(t)
	text := "FEFF# Liste\n\nTurdus merula_Eurasian Blackbird\nparus major\nAmsel\nBlaumeise;Cyanistes caeruleus\nRotkehlchen\tErithacus rubecula\nGibtsnicht\nCanis lupus_Gray Wolf\n"
	got := ResolveSpeciesLines(text, c)
	want := []ResolvedLine{
		{Line: 3, Input: "Turdus merula_Eurasian Blackbird", ScientificName: "Turdus merula"},
		{Line: 4, Input: "parus major", ScientificName: "Parus major"},
		{Line: 5, Input: "Amsel", ScientificName: "Turdus merula", Duplicate: true},
		{Line: 6, Input: "Blaumeise;Cyanistes caeruleus", ScientificName: "Cyanistes caeruleus"},
		{Line: 7, Input: "Rotkehlchen\tErithacus rubecula", ScientificName: "Erithacus rubecula"},
		{Line: 8, Input: "Gibtsnicht", ScientificName: ""},
		{Line: 9, Input: "Canis lupus_Gray Wolf", ScientificName: "Canis lupus"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	// The part after the separator is tried as a common name.
	if r := ResolveSpeciesLines("Unbekannt, Great Tit\r\n", c); len(r) != 1 || r[0].ScientificName != "Parus major" {
		t.Fatalf("second part not matched: %+v", r)
	}
	long := strings.Repeat("x", 150)
	if r := ResolveSpeciesLines(long, c); len(r) != 1 || len([]rune(r[0].Input)) != 100 {
		t.Fatalf("input not cut to 100 runes: %+v", r)
	}
}

func TestResolveSpeciesLinesWithoutCatalog(t *testing.T) {
	got := ResolveSpeciesLines("Turdus merula\na|b\n", nil)
	if len(got) != 2 || got[0].ScientificName != "Turdus merula" || got[1].ScientificName != "" {
		t.Fatalf("got %+v", got)
	}
}
