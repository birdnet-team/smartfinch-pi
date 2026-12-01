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

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

func newTimeTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// F-37: the client can read the Pi clock and set it (safe mode simulates the
// offset, so the full flow is testable without touching the host clock).
func TestSystemTimeGetAndSet(t *testing.T) {
	ts := newTimeTestServer(t)

	var status struct {
		EpochMs   int64  `json:"epochMs"`
		Timezone  string `json:"timezone"`
		NTPSynced bool   `json:"ntpSynced"`
	}
	getJSON(t, ts.URL+"/api/system/time", &status)
	if status.EpochMs == 0 {
		t.Fatal("expected a non-zero epochMs")
	}
	if status.NTPSynced {
		t.Fatal("safe mode must report ntpSynced=false")
	}

	// Set the clock one hour ahead and verify the reported time follows.
	target := time.Now().Add(time.Hour).UnixMilli()
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/system/time", map[string]any{"epochMs": target}, nil, "")
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("set time: status %d, want 200", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	driftMs := status.EpochMs - target
	if driftMs < -5000 || driftMs > 5000 {
		t.Fatalf("clock did not follow the set request: reported %d, target %d (drift %d ms)", status.EpochMs, target, driftMs)
	}
}

func TestSystemTimeSetRejectsImplausibleValues(t *testing.T) {
	ts := newTimeTestServer(t)

	for _, epochMs := range []int64{0, time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), time.Date(2222, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()} {
		resp := doJSON(t, http.MethodPost, ts.URL+"/api/system/time", map[string]any{"epochMs": epochMs}, nil, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("epochMs=%d: status %d, want 400", epochMs, resp.StatusCode)
		}
	}
}

// Setting the time is a protected write (F-41).
func TestSystemTimeSetRequiresAuthWhenProtected(t *testing.T) {
	ts, _ := newProtectedServer(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/system/time", map[string]any{"epochMs": time.Now().UnixMilli()}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated set time: status %d, want 401", resp.StatusCode)
	}
}
