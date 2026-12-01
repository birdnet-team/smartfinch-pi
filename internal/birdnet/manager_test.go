package birdnet

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

type fakeRunner struct{}

func (r *fakeRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	return []Detection{{
		CommonName:     "Common Raven",
		ScientificName: "Corvus corax",
		Confidence:     0.9,
		Timestamp:      ts,
		SourceID:       sourceID,
		WindowStart:    0,
		WindowSeconds:  3.0,
		OverlapUsed:    overlapSeconds,
	}}, nil
}
func (r *fakeRunner) Configured() bool { return true }

type fakeRecorder struct{ n atomic.Uint64 }

func (r *fakeRecorder) Record(ctx context.Context, sourceID, outWAV string, seconds int) error {
	r.n.Add(1)
	if err := os.MkdirAll(filepath.Dir(outWAV), 0o700); err != nil {
		return err
	}
	return os.WriteFile(outWAV, []byte("RIFF....WAVE"), 0o600)
}

func TestManagerPipeline(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	recorder := &fakeRecorder{}
	cfg := func() RuntimeConfig {
		return RuntimeConfig{
			Enabled:        true,
			RecordSeconds:  1,
			PauseSeconds:   1,
			MinConfidence:  0.5,
			MaxDetections:  16,
			MaxQueue:       2,
			SourcePollSecs: 1,
		}
	}
	probe := func() (string, bool) { return "hw:1,0", true }
	m := NewManager(logger, "real", probe, cfg, &fakeRunner{}, recorder)
	m.Start()
	defer m.Stop()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(m.Detections()) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	dets := m.Detections()
	if len(dets) == 0 {
		t.Fatal("expected detections")
	}
	if dets[len(dets)-1].ScientificName != "Corvus corax" {
		t.Fatalf("unexpected detection: %+v", dets[len(dets)-1])
	}
	if recorder.n.Load() == 0 {
		t.Fatal("expected recorder usage")
	}
}

// F-33: the detection listener fires for every pushed detection, outside the
// manager lock (calling Detections() from the callback must not deadlock).
func TestDetectionListenerReceivesPushedDetections(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	var got []Detection
	m.SetDetectionListener(func(d Detection) {
		_ = m.Detections() // must not deadlock: listener runs outside the lock
		got = append(got, d)
	})

	m.pushDetections([]Detection{
		{CommonName: "Amsel", ScientificName: "Turdus merula"},
		{CommonName: "Sperling", ScientificName: "Passer domesticus"},
	})

	if len(got) != 2 {
		t.Fatalf("listener calls: got %d, want 2", len(got))
	}
	if got[0].CommonName != "Amsel" || got[1].CommonName != "Sperling" {
		t.Fatalf("listener received wrong detections: %+v", got)
	}
}

// closeRecorder is a DetectionPersister that records whether it was closed
// (Close is where the SQLite store flushes its pending batch).
type closeRecorder struct{ closed atomic.Bool }

func (p *closeRecorder) Write(Detection) error { return nil }
func (p *closeRecorder) Close() error          { p.closed.Store(true); return nil }

// Regression: the ingest loop slept with time.Sleep, so Stop — and with it
// the final SQLite flush on service shutdown — blocked for up to
// pause_seconds (max 3600 s), long past systemd's stop timeout.
func TestManagerStopDoesNotWaitOutPause(t *testing.T) {
	recorder := &fakeRecorder{}
	cfg := func() RuntimeConfig {
		return RuntimeConfig{Enabled: true, RecordSeconds: 1, PauseSeconds: 3600, MinConfidence: 0.5, MaxDetections: 16, MaxQueue: 2, SourcePollSecs: 1}
	}
	probe := func() (string, bool) { return "hw:1,0", true }
	m := NewManager(log.New(io.Discard, "", 0), "real", probe, cfg, &fakeRunner{}, recorder)
	persister := &closeRecorder{}
	m.SetPersister(persister)
	m.Start()

	deadline := time.Now().Add(5 * time.Second)
	for recorder.n.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if recorder.n.Load() == 0 {
		t.Fatal("worker never captured")
	}
	time.Sleep(100 * time.Millisecond) // now inside the 3600 s pause

	stopped := make(chan struct{})
	go func() { m.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop blocked on the pause between captures")
	}
	if !persister.closed.Load() {
		t.Fatal("Stop did not close (flush) the persister")
	}
}

// slowRecorder takes a while to "record" and notes when recording began.
type slowRecorder struct {
	mu      sync.Mutex
	started time.Time
}

func (r *slowRecorder) Record(ctx context.Context, sourceID, outWAV string, seconds int) error {
	r.mu.Lock()
	if r.started.IsZero() {
		r.started = time.Now().UTC()
	}
	r.mu.Unlock()
	time.Sleep(400 * time.Millisecond)
	if err := os.MkdirAll(filepath.Dir(outWAV), 0o700); err != nil {
		return err
	}
	return os.WriteFile(outWAV, []byte("RIFF....WAVE"), 0o600)
}

// tsRunner reports the capture timestamp the manager passes to Analyze.
type tsRunner struct{ ts chan time.Time }

func (r *tsRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	select {
	case r.ts <- ts:
	default:
	}
	return nil, nil
}
func (r *tsRunner) Configured() bool { return true }

// Regression: the job timestamp was taken after recording finished, so every
// detection (timestamp = capture time + window offset) lagged by the
// recording length.
func TestCaptureTimestampIsRecordingStart(t *testing.T) {
	recorder := &slowRecorder{}
	runner := &tsRunner{ts: make(chan time.Time, 1)}
	cfg := func() RuntimeConfig {
		return RuntimeConfig{Enabled: true, RecordSeconds: 1, PauseSeconds: 3600, MinConfidence: 0.5, MaxDetections: 16, MaxQueue: 2, SourcePollSecs: 1}
	}
	probe := func() (string, bool) { return "hw:1,0", true }
	m := NewManager(log.New(io.Discard, "", 0), "real", probe, cfg, runner, recorder)
	m.Start()
	defer m.Stop()

	select {
	case ts := <-runner.ts:
		recorder.mu.Lock()
		started := recorder.started
		recorder.mu.Unlock()
		if ts.After(started) {
			t.Fatalf("capture timestamp %v is after recording start %v (lags by %v)", ts, started, ts.Sub(started))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no analysis job received")
	}
}

// The worker fallback must use the same defaults as a fresh config.
func TestDefaultRuntimeConfigMatchesConfigDefaults(t *testing.T) {
	d := DefaultRuntimeConfig()
	if d.RecordSeconds != config.DefaultRecordSeconds || d.PauseSeconds != config.DefaultPauseSeconds ||
		d.MinConfidence != config.DefaultConfidenceThreshold || d.AudioMaxClips != config.DefaultAudioMaxClips ||
		d.AudioMaxAgeHours != config.DefaultAudioRetentionDays*24 || d.CleanupStrategy != config.DefaultAudioCleanupStrategy {
		t.Fatalf("worker defaults deviate from internal/config: %+v", d)
	}
}

func det(sci string, conf float64, ts time.Time, windowStart float64) Detection {
	return Detection{ScientificName: sci, CommonName: sci, Confidence: conf, Timestamp: ts, WindowStart: windowStart, WindowSeconds: 3}
}

// Reported from the field: one night produced 2293 "Siren" detections and
// American frogs, and the flood evicted the clips of real birds. Non-bird
// classes are dropped before storing; animal groups are opt-in, human sounds
// and noises never kept.
func TestSelectDetectionsKeepsBirdsAndEnabledGroupsOnly(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	now := time.Now().UTC()
	capture := []Detection{
		det("Garrulus glandarius", 0.88, now, 0),
		det("Siren", 0.95, now, 0),
		det("Human vocal", 0.9, now, 3),
		det("Lithobates clamitans", 0.7, now, 3),
		det("Oecanthus fultoni", 0.7, now, 6),
	}

	got := m.selectDetections(append([]Detection{}, capture...), RuntimeConfig{})
	if len(got) != 1 || got[0].ScientificName != "Garrulus glandarius" {
		t.Fatalf("default must keep birds only, got %+v", got)
	}
	if st := m.Status(); st.FilteredDetections != 4 {
		t.Fatalf("filtered counter = %d, want 4", st.FilteredDetections)
	}

	got = m.selectDetections(append([]Detection{}, capture...), RuntimeConfig{Groups: GroupFilter{Amphibians: true, Insects: true, Mammals: true}})
	names := map[string]bool{}
	for _, d := range got {
		names[d.ScientificName] = true
	}
	if !names["Lithobates clamitans"] || !names["Oecanthus fultoni"] || names["Siren"] || names["Human vocal"] {
		t.Fatalf("enabled groups kept wrong set: %v", names)
	}
}

// A continuous sound used to yield one detection per 3-s window. With the
// repeat cooldown a capture keeps the most confident window per species and
// later captures within the cooldown add nothing.
func TestSelectDetectionsMergesRepeatsOfTheSameSpecies(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	cfg := RuntimeConfig{RepeatCooldownSeconds: 60}
	t0 := time.Date(2026, 10, 20, 22, 0, 0, 0, time.UTC)
	capture := func(start time.Time) []Detection {
		var out []Detection
		for i, conf := range []float64{0.81, 0.93, 0.85, 0.9, 0.8} { // 5 windows of 15 s
			out = append(out, det("Turdus merula", conf, start.Add(time.Duration(i*3)*time.Second), float64(i*3)))
		}
		return append(out, det("Erithacus rubecula", 0.9, start.Add(6*time.Second), 6))
	}

	first := m.selectDetections(capture(t0), cfg)
	if len(first) != 2 {
		t.Fatalf("first capture: %d detections, want 2 (one per species)", len(first))
	}
	for _, d := range first {
		if d.ScientificName == "Turdus merula" && (d.Confidence != 0.93 || d.WindowStart != 3) {
			t.Fatalf("must keep the most confident window (and its clip offset), got %+v", d)
		}
	}
	if again := m.selectDetections(capture(t0.Add(20*time.Second)), cfg); len(again) != 0 {
		t.Fatalf("capture within the cooldown stored %d detections, want 0", len(again))
	}
	if later := m.selectDetections(capture(t0.Add(70*time.Second)), cfg); len(later) != 2 {
		t.Fatalf("capture after the cooldown stored %d detections, want 2", len(later))
	}
	if st := m.Status(); st.MergedDetections != 4+6+4 {
		t.Fatalf("merged counter = %d, want 14", st.MergedDetections)
	}

	// 0 disables the cooldown: every window is stored.
	if all := m.selectDetections(capture(t0.Add(time.Hour)), RuntimeConfig{}); len(all) != 6 {
		t.Fatalf("cooldown 0 stored %d detections, want all 6", len(all))
	}
}

// Privacy (F-29): a bird heard in the same window as a human voice is kept,
// but its clip is not — it would contain the voice.
func TestSelectDetectionsSuppressesAudioInWindowsWithHumanVoice(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	now := time.Now().UTC()
	got := m.selectDetections([]Detection{
		det("Turdus merula", 0.9, now, 0),
		det("Human vocal", 0.8, now, 0),
		det("Erithacus rubecula", 0.9, now.Add(3*time.Second), 3),
	}, RuntimeConfig{})
	if len(got) != 2 {
		t.Fatalf("birds must be kept, got %+v", got)
	}
	for _, d := range got {
		if want := d.ScientificName == "Turdus merula"; d.NoAudio != want {
			t.Fatalf("%s: NoAudio=%v, want %v", d.ScientificName, d.NoAudio, want)
		}
	}
}

// writeOldClips creates n orphan clips of size bytes, older than the grace
// period that protects a clip whose DB row is not flushed yet.
func writeOldClips(t *testing.T, dir string, n, size int) {
	t.Helper()
	old := time.Now().Add(-2 * time.Hour)
	for i := 0; i < n; i++ {
		p := filepath.Join(dir, fmt.Sprintf("clip-%02d.wav", i))
		if err := os.WriteFile(p, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
}

func countClips(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// The clip limit follows the free space on the SD card: with room to spare
// nothing is deleted (and a new clip does not trigger a directory scan);
// below the reserve the janitor deletes, reports it and the storage figures
// follow.
func TestRetentionKeepsTheFreeSpaceReserve(t *testing.T) {
	dir := t.TempDir()
	writeOldClips(t, dir, 4, 1000)
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	m.audioDir = dir
	const gib = uint64(1 << 30)
	free := 50 * gib
	m.statDisk = func(string) (uint64, uint64, error) { return free, 100 * gib, nil }
	evictions := 0
	m.SetEvictionListener(func() { evictions++ })

	m.enforceRetention(true)
	st := m.Storage()
	if countClips(t, dir) != 4 || evictions != 0 {
		t.Fatalf("plenty of space: nothing may be deleted (%d clips, %d evictions)", countClips(t, dir), evictions)
	}
	if !st.Available || st.ReserveBytes != 10*gib || st.Low || st.ClipCount != 4 || st.ClipBytes != 4000 {
		t.Fatalf("storage figures: %+v", st)
	}

	writeOldClips(t, dir, 5, 1000) // clip-04 is new
	m.enforceRetention(false)
	if got := m.Storage().ClipCount; got != 4 {
		t.Fatalf("a new clip with room to spare must not trigger a scan; clip count %d", got)
	}

	free = 10*gib - 1
	m.enforceRetention(false)
	if countClips(t, dir) != 0 || evictions != 1 {
		t.Fatalf("below the reserve the orphans go first (%d clips left, %d evictions)", countClips(t, dir), evictions)
	}
	if st := m.Storage(); !st.Low || st.ClipCount != 0 || st.ClipBytes != 0 {
		t.Fatalf("storage figures after eviction: %+v", st)
	}
}
