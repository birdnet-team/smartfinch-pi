package birdnet

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// Range filter (F-32). BirdNET's range model ("meta model") estimates from
// the station's coordinates and the week of the year which species occur
// there; it is trained on eBird checklists. Birds it does not expect are
// dropped before storing — most false positives are species from other
// continents or seasons that merely sound alike. The filter judges birds
// only: for the few mammals, insects and amphibians the model has no data
// of its own, and those groups have their own opt-in switches.
//
// Without a species list (no coordinates, sidecar without range model,
// sidecar unreachable) nothing is dropped: a missing filter must never cost
// real detections.

// RangeFilterConfig is the worker's view of the range filter settings.
type RangeFilterConfig struct {
	Enabled        bool
	HasCoordinates bool
	Latitude       float64
	Longitude      float64
	// Threshold is the minimum occurrence probability of an expected species.
	Threshold float64
	// HideStored also hides detections stored before (rangeview.go); off,
	// the filter only affects new detections.
	HideStored bool
}

// Active reports whether the filter should be applied.
func (c RangeFilterConfig) Active() bool {
	return c.Enabled && c.HasCoordinates
}

// RangeFilterFromConfig maps the persisted settings (config runtime) to the
// worker's view; shared by the worker wiring (main.go) and the web layer.
func RangeFilterFromConfig(rt config.RuntimeConfig) RangeFilterConfig {
	lat, lon, ok := rt.Coordinates()
	return RangeFilterConfig{
		Enabled:        rt.RangeFilterEnabled,
		HasCoordinates: ok,
		Latitude:       lat,
		Longitude:      lon,
		Threshold:      rt.RangeFilterThreshold,
		HideStored:     rt.RangeFilterHideStored,
	}
}

// BirdNETWeek returns BirdNET's week of the year for t: 48 weeks, four per
// month (days 1–7, 8–14, 15–21, 22–end), as the range model expects.
func BirdNETWeek(t time.Time) int {
	inMonth := (t.Day()-1)/7 + 1
	if inMonth > 4 {
		inMonth = 4
	}
	return (int(t.Month())-1)*4 + inMonth
}

// ExpectedSpecies is one species of the range model's list for a place and
// week; Score is its occurrence probability.
type ExpectedSpecies struct {
	ScientificName string  `json:"scientificName"`
	CommonName     string  `json:"commonName"`
	Score          float64 `json:"score"`
}

// SpeciesLister asks the range model which species to expect at a place and
// week (1–48). Implemented by the HTTP sidecar runner.
type SpeciesLister interface {
	ExpectedSpecies(ctx context.Context, lat, lon float64, week int, threshold float64) ([]ExpectedSpecies, error)
}

// ErrRangeModelUnavailable: the analysis backend has no range model (sidecar
// installed without meta-model.tflite, an older sidecar, or a runner that
// cannot provide one).
var ErrRangeModelUnavailable = errors.New("BirdNET range model unavailable")

// Range filter states reported to the UI.
const (
	RangeStateOff         = "off"         // switched off in the settings
	RangeStateNoLocation  = "no_location" // on, but no coordinates
	RangeStatePending     = "pending"     // list loads with the next detection
	RangeStateActive      = "active"      // list loaded, birds are filtered
	RangeStateUnavailable = "unavailable" // list could not be loaded; nothing filtered
)

// RangeFilterStatus describes the range filter for the status endpoint.
type RangeFilterStatus struct {
	State     string    `json:"state"`
	Week      int       `json:"week,omitempty"`
	Species   int       `json:"species,omitempty"`
	Threshold float64   `json:"threshold,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
	Error     string    `json:"error,omitempty"`
	// NoRangeModel tells an "unavailable" filter caused by a sidecar
	// without range model (reinstall needed) from a transient failure.
	NoRangeModel bool `json:"noRangeModel,omitempty"`
	// HiddenDetections/HiddenSpecies: stored birds the display hides because
	// they were heard in a week the list does not expect them (rangeview.go).
	HiddenDetections int `json:"hiddenDetections,omitempty"`
	HiddenSpecies    int `json:"hiddenSpecies,omitempty"`
}

// rangeRetryInterval spaces out new attempts after a failed list request,
// so a sidecar without range model is not asked on every capture.
const rangeRetryInterval = 2 * time.Minute

// rangeFetchTimeout bounds one list request; loading the range model takes a
// few seconds on a Pi Zero 2 W.
const rangeFetchTimeout = 30 * time.Second

type rangeKey struct {
	lat, lon  float64
	week      int
	threshold float64
}

func rangeKeyFor(cfg RangeFilterConfig, at time.Time) rangeKey {
	return rangeKey{lat: cfg.Latitude, lon: cfg.Longitude, week: BirdNETWeek(at.Local()), threshold: cfg.Threshold}
}

// rangeCache holds the species list for the current place, week and
// threshold. The list changes about once a week; it is fetched lazily when a
// bird has to be judged (or right after the settings changed).
type rangeCache struct {
	lister SpeciesLister
	logger *log.Logger

	// fetch serializes list requests, so the worker and a settings save
	// never ask the sidecar twice for the same list.
	fetch sync.Mutex
	// refreshing guards the single background load started by a status
	// read (refreshAsync).
	refreshing atomic.Bool

	mu        sync.Mutex
	loaded    bool // key below belongs to the last attempt
	key       rangeKey
	allowed   map[string]struct{}
	updatedAt time.Time
	err       error
	retryAt   time.Time
	// lists keeps every week's list loaded for the current place and
	// threshold, for the display filter (rangeview.go).
	lists map[rangeKey]map[string]struct{}
}

// allowedFor returns the set of expected scientific names for key, from the
// cache or the lister. retryNow skips the wait after a failed request (an
// explicit save in the settings).
func (c *rangeCache) allowedFor(ctx context.Context, key rangeKey, retryNow bool) (map[string]struct{}, error) {
	// A list loaded before (also by the display filter, which may be loading
	// other weeks right now) needs no fetch lock; it becomes the current one.
	c.mu.Lock()
	if list, ok := c.lists[key]; ok {
		if !c.loaded || c.key != key || c.err != nil {
			c.loaded, c.key, c.allowed, c.err, c.updatedAt = true, key, list, nil, time.Now().UTC()
		}
		c.mu.Unlock()
		return list, nil
	}
	c.mu.Unlock()
	c.fetch.Lock()
	defer c.fetch.Unlock()

	c.mu.Lock()
	if c.loaded && c.key == key {
		if c.err == nil {
			allowed := c.allowed
			c.mu.Unlock()
			return allowed, nil
		}
		if !retryNow && time.Now().Before(c.retryAt) {
			err := c.err
			c.mu.Unlock()
			return nil, err
		}
	}
	lister := c.lister
	c.mu.Unlock()

	var list []ExpectedSpecies
	err := ErrRangeModelUnavailable
	if lister != nil {
		reqCtx, cancel := context.WithTimeout(ctx, rangeFetchTimeout)
		list, err = lister.ExpectedSpecies(reqCtx, key.lat, key.lon, key.week, key.threshold)
		cancel()
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.loaded, c.key, c.updatedAt = true, key, time.Now().UTC()
	if err != nil {
		// Logged once per attempt; cached failures stay quiet until retryAt.
		if c.logger != nil {
			c.logger.Printf("range filter: species list unavailable, keeping all species: %v", err)
		}
		c.allowed, c.err, c.retryAt = nil, err, time.Now().Add(rangeRetryInterval)
		return nil, err
	}
	allowed := speciesSet(list)
	c.allowed, c.err = allowed, nil
	c.rememberList(key, allowed)
	return allowed, nil
}

// refreshAsync loads the list for key in the background unless a load
// started this way is still running.
func (c *rangeCache) refreshAsync(ctx context.Context, key rangeKey) {
	if !c.refreshing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.refreshing.Store(false)
		_, _ = c.allowedFor(ctx, key, false)
	}()
}

// status reports the cache state for key.
func (c *rangeCache) status(key rangeKey) RangeFilterStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := RangeFilterStatus{State: RangeStatePending, Week: key.week, Threshold: key.threshold}
	if !c.loaded || c.key != key {
		return st
	}
	st.UpdatedAt = c.updatedAt
	if c.err != nil {
		st.State, st.Error = RangeStateUnavailable, c.err.Error()
		st.NoRangeModel = errors.Is(c.err, ErrRangeModelUnavailable)
		return st
	}
	st.State, st.Species = RangeStateActive, len(c.allowed)
	return st
}

// SetSpeciesLister sets the range model backend. NewManager uses the runner
// when it provides one (the HTTP sidecar does); tests inject fakes.
func (m *Manager) SetSpeciesLister(l SpeciesLister) {
	m.rangeCache.mu.Lock()
	defer m.rangeCache.mu.Unlock()
	m.rangeCache.lister = l
	m.rangeCache.loaded = false
	m.rangeCache.lists = nil
}

// RangeFilterStatus reports the range filter for cfg at time now. A list
// not loaded yet (after a restart or at a new week) is loaded in the
// background, so the settings do not show "pending" until the next bird —
// which never comes while the analysis is paused.
func (m *Manager) RangeFilterStatus(cfg RangeFilterConfig, now time.Time) RangeFilterStatus {
	switch {
	case !cfg.Enabled:
		return RangeFilterStatus{State: RangeStateOff}
	case !cfg.HasCoordinates:
		return RangeFilterStatus{State: RangeStateNoLocation}
	}
	key := rangeKeyFor(cfg, now)
	st := m.rangeCache.status(key)
	if st.State == RangeStatePending {
		m.rangeCache.refreshAsync(m.ctx, key)
	}
	st.HiddenDetections, st.HiddenSpecies = m.hiddenCounts()
	return st
}

// ExpectedNow returns the range model's list for cfg at now if it is cached,
// without loading (species lists, F-26: "not expected here now"). ok is false
// when the filter is off, has no coordinates, or the list is not loaded or
// failed. A missing list is loaded in the background like RangeFilterStatus
// does — never with a short deadline: a failed load is cached for
// rangeRetryInterval and would also stop the worker's filter. The map is
// read-only (allowedFor replaces it, never mutates it).
func (m *Manager) ExpectedNow(cfg RangeFilterConfig, now time.Time) (map[string]struct{}, bool) {
	if !cfg.Active() {
		return nil, false
	}
	key := rangeKeyFor(cfg, now)
	c := &m.rangeCache
	c.mu.Lock()
	if c.loaded && c.key == key && c.err == nil {
		allowed := c.allowed
		c.mu.Unlock()
		return allowed, true
	}
	c.mu.Unlock()
	c.refreshAsync(m.ctx, key)
	return nil, false
}

// RefreshRangeFilter re-judges the stored detections for the display
// (switching the filter off shows them all again), then loads the species
// list for cfg now (after a settings save), so the status shows the result —
// hidden detections included — without waiting for the next bird. A failed
// list is retried at once. Safe to call from a goroutine.
func (m *Manager) RefreshRangeFilter(cfg RangeFilterConfig) {
	m.RefreshRangeView(cfg)
	if cfg.Active() {
		_, _ = m.rangeCache.allowedFor(m.ctx, rangeKeyFor(cfg, time.Now()), true)
	}
}

// ExpectedSpecies returns the range model's full list for cfg's place, the
// current week and the given threshold (the settings' species list tester).
func (m *Manager) ExpectedSpecies(ctx context.Context, cfg RangeFilterConfig, threshold float64) (int, []ExpectedSpecies, error) {
	week := BirdNETWeek(time.Now().Local())
	m.rangeCache.mu.Lock()
	lister := m.rangeCache.lister
	m.rangeCache.mu.Unlock()
	if lister == nil {
		return week, nil, ErrRangeModelUnavailable
	}
	if !cfg.HasCoordinates {
		return week, nil, fmt.Errorf("station coordinates are not set")
	}
	reqCtx, cancel := context.WithTimeout(ctx, rangeFetchTimeout)
	defer cancel()
	list, err := lister.ExpectedSpecies(reqCtx, cfg.Latitude, cfg.Longitude, week, threshold)
	return week, list, err
}

// filterByRange drops birds outside the range model's list for the capture's
// place and week and returns the kept detections plus the number dropped.
// Any failure to obtain the list keeps everything.
func (m *Manager) filterByRange(items []Detection, cfg RangeFilterConfig) ([]Detection, uint64) {
	if !cfg.Active() || len(items) == 0 {
		return items, 0
	}
	judged := false
	for _, d := range items {
		if d.ScientificName != "" && ClassifyTaxon(d.ScientificName) == GroupBird {
			judged = true
			break
		}
	}
	if !judged {
		return items, 0
	}
	allowed, err := m.rangeCache.allowedFor(m.ctx, rangeKeyFor(cfg, items[0].Timestamp), false)
	if err != nil {
		return items, 0
	}
	kept := items[:0]
	var dropped uint64
	for _, d := range items {
		if d.ScientificName != "" && ClassifyTaxon(d.ScientificName) == GroupBird {
			if _, ok := allowed[d.ScientificName]; !ok {
				dropped++
				continue
			}
		}
		kept = append(kept, d)
	}
	return kept, dropped
}
