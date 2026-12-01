package birdnet

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHTTPRunnerAnalyze(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "chunk.wav")
	if err := os.WriteFile(wavPath, []byte("RIFF"), 0o600); err != nil {
		t.Fatal(err)
	}

	var gotReq httpAnalyzeRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/analyze":
			if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
				t.Errorf("decode request: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"detections": []map[string]any{
					{"commonName": "Amsel", "scientificName": "Turdus merula", "confidence": 0.91, "startSec": 3.0, "endSec": 6.0},
					{"commonName": "Low", "scientificName": "Below threshold", "confidence": 0.10, "startSec": 0.0, "endSec": 3.0},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := NewHTTPRunner(nil, srv.URL)
	if !r.Configured() {
		t.Fatal("runner should be configured")
	}
	if !r.Reachable(context.Background()) {
		t.Fatal("runner should be reachable")
	}

	ts := time.Date(2026, 6, 11, 10, 0, 0, 0, time.UTC)
	detections, err := r.Analyze(context.Background(), wavPath, "hw:0,0", 0.75, 1.0, ts)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if gotReq.Path != wavPath || gotReq.MinConfidence != 0.75 || gotReq.Overlap != 1.0 {
		t.Errorf("unexpected request payload: %+v", gotReq)
	}
	if len(detections) != 1 {
		t.Fatalf("want 1 detection above threshold, got %d", len(detections))
	}
	d := detections[0]
	if d.CommonName != "Amsel" || d.ScientificName != "Turdus merula" {
		t.Errorf("unexpected species: %+v", d)
	}
	if want := ts.Add(3 * time.Second); !d.Timestamp.Equal(want) {
		t.Errorf("timestamp: want %v, got %v", want, d.Timestamp)
	}
	if d.SourceID != "hw:0,0" {
		t.Errorf("sourceID: got %q", d.SourceID)
	}
	if d.WindowStart != 3.0 || d.WindowSeconds != 3.0 || d.OverlapUsed != 1.0 {
		t.Errorf("window metadata: start=%v window=%v overlap=%v", d.WindowStart, d.WindowSeconds, d.OverlapUsed)
	}
}

func TestHTTPRunnerSidecarError(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "chunk.wav")
	if err := os.WriteFile(wavPath, []byte("RIFF"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "boom"})
	}))
	defer srv.Close()

	r := NewHTTPRunner(nil, srv.URL)
	if _, err := r.Analyze(context.Background(), wavPath, "hw:0,0", 0.5, 0.0, time.Now()); err == nil {
		t.Fatal("expected error from sidecar failure")
	}
}

func TestHTTPRunnerUnreachable(t *testing.T) {
	r := NewHTTPRunner(nil, "http://127.0.0.1:1") // nothing listens here
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if r.Reachable(ctx) {
		t.Fatal("should not be reachable")
	}
}

func TestNewRunnerFromEnv(t *testing.T) {
	t.Setenv("SMARTFINCH_BIRDNET_CMD", "")
	t.Setenv("SMARTFINCH_BIRDNET_URL", "")
	if _, ok := NewRunnerFromEnv(nil).(*HTTPRunner); !ok {
		t.Fatal("default runner should be the HTTP sidecar runner")
	}
	t.Setenv("SMARTFINCH_BIRDNET_CMD", "mycmd --i {input}")
	if _, ok := NewRunnerFromEnv(nil).(*CommandRunner); !ok {
		t.Fatal("explicit SMARTFINCH_BIRDNET_CMD should select the command runner")
	}
}
