package web

import (
	"errors"
	"net/http"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// analysisPatch holds the runtime values of the analysis area (F-72): animal
// groups, confidence, recording/pause, overlap, repeat cooldown, range
// filter. nil keeps the stored value. POST /api/settings/analysis takes it
// as is; /api/settings/runtime validates and applies its share of the
// fields through it, so both endpoints check the same limits.
type analysisPatch struct {
	RecordSeconds         *int     `json:"recordSeconds"`
	PauseSeconds          *int     `json:"pauseSeconds"`
	ConfidenceThreshold   *float64 `json:"confidenceThreshold"`
	OverlapSeconds        *float64 `json:"overlapSeconds"`
	IncludeMammals        *bool    `json:"includeMammals"`
	IncludeInsects        *bool    `json:"includeInsects"`
	IncludeAmphibians     *bool    `json:"includeAmphibians"`
	RepeatCooldownSeconds *int     `json:"repeatCooldownSeconds"`
	RangeFilterEnabled    *bool    `json:"rangeFilterEnabled"`
	RangeFilterThreshold  *float64 `json:"rangeFilterThreshold"`
	RangeFilterHideStored *bool    `json:"rangeFilterHideStored"`
}

func (p analysisPatch) validate() error {
	switch {
	case p.RangeFilterThreshold != nil && (*p.RangeFilterThreshold < config.MinRangeFilterThreshold || *p.RangeFilterThreshold > config.MaxRangeFilterThreshold):
		return errors.New("range filter threshold must be between 0.01 and 0.99")
	case p.RepeatCooldownSeconds != nil && (*p.RepeatCooldownSeconds < 0 || *p.RepeatCooldownSeconds > 3600):
		return errors.New("repeat cooldown must be between 0 and 3600 seconds")
	case p.RecordSeconds != nil && (*p.RecordSeconds < 5 || *p.RecordSeconds > 60):
		return errors.New("recording window must be between 5 and 60 seconds")
	case p.PauseSeconds != nil && (*p.PauseSeconds < 0 || *p.PauseSeconds > 3600):
		return errors.New("pause must be between 0 and 3600 seconds")
	case p.ConfidenceThreshold != nil && (*p.ConfidenceThreshold < 0.1 || *p.ConfidenceThreshold > 0.99):
		return errors.New("confidence threshold must be between 0.10 and 0.99")
	case p.OverlapSeconds != nil && (*p.OverlapSeconds < 0 || *p.OverlapSeconds > 2.5):
		return errors.New("overlap must be between 0.0 and 2.5 seconds")
	}
	return nil
}

func (p analysisPatch) apply(rt *config.RuntimeConfig) {
	setIfPresent(&rt.RecordSeconds, p.RecordSeconds)
	setIfPresent(&rt.PauseSeconds, p.PauseSeconds)
	setIfPresent(&rt.ConfidenceThreshold, p.ConfidenceThreshold)
	setIfPresent(&rt.OverlapSeconds, p.OverlapSeconds)
	setIfPresent(&rt.IncludeMammals, p.IncludeMammals)
	setIfPresent(&rt.IncludeInsects, p.IncludeInsects)
	setIfPresent(&rt.IncludeAmphibians, p.IncludeAmphibians)
	setIfPresent(&rt.RepeatCooldownSeconds, p.RepeatCooldownSeconds)
	setIfPresent(&rt.RangeFilterEnabled, p.RangeFilterEnabled)
	setIfPresent(&rt.RangeFilterThreshold, p.RangeFilterThreshold)
	setIfPresent(&rt.RangeFilterHideStored, p.RangeFilterHideStored)
}

// handleAnalysisSettings saves the analysis area's values (F-72). Open
// without a session when the protection level opens the analysis area; the
// response is the state as the caller may see it.
func (s *Server) handleAnalysisSettings(w http.ResponseWriter, r *http.Request) {
	var patch analysisPatch
	if !s.readJSON(w, r, &patch) {
		return
	}
	if err := patch.validate(); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		patch.apply(&cfg.Runtime)
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// A new range filter threshold loads the species list right away.
	if s.birdnet != nil {
		go s.birdnet.RefreshRangeFilter(birdnet.RangeFilterFromConfig(cfg.Runtime))
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}
