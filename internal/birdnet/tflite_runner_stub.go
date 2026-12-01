//go:build !linux || !cgo
// +build !linux !cgo

package birdnet

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"
)

// TFLiteRunner is a stub implementation for non-Linux builds.
type TFLiteRunner struct {
	logger     *log.Logger
	modelPath  string
	configured bool
}

// NewTFLiteRunner returns a non-configured stub when TFLite is unavailable.
func NewTFLiteRunner(logger *log.Logger, modelPath string) (*TFLiteRunner, error) {
	if logger == nil {
		logger = log.New(os.Stdout, "birdnet:tflite: ", log.LstdFlags|log.LUTC)
	}
	return &TFLiteRunner{logger: logger, modelPath: modelPath, configured: false}, nil
}

func (r *TFLiteRunner) Configured() bool {
	return false
}

func (r *TFLiteRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	return nil, fmt.Errorf("tflite runner unavailable on this platform")
}

func (r *TFLiteRunner) Close() {}
