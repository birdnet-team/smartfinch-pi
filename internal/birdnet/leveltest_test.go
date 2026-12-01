package birdnet

import (
	"io"
	"log"
	"testing"
	"time"
)

func TestLevelVerdictThresholds(t *testing.T) {
	cases := map[float64]string{
		0.0:    "silent",
		0.0002: "silent",
		0.0003: "low",
		0.0029: "low",
		0.003:  "ok",
		0.02:   "ok",
	}
	for rms, want := range cases {
		if got := LevelVerdict(rms); got != want {
			t.Fatalf("LevelVerdict(%v) = %q, want %q", rms, got, want)
		}
	}
}

// Safe mode returns a deterministic simulated measurement so the UI flow is
// testable without audio hardware.
func TestTestCaptureSafeModeSimulates(t *testing.T) {
	m := NewManager(log.New(io.Discard, "", 0), "safe", nil, nil, &fakeRunner{}, &fakeRecorder{})
	level, err := m.TestCapture(2)
	if err != nil {
		t.Fatalf("safe-mode test capture: %v", err)
	}
	if !level.Simulated || level.Source != "test" || level.RMS <= 0 {
		t.Fatalf("unexpected simulated level: %+v", level)
	}
	if LevelVerdict(level.RMS) != "ok" {
		t.Fatalf("simulated level should read ok, got %q (rms %v)", LevelVerdict(level.RMS), level.RMS)
	}
}

// While the duty cycle is enabled and no fresh cycle measurement exists,
// the test must report busy instead of fighting over the ALSA device.
func TestTestCaptureBusyWhenEnabledWithoutFreshCapture(t *testing.T) {
	cfg := func() RuntimeConfig {
		c := DefaultRuntimeConfig()
		c.Enabled = true
		c.RecordSeconds = 15
		c.PauseSeconds = 0
		return c
	}
	m := NewManager(log.New(io.Discard, "", 0), "real", nil, cfg, &fakeRunner{}, &fakeRecorder{})
	if _, err := m.TestCapture(2); err != ErrCaptureBusy {
		t.Fatalf("expected ErrCaptureBusy, got %v", err)
	}
}

// A fresh cycle measurement is reused instead of a new capture.
func TestTestCaptureReusesFreshCycleMeasurement(t *testing.T) {
	cfg := func() RuntimeConfig {
		c := DefaultRuntimeConfig()
		c.Enabled = true
		c.RecordSeconds = 15
		c.PauseSeconds = 0
		return c
	}
	m := NewManager(log.New(io.Discard, "", 0), "real", nil, cfg, &fakeRunner{}, &fakeRecorder{})
	captureAt := time.Now().UTC().Add(-5 * time.Second)
	m.updateStatus(func(st *WorkerStatus) {
		st.LastCaptureAt = captureAt
		st.LastCaptureRms = 0.0123
		st.LastCaptureSamples = 720000
		st.LastSourceID = "hw:1,0"
	})

	level, err := m.TestCapture(2)
	if err != nil {
		t.Fatalf("expected reuse of cycle measurement, got error: %v", err)
	}
	if level.Source != "cycle" || level.RMS != 0.0123 || level.SourceID != "hw:1,0" {
		t.Fatalf("unexpected reused level: %+v", level)
	}
	if !level.CapturedAt.Equal(captureAt) {
		t.Fatalf("capturedAt not taken from cycle: %v", level.CapturedAt)
	}
}

// Disabled cycle + no microphone → clear error (UI shows "no microphone").
func TestTestCaptureWithoutMicrophone(t *testing.T) {
	cfg := func() RuntimeConfig {
		c := DefaultRuntimeConfig()
		c.Enabled = false
		return c
	}
	probe := func() (string, bool) { return "", false }
	m := NewManager(log.New(io.Discard, "", 0), "real", probe, cfg, &fakeRunner{}, &fakeRecorder{})
	if _, err := m.TestCapture(2); err != ErrNoMicrophone {
		t.Fatalf("expected ErrNoMicrophone, got %v", err)
	}
}
