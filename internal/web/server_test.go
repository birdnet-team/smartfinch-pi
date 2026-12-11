package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

type audioSourcesResponse struct {
	Sources []struct {
		Name      string `json:"name"`
		Device    string `json:"device"`
		Available bool   `json:"available"`
		Active    bool   `json:"active"`
		Type      string `json:"type"`
	} `json:"sources"`
}

func TestSetupFlowCompletes(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	state := getState(t, ts.URL)
	if !state.SetupMode {
		t.Fatal("expected initial setup mode")
	}

	postJSON(t, ts.URL+"/api/setup/device", map[string]any{
		"localName": "garden-finch",
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/hotspot", map[string]any{
		"ssid":            "Smartfinch-Pi-Hotspot",
		"password":        "",
		"passwordConfirm": "",
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/network", map[string]any{
		"ssid":     "Garden-Net",
		"password": "12345678",
		"hidden":   false,
		"priority": 8,
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/complete", map[string]any{}, http.StatusOK)

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if !cfg.SetupCompleted {
		t.Fatal("setup was not completed")
	}
	if cfg.Network.SSID != "Garden-Net" {
		t.Fatalf("unexpected ssid: %q", cfg.Network.SSID)
	}
	if len(cfg.Network.Profiles) != 1 {
		t.Fatalf("unexpected profile count: %d", len(cfg.Network.Profiles))
	}
	if cfg.Device.WebPasswordHash != "" {
		t.Fatal("device password should not be changed in setup flow")
	}
}

// The switch from the hotspot to a saved WLAN is triggered when the wizard
// completes and when a WLAN is saved afterwards, never in the middle of the
// wizard, whose visitor is most likely in the hotspot (F-02).
func TestWiFiSwitchTriggeredOnCompletionAndLaterSaves(t *testing.T) {
	var adapterLogs bytes.Buffer
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(&adapterLogs, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	triggers := func() int { return strings.Count(adapterLogs.String(), "switch to a saved WLAN not triggered") }

	wifi := map[string]any{"ssid": "Garden-Net", "password": "12345678", "priority": 8}
	postJSON(t, ts.URL+"/api/setup/network", wifi, http.StatusOK)
	if n := triggers(); n != 0 {
		t.Fatalf("saving a WLAN in the wizard triggered %d switches", n)
	}
	postJSON(t, ts.URL+"/api/setup/complete", map[string]any{}, http.StatusOK)
	if n := triggers(); n != 1 {
		t.Fatalf("completing the setup triggered %d switches, want 1", n)
	}
	postJSON(t, ts.URL+"/api/setup/network", wifi, http.StatusOK)
	if n := triggers(); n != 2 {
		t.Fatalf("saving a WLAN after the setup: %d triggers, want 2", n)
	}
}

func TestStylesAreServed(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/styles/main.css")
	if err != nil {
		t.Fatalf("get styles: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("styles status: %d", resp.StatusCode)
	}
	data, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(data, []byte("color-semantic.css")) {
		t.Fatalf("expected main.css imports, got: %s", string(data))
	}
}

func TestAudioSourcesEndpointReturnsJSONShape(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/audio/sources")
	if err != nil {
		t.Fatalf("get audio sources: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audio sources status: %d", resp.StatusCode)
	}

	var payload audioSourcesResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode audio sources: %v", err)
	}
	if payload.Sources == nil {
		t.Fatal("sources must be present")
	}
}

func TestBirdNETEndpointsWithoutManager(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	for _, endpoint := range []string{"/api/birdnet/detections", "/api/birdnet/status", "/api/birdnet/health"} {
		resp, err := http.Get(ts.URL + endpoint)
		if err != nil {
			t.Fatalf("get %s: %v", endpoint, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status=%d", endpoint, resp.StatusCode)
		}
	}
}

func TestRuntimeSettingsStateEndpointReturnsRuntimeConfig(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	state := getState(t, ts.URL)
	rt := state.Config.Runtime
	if rt.RecordSeconds != config.DefaultRecordSeconds || rt.PauseSeconds != config.DefaultPauseSeconds ||
		rt.ConfidenceThreshold != config.DefaultConfidenceThreshold {
		t.Fatalf("state does not carry the unified runtime defaults: %+v", rt)
	}
	if rt.AnalysisEnabled {
		t.Fatal("analysis must be off before setup completes")
	}
}

func TestRuntimeSettingsSaveViaEndpoint(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/settings/runtime", map[string]any{
		"analysisEnabled":     true,
		"recordSeconds":       15,
		"pauseSeconds":        5,
		"confidenceThreshold": 0.45,
	}, http.StatusOK)

	state := getState(t, ts.URL)
	if !state.Config.Runtime.AnalysisEnabled {
		t.Fatal("expected runtime.analysisEnabled to be true after save")
	}
	if state.Config.Runtime.RecordSeconds != 15 {
		t.Fatalf("unexpected recordSeconds: %d", state.Config.Runtime.RecordSeconds)
	}
	if state.Config.Runtime.PauseSeconds != 5 {
		t.Fatalf("unexpected pauseSeconds: %d", state.Config.Runtime.PauseSeconds)
	}
	if state.Config.Runtime.ConfidenceThreshold != 0.45 {
		t.Fatalf("unexpected confidenceThreshold: %f", state.Config.Runtime.ConfidenceThreshold)
	}
}

func TestStateLocalURLUsesCurrentHostname(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	state := getState(t, ts.URL)
	if state.Status.Hostname == "" {
		t.Fatal("status hostname must not be empty")
	}
	wantPrefix := "http://" + state.Status.Hostname + ".local:8080"
	if !strings.EqualFold(state.Config.Device.LocalURL, wantPrefix) {
		t.Fatalf("local URL mismatch: got %q, want %q", state.Config.Device.LocalURL, wantPrefix)
	}
}

func TestIconsAreServed(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/icons/app-icon.svg")
	if err != nil {
		t.Fatalf("get icon: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("icon status: %d", resp.StatusCode)
	}
	data, _ := io.ReadAll(resp.Body)
	if !bytes.Contains(data, []byte("<svg")) {
		t.Fatalf("expected svg payload, got: %s", string(data))
	}
}

func TestLegacyIconPathRedirects(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	req := httptest.NewRequest(http.MethodGet, "/icon.svg", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("legacy icon status: %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/icons/app-icon.svg" {
		t.Fatalf("legacy redirect location: %q", got)
	}
}

func TestSetupFlowCompletesWithoutWiFi(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/device", map[string]any{
		"localName": "garden-finch",
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/hotspot", map[string]any{
		"ssid":            "Smartfinch-Pi-Hotspot",
		"password":        "",
		"passwordConfirm": "",
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/complete", map[string]any{}, http.StatusOK)

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if !cfg.SetupCompleted {
		t.Fatal("setup was not completed")
	}
	if len(cfg.Network.Profiles) != 0 {
		t.Fatalf("unexpected profile count: %d", len(cfg.Network.Profiles))
	}
}

func TestDuplicateWiFiPrioritiesAreRejected(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/network", map[string]any{
		"ssid":     "Garden-Net",
		"password": "12345678",
		"hidden":   false,
		"priority": 1,
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/network", map[string]any{
		"ssid":     "Workshop",
		"password": "12345678",
		"hidden":   false,
		"priority": 1,
	}, http.StatusBadRequest)
}

func TestSetupNetworkPrioritiesAllowsHotspotZeroOnlyWithoutConfirm(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/network", map[string]any{
		"ssid":     "Garden-Net",
		"password": "12345678",
		"hidden":   false,
		"priority": 5,
	}, http.StatusOK)
	postJSON(t, ts.URL+"/api/setup/network", map[string]any{
		"ssid":     "Workshop",
		"password": "12345678",
		"hidden":   false,
		"priority": 4,
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/network/priorities", map[string]any{
		"order":           []string{"Workshop", "Garden-Net"},
		"hotspotPriority": 0,
	}, http.StatusOK)

	postJSON(t, ts.URL+"/api/setup/network/priorities", map[string]any{
		"order":                        []string{"Garden-Net", "Workshop"},
		"hotspotPriority":              6,
		"confirmHotspotPriorityChange": false,
	}, http.StatusBadRequest)

	postJSON(t, ts.URL+"/api/setup/network/priorities", map[string]any{
		"order":                        []string{"Garden-Net", "Workshop"},
		"hotspotPriority":              6,
		"confirmHotspotPriorityChange": true,
	}, http.StatusOK)

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Network.Profiles[0].SSID != "Garden-Net" || cfg.Network.Profiles[0].Priority != 10 {
		t.Fatalf("unexpected highest priority profile: %+v", cfg.Network.Profiles[0])
	}
	if cfg.Network.Profiles[1].SSID != "Workshop" || cfg.Network.Profiles[1].Priority != 9 {
		t.Fatalf("unexpected second profile: %+v", cfg.Network.Profiles[1])
	}
	if cfg.Network.Hotspot.Priority != 6 {
		t.Fatalf("unexpected hotspot priority: %d", cfg.Network.Hotspot.Priority)
	}
}

// Regression: a new WLAN order reached the config only; NetworkManager, which
// decides what the Pi joins, kept the old priorities.
func TestSetupNetworkPrioritiesReachNetworkManager(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	var adapterLog lockedBuffer
	adapter := system.NewAdapterWithMode(log.New(&adapterLog, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	for _, ssid := range []string{"Garden-Net", "Workshop"} {
		postJSON(t, ts.URL+"/api/setup/network", map[string]any{"ssid": ssid, "password": "12345678"}, http.StatusOK)
	}
	postJSON(t, ts.URL+"/api/setup/network/priorities", map[string]any{
		"order":           []string{"Workshop", "Garden-Net"},
		"hotspotPriority": 0,
	}, http.StatusOK)

	want := `WLAN autoconnect priorities were not changed ("Workshop"=10, "Garden-Net"=9)`
	if logs := adapterLog.String(); !strings.Contains(logs, want) {
		t.Fatalf("expected the order to be handed to the adapter (%s), log:\n%s", want, logs)
	}
}

// lockedBuffer is a log writer the test can read while the adapter writes.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestMergeWiFiProfilesPrefersConfiguredProfiles(t *testing.T) {
	profiles := mergeWiFiProfiles(
		[]config.WiFiProfile{
			{SSID: "preconfigured", Priority: 1, LastTestStatus: "system"},
			{Name: "preconfigured", File: "preconfigured.nmconnection", SSID: "Garden-Net", Priority: 4, LastTestStatus: "system"},
		},
		[]config.WiFiProfile{
			{SSID: "Garden-Net", Priority: 10, LastTestStatus: "ok"},
		},
	)

	if len(profiles) != 2 {
		t.Fatalf("unexpected profile count: %d", len(profiles))
	}
	if profiles[0].SSID != "Garden-Net" || profiles[0].Priority != 10 || profiles[0].LastTestStatus != "ok" {
		t.Fatalf("configured profile was not preferred: %+v", profiles[0])
	}
	if profiles[0].Name != "preconfigured" || profiles[0].File != "preconfigured.nmconnection" {
		t.Fatalf("system profile metadata was not preserved: %+v", profiles[0])
	}
	if profiles[1].SSID != "preconfigured" {
		t.Fatalf("expected system profile to remain visible: %+v", profiles[1])
	}
}

func getState(t *testing.T, baseURL string) stateResponse {
	t.Helper()
	resp, err := http.Get(baseURL + "/api/state")
	if err != nil {
		t.Fatalf("get state: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("state status: %d", resp.StatusCode)
	}
	var state stateResponse
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	return state
}

func postJSON(t *testing.T, url string, payload any, wantStatus int) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("post %s status %d, want %d: %s", url, resp.StatusCode, wantStatus, string(data))
	}
}

func getJSON(t *testing.T, url string, dst any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get %s: status %d", url, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}

func TestDetectionAPIEndpoints(t *testing.T) {
	dir := t.TempDir()
	// Seed a SQLite store with two detections, one carrying an audio clip.
	clip := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(clip, []byte("RIFF0000WAVEfmt "), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "test.db")
	now := time.Now().UTC()
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.95, Timestamp: now, AudioPath: clip})
	_ = seed.Write(birdnet.Detection{CommonName: "Sperling", ScientificName: "Passer domesticus", Confidence: 0.8, Timestamp: now.Add(-time.Minute)})
	if err := seed.Close(); err != nil { // flush
		t.Fatal(err)
	}
	store := config.NewStore(filepath.Join(dir, "config.json"))
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	// Paginated detections.
	var page struct {
		Items []struct {
			ID       int64 `json:"id"`
			HasAudio bool  `json:"hasAudio"`
		} `json:"items"`
		Total int `json:"total"`
	}
	getJSON(t, ts.URL+"/api/detections?limit=10", &page)
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("expected 2 detections, got total=%d items=%d", page.Total, len(page.Items))
	}

	// Species + statistics + recent + logs respond OK.
	for _, path := range []string{"/api/detections/recent", "/api/species", "/api/statistics?period=daily", "/api/birdnet/logs"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: status %d", path, resp.StatusCode)
		}
		resp.Body.Close()
	}

	// Species activity (F-20): both species in range; no coordinates, no sun.
	type activityResp struct {
		Species []struct {
			ScientificName string    `json:"scientificName"`
			Count          int       `json:"count"`
			Hours          [24]int   `json:"hours"`
			First          time.Time `json:"first"`
		} `json:"species"`
		Sun *struct {
			Sunrise int `json:"sunrise"`
			Sunset  int `json:"sunset"`
		} `json:"sun"`
	}
	activityURL := fmt.Sprintf("%s/api/statistics/species-activity?from=%d&to=%d&utcOffset=120", ts.URL, now.Add(-time.Hour).Unix(), now.Add(time.Hour).Unix())
	var act activityResp
	getJSON(t, activityURL, &act)
	if len(act.Species) != 2 || act.Sun != nil {
		t.Fatalf("activity without location: %+v", act)
	}
	// "first" (F-76): each species' earliest detection, to the second.
	wantFirst := map[string]time.Time{"Turdus merula": now, "Passer domesticus": now.Add(-time.Minute)}
	for _, sp := range act.Species {
		if want := wantFirst[sp.ScientificName].Truncate(time.Second); !sp.First.Equal(want) {
			t.Fatalf("%s: first = %v, want %v", sp.ScientificName, sp.First, want)
		}
	}
	if _, err := store.Save(func(c *config.Config) error { c.Runtime.SetCoordinates(52.52, 13.405); return nil }); err != nil {
		t.Fatal(err)
	}
	act = activityResp{}
	getJSON(t, activityURL, &act)
	if act.Sun == nil || act.Sun.Sunrise >= act.Sun.Sunset {
		t.Fatalf("activity with location: sun %+v", act.Sun)
	}
	for _, bad := range []string{"from=10&to=5", "from=0&to=99999999", "from=x&to=1"} {
		resp, err := http.Get(ts.URL + "/api/statistics/species-activity?" + bad)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status %d, want 400", bad, resp.StatusCode)
		}
	}

	// A heatmap cell (F-58): one species in [from, to).
	var cell struct {
		Items []struct {
			ScientificName string `json:"scientificName"`
		} `json:"items"`
		Total int `json:"total"`
	}
	getJSON(t, fmt.Sprintf("%s/api/detections?species=Turdus+merula&from=%d&to=%d", ts.URL, now.Add(-30*time.Second).Unix(), now.Add(time.Minute).Unix()), &cell)
	if cell.Total != 1 || len(cell.Items) != 1 || cell.Items[0].ScientificName != "Turdus merula" {
		t.Fatalf("species + range: %+v", cell)
	}
	getJSON(t, fmt.Sprintf("%s/api/detections?from=%d&to=%d", ts.URL, now.Add(-2*time.Minute).Unix(), now.Add(time.Minute).Unix()), &cell)
	if cell.Total != 2 {
		t.Fatalf("range only: total %d, want 2", cell.Total)
	}
	for _, bad := range []string{"from=10&to=5", "from=1", "species=x&to=x"} {
		resp, err := http.Get(ts.URL + "/api/detections?" + bad)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status %d, want 400", bad, resp.StatusCode)
		}
	}

	// Audio is served for the clip-bearing detection (find its id).
	var audioID int64
	for _, it := range page.Items {
		if it.HasAudio {
			audioID = it.ID
		}
	}
	if audioID == 0 {
		t.Fatal("expected one detection with audio")
	}
	resp, err := http.Get(ts.URL + "/api/detections/" + strconv.FormatInt(audioID, 10) + "/audio")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/wav" {
		t.Fatalf("audio: status=%d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	resp.Body.Close()

	// Analysis control toggles the persisted flag.
	postJSON(t, ts.URL+"/api/analysis/stop", map[string]any{}, http.StatusOK)
	if cfg, _ := store.Load(); cfg.Runtime.AnalysisEnabled {
		t.Fatal("expected analysis disabled after /stop")
	}
	postJSON(t, ts.URL+"/api/analysis/start", map[string]any{}, http.StatusOK)
	if cfg, _ := store.Load(); !cfg.Runtime.AnalysisEnabled {
		t.Fatal("expected analysis enabled after /start")
	}

	// Delete removes the row.
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/detections/"+strconv.FormatInt(audioID, 10), nil)
	dresp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if dresp.StatusCode != http.StatusOK {
		t.Fatalf("delete: status %d", dresp.StatusCode)
	}
	dresp.Body.Close()
	getJSON(t, ts.URL+"/api/detections", &page)
	if page.Total != 1 {
		t.Fatalf("expected 1 detection after delete, got %d", page.Total)
	}
}

// Regression: the settings form re-sent analysisEnabled from the state it had
// at page load. Start analysis, then save a threshold → analysis was silently
// stopped. Omitting the field must keep the current state; an explicit value
// (legacy wizard dashboard) still applies.
func TestRuntimeSettingsSaveKeepsAnalysisStateWhenOmitted(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/analysis/start", map[string]any{}, http.StatusOK)
	postJSON(t, ts.URL+"/api/settings/runtime", map[string]any{
		"recordSeconds": 15, "pauseSeconds": 5, "confidenceThreshold": 0.8,
	}, http.StatusOK)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Runtime.AnalysisEnabled {
		t.Fatal("saving runtime settings without analysisEnabled stopped the analysis")
	}
	if cfg.Runtime.ConfidenceThreshold != 0.8 {
		t.Fatalf("threshold not saved: %v", cfg.Runtime.ConfidenceThreshold)
	}

	postJSON(t, ts.URL+"/api/settings/runtime", map[string]any{
		"analysisEnabled": false, "recordSeconds": 15, "pauseSeconds": 5, "confidenceThreshold": 0.8,
	}, http.StatusOK)
	if cfg, _ := store.Load(); cfg.Runtime.AnalysisEnabled {
		t.Fatal("explicit analysisEnabled=false was ignored")
	}
}

// Regression: species detected in the same window share one clip. Deleting
// one of them removed the shared file, so the other detection still claimed
// hasAudio but its player got a 404.
func TestDeleteDetectionKeepsClipSharedByOtherDetection(t *testing.T) {
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip-shared.wav")
	if err := os.WriteFile(clip, []byte("RIFF0000WAVEfmt "), 0o600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "test.db")
	now := time.Now().UTC()
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", Confidence: 0.95, Timestamp: now, AudioPath: clip})
	_ = seed.Write(birdnet.Detection{CommonName: "Kohlmeise", Confidence: 0.8, Timestamp: now, AudioPath: clip})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	store := config.NewStore(filepath.Join(dir, "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	var page struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	getJSON(t, ts.URL+"/api/detections", &page)
	if len(page.Items) != 2 {
		t.Fatalf("seed: got %d detections", len(page.Items))
	}
	deleted, kept := page.Items[0].ID, page.Items[1].ID

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/detections/"+strconv.FormatInt(deleted, 10), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete: status %d", resp.StatusCode)
	}
	if _, err := os.Stat(clip); err != nil {
		t.Fatalf("shared clip was removed although another detection uses it: %v", err)
	}
	resp, err = http.Get(ts.URL + "/api/detections/" + strconv.FormatInt(kept, 10) + "/audio")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audio of remaining detection: status %d, want 200", resp.StatusCode)
	}
}

// Regression (stage 2): the device name entered in the wizard was only
// stored, never applied — the shown http://<name>.local:8080 did not work.
// Completing the setup applies it; startAnalysis switches detection on.
func TestSetupCompleteAppliesHostnameAndStartsAnalysis(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/device", map[string]any{"localName": "Vogelstation Garten"}, http.StatusOK)
	if got := adapter.Hostname(); got == "vogelstation-garten" {
		t.Fatal("hostname must not change before the setup is completed")
	}
	postJSON(t, ts.URL+"/api/setup/complete", map[string]any{"startAnalysis": true}, http.StatusOK)

	state := getState(t, ts.URL)
	if state.Status.Hostname != "vogelstation-garten" {
		t.Fatalf("hostname not applied: %q", state.Status.Hostname)
	}
	if state.Config.Device.LocalURL != "http://vogelstation-garten.local:8080" {
		t.Fatalf("local URL does not follow the device name: %q", state.Config.Device.LocalURL)
	}
	if !state.Config.Runtime.AnalysisEnabled {
		t.Fatal("startAnalysis did not enable the analysis")
	}
}

// Completing without the option (or with an empty body, as older clients
// send) leaves the analysis off.
func TestSetupCompleteWithoutStartAnalysisKeepsAnalysisOff(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/setup/complete", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("complete with empty body: status %d", resp.StatusCode)
	}
	if cfg, _ := store.Load(); !cfg.SetupCompleted || cfg.Runtime.AnalysisEnabled {
		t.Fatalf("unexpected state after complete: setup=%v analysis=%v", cfg.SetupCompleted, cfg.Runtime.AnalysisEnabled)
	}
}

// After the setup, renaming the device in the app applies it immediately.
func TestSetupDeviceAfterSetupAppliesHostnameImmediately(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(cfg *config.Config) error { cfg.SetupCompleted = true; return nil }); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/device", map[string]any{"localName": "finch-2"}, http.StatusOK)
	if got := adapter.Hostname(); got != "finch-2" {
		t.Fatalf("hostname not applied after setup: %q", got)
	}
}

// Stage 2: after setup the app is the single UI. /setup used to serve a
// second, divergent dashboard (own runtime form, contradicting status).
func TestSetupPathRedirectsToAppAfterCompletion(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	defer ts.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, err := client.Get(ts.URL + "/setup")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/setup during onboarding: status %d, want 200 (wizard)", resp.StatusCode)
	}

	postJSON(t, ts.URL+"/api/setup/complete", map[string]any{}, http.StatusOK)
	resp, err = client.Get(ts.URL + "/setup")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Fatalf("/setup after completion: status %d location %q, want 302 → /", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestSummaryEndpoint(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	now := time.Now().UTC()
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-time.Hour)})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	server := NewServer(config.NewStore(filepath.Join(dir, "config.json")), system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	var sum birdnet.Summary
	getJSON(t, ts.URL+"/api/summary?since="+strconv.FormatInt(now.Add(-2*time.Hour).Unix(), 10), &sum)
	if sum.Detections != 1 || sum.Species != 1 || sum.Latest == nil || sum.Latest.CommonName != "Amsel" {
		t.Fatalf("summary: %+v", sum)
	}
	resp, err := http.Get(ts.URL + "/api/summary?since=yesterday")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid since: status %d, want 400", resp.StatusCode)
	}
}

// Records (F-78): without a database the three objects are null; utcOffset
// (minutes) sets the local day.
func TestRecordsEndpoint(t *testing.T) {
	dir := t.TempDir()
	server := NewServer(config.NewStore(filepath.Join(dir, "config.json")), system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	var empty map[string]any
	getJSON(t, ts.URL+"/api/statistics/records", &empty)
	for _, key := range []string{"busiestDay", "richestDay", "busiestHour"} {
		if v, ok := empty[key]; !ok || v != nil {
			t.Fatalf("without data %s = %v (present %v), want null", key, v, ok)
		}
	}
	if empty["speciesTotal"] != float64(0) || empty["daysActive"] != float64(0) {
		t.Fatalf("without data: %+v", empty)
	}

	dbPath := filepath.Join(dir, "test.db")
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	// 2026-06-10 23:30 UTC = 2026-06-11 01:30 CEST.
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Date(2026, 6, 10, 23, 30, 0, 0, time.UTC)})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	server.SetDetectionStore(repo)

	var utc, cest birdnet.Records
	getJSON(t, ts.URL+"/api/statistics/records", &utc)
	if utc.SpeciesTotal != 1 || utc.DaysActive != 1 || utc.LongestStreak != 1 || utc.BusiestDay == nil || utc.BusiestDay.Date != "2026-06-10" {
		t.Fatalf("UTC records: %+v (busiest %+v)", utc, utc.BusiestDay)
	}
	getJSON(t, ts.URL+"/api/statistics/records?utcOffset=120", &cest)
	if cest.RichestDay == nil || cest.RichestDay.Date != "2026-06-11" || cest.RichestDay.Species != 1 {
		t.Fatalf("CEST records: richest day %+v, want 2026-06-11 with 1", cest.RichestDay)
	}
}

// until ends the summary's range: yesterday up to the same time of day for
// the home page (F-68). It must be a unix timestamp after since.
func TestSummaryEndpointUntil(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	now := time.Now().UTC()
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []birdnet.Detection{
		{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-5 * time.Hour)},
		{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-4 * time.Hour)},
		{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: now.Add(-time.Hour)},
	} {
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
	server := NewServer(config.NewStore(filepath.Join(dir, "config.json")), system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	unix := func(d time.Duration) string { return strconv.FormatInt(now.Add(d).Unix(), 10) }
	since := unix(-6 * time.Hour)

	var part birdnet.Summary
	getJSON(t, ts.URL+"/api/summary?since="+since+"&until="+unix(-2*time.Hour), &part)
	if part.Detections != 2 || part.Species != 1 || len(part.Top) != 1 || part.Top[0].Count != 2 {
		t.Fatalf("until two hours ago: %+v, want 2 detections of 1 species", part)
	}
	if part.Latest == nil || part.Latest.CommonName != "Kohlmeise" {
		t.Fatalf("until two hours ago: latest %+v, want the newest detection overall", part.Latest)
	}
	var whole birdnet.Summary
	getJSON(t, ts.URL+"/api/summary?since="+since, &whole)
	if whole.Detections != 3 || whole.Species != 2 {
		t.Fatalf("without until: %+v, want 3 detections of 2 species", whole)
	}

	for name, query := range map[string]string{
		"not a number":       "since=" + since + "&until=noon",
		"equal to since":     "since=" + since + "&until=" + since,
		"before since":       "since=" + since + "&until=" + unix(-7*time.Hour),
		"before the default": "until=" + unix(-48*time.Hour), // since defaults to 24 hours ago
	} {
		resp, err := http.Get(ts.URL + "/api/summary?" + query)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("until %s: status %d, want 400", name, resp.StatusCode)
		}
	}
}

// The worker mirrors analysis_enabled only on its next loop; the status
// endpoint reports the configured switch right away, so the UI does not show
// "paused" directly after starting the analysis.
func TestBirdNETStatusReportsConfiguredSwitchImmediately(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	manager := birdnet.NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, nil, nil) // never started
	ts := httptest.NewServer(NewServerWithBirdNET(store, adapter, log.New(io.Discard, "", 0), manager).Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/analysis/start", map[string]any{}, http.StatusOK)
	var status birdnet.WorkerStatus
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	if !status.Enabled {
		t.Fatal("status reports paused right after /api/analysis/start")
	}
	postJSON(t, ts.URL+"/api/analysis/stop", map[string]any{}, http.StatusOK)
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	if status.Enabled {
		t.Fatal("status reports enabled right after /api/analysis/stop")
	}
}

// A night of "Siren" detections (before the group filter existed) can be
// listed and removed in one go; birds and clips still in use stay.
func TestExcludedDetectionsListAndDelete(t *testing.T) {
	dir := t.TempDir()
	sirenClip := filepath.Join(dir, "clip-siren.wav")
	sharedClip := filepath.Join(dir, "clip-shared.wav")
	for _, p := range []string{sirenClip, sharedClip} {
		if err := os.WriteFile(p, []byte("RIFF0000WAVEfmt "), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(dir, "test.db")
	now := time.Now().UTC()
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = seed.Write(birdnet.Detection{CommonName: "Siren", ScientificName: "Siren", Confidence: 0.9, Timestamp: now.Add(-time.Duration(i) * time.Minute), AudioPath: sirenClip})
	}
	_ = seed.Write(birdnet.Detection{CommonName: "Green Frog", ScientificName: "Lithobates clamitans", Confidence: 0.8, Timestamp: now, AudioPath: sharedClip})
	_ = seed.Write(birdnet.Detection{CommonName: "Uhu", ScientificName: "Bubo bubo", Confidence: 0.9, Timestamp: now, AudioPath: sharedClip})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	server := NewServer(config.NewStore(filepath.Join(dir, "config.json")), system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	var listed struct {
		Total   int `json:"total"`
		Species []struct {
			ScientificName string `json:"scientificName"`
			Group          string `json:"group"`
		} `json:"species"`
	}
	getJSON(t, ts.URL+"/api/detections/excluded", &listed)
	if listed.Total != 4 || len(listed.Species) != 2 {
		t.Fatalf("excluded: %+v, want 3 sirens + 1 frog", listed)
	}

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/detections/excluded", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete excluded: status %d", resp.StatusCode)
	}
	var page struct {
		Total int `json:"total"`
	}
	getJSON(t, ts.URL+"/api/detections", &page)
	if page.Total != 1 {
		t.Fatalf("remaining detections: %d, want only the owl", page.Total)
	}
	if _, err := os.Stat(sirenClip); !os.IsNotExist(err) {
		t.Fatal("orphaned siren clip was not removed")
	}
	if _, err := os.Stat(sharedClip); err != nil {
		t.Fatal("clip still used by the owl was removed")
	}
}

// The build version (Dockerfile ldflags) is visible in /healthz and the
// settings, so a field report can be matched to the code that ran.
func TestHealthzAndStateReportVersion(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	server := NewServer(store, system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	server.SetVersion("b514078-dirty")
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	var health struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	getJSON(t, ts.URL+"/healthz", &health)
	if !health.OK || health.Version != "b514078-dirty" {
		t.Fatalf("healthz: %+v", health)
	}
	if state := getState(t, ts.URL); state.Version != "b514078-dirty" {
		t.Fatalf("state version: %q", state.Version)
	}
}

// The free-space reserve is set in the storage form; an omitted field (or an
// omitted count/age, where 0 now means "no cap") keeps the stored value.
func TestRuntimeSettingsFreeSpaceReserve(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	server := NewServer(store, system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	base := map[string]any{"recordSeconds": 15, "pauseSeconds": 5, "confidenceThreshold": 0.7}
	with := func(k string, v any) map[string]any {
		out := map[string]any{k: v}
		for bk, bv := range base {
			out[bk] = bv
		}
		return out
	}

	postJSON(t, ts.URL+"/api/settings/runtime", with("audioRetentionDays", 30), http.StatusOK)
	postJSON(t, ts.URL+"/api/settings/runtime", with("audioMinFreePercent", 3), http.StatusBadRequest)
	postJSON(t, ts.URL+"/api/settings/runtime", with("audioMinFreePercent", 20), http.StatusOK)
	postJSON(t, ts.URL+"/api/settings/runtime", with("audioMaxClips", 800), http.StatusOK)
	postJSON(t, ts.URL+"/api/settings/runtime", base, http.StatusOK)

	rt := getState(t, ts.URL).Config.Runtime
	if rt.AudioMinFreePercent != 20 || rt.AudioMaxClips != 800 || rt.AudioRetentionDays != 30 {
		t.Fatalf("runtime after partial saves: %+v", rt)
	}
}

// The system status shows the SD card: free space, the reserve and the
// retained clips.
func TestBirdNETStatusReportsStorage(t *testing.T) {
	t.Setenv("SMARTFINCH_AUDIO_DIR", filepath.Join(t.TempDir(), "clips"))
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	manager := birdnet.NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, nil, nil) // never started
	ts := httptest.NewServer(NewServerWithBirdNET(store, adapter, log.New(io.Discard, "", 0), manager).Handler())
	defer ts.Close()

	var status birdnet.WorkerStatus
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	st := status.Storage
	if !st.Available || st.TotalBytes == 0 || st.ReserveBytes == 0 || st.ReserveBytes > st.TotalBytes/2 {
		t.Fatalf("storage status: %+v", st)
	}
}

// Spectrograms of evicted clips used to stay on the card: the cache sweep
// removes every image whose detection has no recording any more, and images
// of an older rendering style.
func TestPruneSpectrogramCacheRemovesImagesWithoutRecording(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_ = seed.Write(birdnet.Detection{CommonName: "Uhu", ScientificName: "Bubo bubo", Confidence: 0.9, Timestamp: now, AudioPath: filepath.Join(dir, "clip-uhu.wav")})
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-time.Minute)})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	recent, err := repo.RecentDetections(10)
	if err != nil || len(recent) != 2 {
		t.Fatalf("seeded detections: %v %v", recent, err)
	}
	ids := map[string]int64{}
	for _, d := range recent {
		ids[d.CommonName] = d.ID
	}

	cache := filepath.Join(dir, "spectrograms")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{ // file → kept
		fmt.Sprintf("%d%s", ids["Uhu"], spectrogramCacheSuffix):   true,
		fmt.Sprintf("%d%s", ids["Amsel"], spectrogramCacheSuffix): false, // recording evicted
		"999" + spectrogramCacheSuffix:                            false, // detection deleted
		fmt.Sprintf("%d-v2.png", ids["Uhu"]):                      false, // older rendering
		fmt.Sprintf("%d.png", ids["Uhu"]):                         false, // older rendering
		"notes.txt":                                               true,  // not a cache image
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(cache, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	server := NewServer(config.NewStore(filepath.Join(dir, "config.json")), system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe"), log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	server.SetSpectrogrammer(nil, cache)

	server.PruneSpectrogramCache()
	for name, kept := range files {
		_, err := os.Stat(filepath.Join(cache, name))
		if exists := err == nil; exists != kept {
			t.Errorf("%s: exists=%v, want %v", name, exists, kept)
		}
	}
}
