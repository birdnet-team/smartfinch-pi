package audio

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ALSARecorder records from ALSA with arecord. It satisfies
// birdnet.Recorder; the capture worker gets it from main.
type ALSARecorder struct{}

func (r *ALSARecorder) Record(ctx context.Context, sourceID, outPath string, seconds int) error {
	args, err := arecordArgs(sourceID, outPath, seconds)
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "arecord", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("record audio: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// arecordArgs builds the arecord call for one capture: 48 kHz mono S16,
// WAV unless outPath ends in .raw or .pcm.
func arecordArgs(sourceID, outPath string, seconds int) ([]string, error) {
	device := strings.TrimSpace(sourceID)
	if device == "" {
		return nil, fmt.Errorf("empty source ID")
	}
	if seconds < 1 {
		seconds = 1
	}
	typeArg := "wav"
	if ext := strings.ToLower(filepath.Ext(outPath)); ext == ".raw" || ext == ".pcm" {
		typeArg = "raw"
	}
	// Use the "plug" plugin so ALSA converts rate/format when the microphone
	// does not natively support 48kHz mono S16.
	if strings.HasPrefix(device, "hw:") {
		device = "plughw:" + strings.TrimPrefix(device, "hw:")
	}
	return []string{
		"-q",
		"-D", device,
		"-f", "S16_LE",
		"-r", "48000",
		"-c", "1",
		"-t", typeArg,
		"-d", strconv.Itoa(seconds),
		outPath,
	}, nil
}
