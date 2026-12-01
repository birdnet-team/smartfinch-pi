package birdnet

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// SourceProbe returns active source ID and microphone availability.
type SourceProbe func() (sourceID string, hasMicrophone bool)

// ConfigProvider provides current runtime config.
type ConfigProvider func() RuntimeConfig

// Manager owns ingestion and inference workers.
type Manager struct {
	logger   *log.Logger
	mode     string
	runner   Runner
	recorder Recorder
	probe    SourceProbe
	config   ConfigProvider

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	queue chan job

	mu         sync.RWMutex
	detections []Detection
	nextIdx    int
	filled     bool
	status     WorkerStatus
	health     Health

	persister DetectionPersister
	// onDetection is an optional listener invoked for every new detection
	// right after it entered the ring and was handed to the persister (F-33
	// live updates). Invoked outside the manager lock; must not block.
	onDetection func(Detection)
	// consecutive inference errors to trigger backoff/recovery
	consecutiveErrors int
	// notice reports device notices (F-83); analysisFailing remembers that
	// "analysis failing" was reported, so the recovery is reported once.
	// Both guarded by mu.
	notice          NoticeFunc
	analysisFailing bool

	// audioDir is where retained detection clips are stored (persistent disk,
	// not tmpfs). Set from SMARTFINCH_AUDIO_DIR.
	audioDir string
	// retainSignal nudges the retention loop to enforce caps promptly after a
	// new clip is retained (buffered, coalescing; never blocks the worker).
	retainSignal chan struct{}
	// rescanSignal asks the retention loop for a full pass, e.g. after the UI
	// deleted detections, so the storage figures are current.
	rescanSignal chan struct{}
	// statDisk queries the file system holding audioDir (swapped in tests).
	statDisk func(path string) (free, total uint64, err error)
	// onEvicted runs after the janitor deleted clips (the web layer prunes
	// its spectrogram cache). Guarded by mu.
	onEvicted func()
	// clipCount and clipBytes describe the retained clips: the janitor's
	// last directory scan plus the clips written since. Guarded by mu.
	clipCount int
	clipBytes int64
	// lastStorageWarn rate-limits the "card full" log line (retention loop
	// only).
	lastStorageWarn time.Time

	// errLog is a bounded ring of the most recent worker error messages,
	// surfaced to the UI's logs panel.
	errLog []errEntry

	// lastStored remembers per species when a detection was last kept, for
	// the repeat cooldown (selectDetections). Guarded by mu; in memory only.
	lastStored map[string]time.Time
	// listDrops counts per species the detections the species lists dropped
	// since start (F-26, specieslists.go); at most maxSpeciesDrops species.
	listMu         sync.Mutex
	listDrops      map[string]*SpeciesDrop
	listDropsSince time.Time

	// rangeCache holds the range model's species list (F-32, rangefilter.go).
	rangeCache rangeCache
	// rangeView hides stored out-of-range birds from the display (F-32,
	// rangeview.go).
	rangeView rangeView
}

type errEntry struct {
	At      time.Time `json:"at"`
	Message string    `json:"message"`
}

// maxErrLog bounds the in-memory error ring shown in the logs panel.
const maxErrLog = 25

// retentionGrace protects a freshly retained clip from eviction until its
// batched DB row is flushed (so it is no longer seen as an orphan).
const retentionGrace = 60 * time.Second

type job struct {
	wavPath    string
	sourceID   string
	timestamp  time.Time
	confidence float64
	overlap    float64
}

func NewManager(logger *log.Logger, mode string, probe SourceProbe, cfg ConfigProvider, runner Runner, recorder Recorder) *Manager {
	if logger == nil {
		logger = log.New(os.Stdout, "birdnet: ", log.LstdFlags|log.LUTC)
	}
	if cfg == nil {
		cfg = func() RuntimeConfig { return DefaultRuntimeConfig() }
	}
	if runner == nil {
		runner = NewRunnerFromEnv(logger)
	}
	if recorder == nil {
		recorder = noRecorder{}
	}

	queueCap := cfg().MaxQueue
	if queueCap < 1 {
		queueCap = 2
	}
	audioDir := strings.TrimSpace(os.Getenv("SMARTFINCH_AUDIO_DIR"))
	if audioDir == "" {
		audioDir = filepath.Join("data", "clips")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		logger:       logger,
		mode:         strings.ToLower(strings.TrimSpace(mode)),
		runner:       runner,
		recorder:     recorder,
		probe:        probe,
		config:       cfg,
		ctx:          ctx,
		cancel:       cancel,
		queue:        make(chan job, queueCap),
		persister:    &NoOpPersister{}, // default: no-op, can be overridden via SetPersister
		audioDir:     audioDir,
		retainSignal: make(chan struct{}, 1),
		rescanSignal: make(chan struct{}, 1),
		statDisk:     statDisk,
	}
	m.status = WorkerStatus{QueueCapacity: queueCap, Mode: m.mode}
	m.health = Health{Ready: false, RunnerConfigured: runner != nil && runner.Configured(), UpdatedAt: time.Now().UTC()}
	m.listDropsSince = time.Now().UTC()
	m.rangeCache.logger = logger
	if lister, ok := runner.(SpeciesLister); ok {
		m.rangeCache.lister = lister
	}
	return m
}

// DefaultRuntimeConfig is the worker's fallback when the persisted config is
// unavailable. Analysis cadence and retention come from the single default
// set in internal/config, so the worker never runs with values the UI and a
// fresh config would not show.
func DefaultRuntimeConfig() RuntimeConfig {
	return RuntimeConfig{
		Enabled:        true,
		RecordSeconds:  config.DefaultRecordSeconds,
		PauseSeconds:   config.DefaultPauseSeconds,
		MinConfidence:  config.DefaultConfidenceThreshold,
		MaxDetections:  128,
		MaxQueue:       1,
		SourcePollSecs: 3,
		RawPCM:         false,
		// Retention: optional count and age caps plus the free-space
		// reserve on the SD card.
		RetainAudio:         true,
		AudioMaxClips:       config.DefaultAudioMaxClips,
		AudioMaxAgeHours:    config.DefaultAudioRetentionDays * 24,
		AudioMinFreePercent: config.DefaultAudioMinFreePercent,
		CleanupStrategy:     config.DefaultAudioCleanupStrategy,
		OverlapSeconds:      config.DefaultOverlapSeconds,
		// Birds only (zero GroupFilter) and the default repeat cooldown.
		RepeatCooldownSeconds: config.DefaultRepeatCooldownSeconds,
	}
}

func RuntimeConfigFromEnv(base RuntimeConfig) RuntimeConfig {
	cfg := base
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_ENABLED")); v != "" {
		cfg.Enabled = !(v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "off"))
	}
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_RAW")); v != "" {
		cfg.RawPCM = !(v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "off"))
	}

	// Allow overriding key runtime parameters via environment for quick testing
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_MIN_CONF")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			cfg.MinConfidence = f
		}
	}
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_PAUSE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.PauseSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_RECORD")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.RecordSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_MAXQUEUE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxQueue = n
		}
	}
	// Audio retention overrides let the service unit force retention on (and
	// cap it) regardless of what an older persisted config contains.
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_AUDIO_RETAIN")); v != "" {
		cfg.RetainAudio = !(v == "0" || strings.EqualFold(v, "false") || strings.EqualFold(v, "off"))
	}
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_AUDIO_MAXCLIPS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.AudioMaxClips = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("SMARTFINCH_AUDIO_MAXAGE_HOURS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.AudioMaxAgeHours = n
		}
	}
	return cfg
}

func (m *Manager) Start() {
	m.mu.Lock()
	if m.status.Running {
		m.mu.Unlock()
		return
	}
	m.status.Running = true
	m.mu.Unlock()

	m.wg.Add(4)
	go m.ingestLoop()
	go m.inferenceLoop()
	go m.retentionLoop()
	go m.rangeViewLoop()
}

func (m *Manager) Stop() {
	m.cancel()
	m.wg.Wait()
	if m.persister != nil {
		_ = m.persister.Close()
	}
	m.mu.Lock()
	m.status.Running = false
	m.mu.Unlock()
}

// SetPersister sets the detection persister (e.g., for file or database storage).
func (m *Manager) SetPersister(p DetectionPersister) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.persister != nil {
		_ = m.persister.Close()
	}
	if p == nil {
		m.persister = &NoOpPersister{}
	} else {
		m.persister = p
	}
}

// SetDetectionListener registers a callback fired for every new detection
// after ring insert + persister hand-off (F-33 live updates). The callback
// runs on the worker goroutine outside the manager lock and must not block —
// broadcast fan-out with drop-on-slow-consumer belongs to the subscriber.
func (m *Manager) SetDetectionListener(fn func(Detection)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onDetection = fn
}

// SeedDetections preloads the in-memory ring (oldest first) without writing
// to the persister. Used at startup to restore recent history from storage.
func (m *Manager) SeedDetections(items []Detection) {
	if len(items) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.detections) == 0 {
		m.detections = make([]Detection, 256)
	}
	for _, d := range items {
		m.detections[m.nextIdx] = d
		m.nextIdx++
		if m.nextIdx >= len(m.detections) {
			m.nextIdx = 0
			m.filled = true
		}
	}
}

func (m *Manager) Detections() []Detection {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.detections) == 0 {
		return nil
	}
	if !m.filled {
		out := make([]Detection, m.nextIdx)
		copy(out, m.detections[:m.nextIdx])
		return out
	}
	out := make([]Detection, 0, len(m.detections))
	out = append(out, m.detections[m.nextIdx:]...)
	out = append(out, m.detections[:m.nextIdx]...)
	return out
}

func (m *Manager) Status() WorkerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	st := m.status
	st.QueueDepth = len(m.queue)
	return st
}

func (m *Manager) Health() Health {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.health
}

func (m *Manager) ingestLoop() {
	defer m.wg.Done()
	for {
		select {
		case <-m.ctx.Done():
			return
		default:
		}

		cfg := RuntimeConfigFromEnv(m.config())
		if cfg.MaxDetections < 1 {
			cfg.MaxDetections = 256
		}
		m.ensureRingSize(cfg.MaxDetections)
		m.updateStatus(func(st *WorkerStatus) {
			st.Enabled = cfg.Enabled
		})

		if !cfg.Enabled || m.mode != "real" {
			m.updateHealth(func(h *Health) {
				h.Ready = false
				h.MicrophoneReady = false
				h.UpdatedAt = time.Now().UTC()
			})
			m.sleepSeconds(2, 2)
			continue
		}

		sourceID, hasMic := "", false
		if m.probe != nil {
			sourceID, hasMic = m.probe()
		}
		if !hasMic || strings.TrimSpace(sourceID) == "" {
			m.updateHealth(func(h *Health) {
				h.Ready = false
				h.MicrophoneReady = false
				h.LastError = "no active microphone source"
				h.UpdatedAt = time.Now().UTC()
			})
			m.sleepSeconds(cfg.SourcePollSecs, 2)
			continue
		}

		if m.runner == nil || !m.runner.Configured() {
			m.updateHealth(func(h *Health) {
				h.Ready = false
				h.RunnerConfigured = false
				h.MicrophoneReady = true
				h.LastError = "runner not configured"
				h.UpdatedAt = time.Now().UTC()
			})
			m.sleepSeconds(cfg.SourcePollSecs, 2)
			continue
		}

		m.updateHealth(func(h *Health) {
			h.RunnerConfigured = true
			h.MicrophoneReady = true
			h.LastError = ""
			h.UpdatedAt = time.Now().UTC()
		})

		// Detection timestamps are capture start + window offset, so take the
		// time before recording; after it they would lag by RecordSeconds.
		captureStart := time.Now().UTC()
		wavPath, err := m.captureChunk(sourceID, cfg.RecordSeconds)
		if err != nil {
			m.setError(err)
			m.sleepSeconds(cfg.SourcePollSecs, 2)
			continue
		}

		j := job{
			wavPath:    wavPath,
			sourceID:   sourceID,
			timestamp:  captureStart,
			confidence: cfg.MinConfidence,
			overlap:    clampOverlap(cfg.OverlapSeconds),
		}

		samples, rms, statsErr := audioSampleStats(wavPath)
		m.updateStatus(func(st *WorkerStatus) {
			st.LastCaptureSamples = samples
			st.LastCaptureRms = rms
		})
		if statsErr != nil {
			m.logger.Printf("warning: failed to compute capture audio stats: %v", statsErr)
		}

		select {
		case m.queue <- j:
			m.updateStatus(func(st *WorkerStatus) {
				st.LastCaptureAt = j.timestamp
				st.LastSourceID = sourceID
			})
		default:
			_ = os.Remove(wavPath)
			var dropped uint64
			m.updateStatus(func(st *WorkerStatus) {
				st.DroppedJobs++
				st.LastError = "birdnet queue full, dropping capture"
				dropped = st.DroppedJobs
			})
			m.raise("warning", "captures_dropped", map[string]string{"n": strconv.FormatUint(dropped, 10)}, time.Hour)
		}
		m.sleepSeconds(cfg.PauseSeconds, 2)
	}
}

func (m *Manager) inferenceLoop() {
	defer m.wg.Done()
	for {
		select {
		case <-m.ctx.Done():
			return
		case j := <-m.queue:
			detections, err := m.runner.Analyze(m.ctx, j.wavPath, j.sourceID, j.confidence, j.overlap, j.timestamp)
			// The CSV (external-CLI runner) is never retained.
			_ = os.Remove(strings.TrimSuffix(j.wavPath, filepath.Ext(j.wavPath)) + ".csv")
			if err != nil {
				_ = os.Remove(j.wavPath)
				// record error, increment consecutive error counter and backoff
				m.mu.Lock()
				m.consecutiveErrors++
				errCount := m.consecutiveErrors
				report := errCount == analysisFailingAfter
				if report {
					m.analysisFailing = true
				}
				m.mu.Unlock()
				m.setError(err)
				if report {
					m.raise("error", "analysis_failing", map[string]string{"error": shortError(err)}, time.Hour)
				}

				// attempt runner recovery if not configured or after multiple failures
				if errCount >= 3 {
					m.attemptRunnerRecovery()
				}

				// exponential backoff (1,2,4,8,16,32,64s) capped at 64s
				backoffSecs := 1 << (min(errCount-1, 6))
				if backoffSecs < 1 {
					backoffSecs = 1
				}
				select {
				case <-m.ctx.Done():
					return
				case <-time.After(time.Duration(backoffSecs) * time.Second):
				}
				continue
			}
			// success: reset error counter
			m.mu.Lock()
			m.consecutiveErrors = 0
			recovered := m.analysisFailing
			m.analysisFailing = false
			m.mu.Unlock()
			if recovered {
				m.raise("info", "analysis_recovered", nil, 0)
			}
			m.updateStatus(func(st *WorkerStatus) {
				st.ProcessedWindows++
				st.LastInferenceAt = time.Now().UTC()
				st.LastError = ""
			})
			m.updateHealth(func(h *Health) {
				h.Ready = true
				h.LastError = ""
				h.MicrophoneReady = true
				h.RunnerConfigured = m.runner != nil && m.runner.Configured()
				h.UpdatedAt = time.Now().UTC()
			})
			var cfg RuntimeConfig
			if len(detections) > 0 {
				cfg = RuntimeConfigFromEnv(m.config())
				detections = m.selectDetections(detections, cfg)
			}
			if len(detections) > 0 {
				// Store only the exact 3s window each detection came from: slice
				// the capture per distinct window and point that window's
				// detections at their own clip. The full capture is then dropped.
				if cfg.RetainAudio {
					if m.retainSegments(j.wavPath, detections) {
						// Nudge the janitor to enforce caps promptly (non-blocking,
						// coalescing) so new clips evict old ones right away.
						select {
						case m.retainSignal <- struct{}{}:
						default:
						}
					}
				}
				_ = os.Remove(j.wavPath) // capture buffer never kept whole
				m.pushDetections(detections)
				m.updateStatus(func(st *WorkerStatus) {
					st.LastDetectionAt = time.Now().UTC()
				})
			} else {
				_ = os.Remove(j.wavPath)
			}
		}
	}
}

// selectDetections decides which detections of one capture are stored —
// before any clip is written, so dropped ones cost neither SD card nor the
// clip budget:
//
//  1. Group filter: only birds, plus the animal groups switched on; human
//     sounds and technical noises (sirens, engines, …) never.
//  2. Species lists (F-26): blocked species and, in allowlist mode,
//     unlisted ones are dropped after the group filter and before the range
//     filter; they never reach the cooldown.
//  3. Range filter (F-32): birds the BirdNET range model does not expect at
//     the station's coordinates in this week are dropped.
//  4. Repeat cooldown: one detection per species and capture (the most
//     confident window, so its clip is the best one), and none if the same
//     species was already stored within RepeatCooldownSeconds. A continuous
//     sound otherwise yields one detection per 3-s window — up to ~900 per
//     hour at 15 s recording / 5 s pause.
func (m *Manager) selectDetections(items []Detection, cfg RuntimeConfig) []Detection {
	// Windows with a human voice keep no audio at all — not even for a bird
	// heard at the same time (privacy.md, F-29): the clip would contain it.
	humanWindows := map[float64]bool{}
	for _, d := range items {
		if ClassifyTaxon(d.ScientificName) == GroupHuman {
			humanWindows[math.Round(d.WindowStart*1000)/1000] = true
		}
	}

	kept := make([]Detection, 0, len(items))
	var filtered, merged uint64
	for _, d := range items {
		if cfg.Groups.Keeps(ClassifyTaxon(d.ScientificName)) {
			d.NoAudio = humanWindows[math.Round(d.WindowStart*1000)/1000]
			kept = append(kept, d)
		} else {
			filtered++
		}
	}

	kept, listDropped := m.filterBySpeciesLists(kept, cfg.Species)
	kept, outOfRange := m.filterByRange(kept, cfg.Range)

	if cfg.RepeatCooldownSeconds > 0 && len(kept) > 0 {
		// Within the capture: keep the most confident window per species.
		bySpecies := map[string]int{}
		best := make([]Detection, 0, len(kept))
		for _, d := range kept {
			key := speciesKey(d)
			if i, ok := bySpecies[key]; ok {
				merged++
				if d.Confidence > best[i].Confidence {
					best[i] = d
				}
				continue
			}
			bySpecies[key] = len(best)
			best = append(best, d)
		}

		// Across captures: skip species stored less than the cooldown ago.
		cooldown := time.Duration(cfg.RepeatCooldownSeconds) * time.Second
		m.mu.Lock()
		if m.lastStored == nil {
			m.lastStored = map[string]time.Time{}
		}
		kept = best[:0]
		for _, d := range best {
			key := speciesKey(d)
			if last, ok := m.lastStored[key]; ok {
				if gap := d.Timestamp.Sub(last); gap < cooldown && gap > -cooldown {
					merged++
					continue
				}
			}
			m.lastStored[key] = d.Timestamp
			kept = append(kept, d)
		}
		// Forget species not heard for a while (bounded map).
		if len(m.lastStored) > 512 {
			for key, at := range m.lastStored {
				if time.Since(at) > cooldown {
					delete(m.lastStored, key)
				}
			}
		}
		m.mu.Unlock()
	}

	if filtered > 0 || merged > 0 || outOfRange > 0 || listDropped > 0 {
		m.updateStatus(func(st *WorkerStatus) {
			st.FilteredDetections += filtered
			st.MergedDetections += merged
			st.RangeFilteredDetections += outOfRange
			st.SpeciesListFilteredDetections += listDropped
		})
	}
	return kept
}

// speciesKey identifies a species across detections.
func speciesKey(d Detection) string {
	if d.ScientificName != "" {
		return d.ScientificName
	}
	return d.CommonName
}

// attemptRunnerRecovery re-creates the runner from the environment, but only
// when the current runner is unusable. A configured runner is never replaced:
// transient failures (e.g. sidecar restarting) are handled by backoff alone.
func (m *Manager) attemptRunnerRecovery() {
	if m.runner == nil || !m.runner.Configured() {
		m.logger.Printf("attempting birdnet runner recovery from environment")
		r := NewRunnerFromEnv(m.logger)
		if r != nil && r.Configured() {
			m.runner = r
			m.logger.Printf("birdnet runner recovered from environment")
			m.updateHealth(func(h *Health) {
				h.RunnerConfigured = true
				h.UpdatedAt = time.Now().UTC()
			})
			return
		}
	}
	m.updateHealth(func(h *Health) {
		h.RunnerConfigured = m.runner != nil && m.runner.Configured()
		h.UpdatedAt = time.Now().UTC()
	})
}

func (m *Manager) captureChunk(sourceID string, seconds int) (string, error) {
	// SMARTFINCH_BIRDNET_TMPDIR lets deployments place capture files where a
	// separate analysis process can read them (systemd PrivateTmp would hide
	// the default os.TempDir between services).
	base := strings.TrimSpace(os.Getenv("SMARTFINCH_BIRDNET_TMPDIR"))
	if base == "" {
		base = filepath.Join(os.TempDir(), "smartfinch-birdnet")
	}
	dir := base
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	cfg := RuntimeConfigFromEnv(m.config())
	ext := ".wav"
	if cfg.RawPCM {
		ext = ".raw"
	}
	name := "chunk-" + time.Now().UTC().Format("20060102T150405.000000000") + ext
	path := filepath.Join(dir, name)
	ctx, cancel := context.WithTimeout(m.ctx, time.Duration(max(seconds+2, 5))*time.Second)
	defer cancel()
	if err := m.recorder.Record(ctx, sourceID, path, seconds); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func (m *Manager) pushDetections(items []Detection) {
	m.mu.Lock()
	if len(m.detections) == 0 {
		m.detections = make([]Detection, 256)
	}
	for _, d := range items {
		m.detections[m.nextIdx] = d
		m.nextIdx++
		if m.nextIdx >= len(m.detections) {
			m.nextIdx = 0
			m.filled = true
		}

		// Persist the detection. Write is expected to be non-blocking
		// (the persister buffers internally); errors are non-fatal.
		if m.persister != nil {
			if err := m.persister.Write(d); err != nil {
				m.logger.Printf("detection persistence error: %v", err)
			}
		}
	}
	listener := m.onDetection
	m.mu.Unlock()

	// Notify outside the lock (F-33): the listener fans out to SSE clients
	// and must never be able to stall the ring or the worker.
	if listener != nil {
		for _, d := range items {
			listener(d)
		}
	}
}

func (m *Manager) ensureRingSize(size int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if size < 1 {
		size = 1
	}
	if len(m.detections) == size {
		return
	}
	existing := m.snapshotLocked()
	m.detections = make([]Detection, size)
	m.nextIdx = 0
	m.filled = false
	if len(existing) > size {
		existing = existing[len(existing)-size:]
	}
	for _, d := range existing {
		m.detections[m.nextIdx] = d
		m.nextIdx++
	}
	if m.nextIdx >= len(m.detections) {
		m.nextIdx = 0
		m.filled = true
	}
}

func (m *Manager) snapshotLocked() []Detection {
	if len(m.detections) == 0 {
		return nil
	}
	if !m.filled {
		out := make([]Detection, m.nextIdx)
		copy(out, m.detections[:m.nextIdx])
		return out
	}
	out := make([]Detection, 0, len(m.detections))
	out = append(out, m.detections[m.nextIdx:]...)
	out = append(out, m.detections[:m.nextIdx]...)
	return out
}

func (m *Manager) updateStatus(fn func(*WorkerStatus)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.status)
}

func (m *Manager) updateHealth(fn func(*Health)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.health)
}

func (m *Manager) setError(err error) {
	m.logger.Printf("birdnet worker error: %v", err)
	m.updateStatus(func(st *WorkerStatus) {
		st.LastError = err.Error()
	})
	m.updateHealth(func(h *Health) {
		h.Ready = false
		h.LastError = err.Error()
		h.RunnerConfigured = m.runner != nil && m.runner.Configured()
		// MicrophoneReady is intentionally left unchanged here.
		h.UpdatedAt = time.Now().UTC()
	})
	m.mu.Lock()
	m.errLog = append(m.errLog, errEntry{At: time.Now().UTC(), Message: err.Error()})
	if len(m.errLog) > maxErrLog {
		m.errLog = m.errLog[len(m.errLog)-maxErrLog:]
	}
	m.mu.Unlock()
}

// analysisFailingAfter consecutive analysis errors raise a notice: one
// failed window can be a hiccup, three in a row (with backoff) are not.
const analysisFailingAfter = 3

// NoticeFunc reports a device notice (F-83): level info/warning/error, a
// code the UI translates, its parameters, and the shortest interval between
// two notices of that code (0 = always).
type NoticeFunc func(level, code string, params map[string]string, every time.Duration)

// SetNoticeFunc wires the device notices; nil switches them off.
func (m *Manager) SetNoticeFunc(fn NoticeFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notice = fn
}

func (m *Manager) raise(level, code string, params map[string]string, every time.Duration) {
	m.mu.RLock()
	fn := m.notice
	m.mu.RUnlock()
	if fn != nil {
		fn(level, code, params, every)
	}
}

// shortError keeps a notice readable: the first line, at most 200 bytes.
func shortError(err error) string {
	msg, _, _ := strings.Cut(err.Error(), "\n")
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}

// RecentErrors returns the most recent worker errors, newest first, for the
// UI logs panel.
func (m *Manager) RecentErrors() []errEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]errEntry, len(m.errLog))
	for i, e := range m.errLog {
		out[len(m.errLog)-1-i] = e
	}
	return out
}

// retainSegments stores the exact 3s analysis window for each detection. It
// decodes the capture once, then writes one clip per distinct window (so
// multiple species detected in the same window share a file) and sets AudioPath
// on the matching detections. Returns true if at least one clip was written.
func (m *Manager) retainSegments(srcPath string, detections []Detection) bool {
	samples, sr, err := readAudioSamples(srcPath)
	if err != nil {
		m.logger.Printf("warning: failed to read capture for segmentation: %v", err)
		return false
	}
	if err := os.MkdirAll(m.audioDir, 0o755); err != nil {
		m.logger.Printf("warning: failed to create audio dir: %v", err)
		return false
	}

	// Map each distinct window start to a written clip path (dedupe shared windows).
	clips := make(map[float64]string)
	wrote := false
	for i := range detections {
		d := &detections[i]
		if d.NoAudio {
			continue
		}
		win := d.WindowSeconds
		if win <= 0 {
			win = 3.0
			d.WindowSeconds = win
		}
		key := math.Round(d.WindowStart*1000) / 1000
		path, ok := clips[key]
		if !ok {
			dst := filepath.Join(m.audioDir, segmentName(d.WindowStart))
			if err := extractWavSegment(samples, sr, d.WindowStart, win, dst); err != nil {
				m.logger.Printf("warning: failed to extract 3s segment: %v", err)
				continue
			}
			if abs, aerr := filepath.Abs(dst); aerr == nil {
				path = abs
			} else {
				path = dst
			}
			clips[key] = path
			wrote = true
			if info, err := os.Stat(dst); err == nil {
				m.addClipStats(1, info.Size())
			}
		}
		d.AudioPath = path
	}
	return wrote
}

func segmentName(startSec float64) string {
	return fmt.Sprintf("clip-%s-w%05dms.wav",
		time.Now().UTC().Format("20060102T150405.000000000"),
		int(math.Round(startSec*1000)))
}

// extractWavSegment writes samples[start, start+dur) (mono float64 in [-1,1] at
// sr) as a 16-bit PCM WAV at dstPath. Out-of-range slices are clamped/zero-padded
// to a full window so every stored clip is exactly the window length.
func extractWavSegment(samples []float64, sr int, startSec, durSec float64, dstPath string) error {
	if sr <= 0 {
		sr = birdnetSampleRate
	}
	want := int(math.Round(durSec * float64(sr)))
	if want < 1 {
		want = 1
	}
	begin := int(math.Round(startSec * float64(sr)))
	if begin < 0 {
		begin = 0
	}
	data := make([]int, want)
	for i := 0; i < want; i++ {
		src := begin + i
		if src >= 0 && src < len(samples) {
			v := samples[src]
			if v > 1 {
				v = 1
			} else if v < -1 {
				v = -1
			}
			data[i] = int(math.Round(v * 32767))
		}
	}

	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	enc := wav.NewEncoder(f, sr, 16, 1, 1)
	buf := &audio.IntBuffer{Format: &audio.Format{NumChannels: 1, SampleRate: sr}, Data: data, SourceBitDepth: 16}
	if err := enc.Write(buf); err != nil {
		_ = enc.Close()
		_ = f.Close()
		_ = os.Remove(dstPath)
		return err
	}
	if err := enc.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return err
	}
	// Flush to the SD card before the detection pointing at it is committed,
	// so a power loss cannot leave an empty or truncated clip behind.
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(dstPath)
		return err
	}
	return f.Close()
}

func clampOverlap(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 2.5 {
		return 2.5
	}
	return v
}

// retentionLoop enforces the audio retention caps. It runs at startup, then on
// a periodic tick AND promptly whenever a new clip is retained (m.retainSignal),
// so the retained set stays within the cap almost immediately after a new
// recording is saved — new recordings are always kept; old clips are evicted.
func (m *Manager) retentionLoop() {
	defer m.wg.Done()
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	m.enforceRetention(true) // run once promptly at startup
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.enforceRetention(true)
		case <-m.rescanSignal:
			m.enforceRetention(true)
		case <-m.retainSignal:
			m.enforceRetention(false)
		}
	}
}

// SetEvictionListener registers fn to run after the retention janitor deleted
// clips (the web layer prunes its spectrogram cache). It runs on the
// retention goroutine.
func (m *Manager) SetEvictionListener(fn func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onEvicted = fn
}

// RefreshStorage asks the retention loop for a full pass (non-blocking), so
// the storage figures reflect detections deleted in the UI.
func (m *Manager) RefreshStorage() {
	select {
	case m.rescanSignal <- struct{}{}:
	default:
	}
}

// Storage reports free space on the SD card and the retained clips for the
// system status.
func (m *Manager) Storage() StorageStatus {
	cfg := RuntimeConfigFromEnv(m.config())
	m.mu.RLock()
	st := StorageStatus{ClipCount: m.clipCount, ClipBytes: m.clipBytes}
	m.mu.RUnlock()
	free, total, err := m.statDisk(existingDir(m.audioDir))
	if err != nil || total == 0 {
		return st
	}
	st.Available = true
	st.FreeBytes, st.TotalBytes = free, total
	st.ReserveBytes = reserveBytes(total, cfg.AudioMinFreePercent)
	st.Low = free < st.ReserveBytes
	return st
}

// reserveShortfall is how many bytes the janitor has to free to restore the
// free-space reserve (plus headroom); 0 when enough is free or the file
// system cannot be queried.
func (m *Manager) reserveShortfall(cfg RuntimeConfig) int64 {
	free, total, err := m.statDisk(existingDir(m.audioDir))
	if err != nil || total == 0 {
		return 0
	}
	reserve := reserveBytes(total, cfg.AudioMinFreePercent)
	if free >= reserve {
		return 0
	}
	return int64(reserve-free) + diskHeadroom
}

func (m *Manager) addClipStats(n int, bytes int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clipCount += n
	m.clipBytes += bytes
}

func (m *Manager) setClipStats(n int, bytes int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clipCount, m.clipBytes = n, bytes
}

// audioReferencer clears audio_path references for a deleted file.
type audioReferencer interface{ ClearAudioByPath(string) error }

// audioLister exposes per-clip metadata for retention ordering by confidence.
type audioLister interface{ AudioClips() ([]AudioClip, error) }

// enforceRetention evicts clips beyond the limits and refreshes the clip
// figures for the system status. A full pass always scans the clip
// directory. The pass after each new clip (full = false) only scans when a
// count cap is set or the card is short of its reserve: with tens of
// thousands of clips a scan per clip costs the Pi Zero noticeable CPU. The
// age cap is enforced by the periodic full pass.
func (m *Manager) enforceRetention(full bool) {
	cfg := RuntimeConfigFromEnv(m.config())
	need := int64(0)
	if cfg.RetainAudio {
		need = m.reserveShortfall(cfg)
	}
	if !full && need == 0 && (!cfg.RetainAudio || cfg.AudioMaxClips <= 0) {
		return
	}
	entries, err := os.ReadDir(m.audioDir)
	if err != nil {
		m.setClipStats(0, 0)
		return // directory not created yet; nothing to do
	}

	// Pull per-clip DB metadata (newest time, best confidence) so we can order
	// evictions by the configured strategy. Files not in the DB are orphans.
	dbMeta := map[string]clipMeta{}
	if lister, ok := m.persister.(audioLister); ok {
		if clips, err := lister.AudioClips(); err == nil {
			for _, c := range clips {
				dbMeta[c.Path] = clipMeta{
					Path:       c.Path,
					Time:       time.Unix(c.NewestUnix, 0).UTC(),
					Confidence: c.MaxConfidence,
					InDB:       true,
					Species:    c.Species,
				}
			}
		}
	}

	metas := make([]clipMeta, 0, len(entries))
	sizes := make(map[string]int64, len(entries))
	count, bytes := 0, int64(0)
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "clip-") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(m.audioDir, e.Name())
		count++
		bytes += info.Size()
		sizes[path] = info.Size()
		abs, absErr := filepath.Abs(path)
		if absErr != nil {
			abs = path
		}
		if meta, ok := dbMeta[abs]; ok {
			meta.Path = path
			meta.Size = info.Size()
			metas = append(metas, meta)
		} else {
			// Orphan: not referenced by any detection. A just-retained clip is
			// "orphan" until its batched DB row flushes, so skip recently
			// created files to avoid evicting the newest recording.
			if time.Since(info.ModTime()) < retentionGrace {
				continue
			}
			metas = append(metas, clipMeta{Path: path, Time: info.ModTime(), Confidence: -1, InDB: false, Size: info.Size()})
		}
	}
	if !cfg.RetainAudio {
		// Retention off: report the figures, evict nothing.
		m.setClipStats(count, bytes)
		return
	}

	limits := retentionLimits{
		Strategy:  normalizeCleanupStrategy(cfg.CleanupStrategy),
		MaxClips:  cfg.AudioMaxClips,
		MaxAge:    time.Duration(cfg.AudioMaxAgeHours) * time.Hour,
		FreeBytes: need,
	}
	removed, freed := 0, int64(0)
	for _, path := range clipsToDelete(metas, limits, time.Now()) {
		if err := os.Remove(path); err != nil {
			continue
		}
		removed++
		freed += sizes[path]
		if ref, ok := m.persister.(audioReferencer); ok {
			if abs, err := filepath.Abs(path); err == nil {
				_ = ref.ClearAudioByPath(abs)
			}
			_ = ref.ClearAudioByPath(path)
		}
	}
	m.setClipStats(count-removed, bytes-freed)

	if removed > 0 {
		if need > 0 {
			m.logger.Printf("info: storage: removed %d recordings (%d MB) to keep the free-space reserve", removed, freed>>20)
			m.raise("warning", "storage_evicted", map[string]string{
				"n":  strconv.Itoa(removed),
				"mb": strconv.FormatInt(freed>>20, 10),
			}, 24*time.Hour)
		}
		m.mu.RLock()
		onEvicted := m.onEvicted
		m.mu.RUnlock()
		if onEvicted != nil {
			onEvicted()
		}
	}
	if need > 0 && m.reserveShortfall(cfg) > 0 && time.Since(m.lastStorageWarn) >= time.Hour {
		m.lastStorageWarn = time.Now()
		st := m.Storage()
		m.logger.Printf("warning: storage: only %d MB free on the SD card (reserve %d MB) although recordings were removed; the newest recording of each species is kept",
			st.FreeBytes>>20, st.ReserveBytes>>20)
		m.raise("error", "storage_low", map[string]string{
			"free_mb":    strconv.FormatUint(st.FreeBytes>>20, 10),
			"reserve_mb": strconv.FormatUint(st.ReserveBytes>>20, 10),
		}, 12*time.Hour)
	}
}

// sleepSeconds waits v seconds (fallback if negative) but returns as soon as
// the manager stops, so Stop — and with it the final SQLite flush on service
// shutdown — never waits out a long pause (up to 3600 s).
func (m *Manager) sleepSeconds(v, fallback int) {
	if v < 0 {
		v = fallback
	}
	if v == 0 {
		// no sleep requested
		return
	}
	timer := time.NewTimer(time.Duration(v) * time.Second)
	defer timer.Stop()
	select {
	case <-m.ctx.Done():
	case <-timer.C:
	}
}

func audioSampleStats(path string) (int, float64, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".wav", ".wave":
		return wavSampleStats(path)
	case ".raw", ".pcm":
		return rawPCMStats(path)
	default:
		return 0, 0, fmt.Errorf("unsupported audio format for stats: %s", ext)
	}
}

func wavSampleStats(path string) (int, float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()

	dec := wav.NewDecoder(f)
	if !dec.IsValidFile() {
		return 0, 0, fmt.Errorf("invalid wav file or unsupported format")
	}
	buf, err := dec.FullPCMBuffer()
	if err != nil {
		return 0, 0, fmt.Errorf("read wav PCM: %w", err)
	}
	if buf.Format == nil || buf.Format.NumChannels < 1 {
		return 0, 0, fmt.Errorf("invalid wav format")
	}
	count := len(buf.Data) / int(buf.Format.NumChannels)
	if count == 0 {
		return 0, 0, fmt.Errorf("wav file contains no samples")
	}
	var sumSquares float64
	for i := 0; i < len(buf.Data); i += int(buf.Format.NumChannels) {
		var sample float64
		for c := 0; c < int(buf.Format.NumChannels); c++ {
			sample += float64(buf.Data[i+c])
		}
		sample /= float64(buf.Format.NumChannels)
		sample /= math.Pow(2, float64(int(buf.SourceBitDepth)-1))
		sumSquares += sample * sample
	}
	return count, math.Sqrt(sumSquares / float64(count)), nil
}

func rawPCMStats(path string) (int, float64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return 0, 0, err
	}
	if stat.Size() == 0 {
		return 0, 0, fmt.Errorf("raw PCM file is empty")
	}

	reader := bufio.NewReader(file)
	raw := make([]byte, stat.Size())
	if _, err := io.ReadFull(reader, raw); err != nil {
		return 0, 0, fmt.Errorf("read raw PCM: %w", err)
	}
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}

	count := len(raw) / 2
	if count == 0 {
		return 0, 0, fmt.Errorf("raw PCM contains no samples")
	}
	var sumSquares float64
	for i := 0; i+1 < len(raw); i += 2 {
		val := int16(binary.LittleEndian.Uint16(raw[i : i+2]))
		sample := float64(val) / float64(1<<15)
		sumSquares += sample * sample
	}
	return count, math.Sqrt(sumSquares / float64(count)), nil
}
