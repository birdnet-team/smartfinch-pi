package birdnet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// DefaultSidecarURL is where the bundled BirdNET TFLite sidecar service
// (deploy/birdnet/birdnet_server.py) listens by default.
const DefaultSidecarURL = "http://127.0.0.1:7667"

// HTTPRunner delegates analysis to a long-running local BirdNET sidecar
// service over HTTP. The sidecar keeps the TFLite model loaded between
// requests, which avoids the per-chunk model load cost of spawning a CLI —
// essential on a Raspberry Pi Zero 2 W.
//
// API contract (see deploy/birdnet/birdnet_server.py):
//
//	GET  /healthz            -> 200 {"ok": true, ...}
//	POST /analyze            <- {"path": "/abs/file.wav", "minConfidence": 0.75}
//	                         -> {"detections": [{"commonName", "scientificName",
//	                             "confidence", "startSec", "endSec"}]}
//	POST /species            <- {"latitude", "longitude", "week", "threshold"}
//	                         -> {"species": [{"scientificName", "commonName", "score"}]}
//	                            (503 without range model, 404 on older sidecars)
type HTTPRunner struct {
	logger  *log.Logger
	baseURL string
	client  *http.Client
}

// NewHTTPRunner creates a runner against the given base URL. An empty URL
// leaves the runner unconfigured.
func NewHTTPRunner(logger *log.Logger, baseURL string) *HTTPRunner {
	if logger == nil {
		logger = log.New(os.Stdout, "birdnet:http: ", log.LstdFlags|log.LUTC)
	}
	return &HTTPRunner{
		logger:  logger,
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		// Inference on a Pi Zero 2 W takes a few seconds per 3s window; a
		// long chunk can hold several windows, so allow generous time.
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// NewHTTPRunnerFromEnv reads SMARTFINCH_BIRDNET_URL, defaulting to the local
// sidecar address.
func NewHTTPRunnerFromEnv(logger *log.Logger) *HTTPRunner {
	url := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_URL"))
	if url == "" {
		url = DefaultSidecarURL
	}
	return NewHTTPRunner(logger, url)
}

func (r *HTTPRunner) Configured() bool {
	return r != nil && r.baseURL != ""
}

// Reachable reports whether the sidecar answers its health endpoint. Used at
// startup to log whether the BirdNET analysis process is installed/running.
func (r *HTTPRunner) Reachable(ctx context.Context) bool {
	if !r.Configured() {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.baseURL+"/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

type httpAnalyzeRequest struct {
	Path          string  `json:"path"`
	MinConfidence float64 `json:"minConfidence"`
	Overlap       float64 `json:"overlap"`
}

type httpAnalyzeResponse struct {
	Detections []struct {
		CommonName     string  `json:"commonName"`
		ScientificName string  `json:"scientificName"`
		Confidence     float64 `json:"confidence"`
		StartSec       float64 `json:"startSec"`
		EndSec         float64 `json:"endSec"`
	} `json:"detections"`
	Error string `json:"error"`
}

// Spectrogram asks the sidecar to render a PNG spectrogram of the given clip.
// startSec/endSec optionally select a sub-range (0,0 = whole file). Returns the
// raw PNG bytes.
func (r *HTTPRunner) Spectrogram(ctx context.Context, wavPath string, startSec, endSec float64) ([]byte, error) {
	if !r.Configured() {
		return nil, fmt.Errorf("birdnet sidecar URL is not configured")
	}
	body, err := json.Marshal(map[string]any{"path": wavPath, "startSec": startSec, "endSec": endSec})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+"/spectrogram", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("birdnet sidecar spectrogram request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read spectrogram response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("birdnet sidecar spectrogram error (status %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

// ExpectedSpecies asks the sidecar's range model which species occur at the
// place in BirdNET week (1–48) with at least the given probability (F-32).
// A sidecar without range model (503) or from before F-32 (404) yields
// ErrRangeModelUnavailable.
func (r *HTTPRunner) ExpectedSpecies(ctx context.Context, lat, lon float64, week int, threshold float64) ([]ExpectedSpecies, error) {
	if !r.Configured() {
		return nil, ErrRangeModelUnavailable
	}
	body, err := json.Marshal(map[string]any{"latitude": lat, "longitude": lon, "week": week, "threshold": threshold})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+"/species", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("birdnet sidecar species request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read species response: %w", err)
	}
	var parsed struct {
		Species []ExpectedSpecies `json:"species"`
		Error   string            `json:"error"`
	}
	_ = json.Unmarshal(raw, &parsed)
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%w: sidecar predates the range filter (reinstall with deploy/birdnet/install-birdnet.sh)", ErrRangeModelUnavailable)
	case resp.StatusCode == http.StatusServiceUnavailable:
		return nil, fmt.Errorf("%w: %s", ErrRangeModelUnavailable, parsed.Error)
	case resp.StatusCode != http.StatusOK:
		msg := parsed.Error
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return nil, fmt.Errorf("birdnet sidecar species error (status %d): %s", resp.StatusCode, msg)
	}
	if parsed.Species == nil {
		parsed.Species = []ExpectedSpecies{}
	}
	return parsed.Species, nil
}

func (r *HTTPRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	if !r.Configured() {
		return nil, fmt.Errorf("birdnet sidecar URL is not configured")
	}
	if _, err := os.Stat(wavPath); err != nil {
		return nil, err
	}

	body, err := json.Marshal(httpAnalyzeRequest{Path: wavPath, MinConfidence: minConfidence, Overlap: overlapSeconds})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.baseURL+"/analyze", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("birdnet sidecar request failed (is birdnet-server.service running?): %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read sidecar response: %w", err)
	}
	var parsed httpAnalyzeResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("invalid sidecar response (status %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := parsed.Error
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return nil, fmt.Errorf("birdnet sidecar error (status %d): %s", resp.StatusCode, msg)
	}

	detections := make([]Detection, 0, len(parsed.Detections))
	for _, d := range parsed.Detections {
		if d.Confidence < minConfidence {
			continue
		}
		windowSeconds := d.EndSec - d.StartSec
		if windowSeconds <= 0 {
			windowSeconds = 3.0
		}
		detections = append(detections, Detection{
			CommonName:     d.CommonName,
			ScientificName: d.ScientificName,
			Confidence:     d.Confidence,
			Timestamp:      ts.Add(time.Duration(d.StartSec * float64(time.Second))),
			SourceID:       sourceID,
			WindowStart:    d.StartSec,
			WindowSeconds:  windowSeconds,
			OverlapUsed:    overlapSeconds,
		})
	}
	return detections, nil
}
