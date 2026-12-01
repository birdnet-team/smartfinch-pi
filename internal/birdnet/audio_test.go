package birdnet

import (
	"math"
	"path/filepath"
	"testing"
)

func TestExtractWavSegment(t *testing.T) {
	sr := birdnetSampleRate
	// 6 seconds of a ramp so we can tell which slice we extracted.
	total := 6 * sr
	samples := make([]float64, total)
	for i := range samples {
		samples[i] = float64(i) / float64(total) // 0..1 ramp
	}

	dst := filepath.Join(t.TempDir(), "seg.wav")
	if err := extractWavSegment(samples, sr, 1.5, 3.0, dst); err != nil {
		t.Fatalf("extract: %v", err)
	}

	got, gotSR, err := readAudioSamples(dst)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if gotSR != sr {
		t.Fatalf("sample rate: want %d got %d", sr, gotSR)
	}
	// Exactly 3 seconds of samples.
	if len(got) != 3*sr {
		t.Fatalf("length: want %d got %d", 3*sr, len(got))
	}
	// First sample of the slice should be ~ ramp value at t=1.5s.
	wantFirst := samples[int(1.5*float64(sr))]
	if math.Abs(got[0]-wantFirst) > 0.01 {
		t.Fatalf("first sample: want ~%.3f got %.3f", wantFirst, got[0])
	}
}

func TestExtractWavSegmentZeroPadsBeyondEnd(t *testing.T) {
	sr := birdnetSampleRate
	samples := make([]float64, sr) // only 1 second of audio
	for i := range samples {
		samples[i] = 0.5
	}
	dst := filepath.Join(t.TempDir(), "pad.wav")
	// Ask for a 3s window starting at 0 -> 1s of data + 2s of zero padding.
	if err := extractWavSegment(samples, sr, 0, 3.0, dst); err != nil {
		t.Fatalf("extract: %v", err)
	}
	got, _, err := readAudioSamples(dst)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if len(got) != 3*sr {
		t.Fatalf("length: want %d got %d", 3*sr, len(got))
	}
	if math.Abs(got[sr/2]-0.5) > 0.01 {
		t.Fatalf("expected real audio in first second, got %.3f", got[sr/2])
	}
	if math.Abs(got[2*sr]) > 0.01 {
		t.Fatalf("expected zero padding past 1s, got %.3f", got[2*sr])
	}
}
