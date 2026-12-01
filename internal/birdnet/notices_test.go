package birdnet

import (
	"context"
	"errors"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// noticeRecorder collects the device notices (F-83) the manager raises.
type noticeRecorder struct {
	mu    sync.Mutex
	codes []string
	last  map[string]map[string]string
}

func (r *noticeRecorder) report(level, code string, params map[string]string, every time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.codes = append(r.codes, code)
	if r.last == nil {
		r.last = map[string]map[string]string{}
	}
	r.last[code] = params
}

func (r *noticeRecorder) has(code string) (map[string]string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.last[code]
	return p, ok
}

// Below the reserve the janitor deletes recordings and says so; if the space
// is still short afterwards, that is an error notice of its own.
func TestRetentionRaisesStorageNotices(t *testing.T) {
	dir := t.TempDir()
	writeOldClips(t, dir, 4, 1<<20)
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	m.audioDir = dir
	const gib = uint64(1 << 30)
	m.statDisk = func(string) (uint64, uint64, error) { return 10*gib - 1, 100 * gib, nil }
	rec := &noticeRecorder{}
	m.SetNoticeFunc(rec.report)

	m.enforceRetention(true)
	evicted, ok := rec.has("storage_evicted")
	if !ok || evicted["n"] != "4" || evicted["mb"] != "4" {
		t.Fatalf("storage_evicted %v (%v), notices %v", evicted, ok, rec.codes)
	}
	low, ok := rec.has("storage_low")
	if !ok || low["reserve_mb"] != "10240" {
		t.Fatalf("storage_low %v (%v)", low, ok)
	}
}

// failingRunner fails its first n analyses, then succeeds.
type failingRunner struct {
	n     int32
	calls atomic.Int32
}

func (r *failingRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	if r.calls.Add(1) <= r.n {
		return nil, errors.New("sidecar unreachable: connection refused\ndetails")
	}
	return nil, nil
}
func (r *failingRunner) Configured() bool { return true }

// Three failed analyses in a row raise "analysis failing" (first line of
// the error only); the next success raises "running again", once.
func TestAnalysisFailingAndRecoveredNotices(t *testing.T) {
	cfg := func() RuntimeConfig {
		return RuntimeConfig{Enabled: true, RecordSeconds: 1, PauseSeconds: 0, MinConfidence: 0.5, MaxDetections: 16, MaxQueue: 2, SourcePollSecs: 1}
	}
	probe := func() (string, bool) { return "hw:1,0", true }
	runner := &failingRunner{n: 3}
	m := NewManager(log.New(io.Discard, "", 0), "real", probe, cfg, runner, &fakeRecorder{})
	rec := &noticeRecorder{}
	m.SetNoticeFunc(rec.report)
	m.Start()
	defer m.Stop()

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := rec.has("analysis_recovered"); ok {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	failing, ok := rec.has("analysis_failing")
	if !ok || failing["error"] != "sidecar unreachable: connection refused" {
		t.Fatalf("analysis_failing %v (%v), notices %v", failing, ok, rec.codes)
	}
	if _, ok := rec.has("analysis_recovered"); !ok {
		t.Fatalf("no analysis_recovered, notices %v", rec.codes)
	}
	time.Sleep(200 * time.Millisecond) // more successful windows
	rec.mu.Lock()
	defer rec.mu.Unlock()
	n := 0
	for _, c := range rec.codes {
		if c == "analysis_failing" || c == "analysis_recovered" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want one failing and one recovered notice, got %v", rec.codes)
	}
}
