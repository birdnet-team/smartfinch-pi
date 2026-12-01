package web

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
	"github.com/birdnet-team/smartfinch-pi/internal/update"
)

const updateTestAsset = "smartfinch-linux-arm64"

// newUpdateTestServer serves the app in safe mode with an updater that talks
// to a fake GitHub offering v0.2.0.
func newUpdateTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	binary := []byte("smartfinch v0.2.0")
	const base = "/" + update.DefaultRepo + "/releases/download/v0.2.0/"
	gh := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + update.DefaultRepo + "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v0.2.0",
				"html_url":     "https://github.com/" + update.DefaultRepo + "/releases/tag/v0.2.0",
				"published_at": "2026-11-01T10:00:00Z",
				"assets":       []map[string]any{{"name": updateTestAsset, "size": len(binary)}, {"name": "SHA256SUMS"}},
			})
		case base + "SHA256SUMS":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(binary), updateTestAsset)
		case base + updateTestAsset:
			_, _ = w.Write(binary)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gh.Close)

	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	updater, err := update.New(update.Options{
		Current:     "v0.1.0",
		Dir:         filepath.Join(t.TempDir(), "update"),
		Asset:       updateTestAsset,
		Trigger:     adapter,
		APIURL:      gh.URL,
		DownloadURL: gh.URL,
		Client:      gh.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	server.SetUpdater(updater)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func decodeUpdateStatus(t *testing.T, resp *http.Response, wantStatus int) update.Status {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d, want %d: %s", resp.StatusCode, wantStatus, body)
	}
	var st update.Status
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

// F-39: check, then install; safe mode downloads and verifies but does not
// start the update unit.
func TestUpdateCheckAndInstallSafeMode(t *testing.T) {
	ts := newUpdateTestServer(t)

	resp, err := http.Get(ts.URL + "/api/system/update")
	if err != nil {
		t.Fatal(err)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control %q", cc)
	}
	st := decodeUpdateStatus(t, resp, http.StatusOK)
	if st.Current != "v0.1.0" || st.Check != nil || st.Install.State != update.InstallIdle {
		t.Fatalf("initial status %+v", st)
	}

	// Only the version the check offered can be installed.
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/system/update/install", map[string]any{"version": "v0.2.0"}, nil, "")
	var conflict struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&conflict)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict || conflict.Code != "not_checked" {
		t.Fatalf("install before check: %d %q, want 409 not_checked", resp.StatusCode, conflict.Code)
	}

	st = decodeUpdateStatus(t, doJSON(t, http.MethodPost, ts.URL+"/api/system/update/check", nil, nil, ""), http.StatusOK)
	if st.Check == nil || !st.Check.Available || st.Check.Latest != "v0.2.0" {
		t.Fatalf("check %+v", st.Check)
	}

	resp = doJSON(t, http.MethodPost, ts.URL+"/api/system/update/install", map[string]any{}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("install without version: %d, want 400", resp.StatusCode)
	}

	st = decodeUpdateStatus(t, doJSON(t, http.MethodPost, ts.URL+"/api/system/update/install", map[string]any{"version": "v0.2.0"}, nil, ""), http.StatusAccepted)
	if st.Install.Version != "v0.2.0" {
		t.Fatalf("install %+v", st.Install)
	}
	deadline := time.Now().Add(5 * time.Second)
	for st.Install.State == update.InstallDownloading && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		resp, err := http.Get(ts.URL + "/api/system/update")
		if err != nil {
			t.Fatal(err)
		}
		st = decodeUpdateStatus(t, resp, http.StatusOK)
	}
	if st.Install.State != update.InstallSimulated {
		t.Fatalf("install %+v, want simulated", st.Install)
	}
}

func TestUpdateWithoutUpdaterIsUnavailable(t *testing.T) {
	ts := newTimeTestServer(t)
	resp, err := http.Get(ts.URL + "/api/system/update")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || body.Code != "update_unavailable" {
		t.Fatalf("status %d code %q, want 503 update_unavailable", resp.StatusCode, body.Code)
	}
}

// Contacting the release server is state-changing for the network: a
// cross-origin page must not trigger it.
func TestUpdateCheckRejectsCrossOrigin(t *testing.T) {
	ts := newUpdateTestServer(t)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/system/update/check", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin check: status %d, want 403", resp.StatusCode)
	}
}
