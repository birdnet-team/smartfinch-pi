package web

import (
	"context"
	"net/http"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// What /api/state and the status endpoints show a caller without full access
// (F-72): settings protection on, no session. Hiding in the client alone is
// no protection, so the server leaves the data out.
//
// Always included: setup mode, language and formats, preset and visible
// pages, the site name (coordinates stay protected), whether the analysis
// runs and whether weather is on. Open areas add their own values: the
// device check the system status and version, the analysis area the
// analysis settings. Never included: WLAN profiles, hotspot, device names
// and addresses, coordinates, storage settings, config path.

// AnalysisRuntime holds the runtime values of the analysis area: what a
// visitor may change while the protection level opens it.
type AnalysisRuntime struct {
	RecordSeconds         int     `json:"recordSeconds"`
	PauseSeconds          int     `json:"pauseSeconds"`
	ConfidenceThreshold   float64 `json:"confidenceThreshold"`
	OverlapSeconds        float64 `json:"overlapSeconds"`
	IncludeMammals        bool    `json:"includeMammals"`
	IncludeInsects        bool    `json:"includeInsects"`
	IncludeAmphibians     bool    `json:"includeAmphibians"`
	RepeatCooldownSeconds int     `json:"repeatCooldownSeconds"`
	RangeFilterEnabled    bool    `json:"rangeFilterEnabled"`
	RangeFilterThreshold  float64 `json:"rangeFilterThreshold"`
	RangeFilterHideStored bool    `json:"rangeFilterHideStored"`
}

func analysisRuntimeFrom(rt config.RuntimeConfig) AnalysisRuntime {
	return AnalysisRuntime{
		RecordSeconds:         rt.RecordSeconds,
		PauseSeconds:          rt.PauseSeconds,
		ConfidenceThreshold:   rt.ConfidenceThreshold,
		OverlapSeconds:        rt.OverlapSeconds,
		IncludeMammals:        rt.IncludeMammals,
		IncludeInsects:        rt.IncludeInsects,
		IncludeAmphibians:     rt.IncludeAmphibians,
		RepeatCooldownSeconds: rt.RepeatCooldownSeconds,
		RangeFilterEnabled:    rt.RangeFilterEnabled,
		RangeFilterThreshold:  rt.RangeFilterThreshold,
		RangeFilterHideStored: rt.RangeFilterHideStored,
	}
}

type restrictedState struct {
	SetupMode bool `json:"setupMode"`
	// Restricted tells the client that values are left out; the full
	// state carries false.
	Restricted  bool              `json:"restricted"`
	Config      restrictedConfig  `json:"config"`
	Status      *restrictedStatus `json:"status,omitempty"`
	AdapterMode string            `json:"adapterMode"`
	Version     string            `json:"version,omitempty"`
}

type restrictedConfig struct {
	SetupCompleted bool              `json:"setupCompleted"`
	Runtime        restrictedRuntime `json:"runtime"`
	UI             publicUI          `json:"ui"`
}

type restrictedRuntime struct {
	AnalysisEnabled bool   `json:"analysisEnabled"`
	Location        string `json:"location"`
	WeatherEnabled  bool   `json:"weatherEnabled"`
	HasCoordinates  bool   `json:"hasCoordinates"`
	// Present only while the analysis area is open.
	*AnalysisRuntime
}

// restrictedStatus is the system status of the device check: health of the
// device, no names, networks or addresses.
type restrictedStatus struct {
	UptimeSeconds int64    `json:"uptimeSeconds"`
	MemoryAllocMB uint64   `json:"memoryAllocMb"`
	TemperatureC  *float64 `json:"temperatureC,omitempty"`
}

// stateFor is the state as the caller of r may see it: everything with full
// access, else the restricted state.
func (s *Server) stateFor(r *http.Request, cfg config.Config) any {
	acc := s.accessFor(r, cfg)
	if acc.full() {
		return s.stateFrom(r.Context(), cfg)
	}
	return s.restrictedStateFrom(r.Context(), cfg, acc)
}

func (s *Server) restrictedStateFrom(ctx context.Context, cfg config.Config, acc access) restrictedState {
	_, _, hasCoords := cfg.Runtime.Coordinates()
	state := restrictedState{
		SetupMode:   !cfg.SetupCompleted,
		Restricted:  true,
		AdapterMode: s.adapter.Mode(),
		Config: restrictedConfig{
			SetupCompleted: cfg.SetupCompleted,
			Runtime: restrictedRuntime{
				AnalysisEnabled: cfg.Runtime.AnalysisEnabled,
				Location:        cfg.Runtime.Location,
				WeatherEnabled:  cfg.Runtime.WeatherEnabled,
				HasCoordinates:  hasCoords,
			},
			UI: publicUIFrom(cfg),
		},
	}
	state.Config.UI.SpeciesNames = s.speciesNamesAvailable()
	if acc.allows(config.AreaAnalysis) {
		values := analysisRuntimeFrom(cfg.Runtime)
		state.Config.Runtime.AnalysisRuntime = &values
	}
	if acc.allows(config.AreaDeviceCheck) {
		// Status asks the system (SSID probe, cached); only then.
		st := s.adapter.Status(ctx, cfg)
		state.Status = &restrictedStatus{
			UptimeSeconds: st.UptimeSeconds,
			MemoryAllocMB: st.MemoryAllocMB,
			TemperatureC:  st.TemperatureC,
		}
		state.Version = s.version
	}
	return state
}

// statusDetailAreas may see the detailed analysis status (queue, errors,
// storage, range filter): the device check shows it, the analysis area
// needs it for the range filter and the start/pause panel.
var statusDetailAreas = []string{config.AreaDeviceCheck, config.AreaAnalysis}

// restrictedBirdNETStatus is the coarse status of the header chip and the
// overview: running or paused.
func restrictedBirdNETStatus(cfg config.Config) map[string]any {
	return map[string]any{"enabled": cfg.Runtime.AnalysisEnabled, "restricted": true}
}
