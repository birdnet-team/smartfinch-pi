package birdnet

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Range filter, display side (F-32), opt-in. The worker drops birds the
// range model does not expect before storing them (rangefilter.go); that
// only affects new detections. With range_filter_hide_stored, detections
// stored earlier — before the coordinates were set, or while no list was
// available — are hidden from every list, statistic and the home page as
// well. They are never deleted: switching the option off or moving the
// station shows them again. Each detection is judged by the week it was
// heard, so a cuckoo from May stays visible in October.

// RangeView is the part of the detection store the display filter needs
// (implemented by SQLiteStore).
type RangeView interface {
	SpeciesWeeks(utcOffsetSeconds int) ([]SpeciesWeek, error)
	SetHidden(keys []string, utcOffsetSeconds int)
}

// rangeViewInterval re-judges the stored detections: lists of new weeks get
// loaded, and birds stored while no list was available get hidden.
const rangeViewInterval = 30 * time.Minute

// rangeViewFirstDelay lets the startup (sidecar model load, first capture)
// settle before the first pass asks the sidecar for up to 48 week lists.
const rangeViewFirstDelay = 20 * time.Second

// errListNotLoaded: a cache-only lookup found no list for the week.
var errListNotLoaded = errors.New("range list not loaded")

type rangeView struct {
	// run serializes passes; store is set under it.
	run   sync.Mutex
	store RangeView

	// Detections and species the last pass hid; guarded by mu.
	mu         sync.Mutex
	detections int
	species    int
}

// SetRangeView connects the detection store (main.go). The worker's
// rangeViewLoop and every settings save (RefreshRangeFilter) then judge the
// stored detections.
func (m *Manager) SetRangeView(store RangeView) {
	m.rangeView.run.Lock()
	m.rangeView.store = store
	m.rangeView.run.Unlock()
}

// RefreshRangeView judges the stored detections against cfg now.
func (m *Manager) RefreshRangeView(cfg RangeFilterConfig) {
	v := &m.rangeView
	v.run.Lock()
	defer v.run.Unlock()
	if v.store == nil {
		return
	}
	_, offset := time.Now().Zone()
	keys, detections, species, err := m.hiddenKeys(cfg, v.store, offset)
	if err != nil {
		// Keep the current view; the next pass tries again.
		m.logger.Printf("range filter: stored detections not judged: %v", err)
		return
	}
	v.store.SetHidden(keys, offset)
	v.mu.Lock()
	v.detections, v.species = detections, species
	v.mu.Unlock()
}

// hiddenCounts reports the detections and species the last pass hid.
func (m *Manager) hiddenCounts() (int, int) {
	m.rangeView.mu.Lock()
	defer m.rangeView.mu.Unlock()
	return m.rangeView.detections, m.rangeView.species
}

// hiddenKeys returns the "scientific name|week" keys of stored birds that
// the list of the week they were heard does not expect, with the number of
// detections and species behind them. Weeks are asked one by one; after the
// first failed request only lists already loaded are used — a week without
// list hides nothing.
func (m *Manager) hiddenKeys(cfg RangeFilterConfig, store RangeView, offset int) ([]string, int, int, error) {
	if !cfg.Active() || !cfg.HideStored {
		return nil, 0, 0, nil
	}
	combos, err := store.SpeciesWeeks(offset)
	if err != nil {
		return nil, 0, 0, err
	}
	lists := map[int]map[string]struct{}{}
	fetch := true
	var keys []string
	detections, species := 0, 0
	lastSpecies := ""
	for _, c := range combos {
		if c.Week < 1 || c.Week > 48 || ClassifyTaxon(c.ScientificName) != GroupBird {
			continue
		}
		allowed, ok := lists[c.Week]
		if !ok {
			key := rangeKey{lat: cfg.Latitude, lon: cfg.Longitude, week: c.Week, threshold: cfg.Threshold}
			list, err := m.rangeCache.listFor(m.ctx, key, fetch)
			if err != nil {
				if fetch && !errors.Is(err, errListNotLoaded) {
					m.logger.Printf("range filter: list for week %d unavailable, showing that week unfiltered: %v", c.Week, err)
				}
				fetch = false
				continue
			}
			lists[c.Week], allowed = list, list
		}
		if _, expected := allowed[c.ScientificName]; expected {
			continue
		}
		keys = append(keys, fmt.Sprintf("%s|%d", c.ScientificName, c.Week))
		detections += c.Count
		if c.ScientificName != lastSpecies {
			species++
			lastSpecies = c.ScientificName
		}
	}
	return keys, detections, species, nil
}

// rangeViewLoop runs a pass shortly after the start and then every
// rangeViewInterval.
func (m *Manager) rangeViewLoop() {
	defer m.wg.Done()
	timer := time.NewTimer(rangeViewFirstDelay)
	defer timer.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-timer.C:
			m.RefreshRangeView(RuntimeConfigFromEnv(m.config()).Range)
			timer.Reset(rangeViewInterval)
		}
	}
}

// listFor returns the expected species for key from the week cache, or —
// with fetch — from the lister. Requests are serialized with allowedFor, one
// at a time, so the worker never waits for more than one request.
func (c *rangeCache) listFor(ctx context.Context, key rangeKey, fetch bool) (map[string]struct{}, error) {
	if list, ok := c.cachedList(key); ok {
		return list, nil
	}
	if !fetch {
		return nil, errListNotLoaded
	}
	c.fetch.Lock()
	defer c.fetch.Unlock()
	if list, ok := c.cachedList(key); ok { // loaded while we waited
		return list, nil
	}
	c.mu.Lock()
	lister := c.lister
	c.mu.Unlock()
	if lister == nil {
		return nil, ErrRangeModelUnavailable
	}
	reqCtx, cancel := context.WithTimeout(ctx, rangeFetchTimeout)
	list, err := lister.ExpectedSpecies(reqCtx, key.lat, key.lon, key.week, key.threshold)
	cancel()
	if err != nil {
		return nil, err
	}
	allowed := speciesSet(list)
	c.mu.Lock()
	c.rememberList(key, allowed)
	c.mu.Unlock()
	return allowed, nil
}

func (c *rangeCache) cachedList(key rangeKey) (map[string]struct{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	list, ok := c.lists[key]
	return list, ok
}

// rememberList keeps a week's list for the display filter; lists of another
// place or threshold are dropped first, so at most 48 remain. Callers hold
// c.mu.
func (c *rangeCache) rememberList(key rangeKey, list map[string]struct{}) {
	for k := range c.lists {
		if k.lat != key.lat || k.lon != key.lon || k.threshold != key.threshold {
			delete(c.lists, k)
		}
	}
	if c.lists == nil {
		c.lists = map[rangeKey]map[string]struct{}{}
	}
	c.lists[key] = list
}

func speciesSet(list []ExpectedSpecies) map[string]struct{} {
	allowed := make(map[string]struct{}, len(list))
	for _, sp := range list {
		allowed[sp.ScientificName] = struct{}{}
	}
	return allowed
}
