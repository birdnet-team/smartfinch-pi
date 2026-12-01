//go:build linux && cgo
// +build linux,cgo

package birdnet

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tflite "github.com/mattn/go-tflite"
)

// TFLiteRunner runs the BirdNET v2.4 TFLite audio model in-process.
//
// The BirdNET v2.4 audio model takes a raw mono waveform of exactly 3 seconds
// at 48 kHz (input shape [1, 144000], float32 in [-1, 1]) and returns one
// logit per species label. Spectrogram computation happens inside the model,
// so no mel preprocessing is required here. Output logits are mapped to
// confidences with a sigmoid, matching BirdNET-Analyzer.
type TFLiteRunner struct {
	logger     *log.Logger
	modelPath  string
	labels     []string
	model      *tflite.Model
	interp     *tflite.Interpreter
	mu         sync.Mutex
	configured bool
	timeout    time.Duration
}

const (
	defaultTFLiteModelPath = "data/BirdNET_v2.4_tflite_fp16/audio-model-fp16.tflite"
	defaultTFLiteLabelsRel = "labels/en_us.txt"

	// birdnetSampleRate is defined in audio.go (shared, non-cgo).
	birdnetWindowSamples = 3 * birdnetSampleRate // 3 second windows
	// Windows shorter than this are dropped instead of zero-padded.
	birdnetMinWindowSamples = birdnetWindowSamples / 2
)

// NewTFLiteRunner attempts to load a TFLite model from path. If path is empty
// it will look at SMARTFINCH_BIRDNET_MODEL env var or default to the bundled
// BirdNET FP16 model under data/BirdNET_v2.4_tflite_fp16/audio-model-fp16.tflite.
// It also loads labels from SMARTFINCH_BIRDNET_LABELS or the bundled
// en_us label file in the same model directory.
func NewTFLiteRunner(logger *log.Logger, modelPath string) (*TFLiteRunner, error) {
	if logger == nil {
		logger = log.New(os.Stdout, "birdnet:tflite: ", log.LstdFlags|log.LUTC)
	}
	if modelPath == "" {
		modelPath = os.Getenv("SMARTFINCH_BIRDNET_MODEL")
	}
	if modelPath == "" {
		modelPath = defaultTFLiteModelPath
	}

	if _, err := os.Stat(modelPath); err != nil {
		return &TFLiteRunner{logger: logger, modelPath: modelPath, configured: false}, fmt.Errorf("model not found: %w", err)
	}

	labelPath := os.Getenv("SMARTFINCH_BIRDNET_LABELS")
	if labelPath == "" {
		labelPath = filepath.Join(filepath.Dir(modelPath), defaultTFLiteLabelsRel)
	}

	labels, err := loadLabels(labelPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load labels from %s: %w", labelPath, err)
	}

	model := tflite.NewModelFromFile(modelPath)
	if model == nil {
		return nil, fmt.Errorf("failed to load tflite model from %s", modelPath)
	}

	opts := tflite.NewInterpreterOptions()
	opts.SetNumThread(2)
	interp := tflite.NewInterpreter(model, opts)
	if interp == nil {
		model.Delete()
		opts.Delete()
		return nil, fmt.Errorf("failed to create tflite interpreter")
	}

	if interp.AllocateTensors() != tflite.OK {
		interp.Delete()
		model.Delete()
		opts.Delete()
		return nil, fmt.Errorf("allocate tensors failed")
	}

	r := &TFLiteRunner{
		logger:     logger,
		modelPath:  modelPath,
		labels:     labels,
		model:      model,
		interp:     interp,
		configured: true,
		timeout:    60 * time.Second,
	}
	logger.Printf("loaded tflite model: %s (%d labels)", modelPath, len(labels))
	return r, nil
}

func (r *TFLiteRunner) Configured() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.configured
}

// Analyze runs BirdNET inference over the recorded chunk. The chunk is split
// into 3 second windows stepped by 3.0-overlapSeconds; each window is fed to
// the model and all species with sigmoid confidence >= minConfidence are
// reported.
func (r *TFLiteRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.configured || r.interp == nil {
		return nil, fmt.Errorf("tflite runner not configured")
	}
	if _, err := os.Stat(wavPath); err != nil {
		return nil, fmt.Errorf("wav file missing: %w", err)
	}

	samples, sr, err := readAudioSamples(wavPath)
	if err != nil {
		return nil, err
	}
	if sr != birdnetSampleRate {
		samples = resampleLinear(samples, sr, birdnetSampleRate)
	}
	if len(samples) < birdnetMinWindowSamples {
		return nil, fmt.Errorf("audio too short for analysis: %d samples", len(samples))
	}

	inT := r.interp.GetInputTensor(0)
	if inT == nil {
		return nil, fmt.Errorf("model has no input tensor")
	}
	inLen := 1
	for i := 0; i < inT.NumDims(); i++ {
		inLen *= inT.Dim(i)
	}
	if inLen != birdnetWindowSamples {
		return nil, fmt.Errorf("unexpected model input size %d (want %d raw audio samples)", inLen, birdnetWindowSamples)
	}

	outT := r.interp.GetOutputTensor(0)
	if outT == nil {
		return nil, fmt.Errorf("model has no output tensor")
	}
	outLen := 1
	for i := 0; i < outT.NumDims(); i++ {
		outLen *= outT.Dim(i)
	}

	input := make([]float32, birdnetWindowSamples)
	output := make([]float32, outLen)
	var detections []Detection

	if overlapSeconds < 0 {
		overlapSeconds = 0
	} else if overlapSeconds > 2.5 {
		overlapSeconds = 2.5
	}
	step := int(math.Round((3.0 - overlapSeconds) * float64(birdnetSampleRate)))
	if step < 1 {
		step = birdnetWindowSamples
	}

	for start := 0; start < len(samples); start += step {
		select {
		case <-ctx.Done():
			return detections, ctx.Err()
		default:
		}
		end := start + birdnetWindowSamples
		if end > len(samples) {
			if len(samples)-start < birdnetMinWindowSamples {
				break
			}
			end = len(samples)
		}
		for i := range input {
			if start+i < end {
				input[i] = float32(samples[start+i])
			} else {
				input[i] = 0
			}
		}

		if status := inT.CopyFromBuffer(input); status != tflite.OK {
			return detections, fmt.Errorf("failed to copy input buffer to tensor")
		}
		if status := r.interp.Invoke(); status != tflite.OK {
			return detections, fmt.Errorf("tflite invoke failed")
		}
		if status := outT.CopyToBuffer(output); status != tflite.OK {
			return detections, fmt.Errorf("failed to copy output buffer")
		}

		startSec := float64(start) / float64(birdnetSampleRate)
		windowOffset := time.Duration(startSec * float64(time.Second))
		for i, logit := range output {
			conf := sigmoid(float64(logit))
			if conf < minConfidence {
				continue
			}
			commonName, scientificName := r.parseLabel(i)
			detections = append(detections, Detection{
				CommonName:     commonName,
				ScientificName: scientificName,
				Confidence:     conf,
				Timestamp:      ts.Add(windowOffset),
				SourceID:       sourceID,
				WindowStart:    startSec,
				WindowSeconds:  3.0,
				OverlapUsed:    overlapSeconds,
			})
		}
	}
	return detections, nil
}

func sigmoid(x float64) float64 {
	if x > 15 {
		x = 15
	} else if x < -15 {
		x = -15
	}
	return 1.0 / (1.0 + math.Exp(-x))
}

func (r *TFLiteRunner) parseLabel(index int) (string, string) {
	if index < 0 || index >= len(r.labels) {
		return fmt.Sprintf("species_%d", index), ""
	}
	line := strings.TrimSpace(r.labels[index])
	if line == "" {
		return fmt.Sprintf("species_%d", index), ""
	}
	parts := strings.SplitN(line, "_", 2)
	if len(parts) != 2 {
		return line, ""
	}
	scientific := strings.TrimSpace(parts[0])
	common := strings.TrimSpace(parts[1])
	if common == "" {
		return scientific, ""
	}
	return common, scientific
}

func loadLabels(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	labels := make([]string, 0)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		labels = append(labels, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(labels) == 0 {
		return nil, fmt.Errorf("no labels found in %s", path)
	}
	return labels, nil
}

// Close frees interpreter and model resources.
func (r *TFLiteRunner) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.interp != nil {
		r.interp.Delete()
		r.interp = nil
	}
	if r.model != nil {
		r.model.Delete()
		r.model = nil
	}
	r.configured = false
}
