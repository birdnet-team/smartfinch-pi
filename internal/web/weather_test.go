package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

func newWeatherTestServer(t *testing.T, stored ...birdnet.Detection) (*httptest.Server, *config.Store) {
	t.Helper()
	dir := t.TempDir()
	store := config.NewStore(filepath.Join(dir, "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	dbPath := filepath.Join(dir, "test.db")
	if len(stored) > 0 {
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
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	server.SetDetectionStore(repo)
	server.SetWeatherStore(repo)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts, store
}

func decodeBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

// F-47: visitors set and edit the day's weather without the settings
// password; invalid input is rejected and the list returns what was stored.
func TestWeatherEndpoints(t *testing.T) {
	ts, _ := newWeatherTestServer(t)
	url := ts.URL + "/api/weather/2026-06-10"

	for name, body := range map[string]map[string]any{
		"unknown condition": {"condition": "lovely"},
		"too hot":           {"condition": "sunny", "temperatureC": 80},
		"free text field":   {"condition": "sunny", "note": "Lisa was here"},
	} {
		resp := doJSON(t, http.MethodPut, url, body, nil, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, resp.StatusCode)
		}
	}
	for _, bad := range []string{"/api/weather/10.06.2026", "/api/weather/2999-01-01"} {
		resp := doJSON(t, http.MethodPut, ts.URL+bad, map[string]any{"condition": "sunny"}, nil, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", bad, resp.StatusCode)
		}
	}

	resp := doJSON(t, http.MethodPut, url, map[string]any{"condition": "rain", "temperatureC": 11.5}, nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put: status %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = doJSON(t, http.MethodPut, url, map[string]any{"condition": "sunny", "temperatureC": nil}, nil, "")
	day := decodeBody[birdnet.WeatherDay](t, resp)
	if day.Condition != birdnet.WeatherSunny || day.TemperatureC != nil || day.UpdatedAt.IsZero() {
		t.Fatalf("last write must win: %+v", day)
	}

	resp, err := http.Get(ts.URL + "/api/weather?from=2026-06-01&to=2026-06-30")
	if err != nil {
		t.Fatal(err)
	}
	list := decodeBody[struct {
		Days       []birdnet.WeatherDay `json:"days"`
		Conditions []string             `json:"conditions"`
	}](t, resp)
	if len(list.Days) != 1 || list.Days[0].Date != "2026-06-10" || len(list.Conditions) == 0 {
		t.Fatalf("list: %+v", list)
	}

	resp = doJSON(t, http.MethodDelete, url, nil, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete: status %d", resp.StatusCode)
	}
	resp = doJSON(t, http.MethodDelete, url, nil, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete: status %d", resp.StatusCode)
	}
}

// A preset without allow_weather_input (projector mode) refuses entries.
func TestWeatherInputFollowsPreset(t *testing.T) {
	ts, _ := newWeatherTestServer(t)
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/preset", map[string]any{"name": "display"}, nil, "")
	resp.Body.Close()

	resp = doJSON(t, http.MethodPut, ts.URL+"/api/weather/2026-06-10", map[string]any{"condition": "sunny"}, nil, "")
	body := decodeBody[map[string]string](t, resp)
	if resp.StatusCode != http.StatusForbidden || body["code"] != "weather_input_disabled" {
		t.Fatalf("display preset: status %d, body %v", resp.StatusCode, body)
	}
}

// The weather switch in the settings refuses entries; reading stays open.
func TestWeatherInputFollowsSwitch(t *testing.T) {
	ts, store := newWeatherTestServer(t)
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.Runtime.WeatherEnabled = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	resp := doJSON(t, http.MethodPut, ts.URL+"/api/weather/2026-06-10", map[string]any{"condition": "sunny"}, nil, "")
	body := decodeBody[map[string]string](t, resp)
	if resp.StatusCode != http.StatusForbidden || body["code"] != "weather_disabled" {
		t.Fatalf("switched off: status %d, body %v", resp.StatusCode, body)
	}
	resp = doJSON(t, http.MethodDelete, ts.URL+"/api/weather/2026-06-10", nil, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("delete while switched off: status %d", resp.StatusCode)
	}
	resp, err := http.Get(ts.URL + "/api/weather")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list while switched off: status %d", resp.StatusCode)
	}
}

// F-48: the overview endpoints accept the weather filter.
func TestOverviewsAcceptWeatherFilter(t *testing.T) {
	ts, _ := newWeatherTestServer(t,
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC)},
		birdnet.Detection{CommonName: "Star", ScientificName: "Sturnus vulgaris", Confidence: 0.9, Timestamp: time.Date(2026, 6, 11, 9, 0, 0, 0, time.UTC)},
	)
	resp := doJSON(t, http.MethodPut, ts.URL+"/api/weather/2026-06-10", map[string]any{"condition": "sunny", "temperatureC": 22}, nil, "")
	resp.Body.Close()

	get := func(path string, want int) *http.Response {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			resp.Body.Close()
			t.Fatalf("%s: status %d, want %d", path, resp.StatusCode, want)
		}
		return resp
	}

	page := decodeBody[birdnet.Page](t, get("/api/detections?weather=sunny&utcOffset=120", http.StatusOK))
	if page.Total != 1 || page.Items[0].CommonName != "Amsel" {
		t.Fatalf("filtered detections: %+v", page)
	}
	if page := decodeBody[birdnet.Page](t, get("/api/detections?tempMin=25", http.StatusOK)); page.Total != 0 {
		t.Fatalf("> 25 °C: %+v", page)
	}
	species := decodeBody[struct {
		Species []birdnet.SpeciesCount `json:"species"`
	}](t, get("/api/species?weather=sunny,rain", http.StatusOK))
	if len(species.Species) != 1 {
		t.Fatalf("filtered species: %+v", species)
	}
	stats := decodeBody[struct {
		Buckets []birdnet.StatsBucket `json:"buckets"`
	}](t, get("/api/statistics?period=daily&tempMax=30&tempMin=20", http.StatusOK))
	if len(stats.Buckets) != 1 || stats.Buckets[0].Label != "2026-06-10" {
		t.Fatalf("filtered stats: %+v", stats)
	}
	if page := decodeBody[birdnet.Page](t, get("/api/species/Sturnus%20vulgaris/detections?weather=sunny", http.StatusOK)); page.Total != 0 {
		t.Fatalf("filtered species drill-down: %+v", page)
	}

	detail := decodeBody[birdnet.SpeciesDetail](t, get("/api/species/Sturnus%20vulgaris?weather=sunny&utcOffset=120", http.StatusOK))
	if detail.CommonName != "Star" || detail.Total != 0 || detail.Days != 0 || detail.LastSeen != nil {
		t.Fatalf("filtered species page: %+v", detail)
	}

	get("/api/detections?weather=lovely", http.StatusBadRequest).Body.Close()
	get("/api/statistics?tempMin=warm", http.StatusBadRequest).Body.Close()
	get("/api/species/Sturnus%20vulgaris?weather=lovely", http.StatusBadRequest).Body.Close()
}

// F-66: the species list takes a time range and reports firstSeen; the
// species page answers a direct key with spaces and umlauts, 404 for a
// species that is not stored.
func TestSpeciesListRangeAndDetail(t *testing.T) {
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	ts, _ := newWeatherTestServer(t,
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(-24 * time.Hour)},
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(8 * time.Hour)},
		birdnet.Detection{CommonName: "Grünfink", Confidence: 0.8, Timestamp: day.Add(9 * time.Hour)},
	)
	get := func(path string, want int) *http.Response {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			resp.Body.Close()
			t.Fatalf("%s: status %d, want %d", path, resp.StatusCode, want)
		}
		return resp
	}

	from, to := day.Unix(), day.Add(24*time.Hour).Unix()
	list := decodeBody[struct {
		Species []birdnet.SpeciesCount `json:"species"`
	}](t, get(fmt.Sprintf("/api/species?from=%d&to=%d", from, to), http.StatusOK))
	if len(list.Species) != 2 || list.Species[0].Count != 1 || list.Species[1].Count != 1 {
		t.Fatalf("species of the day: %+v", list.Species)
	}
	for _, sp := range list.Species {
		if sp.FirstSeen.IsZero() || sp.FirstSeen.Before(day) {
			t.Fatalf("firstSeen outside the range: %+v", sp)
		}
	}
	get(fmt.Sprintf("/api/species?from=%d", from), http.StatusBadRequest).Body.Close()
	get(fmt.Sprintf("/api/species?from=%d&to=%d", to, from), http.StatusBadRequest).Body.Close()

	detail := decodeBody[birdnet.SpeciesDetail](t, get("/api/species/Turdus%20merula?utcOffset=120", http.StatusOK))
	if detail.Total != 2 || detail.Days != 2 || detail.FirstSeen == nil || detail.Best == nil {
		t.Fatalf("species page: %+v", detail)
	}
	green := decodeBody[birdnet.SpeciesDetail](t, get("/api/species/Gr%C3%BCnfink", http.StatusOK))
	if green.CommonName != "Grünfink" || green.Total != 1 {
		t.Fatalf("common-name key with umlaut: %+v", green)
	}
	get("/api/species/Corvus%20corax", http.StatusNotFound).Body.Close()
}
