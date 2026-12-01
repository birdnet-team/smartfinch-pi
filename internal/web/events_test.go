package web

import (
	"bufio"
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

// F-33: a published detection reaches an open /events stream as an SSE
// "detection" event with the JSON payload of the detection.
func TestEventsStreamDeliversDetectionEvents(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events status: %d", resp.StatusCode)
	}

	lines := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	// The handler sends an initial status event right after subscribing —
	// once it arrives, the detection subscription is guaranteed active.
	waitForLine(t, lines, "event: status", 5*time.Second)

	server.PublishDetection(birdnet.Detection{
		CommonName:     "Amsel",
		ScientificName: "Turdus merula",
		Confidence:     0.93,
		Timestamp:      time.Now().UTC(),
		AudioPath:      "/tmp/clip.wav",
	})

	waitForLine(t, lines, "event: detection", 5*time.Second)
	data := waitForPrefix(t, lines, "data: ", 5*time.Second)
	if !strings.Contains(data, `"commonName":"Amsel"`) {
		t.Fatalf("detection payload missing species: %s", data)
	}
	// HasAudio must be derived for the SSE payload like everywhere else.
	if !strings.Contains(data, `"hasAudio":true`) {
		t.Fatalf("detection payload missing derived hasAudio: %s", data)
	}
}

func waitForLine(t *testing.T, lines <-chan string, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("stream closed while waiting for %q", want)
			}
			if strings.TrimSpace(line) == want {
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q", want)
		}
	}
}

func waitForPrefix(t *testing.T, lines <-chan string, prefix string, timeout time.Duration) string {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("stream closed while waiting for prefix %q", prefix)
			}
			if strings.HasPrefix(line, prefix) {
				return line
			}
		case <-deadline:
			t.Fatalf("timed out waiting for prefix %q", prefix)
		}
	}
}
