package web

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// F-83/F-84: the tester report carries device, settings and detection
// figures, the latitude only in whole degrees, and nothing that names the
// device, its network or the exact place.
func TestSystemReport(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "report.db")
	seed, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = seed.Write(birdnet.Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Now().Add(-time.Hour)})
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	repo, err := birdnet.NewSQLiteStore(log.New(io.Discard, "", 0), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	store := config.NewStore(filepath.Join(dir, "config.json"))
	lat, lon := 52.52, 13.41
	if _, err := store.Save(func(c *config.Config) error {
		c.Device.Hostname = "geheimname"
		c.Device.WebName = "webgeheim"
		c.Network.SSID = "HeimnetzGeheim"
		c.Network.LastIPAddress = "192.168.77.12"
		c.Runtime.Location = "Raum 12 Geheim"
		c.Runtime.Latitude, c.Runtime.Longitude = &lat, &lon
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	server.SetDetectionStore(repo)
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)

	resp := doJSON(t, http.MethodGet, ts.URL+"/api/system/report", nil, nil, "")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, want 200", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Version *string `json:"version"`
		Device  struct {
			Arch string `json:"arch"`
		} `json:"device"`
		Settings struct {
			LatitudeRounded *int    `json:"latitudeRounded"`
			Threshold       float64 `json:"confidenceThreshold"`
		} `json:"settings"`
		Detections struct {
			Total int `json:"total"`
			Top7d []struct {
				ScientificName string `json:"scientificName"`
			} `json:"top7d"`
		} `json:"detections"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.Version == nil || body.Device.Arch == "" || body.Settings.Threshold == 0 {
		t.Fatalf("missing figures: %s", raw)
	}
	if body.Settings.LatitudeRounded == nil || *body.Settings.LatitudeRounded != 53 {
		t.Fatalf("latitude must be rounded to 53: %s", raw)
	}
	if body.Detections.Total != 1 || len(body.Detections.Top7d) != 1 || body.Detections.Top7d[0].ScientificName != "Turdus merula" {
		t.Fatalf("detections: %s", raw)
	}
	for _, leak := range []string{"geheim", "Geheim", "192.168.77.12", "52.52", "13.41", "hostname", "ipAddresses", "connectedSsid", "longitude"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("report leaks %q: %s", leak, raw)
		}
	}
}
