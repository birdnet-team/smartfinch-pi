package web

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

type fakeSpeciesLister struct {
	mu         sync.Mutex
	err        error
	thresholds []float64
}

func (f *fakeSpeciesLister) ExpectedSpecies(ctx context.Context, lat, lon float64, week int, threshold float64) ([]birdnet.ExpectedSpecies, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.thresholds = append(f.thresholds, threshold)
	if f.err != nil {
		return nil, f.err
	}
	return []birdnet.ExpectedSpecies{
		{ScientificName: "Turdus merula", CommonName: "Amsel", Score: 0.97},
		{ScientificName: "Erithacus rubecula", CommonName: "Rotkehlchen", Score: 0.9},
	}, nil
}

func newRangeTestServer(t *testing.T, lister birdnet.SpeciesLister, stored ...birdnet.Detection) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	store := config.NewStore(filepath.Join(dir, "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	manager := birdnet.NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, nil, nil) // never started
	manager.SetSpeciesLister(lister)
	server := NewServerWithBirdNET(store, adapter, log.New(io.Discard, "", 0), manager)
	if len(stored) > 0 {
		dbPath := filepath.Join(dir, "test.db")
		seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range stored {
			_ = seed.Write(d)
		}
		if err := seed.Close(); err != nil {
			t.Fatal(err)
		}
		repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = repo.Close() })
		server.SetDetectionStore(repo)
		manager.SetRangeView(repo)
	}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func runtimeWith(extra map[string]any) map[string]any {
	out := map[string]any{"recordSeconds": 15, "pauseSeconds": 5, "confidenceThreshold": 0.7}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// F-32: coordinates are saved as a validated pair, rounded to ~1 km; an
// omitted pair keeps the stored one, clearCoordinates removes it.
func TestRuntimeSettingsCoordinates(t *testing.T) {
	ts := newRangeTestServer(t, &fakeSpeciesLister{})
	url := ts.URL + "/api/settings/runtime"

	rt := getState(t, ts.URL).Config.Runtime
	if rt.Latitude != nil || rt.Longitude != nil || !rt.RangeFilterEnabled || rt.RangeFilterThreshold != config.DefaultRangeFilterThreshold {
		t.Fatalf("fresh device: %+v", rt)
	}

	for name, body := range map[string]map[string]any{
		"half pair":    {"latitude": 52.5},
		"out of range": {"latitude": 91, "longitude": 13.4},
		"null island":  {"latitude": 0, "longitude": 0},
		"threshold":    {"rangeFilterThreshold": 0.001},
	} {
		t.Run(name, func(t *testing.T) { postJSON(t, url, runtimeWith(body), http.StatusBadRequest) })
	}

	postJSON(t, url, runtimeWith(map[string]any{"latitude": 52.516275, "longitude": 13.377704, "rangeFilterThreshold": 0.05}), http.StatusOK)
	postJSON(t, url, runtimeWith(nil), http.StatusOK) // other form: pair omitted
	rt = getState(t, ts.URL).Config.Runtime
	if rt.Latitude == nil || *rt.Latitude != 52.52 || rt.Longitude == nil || *rt.Longitude != 13.38 || rt.RangeFilterThreshold != 0.05 {
		t.Fatalf("after save: lat %v lon %v threshold %v", rt.Latitude, rt.Longitude, rt.RangeFilterThreshold)
	}

	postJSON(t, url, runtimeWith(map[string]any{"clearCoordinates": true, "rangeFilterEnabled": false}), http.StatusOK)
	rt = getState(t, ts.URL).Config.Runtime
	if rt.Latitude != nil || rt.Longitude != nil || rt.RangeFilterEnabled {
		t.Fatalf("after clear: %+v", rt)
	}
}

// The species list tester: the range model's list for the current week,
// joined with what the station already stored — heard expected species get
// their count, stored birds outside the list are named (non-birds are never
// range-filtered, so they are not).
func TestExpectedSpeciesEndpoint(t *testing.T) {
	lister := &fakeSpeciesLister{}
	now := time.Now().UTC()
	ts := newRangeTestServer(t, lister,
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now},
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.8, Timestamp: now.Add(-time.Hour)},
		birdnet.Detection{CommonName: "Rotkardinal", ScientificName: "Cardinalis cardinalis", Confidence: 0.8, Timestamp: now},
		birdnet.Detection{CommonName: "Green Frog", ScientificName: "Lithobates clamitans", Confidence: 0.8, Timestamp: now},
	)
	endpoint := ts.URL + "/api/birdnet/expected-species"

	var body struct {
		Error   string `json:"error"`
		Code    string `json:"code"`
		Week    int    `json:"week"`
		Species []struct {
			ScientificName string  `json:"scientificName"`
			Score          float64 `json:"score"`
			Detections     int     `json:"detections"`
		} `json:"species"`
		NotExpected []birdnet.SpeciesCount `json:"notExpected"`
	}
	get := func(url string, want int) {
		t.Helper()
		resp, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body.Code, body.Species, body.NotExpected = "", nil, nil
		_ = json.NewDecoder(resp.Body).Decode(&body)
		if resp.StatusCode != want {
			t.Fatalf("GET %s: status %d (%s), want %d", url, resp.StatusCode, body.Error, want)
		}
	}

	get(endpoint, http.StatusConflict)
	if body.Code != "no_location" {
		t.Fatalf("without coordinates: code %q, want no_location", body.Code)
	}

	postJSON(t, ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"latitude": 52.52, "longitude": 13.4}), http.StatusOK)
	get(endpoint+"?threshold=0.1", http.StatusOK)
	if len(body.Species) != 2 || body.Week != birdnet.BirdNETWeek(time.Now().Local()) {
		t.Fatalf("list: week %d, %d species", body.Week, len(body.Species))
	}
	if sp := body.Species[0]; sp.ScientificName != "Turdus merula" || sp.Score != 0.97 || sp.Detections != 2 {
		t.Fatalf("first expected species: %+v, want the blackbird with 2 detections", sp)
	}
	if body.Species[1].Detections != 0 {
		t.Fatalf("robin never heard, got %d detections", body.Species[1].Detections)
	}
	if len(body.NotExpected) != 1 || body.NotExpected[0].ScientificName != "Cardinalis cardinalis" {
		t.Fatalf("not expected: %+v, want only the cardinal (frogs are not range-filtered)", body.NotExpected)
	}
	lister.mu.Lock()
	last := lister.thresholds[len(lister.thresholds)-1]
	lister.mu.Unlock()
	if last != 0.1 {
		t.Fatalf("threshold passed to the range model = %v, want 0.1", last)
	}
	get(endpoint+"?threshold=2", http.StatusBadRequest)

	lister.mu.Lock()
	lister.err = birdnet.ErrRangeModelUnavailable
	lister.mu.Unlock()
	get(endpoint, http.StatusServiceUnavailable)
	if body.Code != "range_model_unavailable" {
		t.Fatalf("without range model: code %q", body.Code)
	}
}

// The range filter affects new detections only. Hiding stored birds the
// range model does not expect is an opt-in (rangeFilterHideStored): they
// disappear from lists and counts — not deleted, the settings list still
// names them, and switching the option off shows them again.
func TestStoredOutOfRangeBirdsAreHiddenOnlyWithTheOptIn(t *testing.T) {
	now := time.Now().UTC()
	ts := newRangeTestServer(t, &fakeSpeciesLister{},
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now},
		birdnet.Detection{CommonName: "Rotkardinal", ScientificName: "Cardinalis cardinalis", Confidence: 0.8, Timestamp: now},
		birdnet.Detection{CommonName: "Rotkardinal", ScientificName: "Cardinalis cardinalis", Confidence: 0.8, Timestamp: now.Add(-time.Minute)},
		birdnet.Detection{CommonName: "Green Frog", ScientificName: "Lithobates clamitans", Confidence: 0.8, Timestamp: now},
	)
	speciesCount := func() int {
		var body struct {
			Species []birdnet.SpeciesCount `json:"species"`
		}
		getJSON(t, ts.URL+"/api/species", &body)
		return len(body.Species)
	}
	waitFor := func(want int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for speciesCount() != want {
			if time.Now().After(deadline) {
				t.Fatalf("visible species = %d, want %d", speciesCount(), want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	var status birdnet.WorkerStatus
	waitActive := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			getJSON(t, ts.URL+"/api/birdnet/status", &status)
			if status.RangeFilter.State == birdnet.RangeStateActive || time.Now().After(deadline) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// Coordinates alone: the save's background pass has run once the list
	// is active, and the cardinal stays visible.
	postJSON(t, ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"latitude": 52.52, "longitude": 13.4}), http.StatusOK)
	waitActive()
	if n := speciesCount(); n != 3 {
		t.Fatalf("without the opt-in: %d species visible, want 3", n)
	}
	if st := status.RangeFilter; st.HiddenDetections != 0 {
		t.Fatalf("without the opt-in: %d hidden detections", st.HiddenDetections)
	}
	if rt := getState(t, ts.URL).Config.Runtime; rt.RangeFilterHideStored {
		t.Fatal("rangeFilterHideStored must default to off")
	}

	postJSON(t, ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"rangeFilterHideStored": true}), http.StatusOK)
	waitFor(2) // the cardinal is hidden, the frog is not range-filtered
	var page birdnet.Page
	getJSON(t, ts.URL+"/api/detections", &page)
	if page.Total != 2 {
		t.Fatalf("detections total %d, want 2", page.Total)
	}
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	if st := status.RangeFilter; st.HiddenDetections != 2 || st.HiddenSpecies != 1 {
		t.Fatalf("status: %+v, want 2 hidden detections of 1 species", st)
	}

	postJSON(t, ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"rangeFilterHideStored": false}), http.StatusOK)
	waitFor(3)
}

// Saving coordinates loads the species list right away, so the settings can
// show "active, N species" without waiting for the next bird.
func TestBirdNETStatusReportsRangeFilter(t *testing.T) {
	ts := newRangeTestServer(t, &fakeSpeciesLister{})
	var status birdnet.WorkerStatus
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	if status.RangeFilter.State != birdnet.RangeStateNoLocation {
		t.Fatalf("without coordinates: state %q", status.RangeFilter.State)
	}

	postJSON(t, ts.URL+"/api/settings/runtime", runtimeWith(map[string]any{"latitude": 52.52, "longitude": 13.4}), http.StatusOK)
	deadline := time.Now().Add(3 * time.Second)
	for {
		getJSON(t, ts.URL+"/api/birdnet/status", &status)
		if status.RangeFilter.State == birdnet.RangeStateActive || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st := status.RangeFilter; st.State != birdnet.RangeStateActive || st.Species != 2 {
		t.Fatalf("after saving coordinates: %+v", st)
	}
}
