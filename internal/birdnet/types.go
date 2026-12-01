package birdnet

import "time"

// Detection is a normalized BirdNET species detection.
type Detection struct {
	// ID is the SQLite row id. Zero for not-yet-persisted detections (e.g.
	// items still in the in-memory ring before the next batch flush).
	ID             int64     `json:"id"`
	CommonName     string    `json:"commonName"`
	ScientificName string    `json:"scientificName"`
	Confidence     float64   `json:"confidence"`
	Timestamp      time.Time `json:"timestamp"`
	SourceID       string    `json:"sourceId"`
	// AudioPath is the absolute path of the retained audio clip on disk, or
	// empty when no audio is stored (deleted, cleaned up, or retention off).
	// It is not serialized; the UI uses HasAudio instead.
	AudioPath string `json:"-"`
	// HasAudio is derived from AudioPath at read time and tells the UI whether
	// to offer the audio player and spectrogram for this detection.
	HasAudio bool `json:"hasAudio"`
	// AudioEvicted: the clip existed but the retention janitor removed it
	// (storage cap) — the UI explains the missing recording.
	AudioEvicted bool `json:"audioEvicted"`
	// Group is the taxon group (bird, mammal, insect, amphibian), derived
	// from the scientific name at read time; not persisted.
	Group TaxonGroup `json:"group"`

	// Timestamp above is the absolute start of the analysis window; the window
	// is WindowSeconds long, so the end is Timestamp + WindowSeconds.
	WindowSeconds float64 `json:"windowSeconds"`
	// OverlapUsed is the window overlap (seconds) configured when this detection
	// was produced; step between windows was WindowSeconds - OverlapUsed.
	OverlapUsed float64 `json:"overlapUsed"`
	// WindowStart is the within-capture offset (seconds) of this detection's 3s
	// window, used transiently to slice the stored clip; not persisted/serialized.
	WindowStart float64 `json:"-"`
	// NoAudio (transient) forbids keeping this window's clip: a human voice
	// was detected in the same window (privacy, F-29).
	NoAudio bool `json:"-"`
}

// RuntimeConfig controls ingestion and inference cadence.
type RuntimeConfig struct {
	Enabled        bool
	RecordSeconds  int
	PauseSeconds   int
	MinConfidence  float64
	MaxDetections  int
	MaxQueue       int
	SourcePollSecs int
	RawPCM         bool

	// Audio retention. When RetainAudio is true, the capture that produced a
	// detection is kept on disk and referenced from the detection so the UI
	// can play it and render a spectrogram. The janitor evicts clips beyond
	// the optional count and age caps (0 = off) and whenever free space on
	// the SD card drops below AudioMinFreePercent (at least 1 GB).
	RetainAudio         bool
	AudioMaxClips       int
	AudioMaxAgeHours    int
	AudioMinFreePercent int
	// CleanupStrategy decides which clips are evicted first when a cap is hit:
	// "oldest" (default) or "lowest_confidence".
	CleanupStrategy string
	// OverlapSeconds is the analysis-window overlap (0.0-2.5). Window step is
	// 3.0 - OverlapSeconds; higher overlap means more inference calls.
	OverlapSeconds float64

	// Groups selects the non-bird animal groups to keep (see taxa.go);
	// human and noise classes are always dropped.
	Groups GroupFilter
	// RepeatCooldownSeconds: at most one detection per species within this
	// window; 0 keeps every analysis window.
	RepeatCooldownSeconds int
	// Range drops birds the BirdNET range model does not expect at the
	// station's coordinates in the current week (F-32, rangefilter.go).
	Range RangeFilterConfig
	// Species drops blocked species and, in allowlist mode, unlisted ones
	// (F-26, specieslists.go).
	Species SpeciesFilter
}

// WorkerStatus contains queue and worker runtime state.
type WorkerStatus struct {
	Running            bool      `json:"running"`
	Mode               string    `json:"mode"`
	Enabled            bool      `json:"enabled"`
	QueueDepth         int       `json:"queueDepth"`
	QueueCapacity      int       `json:"queueCapacity"`
	DroppedJobs        uint64    `json:"droppedJobs"`
	LastError          string    `json:"lastError,omitempty"`
	LastCaptureAt      time.Time `json:"lastCaptureAt,omitempty"`
	LastCaptureSamples int       `json:"lastCaptureSamples,omitempty"`
	LastCaptureRms     float64   `json:"lastCaptureRms,omitempty"`
	LastInferenceAt    time.Time `json:"lastInferenceAt,omitempty"`
	LastDetectionAt    time.Time `json:"lastDetectionAt,omitempty"`
	LastSourceID       string    `json:"lastSourceId,omitempty"`
	ProcessedWindows   uint64    `json:"processedWindows"`
	// FilteredDetections counts detections dropped by the animal-group
	// filter (incl. human sounds and technical noises) since start.
	FilteredDetections uint64 `json:"filteredDetections"`
	// MergedDetections counts repeats folded into an earlier detection of
	// the same species by the repeat cooldown since start.
	MergedDetections uint64 `json:"mergedDetections"`
	// RangeFilteredDetections counts birds dropped by the range filter
	// (not expected at the station's place and week) since start.
	RangeFilteredDetections uint64 `json:"rangeFilteredDetections"`
	// SpeciesListFilteredDetections counts detections dropped by the species
	// lists (F-26: blocked, or not on the allow list) since start.
	SpeciesListFilteredDetections uint64 `json:"speciesListFilteredDetections"`
	// SpeciesLists is left empty by Status; the status endpoint fills it
	// for authorized callers from the persisted config.
	SpeciesLists *SpeciesListsStatus `json:"speciesLists,omitempty"`
	// RangeFilter is left empty by Status (it needs the persisted config);
	// the status endpoint fills it from Manager.RangeFilterStatus.
	RangeFilter RangeFilterStatus `json:"rangeFilter"`
	// Storage is left empty by Status (it queries the file system); the
	// status endpoint fills it from Manager.Storage.
	Storage StorageStatus `json:"storage"`
}

// SpeciesListsStatus summarizes the species lists (F-26) for the status card.
type SpeciesListsStatus struct {
	Mode  string `json:"mode"`
	Allow int    `json:"allow"`
	Block int    `json:"block"`
}

// StorageStatus describes the SD card and the retained clips for the system
// status. Clip figures come from the janitor's last directory scan plus the
// clips written since.
type StorageStatus struct {
	// Available is false when the file system could not be queried.
	Available  bool   `json:"available"`
	FreeBytes  uint64 `json:"freeBytes"`
	TotalBytes uint64 `json:"totalBytes"`
	// ReserveBytes is the free space the janitor keeps; Low reports that
	// less is free right now.
	ReserveBytes uint64 `json:"reserveBytes"`
	Low          bool   `json:"low"`
	ClipCount    int    `json:"clipCount"`
	ClipBytes    int64  `json:"clipBytes"`
}

// Health reports birdnet runtime readiness.
type Health struct {
	Ready            bool      `json:"ready"`
	RunnerConfigured bool      `json:"runnerConfigured"`
	MicrophoneReady  bool      `json:"microphoneReady"`
	LastError        string    `json:"lastError,omitempty"`
	UpdatedAt        time.Time `json:"updatedAt"`
}
