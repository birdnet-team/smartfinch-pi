package birdnet

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Runner maps a wav chunk to BirdNET detections. overlapSeconds (0.0-2.5) sets
// the analysis-window overlap; the runner steps windows by 3.0-overlap seconds.
type Runner interface {
	Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error)
	Configured() bool
}

// Recorder records audio from a source into a file.
type Recorder interface {
	Record(ctx context.Context, sourceID, outPath string, seconds int) error
}

// CommandRunner runs a BirdNET-compatible CLI and parses CSV output.
type CommandRunner struct {
	logger  *log.Logger
	command string
	args    []string
	timeout time.Duration
}

func NewCommandRunner(logger *log.Logger, command string, args []string) *CommandRunner {
	return &CommandRunner{
		logger:  logger,
		command: strings.TrimSpace(command),
		args:    append([]string(nil), args...),
		timeout: 60 * time.Second,
	}
}

// NewCommandRunnerFromEnv builds a CLI runner from SMARTFINCH_BIRDNET_CMD.
// If the variable is unset the runner is unconfigured; there is deliberately
// no built-in default command, because guessing an analyzer invocation only
// produces a stream of misleading errors when the tool is not installed.
func NewCommandRunnerFromEnv(logger *log.Logger) *CommandRunner {
	cmdline := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_CMD"))
	parts := strings.Fields(cmdline)
	if len(parts) == 0 {
		return NewCommandRunner(logger, "", nil)
	}
	return NewCommandRunner(logger, parts[0], parts[1:])
}

// NewRunnerFromEnv selects the analysis backend from the environment:
// an explicit SMARTFINCH_BIRDNET_CMD wins, otherwise the local HTTP sidecar
// (SMARTFINCH_BIRDNET_URL, default http://127.0.0.1:7667) is used. The
// returned value always satisfies Runner; swap backends via these variables
// without code changes.
func NewRunnerFromEnv(logger *log.Logger) Runner {
	if strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_CMD")) != "" {
		return NewCommandRunnerFromEnv(logger)
	}
	return NewHTTPRunnerFromEnv(logger)
}

func (r *CommandRunner) Configured() bool {
	return r != nil && r.command != ""
}

func (r *CommandRunner) Analyze(ctx context.Context, wavPath, sourceID string, minConfidence, overlapSeconds float64, ts time.Time) ([]Detection, error) {
	if !r.Configured() {
		return nil, fmt.Errorf("birdnet runner command is not configured")
	}
	if _, err := os.Stat(wavPath); err != nil {
		return nil, err
	}
	csvPath := strings.TrimSuffix(wavPath, filepath.Ext(wavPath)) + ".csv"
	_ = os.Remove(csvPath)

	// {overlap} is exposed for external analyzers that accept it; window slicing
	// for the external CLI is otherwise the tool's own concern.
	args := make([]string, 0, len(r.args))
	for _, a := range r.args {
		a = strings.ReplaceAll(a, "{input}", wavPath)
		a = strings.ReplaceAll(a, "{output}", csvPath)
		a = strings.ReplaceAll(a, "{min_conf}", strconv.FormatFloat(minConfidence, 'f', 2, 64))
		a = strings.ReplaceAll(a, "{overlap}", strconv.FormatFloat(overlapSeconds, 'f', 2, 64))
		args = append(args, a)
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if r.timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, r.command, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("run birdnet command: %w: %s", err, msg)
	}
	if _, err := os.Stat(csvPath); err != nil {
		if strings.TrimSpace(string(out)) != "" {
			r.logger.Printf("birdnet command output: %s", strings.TrimSpace(string(out)))
		}
		return nil, fmt.Errorf("birdnet output csv missing: %w", err)
	}

	detections, err := parseDetectionsCSV(csvPath, sourceID, ts, minConfidence)
	if err != nil {
		return nil, err
	}
	return detections, nil
}

// noRecorder stands in when NewManager gets no Recorder: captures fail with a
// clear error instead of a nil dereference. The real recorder lives in
// internal/audio and is wired in main.
type noRecorder struct{}

func (noRecorder) Record(context.Context, string, string, int) error {
	return fmt.Errorf("no audio recorder configured")
}
