package birdnet

// Species lists (F-26), worker side: the filter built from the config, the
// verdict per species, the in-memory statistics of dropped detections and
// the interface of stores that hide excluded species.

import (
	"sort"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

const (
	SpeciesBlocked    = "blocked"     // on the block list
	SpeciesNotAllowed = "not_allowed" // allowlist mode and not on the allow list
	maxSpeciesDrops   = 512
)

// SpeciesFilter is the species-list part of RuntimeConfig. Maps are nil when
// empty; a nil map lookup is false.
type SpeciesFilter struct {
	AllowOnly bool
	Allow     map[string]struct{}
	Block     map[string]struct{}
}

// SpeciesFilterFromConfig builds the filter from the config lists.
// AllowOnly needs at least one allow entry (normalization guarantees it;
// checked again so an empty list can never hide everything).
func SpeciesFilterFromConfig(rt config.RuntimeConfig) SpeciesFilter {
	l := rt.SpeciesLists
	f := SpeciesFilter{AllowOnly: l.Mode == config.SpeciesModeAllowlist && len(l.Allow) > 0}
	if len(l.Block) > 0 {
		f.Block = make(map[string]struct{}, len(l.Block))
		for _, e := range l.Block {
			f.Block[e.ScientificName] = struct{}{}
		}
	}
	if f.AllowOnly {
		f.Allow = make(map[string]struct{}, len(l.Allow))
		for _, e := range l.Allow {
			f.Allow[e.ScientificName] = struct{}{}
		}
	}
	return f
}

// Active reports whether the filter can drop anything.
func (f SpeciesFilter) Active() bool { return f.AllowOnly || len(f.Block) > 0 }

// Verdict is "" when a species may be stored, else SpeciesBlocked or
// SpeciesNotAllowed. Blocking wins. An empty name (rows from before
// scientific names) is never blocked, but is not allowed in allowlist mode.
func (f SpeciesFilter) Verdict(scientificName string) string {
	if scientificName != "" {
		if _, ok := f.Block[scientificName]; ok {
			return SpeciesBlocked
		}
	}
	if f.AllowOnly {
		if _, ok := f.Allow[scientificName]; !ok || scientificName == "" {
			return SpeciesNotAllowed
		}
	}
	return ""
}

// SpeciesDrop counts the detections of one species the lists dropped since
// start (in memory only).
type SpeciesDrop struct {
	ScientificName string    `json:"scientificName"`
	CommonName     string    `json:"commonName"`
	Verdict        string    `json:"verdict"` // of the last drop
	Count          int       `json:"count"`
	LastAt         time.Time `json:"lastAt"`
	MaxConfidence  float64   `json:"maxConfidence"`
}

// SpeciesViewSetter is implemented by stores that hide stored detections of
// species the lists exclude (SQLiteStore).
type SpeciesViewSetter interface {
	SetSpeciesView(SpeciesFilter)
}

// filterBySpeciesLists drops the detections the species lists exclude and
// returns the kept ones plus the number dropped. It never writes into the
// input's backing array.
func (m *Manager) filterBySpeciesLists(items []Detection, f SpeciesFilter) ([]Detection, uint64) {
	if !f.Active() || len(items) == 0 {
		return items, 0
	}
	kept := make([]Detection, 0, len(items))
	var dropped uint64
	for _, d := range items {
		if v := f.Verdict(d.ScientificName); v != "" {
			dropped++
			m.recordSpeciesDrop(d, v)
			continue
		}
		kept = append(kept, d)
	}
	return kept, dropped
}

// recordSpeciesDrop adds d to the statistics of dropped species. At most
// maxSpeciesDrops species are kept; a new one replaces the one dropped
// longest ago.
func (m *Manager) recordSpeciesDrop(d Detection, verdict string) {
	key := speciesKey(d)
	m.listMu.Lock()
	defer m.listMu.Unlock()
	if m.listDrops == nil {
		m.listDrops = map[string]*SpeciesDrop{}
	}
	e, ok := m.listDrops[key]
	if !ok {
		if len(m.listDrops) >= maxSpeciesDrops {
			oldestKey := ""
			var oldest time.Time
			for k, v := range m.listDrops {
				if oldestKey == "" || v.LastAt.Before(oldest) {
					oldestKey, oldest = k, v.LastAt
				}
			}
			delete(m.listDrops, oldestKey)
		}
		e = &SpeciesDrop{ScientificName: d.ScientificName}
		m.listDrops[key] = e
	}
	e.CommonName = d.CommonName
	e.Verdict = verdict
	e.Count++
	if d.Timestamp.After(e.LastAt) {
		e.LastAt = d.Timestamp
	}
	if d.Confidence > e.MaxConfidence {
		e.MaxConfidence = d.Confidence
	}
}

// SpeciesListDrops returns since when drops are counted and a copy of the
// statistics, most dropped first (ties by scientific name).
func (m *Manager) SpeciesListDrops() (time.Time, []SpeciesDrop) {
	m.listMu.Lock()
	out := make([]SpeciesDrop, 0, len(m.listDrops))
	for _, e := range m.listDrops {
		out = append(out, *e)
	}
	since := m.listDropsSince
	m.listMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].ScientificName < out[j].ScientificName
	})
	return since, out
}
