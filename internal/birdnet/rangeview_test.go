package birdnet

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// weekLister expects different species per week, like the range model.
type weekLister struct {
	mu     sync.Mutex
	byWeek map[int][]string
	err    error
	calls  int
}

func (f *weekLister) ExpectedSpecies(ctx context.Context, lat, lon float64, week int, threshold float64) ([]ExpectedSpecies, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	var out []ExpectedSpecies
	for _, sci := range f.byWeek[week] {
		out = append(out, ExpectedSpecies{ScientificName: sci, CommonName: sci, Score: 0.5})
	}
	return out, nil
}

func at(t *testing.T, value string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func names(species []SpeciesCount) []string {
	var out []string
	for _, sp := range species {
		out = append(out, sp.ScientificName)
	}
	slices.Sort(out)
	return out
}

// The SQL week of a stored detection must be BirdNETWeek of its local date:
// the display filter compares it with the range list of exactly that week.
func TestSpeciesWeeksMatchesBirdNETWeek(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weeks.db")
	stamps := []string{
		"2026-01-07T12:00:00Z", "2026-01-08T12:00:00Z", "2026-01-21T12:00:00Z", "2026-01-22T12:00:00Z",
		"2026-02-28T12:00:00Z", "2026-03-01T12:00:00Z", "2026-06-15T12:00:00Z", "2026-12-31T12:00:00Z",
	}
	var dets []Detection
	for i, s := range stamps {
		dets = append(dets, Detection{CommonName: s, ScientificName: string(rune('A'+i)) + " test", Confidence: 0.9, Timestamp: at(t, s)})
	}
	// 23:30 UTC on the 7th is already the 8th (week 2) one hour east.
	dets = append(dets, Detection{CommonName: "late", ScientificName: "Z late", Confidence: 0.9, Timestamp: at(t, "2026-01-07T23:30:00Z")})
	writeAndFlush(t, path, dets...)
	store := openForRead(t, path)

	got, err := store.SpeciesWeeks(0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{}
	for i, s := range stamps {
		want[string(rune('A'+i))+" test"] = BirdNETWeek(at(t, s))
	}
	want["Z late"] = 1
	for _, sw := range got {
		if sw.Week != want[sw.ScientificName] || sw.Count != 1 {
			t.Errorf("%s: week %d count %d, want week %d count 1", sw.ScientificName, sw.Week, sw.Count, want[sw.ScientificName])
		}
	}
	if len(got) != len(want) {
		t.Fatalf("got %d species-weeks, want %d", len(got), len(want))
	}
	shifted, err := store.SpeciesWeeks(3600)
	if err != nil {
		t.Fatal(err)
	}
	for _, sw := range shifted {
		if sw.ScientificName == "Z late" && sw.Week != 2 {
			t.Fatalf("23:30 UTC + 1 h is 8 January (week 2), got week %d", sw.Week)
		}
	}
}

// Hidden species-weeks disappear from every list, count and statistic, but
// stay in StoredSpecies and reappear when the hidden set is cleared.
func TestSetHiddenFiltersReadQueries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hidden.db")
	may := at(t, "2026-05-10T12:00:00Z")     // week 18
	october := at(t, "2026-10-10T12:00:00Z") // week 38
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: october},
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: may},
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: october.Add(time.Minute)},
		Detection{CommonName: "Bronzeflügeltaube", ScientificName: "Phaps chalcoptera", Confidence: 0.94, Timestamp: october.Add(2 * time.Minute)},
	)
	store := openForRead(t, path)
	visibleBefore, _ := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{}) // fills the cache, which SetHidden must drop
	if len(visibleBefore) != 3 {
		t.Fatalf("before hiding: %d species, want 3", len(visibleBefore))
	}

	store.SetHidden([]string{"Cuculus canorus|38", "Phaps chalcoptera|38"}, 0)

	recent, err := store.RecentDetections(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 || recent[0].ScientificName != "Turdus merula" || recent[1].ScientificName != "Cuculus canorus" {
		t.Fatalf("recent = %+v, want the blackbird and the May cuckoo", recent)
	}
	page, err := store.DetectionsPage(10, 0, WeatherFilter{})
	if err != nil || page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("page total %d items %d (%v), want 2/2", page.Total, len(page.Items), err)
	}
	cuckoo, err := store.DetectionsBySpecies("Cuculus canorus", 10, 0, WeatherFilter{})
	if err != nil || cuckoo.Total != 1 || !cuckoo.Items[0].Timestamp.Equal(may) {
		t.Fatalf("cuckoo page = %+v (%v), want only the May detection", cuckoo, err)
	}
	all, err := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(all); !slices.Equal(got, []string{"Cuculus canorus", "Turdus merula"}) {
		t.Fatalf("AllSpecies = %v", got)
	}
	stored, err := store.StoredSpecies()
	if err != nil {
		t.Fatal(err)
	}
	if got := names(stored); len(got) != 3 {
		t.Fatalf("StoredSpecies = %v, want all three", got)
	}
	stats, err := store.Statistics("yearly", 0, time.Monday, WeatherFilter{})
	if err != nil || len(stats) != 1 || stats[0].Count != 2 || stats[0].Species != 2 {
		t.Fatalf("statistics = %+v (%v), want 2 detections of 2 species", stats, err)
	}
	summary, err := store.Summary(october.Add(-time.Hour), time.Time{}, 3)
	if err != nil || summary.Detections != 1 || summary.Latest == nil || summary.Latest.ScientificName != "Turdus merula" {
		t.Fatalf("summary = %+v (%v), want only the blackbird today", summary, err)
	}

	store.SetHidden(nil, 0)
	all, _ = store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{})
	if len(all) != 3 {
		t.Fatalf("after clearing: %d species, want 3", len(all))
	}
}

// hideStored is the Berlin filter with the opt-in to hide stored birds.
var hideStored = func() RangeFilterConfig { c := berlin; c.HideStored = true; return c }()

// By default the filter only affects new detections: nothing stored is
// hidden, and the sidecar is not even asked for the week lists.
func TestRefreshRangeViewHidesNothingByDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "default.db")
	writeAndFlush(t, path,
		Detection{CommonName: "Bronzeflügeltaube", ScientificName: "Phaps chalcoptera", Confidence: 0.94, Timestamp: at(t, "2026-10-10T12:00:00Z")},
	)
	store := openForRead(t, path)
	lister := &weekLister{byWeek: map[int][]string{}}
	m := NewManager(nil, "safe", nil, nil, nil, nil)
	m.SetSpeciesLister(lister)
	m.SetRangeView(store)

	m.RefreshRangeView(berlin)

	if all, _ := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{}); len(all) != 1 {
		t.Fatalf("%d species visible, want the stored pigeon", len(all))
	}
	if lister.calls != 0 {
		t.Fatalf("lister asked %d times without the opt-in", lister.calls)
	}
}

// RefreshRangeView (opt-in) judges every stored bird by the list of the week
// it was heard; non-birds are never hidden, and switching off shows all.
func TestRefreshRangeViewJudgesEachDetectionByItsWeek(t *testing.T) {
	path := filepath.Join(t.TempDir(), "view.db")
	may := at(t, "2026-05-10T12:00:00Z")
	october := at(t, "2026-10-10T12:00:00Z")
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: october},
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: may},
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: october},
		Detection{CommonName: "Bronzeflügeltaube", ScientificName: "Phaps chalcoptera", Confidence: 0.94, Timestamp: october},
		Detection{CommonName: "Bronzeflügeltaube", ScientificName: "Phaps chalcoptera", Confidence: 0.9, Timestamp: may},
		Detection{CommonName: "Wolf", ScientificName: "Canis lupus", Confidence: 0.8, Timestamp: october},
	)
	store := openForRead(t, path)
	lister := &weekLister{byWeek: map[int][]string{
		BirdNETWeek(may):     {"Turdus merula", "Cuculus canorus"},
		BirdNETWeek(october): {"Turdus merula"},
	}}
	m := NewManager(nil, "safe", nil, nil, nil, nil)
	m.SetSpeciesLister(lister)
	m.SetRangeView(store)

	m.RefreshRangeView(hideStored)

	all, err := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(all); !slices.Equal(got, []string{"Canis lupus", "Cuculus canorus", "Turdus merula"}) {
		t.Fatalf("visible species = %v, want wolf, May cuckoo and blackbird", got)
	}
	for _, sp := range all {
		if sp.ScientificName == "Cuculus canorus" && sp.Count != 1 {
			t.Fatalf("cuckoo count %d, want only the May detection", sp.Count)
		}
	}
	st := m.RangeFilterStatus(hideStored, october)
	if st.HiddenDetections != 3 || st.HiddenSpecies != 2 {
		t.Fatalf("status hidden %d detections / %d species, want 3 / 2", st.HiddenDetections, st.HiddenSpecies)
	}
	if lister.calls != 2 {
		t.Fatalf("lister asked %d times, want once per stored week", lister.calls)
	}
	// A second pass uses the cached week lists.
	m.RefreshRangeView(hideStored)
	if lister.calls != 2 {
		t.Fatalf("second pass asked the lister again (%d calls)", lister.calls)
	}

	for name, cfg := range map[string]RangeFilterConfig{"option off": berlin, "filter off": {Enabled: false, HasCoordinates: true, Latitude: 52.52, Longitude: 13.4, Threshold: 0.03, HideStored: true}} {
		m.RefreshRangeView(hideStored)
		m.RefreshRangeView(cfg)
		if all, _ := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{}); len(all) != 4 {
			t.Fatalf("%s: %d species visible, want 4", name, len(all))
		}
		if st := m.RangeFilterStatus(berlin, october); st.HiddenDetections != 0 {
			t.Fatalf("%s: still %d hidden detections reported", name, st.HiddenDetections)
		}
	}
}

// Without a species list nothing is hidden: a missing filter must never hide
// real detections.
func TestRefreshRangeViewWithoutListHidesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nolist.db")
	writeAndFlush(t, path,
		Detection{CommonName: "Bronzeflügeltaube", ScientificName: "Phaps chalcoptera", Confidence: 0.94, Timestamp: at(t, "2026-10-10T12:00:00Z")},
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: at(t, "2026-05-10T12:00:00Z")},
	)
	store := openForRead(t, path)
	lister := &weekLister{err: errors.New("sidecar down")}
	m := NewManager(nil, "safe", nil, nil, nil, nil)
	m.SetSpeciesLister(lister)
	m.SetRangeView(store)

	m.RefreshRangeView(hideStored)

	if all, _ := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{}); len(all) != 2 {
		t.Fatalf("%d species visible without a list, want 2", len(all))
	}
	if lister.calls != 1 {
		t.Fatalf("lister asked %d times after the first failure, want 1", lister.calls)
	}
}
