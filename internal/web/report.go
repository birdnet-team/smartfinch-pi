package web

import (
	"context"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// reportTopSpecies is how many species of the last 7 days the report lists.
const reportTopSpecies = 10

// reportAnalysis is the analysis part of the tester report (F-83, F-84):
// counters since the start of the app and the storage figures.
type reportAnalysis struct {
	Enabled                       bool      `json:"enabled"`
	ProcessedWindows              uint64    `json:"processedWindows"`
	DroppedJobs                   uint64    `json:"droppedJobs"`
	QueueDepth                    int       `json:"queueDepth"`
	QueueCapacity                 int       `json:"queueCapacity"`
	FilteredDetections            uint64    `json:"filteredDetections"`
	MergedDetections              uint64    `json:"mergedDetections"`
	RangeFilteredDetections       uint64    `json:"rangeFilteredDetections"`
	SpeciesListFilteredDetections uint64    `json:"speciesListFilteredDetections"`
	LastError                     string    `json:"lastError,omitempty"`
	LastCaptureAt                 time.Time `json:"lastCaptureAt,omitempty"`
	LastCaptureRms                float64   `json:"lastCaptureRms,omitempty"`
	LastInferenceAt               time.Time `json:"lastInferenceAt,omitempty"`
	LastDetectionAt               time.Time `json:"lastDetectionAt,omitempty"`
	FreeBytes                     uint64    `json:"freeBytes"`
	TotalBytes                    uint64    `json:"totalBytes"`
	ReserveBytes                  uint64    `json:"reserveBytes"`
	ClipCount                     int       `json:"clipCount"`
	ClipBytes                     int64     `json:"clipBytes"`
}

// reportMicrophone is the active audio source: hardware names only.
type reportMicrophone struct {
	Present   bool   `json:"present"`
	Name      string `json:"name,omitempty"`
	Device    string `json:"device,omitempty"`
	Type      string `json:"type,omitempty"`
	Available bool   `json:"available"`
	Sources   int    `json:"sources"`
	Error     string `json:"error,omitempty"`
}

// reportSettings are the settings that change what the device detects and
// keeps. LatitudeRounded is the latitude in whole degrees (about 110 km
// wide bands): enough to judge whether a species is plausible in the
// region, not enough to find the station. The longitude stays out.
type reportSettings struct {
	RecordSeconds         int                       `json:"recordSeconds"`
	PauseSeconds          int                       `json:"pauseSeconds"`
	ConfidenceThreshold   float64                   `json:"confidenceThreshold"`
	OverlapSeconds        float64                   `json:"overlapSeconds"`
	RepeatCooldownSeconds int                       `json:"repeatCooldownSeconds"`
	IncludeMammals        bool                      `json:"includeMammals"`
	IncludeInsects        bool                      `json:"includeInsects"`
	IncludeAmphibians     bool                      `json:"includeAmphibians"`
	RangeFilter           birdnet.RangeFilterStatus `json:"rangeFilter"`
	LatitudeRounded       *int                      `json:"latitudeRounded,omitempty"`
	SpeciesListMode       string                    `json:"speciesListMode"`
	SpeciesAllowed        int                       `json:"speciesAllowed"`
	SpeciesBlocked        int                       `json:"speciesBlocked"`
	RetainAudio           bool                      `json:"retainAudio"`
	AudioRetentionDays    int                       `json:"audioRetentionDays"`
	AudioMaxClips         int                       `json:"audioMaxClips"`
	AudioMinFreePercent   int                       `json:"audioMinFreePercent"`
	AudioCleanupStrategy  string                    `json:"audioCleanupStrategy"`
	WeatherEnabled        bool                      `json:"weatherEnabled"`
	Preset                string                    `json:"preset"`
	UILanguage            string                    `json:"uiLanguage"`
	SpeciesLanguage       string                    `json:"speciesLanguage,omitempty"`
	FormatRegion          string                    `json:"formatRegion,omitempty"`
	ProtectionEnabled     bool                      `json:"protectionEnabled"`
	ProtectionLevel       string                    `json:"protectionLevel,omitempty"`
	ConfigCreatedAt       time.Time                 `json:"configCreatedAt"`
}

// reportStorage adds what the analysis figures do not cover.
type reportStorage struct {
	SpectrogramFiles int   `json:"spectrogramFiles"`
	SpectrogramBytes int64 `json:"spectrogramBytes"`
}

// handleSystemReport answers the tester report (F-83, F-84): version,
// device, network, services, microphone, settings, detections and storage,
// without device name, addresses, Wi-Fi names, longitude or exact latitude.
// Read on demand only; the notices themselves come from
// /api/system/notices.
func (s *Server) handleSystemReport(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	resp := map[string]any{
		"version":    s.version,
		"device":     s.adapter.DeviceReport(ctx),
		"microphone": s.reportMicrophone(),
		"settings":   s.reportSettings(cfg),
		"storage":    s.reportStorage(),
	}
	if s.birdnet != nil {
		resp["analysis"] = s.reportAnalysis(cfg)
	}
	if s.repoReady() {
		if d, err := s.detections.DetectionReport(time.Now(), reportTopSpecies); err == nil {
			resp["detections"] = d
		} else {
			s.logger.Printf("report: detections: %v", err)
		}
	}
	s.writeJSON(w, http.StatusOK, resp)
}

func (s *Server) reportAnalysis(cfg config.Config) reportAnalysis {
	st, storage := s.birdnet.Status(), s.birdnet.Storage()
	return reportAnalysis{
		Enabled:                       cfg.Runtime.AnalysisEnabled,
		ProcessedWindows:              st.ProcessedWindows,
		DroppedJobs:                   st.DroppedJobs,
		QueueDepth:                    st.QueueDepth,
		QueueCapacity:                 st.QueueCapacity,
		FilteredDetections:            st.FilteredDetections,
		MergedDetections:              st.MergedDetections,
		RangeFilteredDetections:       st.RangeFilteredDetections,
		SpeciesListFilteredDetections: st.SpeciesListFilteredDetections,
		LastError:                     st.LastError,
		LastCaptureAt:                 st.LastCaptureAt,
		LastCaptureRms:                st.LastCaptureRms,
		LastInferenceAt:               st.LastInferenceAt,
		LastDetectionAt:               st.LastDetectionAt,
		FreeBytes:                     storage.FreeBytes,
		TotalBytes:                    storage.TotalBytes,
		ReserveBytes:                  storage.ReserveBytes,
		ClipCount:                     storage.ClipCount,
		ClipBytes:                     storage.ClipBytes,
	}
}

func (s *Server) reportMicrophone() reportMicrophone {
	st := s.adapter.AudioStatus()
	m := reportMicrophone{Present: st.HasMicrophone, Sources: len(st.Sources), Error: st.Error}
	if a := st.ActiveSource; a != nil {
		m.Name, m.Device, m.Type, m.Available = a.Name, a.Device, a.Type, a.Available
	}
	return m
}

func (s *Server) reportSettings(cfg config.Config) reportSettings {
	rt := cfg.Runtime
	out := reportSettings{
		RecordSeconds:         rt.RecordSeconds,
		PauseSeconds:          rt.PauseSeconds,
		ConfidenceThreshold:   rt.ConfidenceThreshold,
		OverlapSeconds:        rt.OverlapSeconds,
		RepeatCooldownSeconds: rt.RepeatCooldownSeconds,
		IncludeMammals:        rt.IncludeMammals,
		IncludeInsects:        rt.IncludeInsects,
		IncludeAmphibians:     rt.IncludeAmphibians,
		SpeciesListMode:       rt.SpeciesLists.Mode,
		SpeciesAllowed:        len(rt.SpeciesLists.Allow),
		SpeciesBlocked:        len(rt.SpeciesLists.Block),
		RetainAudio:           rt.RetainAudio,
		AudioRetentionDays:    rt.AudioRetentionDays,
		AudioMaxClips:         rt.AudioMaxClips,
		AudioMinFreePercent:   rt.AudioMinFreePercent,
		AudioCleanupStrategy:  rt.AudioCleanupStrategy,
		WeatherEnabled:        rt.WeatherEnabled,
		Preset:                cfg.Preset.Name,
		UILanguage:            cfg.Device.UILanguage,
		SpeciesLanguage:       cfg.Device.SpeciesLanguage,
		FormatRegion:          cfg.Device.FormatRegion,
		ProtectionEnabled:     cfg.Device.SettingsPasswordEnabled,
		ConfigCreatedAt:       cfg.CreatedAt,
	}
	if out.ProtectionEnabled {
		out.ProtectionLevel = cfg.Device.ProtectionLevel
	}
	if lat, _, ok := rt.Coordinates(); ok {
		v := int(math.Round(lat))
		out.LatitudeRounded = &v
	}
	if s.birdnet != nil {
		out.RangeFilter = s.birdnet.RangeFilterStatus(birdnet.RangeFilterFromConfig(rt), time.Now())
	} else {
		out.RangeFilter = birdnet.RangeFilterStatus{State: birdnet.RangeStateOff}
		if rt.RangeFilterEnabled {
			out.RangeFilter.State = birdnet.RangeStateNoLocation
		}
	}
	return out
}

// reportStorage counts the cached spectrograms (one directory listing).
func (s *Server) reportStorage() reportStorage {
	var out reportStorage
	if s.spectroDir == "" {
		return out
	}
	entries, err := os.ReadDir(s.spectroDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), spectrogramCacheSuffix) {
			continue
		}
		if info, err := e.Info(); err == nil {
			out.SpectrogramFiles++
			out.SpectrogramBytes += info.Size()
		}
	}
	return out
}
