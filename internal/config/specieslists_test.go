package config

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var speciesTestNow = time.Date(2026, 11, 24, 8, 0, 0, 0, time.FixedZone("CET", 3600))

func TestNormalizeSpeciesListsZeroValue(t *testing.T) {
	var l SpeciesLists
	NormalizeSpeciesLists(&l, speciesTestNow)
	if l.Mode != SpeciesModeAll {
		t.Fatalf("mode = %q, want all", l.Mode)
	}
	if l.Allow == nil || l.Block == nil || len(l.Allow) != 0 || len(l.Block) != 0 {
		t.Fatalf("lists = %#v / %#v, want empty non-nil slices", l.Allow, l.Block)
	}
}

func TestNormalizeSpeciesListsRepairsEntries(t *testing.T) {
	first := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	l := SpeciesLists{
		Mode: "whitelist",
		Block: []SpeciesListEntry{
			{ScientificName: "  Turdus merula ", AddedAt: first, Source: SpeciesSourceDetection},
			{ScientificName: ""},
			{ScientificName: "a|b"},
			{ScientificName: "a/b"},
			{ScientificName: "Turdus merula_Amsel"},
			{ScientificName: "Turdus\x00merula"},
			{ScientificName: strings.Repeat("a", 101)},
			{ScientificName: "\xff"},
			{ScientificName: "Turdus merula", AddedAt: speciesTestNow, Source: SpeciesSourceImport},
			{ScientificName: "Parus major", Source: "foo"},
		},
	}
	NormalizeSpeciesLists(&l, speciesTestNow)
	if l.Mode != SpeciesModeAll {
		t.Fatalf("mode = %q, want all", l.Mode)
	}
	if len(l.Block) != 2 {
		t.Fatalf("block = %#v, want 2 entries", l.Block)
	}
	if got := l.Block[0]; got.ScientificName != "Turdus merula" || !got.AddedAt.Equal(first) || got.Source != SpeciesSourceDetection {
		t.Fatalf("first entry = %#v, want the trimmed first duplicate", got)
	}
	got := l.Block[1]
	if got.ScientificName != "Parus major" || got.Source != SpeciesSourceManual {
		t.Fatalf("second entry = %#v, want Parus major from manual", got)
	}
	if !got.AddedAt.Equal(speciesTestNow) || got.AddedAt.Location() != time.UTC {
		t.Fatalf("added_at = %v, want now in UTC", got.AddedAt)
	}
}

func TestNormalizeSpeciesListsCapsEntries(t *testing.T) {
	var l SpeciesLists
	for i := 0; i < MaxSpeciesListEntries+1; i++ {
		l.Allow = append(l.Allow, SpeciesListEntry{ScientificName: fmt.Sprintf("Species %04d", i)})
	}
	NormalizeSpeciesLists(&l, speciesTestNow)
	if len(l.Allow) != MaxSpeciesListEntries {
		t.Fatalf("len = %d, want %d", len(l.Allow), MaxSpeciesListEntries)
	}
	if l.Allow[0].ScientificName != "Species 0000" || l.Allow[MaxSpeciesListEntries-1].ScientificName != "Species 0999" {
		t.Fatalf("kept %q … %q, want the first 1000", l.Allow[0].ScientificName, l.Allow[MaxSpeciesListEntries-1].ScientificName)
	}
}

func TestNormalizeSpeciesListsEmptyAllowlistFallsBack(t *testing.T) {
	empty := SpeciesLists{Mode: SpeciesModeAllowlist}
	NormalizeSpeciesLists(&empty, speciesTestNow)
	if empty.Mode != SpeciesModeAll {
		t.Fatalf("empty allowlist mode = %q, want all", empty.Mode)
	}
	one := SpeciesLists{Mode: SpeciesModeAllowlist, Allow: []SpeciesListEntry{{ScientificName: "Turdus merula"}}}
	NormalizeSpeciesLists(&one, speciesTestNow)
	if one.Mode != SpeciesModeAllowlist {
		t.Fatalf("mode = %q, want allowlist", one.Mode)
	}
}

func TestStoreLoadsConfigWithoutSpeciesLists(t *testing.T) {
	path := writeConfigFile(t, t.TempDir(), fmt.Sprintf(`{"version": %d, "runtime": {"record_seconds": 15}}`, CurrentVersion))
	store := NewStore(path)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	l := cfg.Runtime.SpeciesLists
	if l.Mode != SpeciesModeAll || l.Allow == nil || l.Block == nil || len(l.Allow)+len(l.Block) != 0 {
		t.Fatalf("species lists = %#v, want mode all and empty lists", l)
	}

	added := time.Date(2026, 11, 24, 8, 5, 0, 0, time.UTC)
	if _, err := store.Save(func(c *Config) error {
		c.Runtime.SpeciesLists.Block = append(c.Runtime.SpeciesLists.Block,
			SpeciesListEntry{ScientificName: "Strix aluco", AddedAt: added, Source: SpeciesSourceDetection})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err = store.Load()
	if err != nil {
		t.Fatal(err)
	}
	block := cfg.Runtime.SpeciesLists.Block
	if len(block) != 1 || block[0].ScientificName != "Strix aluco" || !block[0].AddedAt.Equal(added) || block[0].Source != SpeciesSourceDetection {
		t.Fatalf("block = %#v, want the saved entry", block)
	}
}

func TestDefaultConfigHasEmptySpeciesLists(t *testing.T) {
	l := DefaultConfig(speciesTestNow).Runtime.SpeciesLists
	if l.Mode != SpeciesModeAll || l.Allow == nil || l.Block == nil {
		t.Fatalf("default species lists = %#v", l)
	}
}
