package web

import (
	"encoding/json"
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

// F-35: the audio level test endpoint returns a structured measurement. With
// a safe-mode manager the value is simulated and reads "ok".
func TestAudioTestEndpointReturnsMeasurement(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	manager := birdnet.NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, nil, nil)
	server := NewServerWithBirdNET(store, adapter, log.New(io.Discard, "", 0), manager)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/audio/test", nil, nil, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audio test status: %d", resp.StatusCode)
	}
	var result struct {
		Status    string  `json:"status"`
		RMS       float64 `json:"rms"`
		Verdict   string  `json:"verdict"`
		Source    string  `json:"source"`
		Simulated bool    `json:"simulated"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Status != "ok" || result.Verdict != "ok" || !result.Simulated {
		t.Fatalf("unexpected measurement: %+v", result)
	}
	if result.RMS <= 0 || result.Source != "test" {
		t.Fatalf("implausible measurement values: %+v", result)
	}
}

// Without a wired manager the endpoint degrades with 503 instead of panicking.
func TestAudioTestEndpointWithoutManager(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/audio/test", nil, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without manager, got %d", resp.StatusCode)
	}
}
