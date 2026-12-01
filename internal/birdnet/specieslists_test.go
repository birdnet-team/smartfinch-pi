package birdnet

import (
	"fmt"
	"io"
	"log"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

func newSpeciesTestManager() *Manager {
	return NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
}

func speciesSetOf(names ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, n := range names {
		set[n] = struct{}{}
	}
	return set
}

func keptNames(items []Detection) map[string]bool {
	names := map[string]bool{}
	for _, d := range items {
		names[d.ScientificName] = true
	}
	return names
}

func TestSpeciesFilterVerdict(t *testing.T) {
	block := speciesSetOf("Parus major")
	allowlist := SpeciesFilter{AllowOnly: true, Allow: speciesSetOf("Turdus merula", "Parus major"), Block: block}
	for _, tc := range []struct {
		name   string
		filter SpeciesFilter
		sci    string
		want   string
	}{
		{"all without blocks", SpeciesFilter{}, "Turdus merula", ""},
		{"blocked", SpeciesFilter{Block: block}, "Parus major", SpeciesBlocked},
		{"all, other species", SpeciesFilter{Block: block}, "Turdus merula", ""},
		{"allowlist listed", allowlist, "Turdus merula", ""},
		{"allowlist unlisted", allowlist, "Pica pica", SpeciesNotAllowed},
		{"allowlist listed and blocked", allowlist, "Parus major", SpeciesBlocked},
		{"allowlist empty name", allowlist, "", SpeciesNotAllowed},
		{"all empty name with blocks", SpeciesFilter{Block: speciesSetOf("Parus major", "")}, "", ""},
	} {
		if got := tc.filter.Verdict(tc.sci); got != tc.want {
			t.Errorf("%s: Verdict(%q) = %q, want %q", tc.name, tc.sci, got, tc.want)
		}
	}
}

func TestSpeciesFilterFromConfigNeedsAllowEntries(t *testing.T) {
	rt := config.RuntimeConfig{SpeciesLists: config.SpeciesLists{Mode: config.SpeciesModeAllowlist}}
	f := SpeciesFilterFromConfig(rt)
	if f.AllowOnly || f.Active() {
		t.Fatalf("allowlist without entries must not filter: %+v", f)
	}
	rt.SpeciesLists.Allow = []config.SpeciesListEntry{{ScientificName: "Turdus merula"}}
	rt.SpeciesLists.Block = []config.SpeciesListEntry{{ScientificName: "Parus major"}}
	f = SpeciesFilterFromConfig(rt)
	if !f.AllowOnly || len(f.Allow) != 1 || len(f.Block) != 1 {
		t.Fatalf("filter = %+v, want allow-only with one entry per list", f)
	}
	rt.SpeciesLists.Mode = config.SpeciesModeAll
	if f = SpeciesFilterFromConfig(rt); f.AllowOnly || f.Allow != nil {
		t.Fatalf("mode all must ignore the allow list: %+v", f)
	}
}

func TestSelectDetectionsDropsBlockedSpecies(t *testing.T) {
	m := newSpeciesTestManager()
	now := time.Now().UTC()
	cfg := RuntimeConfig{Species: SpeciesFilter{Block: speciesSetOf("Parus major")}}
	got := m.selectDetections([]Detection{
		det("Turdus merula", 0.9, now, 0),
		det("Parus major", 0.8, now, 3),
		det("Erithacus rubecula", 0.85, now, 6),
	}, cfg)
	names := keptNames(got)
	if len(got) != 2 || !names["Turdus merula"] || !names["Erithacus rubecula"] {
		t.Fatalf("kept %v, want blackbird and robin", names)
	}
	st := m.Status()
	if st.SpeciesListFilteredDetections != 1 || st.FilteredDetections != 0 {
		t.Fatalf("counters: species lists %d, group %d; want 1 and 0", st.SpeciesListFilteredDetections, st.FilteredDetections)
	}
}

func TestSelectDetectionsAllowlistKeepsListedOnly(t *testing.T) {
	m := newSpeciesTestManager()
	now := time.Now().UTC()
	cfg := RuntimeConfig{Species: SpeciesFilter{AllowOnly: true, Allow: speciesSetOf("Turdus merula")}}
	got := m.selectDetections([]Detection{
		det("Turdus merula", 0.9, now, 0),
		det("Parus major", 0.8, now, 3),
		det("Erithacus rubecula", 0.85, now, 6),
	}, cfg)
	if len(got) != 1 || got[0].ScientificName != "Turdus merula" {
		t.Fatalf("kept %v, want only the blackbird", keptNames(got))
	}
	if st := m.Status(); st.SpeciesListFilteredDetections != 2 {
		t.Fatalf("species list counter = %d, want 2", st.SpeciesListFilteredDetections)
	}
}

// R3: the lists run before the range filter, so a blocked species does not
// count as "not expected here".
func TestSelectDetectionsSpeciesListsRunBeforeRangeFilter(t *testing.T) {
	m := newSpeciesTestManager()
	m.SetSpeciesLister(&fakeLister{species: []string{"Turdus merula", "Parus major"}})
	cfg := RuntimeConfig{Range: berlin, Species: SpeciesFilter{Block: speciesSetOf("Parus major")}}
	at := time.Date(2026, 5, 10, 6, 0, 0, 0, time.Local)
	got := m.selectDetections([]Detection{
		det("Turdus merula", 0.9, at, 0),
		det("Parus major", 0.8, at, 3),
		det("Pica pica", 0.85, at, 6),
	}, cfg)
	if len(got) != 1 || got[0].ScientificName != "Turdus merula" {
		t.Fatalf("kept %v, want only the blackbird", keptNames(got))
	}
	st := m.Status()
	if st.SpeciesListFilteredDetections != 1 || st.RangeFilteredDetections != 1 {
		t.Fatalf("counters: species lists %d, range %d; want 1 and 1", st.SpeciesListFilteredDetections, st.RangeFilteredDetections)
	}
}

func TestDroppedSpeciesDoNotStartCooldown(t *testing.T) {
	m := newSpeciesTestManager()
	t0 := time.Date(2026, 10, 20, 22, 0, 0, 0, time.UTC)
	blocked := RuntimeConfig{RepeatCooldownSeconds: 60, Species: SpeciesFilter{Block: speciesSetOf("Turdus merula")}}
	if got := m.selectDetections([]Detection{det("Turdus merula", 0.9, t0, 0)}, blocked); len(got) != 0 {
		t.Fatalf("blocked blackbird kept: %+v", got)
	}
	open := RuntimeConfig{RepeatCooldownSeconds: 60}
	if got := m.selectDetections([]Detection{det("Turdus merula", 0.9, t0.Add(10*time.Second), 0)}, open); len(got) != 1 {
		t.Fatalf("after unblocking, kept %d detections, want 1 (the drop must not start the cooldown)", len(got))
	}
}

func TestSpeciesListDropsAggregatesAndIsBounded(t *testing.T) {
	m := newSpeciesTestManager()
	t0 := time.Date(2026, 11, 24, 6, 0, 0, 0, time.UTC)
	f := SpeciesFilter{Block: speciesSetOf("Strix aluco")}
	m.filterBySpeciesLists([]Detection{det("Strix aluco", 0.4, t0.Add(time.Minute), 0)}, f)
	m.filterBySpeciesLists([]Detection{det("Strix aluco", 0.7, t0, 0)}, f)
	since, drops := m.SpeciesListDrops()
	if since.IsZero() {
		t.Fatal("droppedSince is zero")
	}
	if len(drops) != 1 {
		t.Fatalf("drops = %+v, want one species", drops)
	}
	d := drops[0]
	if d.Count != 2 || d.MaxConfidence != 0.7 || !d.LastAt.Equal(t0.Add(time.Minute)) || d.Verdict != SpeciesBlocked {
		t.Fatalf("drop = %+v, want count 2, max 0.7, last at the later time, blocked", d)
	}

	m = newSpeciesTestManager()
	allow := SpeciesFilter{AllowOnly: true, Allow: speciesSetOf("Turdus merula")}
	for i := 0; i < maxSpeciesDrops+1; i++ {
		m.filterBySpeciesLists([]Detection{det(fmt.Sprintf("Species %04d", i), 0.8, t0.Add(time.Duration(i)*time.Second), 0)}, allow)
	}
	_, drops = m.SpeciesListDrops()
	if len(drops) != maxSpeciesDrops {
		t.Fatalf("len = %d, want %d", len(drops), maxSpeciesDrops)
	}
	for _, d := range drops {
		if d.ScientificName == "Species 0000" {
			t.Fatal("the species dropped longest ago must be evicted")
		}
	}
}

func TestExpectedNowUsesCacheOnly(t *testing.T) {
	m := newSpeciesTestManager()
	lister := &fakeLister{species: []string{"Turdus merula", "Parus major"}}
	m.SetSpeciesLister(lister)
	now := time.Now()

	if _, ok := m.ExpectedNow(RangeFilterConfig{}, now); ok {
		t.Fatal("filter off must report ok false")
	}
	if lister.callCount() != 0 {
		t.Fatal("filter off must not load a list")
	}
	if _, ok := m.ExpectedNow(berlin, now); ok {
		t.Fatal("empty cache must report ok false")
	}
	// The missing list is loaded in the background.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if set, ok := m.ExpectedNow(berlin, now); ok {
			if _, has := set["Parus major"]; !has || len(set) != 2 {
				t.Fatalf("expected set = %v", set)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ExpectedNow did not load the list in the background")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if lister.callCount() != 1 {
		t.Fatalf("list loaded %d times, want 1", lister.callCount())
	}

	m = newSpeciesTestManager()
	m.SetSpeciesLister(&fakeLister{species: []string{"Turdus merula"}})
	m.RefreshRangeFilter(berlin)
	set, ok := m.ExpectedNow(berlin, time.Now())
	if _, has := set["Turdus merula"]; !ok || !has {
		t.Fatalf("after RefreshRangeFilter: ok %v, set %v", ok, set)
	}
}
