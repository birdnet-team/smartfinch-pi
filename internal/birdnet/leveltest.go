package birdnet

import (
	"errors"
	"os"
	"time"
)

// Microphone level test (F-35).
//
// The most common field problem is "nothing gets detected" because the mic
// input is muted or its gain sits at zero. The level test makes the input
// level visible in the UI without a restart: a short on-demand capture into
// tmpfs whose RMS is reported and whose file is discarded immediately.
//
// Device coordination: the ALSA device is exclusive. While the duty-cycle
// worker is enabled, the test does not fight over the device — it reuses the
// cycle's most recent measurement when fresh, and reports "busy" otherwise.

// Level verdict thresholds (empirical, see features.md F-35): a healthy
// outdoor mic sits well above 0.003 RMS; below 0.0003 the input is
// effectively silent (muted mixer, dead cable).
const (
	levelSilentRMS = 0.0003
	levelLowRMS    = 0.003
)

// ErrCaptureBusy means the analysis cycle currently owns the microphone and
// no fresh cycle measurement was available to reuse.
var ErrCaptureBusy = errors.New("microphone is in use by the analysis cycle; try again shortly")

// ErrNoMicrophone means no usable capture source is available.
var ErrNoMicrophone = errors.New("no microphone available")

// LevelTest is one microphone level measurement.
type LevelTest struct {
	RMS     float64 `json:"rms"`
	Samples int     `json:"samples"`
	// Source is "test" for an on-demand capture or "cycle" when the value
	// was reused from the running analysis cycle's last capture.
	Source     string    `json:"source"`
	SourceID   string    `json:"sourceId,omitempty"`
	CapturedAt time.Time `json:"capturedAt"`
	// Simulated marks safe-mode values (development without hardware).
	Simulated bool `json:"simulated,omitempty"`
}

// LevelVerdict classifies an RMS value: "silent", "low", or "ok".
func LevelVerdict(rms float64) string {
	switch {
	case rms < levelSilentRMS:
		return "silent"
	case rms < levelLowRMS:
		return "low"
	default:
		return "ok"
	}
}

// TestCapture measures the current microphone input level (F-35). seconds is
// clamped to 1–5 (default 2). Never restarts or reconfigures anything.
func (m *Manager) TestCapture(seconds int) (LevelTest, error) {
	if seconds < 1 || seconds > 5 {
		seconds = 2
	}

	if m.mode != "real" {
		// Safe mode: deterministic simulated level so the UI flow is fully
		// testable without audio hardware.
		return LevelTest{
			RMS:        0.02,
			Samples:    seconds * 48000,
			Source:     "test",
			SourceID:   "safe-mock",
			CapturedAt: time.Now().UTC(),
			Simulated:  true,
		}, nil
	}

	cfg := m.config()
	if cfg.Enabled {
		// Duty cycle active: reuse its most recent measurement when fresh
		// (one full cycle plus margin) instead of colliding on the device.
		st := m.Status()
		freshness := time.Duration(cfg.RecordSeconds+cfg.PauseSeconds+15) * time.Second
		if !st.LastCaptureAt.IsZero() && time.Since(st.LastCaptureAt) < freshness {
			return LevelTest{
				RMS:        st.LastCaptureRms,
				Samples:    st.LastCaptureSamples,
				Source:     "cycle",
				SourceID:   st.LastSourceID,
				CapturedAt: st.LastCaptureAt,
			}, nil
		}
		return LevelTest{}, ErrCaptureBusy
	}

	sourceID, hasMic := "", false
	if m.probe != nil {
		sourceID, hasMic = m.probe()
	}
	if !hasMic {
		return LevelTest{}, ErrNoMicrophone
	}

	// Short on-demand capture into the tmpfs capture dir; the file is
	// discarded right after measuring — this is a meter, not a recording.
	path, err := m.captureChunk(sourceID, seconds)
	if err != nil {
		return LevelTest{}, err
	}
	defer func() { _ = os.Remove(path) }()

	samples, rms, err := audioSampleStats(path)
	if err != nil {
		return LevelTest{}, err
	}
	return LevelTest{
		RMS:        rms,
		Samples:    samples,
		Source:     "test",
		SourceID:   sourceID,
		CapturedAt: time.Now().UTC(),
	}, nil
}
