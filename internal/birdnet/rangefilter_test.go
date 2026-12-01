package birdnet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeLister struct {
	mu      sync.Mutex
	species []string
	err     error
	calls   int
	weeks   []int
}

func (f *fakeLister) ExpectedSpecies(ctx context.Context, lat, lon float64, week int, threshold float64) ([]ExpectedSpecies, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.weeks = append(f.weeks, week)
	if f.err != nil {
		return nil, f.err
	}
	out := make([]ExpectedSpecies, 0, len(f.species))
	for _, sci := range f.species {
		out = append(out, ExpectedSpecies{ScientificName: sci, CommonName: sci, Score: 0.5})
	}
	return out, nil
}

func (f *fakeLister) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

var berlin = RangeFilterConfig{Enabled: true, HasCoordinates: true, Latitude: 52.52, Longitude: 13.4, Threshold: 0.03}

func TestBirdNETWeek(t *testing.T) {
	for _, tc := range []struct {
		date string
		want int
	}{
		{"2026-01-01", 1}, {"2026-01-07", 1}, {"2026-01-08", 2}, {"2026-01-21", 3},
		{"2026-01-22", 4}, {"2026-01-31", 4}, {"2026-02-01", 5}, {"2026-06-15", 23},
		{"2026-12-31", 48},
	} {
		d, err := time.Parse("2006-01-02", tc.date)
		if err != nil {
			t.Fatal(err)
		}
		if got := BirdNETWeek(d); got != tc.want {
			t.Errorf("BirdNETWeek(%s) = %d, want %d", tc.date, got, tc.want)
		}
	}
}

// F-32: birds the range model does not expect here and now are dropped —
// a Northern Cardinal "heard" in Berlin is a false positive. Other animal
// groups and the list's own species pass; the list is fetched once per week.
func TestSelectDetectionsDropsBirdsOutsideTheRange(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	lister := &fakeLister{species: []string{"Turdus merula", "Erithacus rubecula"}}
	m.SetSpeciesLister(lister)
	cfg := RuntimeConfig{Range: berlin, Groups: GroupFilter{Amphibians: true}}
	at := time.Date(2026, 5, 10, 6, 0, 0, 0, time.Local)

	got := m.selectDetections([]Detection{
		det("Turdus merula", 0.9, at, 0),
		det("Cardinalis cardinalis", 0.85, at, 3),
		det("Lithobates clamitans", 0.8, at, 6),
		det("Human vocal", 0.9, at, 9),
	}, cfg)
	names := map[string]bool{}
	for _, d := range got {
		names[d.ScientificName] = true
	}
	if len(got) != 2 || !names["Turdus merula"] || !names["Lithobates clamitans"] {
		t.Fatalf("kept %v, want the blackbird and the (opted-in) frog", names)
	}
	st := m.Status()
	if st.RangeFilteredDetections != 1 || st.FilteredDetections != 1 {
		t.Fatalf("counters: range %d, group %d; want 1 and 1", st.RangeFilteredDetections, st.FilteredDetections)
	}
	if lister.weeks[0] != BirdNETWeek(at) {
		t.Fatalf("asked for week %d, want %d", lister.weeks[0], BirdNETWeek(at))
	}

	m.selectDetections([]Detection{det("Erithacus rubecula", 0.9, at.Add(time.Hour), 0)}, cfg)
	if lister.callCount() != 1 {
		t.Fatalf("species list fetched %d times within one week, want 1", lister.callCount())
	}
	if st := m.RangeFilterStatus(berlin, at); st.State != RangeStateActive || st.Species != 2 {
		t.Fatalf("status = %+v, want active with 2 species", st)
	}
}

// Without a species list (sidecar without range model, sidecar down) the
// filter must not cost real detections, and must not ask on every capture.
func TestRangeFilterKeepsEverythingWithoutSpeciesList(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	lister := &fakeLister{err: ErrRangeModelUnavailable}
	m.SetSpeciesLister(lister)
	cfg := RuntimeConfig{Range: berlin}
	at := time.Now()

	for i := 0; i < 3; i++ {
		got := m.selectDetections([]Detection{det("Cardinalis cardinalis", 0.85, at, 0)}, cfg)
		if len(got) != 1 {
			t.Fatalf("capture %d: kept %d detections, want 1", i, len(got))
		}
	}
	if lister.callCount() != 1 {
		t.Fatalf("failed list requested %d times, want 1 until the retry interval", lister.callCount())
	}
	st := m.RangeFilterStatus(berlin, at)
	if st.State != RangeStateUnavailable || st.Error == "" || !st.NoRangeModel {
		t.Fatalf("status = %+v, want unavailable for lack of a range model", st)
	}
	if m.Status().RangeFilteredDetections != 0 {
		t.Fatal("nothing may count as range-filtered without a list")
	}
	// Saving the settings retries at once (e.g. after reinstalling the sidecar).
	m.RefreshRangeFilter(berlin)
	if lister.callCount() != 2 {
		t.Fatalf("refresh after a failure: %d requests, want 2", lister.callCount())
	}
}

func TestRangeFilterInactiveNeverAsks(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	lister := &fakeLister{species: []string{}}
	m.SetSpeciesLister(lister)
	at := time.Now()
	off := berlin
	off.Enabled = false
	noCoords := RangeFilterConfig{Enabled: true, Threshold: 0.03}

	for _, rc := range []RangeFilterConfig{off, noCoords} {
		if got := m.selectDetections([]Detection{det("Cardinalis cardinalis", 0.85, at, 0)}, RuntimeConfig{Range: rc}); len(got) != 1 {
			t.Fatalf("inactive filter %+v dropped a detection", rc)
		}
	}
	// Captures without birds do not need the list either.
	m.selectDetections([]Detection{det("Siren", 0.9, at, 0)}, RuntimeConfig{Range: berlin})
	if lister.callCount() != 0 {
		t.Fatalf("lister called %d times, want 0", lister.callCount())
	}
	if st := m.RangeFilterStatus(off, at); st.State != RangeStateOff {
		t.Fatalf("status = %q, want off", st.State)
	}
	if st := m.RangeFilterStatus(noCoords, at); st.State != RangeStateNoLocation {
		t.Fatalf("status = %q, want no_location", st.State)
	}
	if st := m.RangeFilterStatus(berlin, at); st.State != RangeStatePending {
		t.Fatalf("status = %q, want pending before the first list", st.State)
	}
}

func TestHTTPRunnerExpectedSpecies(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/species" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"week": 19, "threshold": 0.03,
			"species": []map[string]any{{"scientificName": "Turdus merula", "commonName": "Amsel", "score": 0.97}},
		})
	}))
	defer srv.Close()

	list, err := NewHTTPRunner(nil, srv.URL).ExpectedSpecies(context.Background(), 52.52, 13.4, 19, 0.03)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ScientificName != "Turdus merula" || list[0].Score != 0.97 {
		t.Fatalf("list = %+v", list)
	}
	if got["latitude"] != 52.52 || got["longitude"] != 13.4 || got["week"] != float64(19) || got["threshold"] != 0.03 {
		t.Fatalf("request = %v", got)
	}
}

// A sidecar without meta-model.tflite (503) or from before F-32 (404) is
// reported as "range model unavailable", not as an analysis failure.
func TestHTTPRunnerExpectedSpeciesWithoutRangeModel(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusNotFound} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "range model not installed"})
		}))
		_, err := NewHTTPRunner(nil, srv.URL).ExpectedSpecies(context.Background(), 52.52, 13.4, 19, 0.03)
		srv.Close()
		if !errors.Is(err, ErrRangeModelUnavailable) {
			t.Fatalf("status %d: err = %v, want ErrRangeModelUnavailable", status, err)
		}
	}
}

// After a restart (or at a new week) a status read starts loading the list;
// with the analysis paused no bird would ever trigger it.
func TestRangeFilterStatusLoadsPendingList(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	lister := &fakeLister{species: []string{"Turdus merula"}}
	m.SetSpeciesLister(lister)
	now := time.Now()

	if st := m.RangeFilterStatus(berlin, now); st.State != RangeStatePending {
		t.Fatalf("first read: %q, want pending", st.State)
	}
	deadline := time.Now().Add(2 * time.Second)
	for m.RangeFilterStatus(berlin, now).State != RangeStateActive {
		if time.Now().After(deadline) {
			t.Fatal("status read did not load the pending list")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if lister.callCount() != 1 {
		t.Fatalf("list loaded %d times, want 1", lister.callCount())
	}
}
