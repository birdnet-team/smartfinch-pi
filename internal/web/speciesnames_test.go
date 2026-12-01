package web

import (
	"bufio"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/i18n"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// newNamesTestServer seeds detections and wires species names from a label
// directory with de.txt and en_us.txt (en_us left out when withEnglish is
// false, like a Pi whose sidecar only has the German file).
func newNamesTestServer(t *testing.T, withEnglish bool, stored ...birdnet.Detection) (*httptest.Server, *Server, *config.Store) {
	t.Helper()
	dir := t.TempDir()
	labels := filepath.Join(dir, "labels")
	if err := os.MkdirAll(labels, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"de.txt": "Turdus merula_Amsel\nParus major_Kohlmeise\n"}
	if withEnglish {
		files["en_us.txt"] = "Turdus merula_Eurasian Blackbird\nParus major_Great Tit\n"
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(labels, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	store := config.NewStore(filepath.Join(dir, "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	server.SetTranslator(i18n.New(log.New(io.Discard, "", 0)))
	server.SetSpeciesNames(birdnet.NewSpeciesNames(labels, log.New(io.Discard, "", 0)))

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
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts, server, store
}

func setLocale(t *testing.T, store *config.Store, ui, species string) {
	t.Helper()
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.Device.UILanguage = ui
		cfg.Device.SpeciesLanguage = species
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// F-31: switching the species language renames stored detections in every
// overview (via scientific name); species without a known name keep the
// stored one, and rows of one species stored under two names are merged.
func TestSpeciesLanguageRenamesStoredDetections(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	ts, _, store := newNamesTestServer(t, true,
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-3 * time.Minute)},
		// Stored while the sidecar ran with English labels.
		birdnet.Detection{CommonName: "Eurasian Blackbird", ScientificName: "Turdus merula", Confidence: 0.8, Timestamp: now.Add(-2 * time.Minute)},
		birdnet.Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.9, Timestamp: now.Add(-90 * time.Second)},
		// Not in the label files: the stored name stays.
		birdnet.Detection{CommonName: "Elster", ScientificName: "Pica pica", Confidence: 0.9, Timestamp: now.Add(-time.Minute)},
	)

	setLocale(t, store, "de", "en")
	var page birdnet.Page
	getJSON(t, ts.URL+"/api/detections?limit=10", &page)
	names := map[string]int{}
	for _, d := range page.Items {
		names[d.CommonName]++
	}
	if names["Eurasian Blackbird"] != 2 || names["Great Tit"] != 1 || names["Elster"] != 1 {
		t.Fatalf("detections not renamed to English: %v", names)
	}

	var species struct {
		Species []birdnet.SpeciesCount `json:"species"`
	}
	getJSON(t, ts.URL+"/api/species", &species)
	if len(species.Species) != 3 || species.Species[0].CommonName != "Eurasian Blackbird" || species.Species[0].Count != 2 {
		t.Fatalf("species list not renamed/merged: %+v", species.Species)
	}

	var bySpecies birdnet.Page
	getJSON(t, ts.URL+"/api/species/Parus%20major/detections", &bySpecies)
	if len(bySpecies.Items) != 1 || bySpecies.Items[0].CommonName != "Great Tit" {
		t.Fatalf("drill-down not renamed: %+v", bySpecies.Items)
	}

	var detail birdnet.SpeciesDetail
	getJSON(t, ts.URL+"/api/species/Turdus%20merula", &detail)
	if detail.CommonName != "Eurasian Blackbird" || detail.Total != 2 {
		t.Fatalf("species page not renamed: %+v", detail)
	}

	var summary birdnet.Summary
	getJSON(t, ts.URL+"/api/summary?since=0", &summary)
	if len(summary.Top) == 0 || summary.Top[0].CommonName != "Eurasian Blackbird" || summary.Top[0].Count != 2 {
		t.Fatalf("summary top not renamed/merged: %+v", summary.Top)
	}
	if summary.Latest == nil || summary.Latest.CommonName != "Elster" {
		t.Fatalf("summary latest: %+v", summary.Latest)
	}

	var recent struct {
		Detections []birdnet.Detection `json:"detections"`
	}
	getJSON(t, ts.URL+"/api/detections/recent?limit=10", &recent)
	if len(recent.Detections) != 4 || recent.Detections[1].CommonName != "Great Tit" {
		t.Fatalf("recent detections not renamed: %+v", recent.Detections)
	}

	// Back to German: also the English-stored row reads "Amsel". The cached
	// aggregates were not modified by the English pass.
	setLocale(t, store, "de", "de")
	getJSON(t, ts.URL+"/api/species", &species)
	if species.Species[0].CommonName != "Amsel" || species.Species[0].Count != 2 {
		t.Fatalf("German species list: %+v", species.Species)
	}

	// Default "" follows the UI language.
	setLocale(t, store, "en", "")
	getJSON(t, ts.URL+"/api/detections?limit=10", &page)
	for _, d := range page.Items {
		if d.ScientificName == "Turdus merula" && d.CommonName != "Eurasian Blackbird" {
			t.Fatalf("English UI without species setting: %q", d.CommonName)
		}
	}
}

// A Pi without en_us.txt shows the stored names in English mode, and the
// state tells the settings page that English names are not installed.
func TestSpeciesLanguageFallsBackWithoutLabelFile(t *testing.T) {
	ts, _, store := newNamesTestServer(t, false,
		birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Now().UTC()},
	)
	setLocale(t, store, "en", "en")
	var page birdnet.Page
	getJSON(t, ts.URL+"/api/detections", &page)
	if len(page.Items) != 1 || page.Items[0].CommonName != "Amsel" {
		t.Fatalf("stored name not kept: %+v", page.Items)
	}
	state := getState(t, ts.URL)
	if !state.Config.UI.SpeciesNames["de"] || state.Config.UI.SpeciesNames["en"] {
		t.Fatalf("availability: %v", state.Config.UI.SpeciesNames)
	}
	if state.Config.UI.SpeciesLanguage != "en" {
		t.Fatalf("state species language %q", state.Config.UI.SpeciesLanguage)
	}
}

// Live detections (SSE) carry the configured name like the REST lists.
func TestEventsStreamUsesSpeciesLanguage(t *testing.T) {
	ts, server, store := newNamesTestServer(t, true)
	setLocale(t, store, "de", "en")

	resp, err := http.Get(ts.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	waitForLine(t, lines, "event: status", 5*time.Second)
	server.PublishDetection(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Now().UTC()})
	waitForLine(t, lines, "event: detection", 5*time.Second)
	if data := waitForPrefix(t, lines, "data: ", 5*time.Second); !strings.Contains(data, `"commonName":"Eurasian Blackbird"`) {
		t.Fatalf("live detection not renamed: %s", data)
	}
}

// F-31/F-49: the language endpoint stores species language and format
// region next to the UI language; omitted fields keep their value, "" goes
// back to "follow the UI language", unknown values are rejected.
func TestLanguageSettingsStoreSpeciesLanguageAndFormatRegion(t *testing.T) {
	ts, store := newServerWithTranslator(t)
	post := func(body map[string]any) int {
		t.Helper()
		resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/language", body, nil, "")
		resp.Body.Close()
		return resp.StatusCode
	}

	if code := post(map[string]any{"language": "de", "speciesLanguage": "en", "formatRegion": "us"}); code != http.StatusOK {
		t.Fatalf("save: status %d", code)
	}
	cfg, _ := store.Load()
	if cfg.Device.SpeciesLanguage != "en" || cfg.Device.FormatRegion != "us" {
		t.Fatalf("not persisted: %+v", cfg.Device)
	}
	// The setup wizard only sends the language.
	if code := post(map[string]any{"language": "en"}); code != http.StatusOK {
		t.Fatalf("language only: status %d", code)
	}
	if cfg, _ = store.Load(); cfg.Device.SpeciesLanguage != "en" || cfg.Device.FormatRegion != "us" {
		t.Fatalf("omitted fields changed: %+v", cfg.Device)
	}
	if code := post(map[string]any{"language": "en", "speciesLanguage": "", "formatRegion": ""}); code != http.StatusOK {
		t.Fatalf("reset: status %d", code)
	}
	if cfg, _ = store.Load(); cfg.Device.SpeciesLanguage != "" || cfg.Device.FormatRegion != "" {
		t.Fatalf("not reset to automatic: %+v", cfg.Device)
	}
	for _, bad := range []map[string]any{
		{"language": "de", "speciesLanguage": "fr"},
		{"language": "de", "formatRegion": "metric"},
	} {
		if code := post(bad); code != http.StatusBadRequest {
			t.Errorf("%v: status %d, want 400", bad, code)
		}
	}
}

// F-49: /api/i18n tells the client which units and formats to use.
func TestI18nReportsFormatRegion(t *testing.T) {
	ts, store := newServerWithTranslator(t)
	var bundle struct {
		FormatRegion string `json:"formatRegion"`
	}
	for _, tc := range []struct{ ui, region, want string }{
		{"de", "", "de"},
		{"en", "", "us"},
		{"en", "de", "de"},
		{"de", "us", "us"},
	} {
		if _, err := store.Save(func(cfg *config.Config) error {
			cfg.Device.UILanguage, cfg.Device.FormatRegion = tc.ui, tc.region
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		getJSON(t, ts.URL+"/api/i18n", &bundle)
		if bundle.FormatRegion != tc.want {
			t.Errorf("ui=%s region=%q: formatRegion %q, want %q", tc.ui, tc.region, bundle.FormatRegion, tc.want)
		}
	}
}

// F-49: weekly statistics start on Sunday for US formats.
func TestStatisticsWeekStartParameter(t *testing.T) {
	sunday := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	ts, _, _ := newNamesTestServer(t, false, birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: sunday})
	var stats struct {
		Buckets []birdnet.StatsBucket `json:"buckets"`
	}
	getJSON(t, ts.URL+"/api/statistics?period=weekly&utcOffset=0", &stats)
	if len(stats.Buckets) != 1 || stats.Buckets[0].Label != "2026-10-12" {
		t.Fatalf("Monday week: %+v", stats.Buckets)
	}
	getJSON(t, ts.URL+"/api/statistics?period=weekly&utcOffset=0&weekStart=sunday", &stats)
	if len(stats.Buckets) != 1 || stats.Buckets[0].Label != "2026-10-18" {
		t.Fatalf("Sunday week: %+v", stats.Buckets)
	}
	resp, err := http.Get(ts.URL + "/api/statistics?period=weekly&weekStart=friday")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("weekStart=friday: status %d, want 400", resp.StatusCode)
	}
}

// Rows of one species stored under two names are merged; the earlier first
// detection wins (F-76).
func TestLocalizeActivityKeepsEarliestFirst(t *testing.T) {
	early := time.Date(2026, 6, 10, 3, 40, 0, 0, time.UTC)
	got := localizeActivity(birdnet.SpeciesNameTable{"Turdus merula": "Amsel"}, []birdnet.SpeciesActivity{
		{CommonName: "Eurasian Blackbird", ScientificName: "Turdus merula", Count: 2, First: early.Add(time.Hour)},
		{CommonName: "Amsel", ScientificName: "Turdus merula", Count: 1, First: early},
	})
	if len(got) != 1 || got[0].CommonName != "Amsel" || got[0].Count != 3 || !got[0].First.Equal(early) {
		t.Fatalf("merged activity: %+v", got)
	}
}
