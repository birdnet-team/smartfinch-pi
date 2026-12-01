package web

import (
	"sort"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
)

// Species names in the configured language (F-31). Every response that
// carries a commonName resolves it here by scientific name, so switching the
// language renames stored detections too. Missing label files or species keep
// the stored name. The store's cached slices are never modified: the helpers
// return copies.

// SetSpeciesNames wires the species-name lookup (BirdNET label files).
func (s *Server) SetSpeciesNames(names *birdnet.SpeciesNames) {
	s.names = names
}

// speciesNameTable is the lookup of the configured species language; nil
// (stored names) when no lookup is wired or the language is not installed.
func (s *Server) speciesNameTable() birdnet.SpeciesNameTable {
	if s.names == nil {
		return nil
	}
	cfg, err := s.store.Load()
	if err != nil {
		return nil
	}
	return s.names.Table(cfg.Device.EffectiveSpeciesLanguage())
}

// speciesNamesAvailable reports per species language whether its names are
// installed; the settings page warns when the chosen one is missing.
func (s *Server) speciesNamesAvailable() map[string]bool {
	out := map[string]bool{}
	for _, lang := range []string{"de", "en"} {
		out[lang] = s.names.Available(lang)
	}
	return out
}

func localizeDetection(t birdnet.SpeciesNameTable, d birdnet.Detection) birdnet.Detection {
	d.CommonName = t.Name(d.ScientificName, d.CommonName)
	return d
}

func localizeDetections(t birdnet.SpeciesNameTable, items []birdnet.Detection) []birdnet.Detection {
	if t == nil || len(items) == 0 {
		return items
	}
	out := make([]birdnet.Detection, len(items))
	for i, d := range items {
		out[i] = localizeDetection(t, d)
	}
	return out
}

func localizePage(t birdnet.SpeciesNameTable, page birdnet.Page) birdnet.Page {
	page.Items = localizeDetections(t, page.Items)
	return page
}

// localizeSpecies renames a species list. Rows of one species stored under
// different names (the sidecar's label language changed at some point) would
// now show up twice with the same name, so they are merged: counts add up,
// the latest sighting and the earliest first sighting win, and the list is re-sorted by count.
func localizeSpecies(t birdnet.SpeciesNameTable, items []birdnet.SpeciesCount) []birdnet.SpeciesCount {
	if t == nil || len(items) == 0 {
		return items
	}
	out := make([]birdnet.SpeciesCount, 0, len(items))
	index := map[string]int{}
	for _, sp := range items {
		sp.CommonName = t.Name(sp.ScientificName, sp.CommonName)
		if i, ok := index[sp.ScientificName]; ok && sp.ScientificName != "" {
			out[i].Count += sp.Count
			if sp.LastSeen.After(out[i].LastSeen) {
				out[i].LastSeen = sp.LastSeen
			}
			if !sp.FirstSeen.IsZero() && (out[i].FirstSeen.IsZero() || sp.FirstSeen.Before(out[i].FirstSeen)) {
				out[i].FirstSeen = sp.FirstSeen
			}
			continue
		}
		index[sp.ScientificName] = len(out)
		out = append(out, sp)
	}
	if len(out) < len(items) {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	}
	return out
}

// localizeActivity renames and merges like localizeSpecies; merged rows add
// up their hourly counts too and keep the earlier first detection.
func localizeActivity(t birdnet.SpeciesNameTable, items []birdnet.SpeciesActivity) []birdnet.SpeciesActivity {
	if t == nil || len(items) == 0 {
		return items
	}
	out := make([]birdnet.SpeciesActivity, 0, len(items))
	index := map[string]int{}
	for _, sp := range items {
		sp.CommonName = t.Name(sp.ScientificName, sp.CommonName)
		if i, ok := index[sp.ScientificName]; ok && sp.ScientificName != "" {
			out[i].Count += sp.Count
			for h, n := range sp.Hours {
				out[i].Hours[h] += n
			}
			if sp.First.Before(out[i].First) {
				out[i].First = sp.First
			}
			continue
		}
		index[sp.ScientificName] = len(out)
		out = append(out, sp)
	}
	if len(out) < len(items) {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	}
	return out
}

func localizeSummary(t birdnet.SpeciesNameTable, sum birdnet.Summary) birdnet.Summary {
	if t == nil {
		return sum
	}
	sum.Top = localizeSpecies(t, sum.Top)
	if sum.Latest != nil {
		latest := localizeDetection(t, *sum.Latest)
		sum.Latest = &latest
	}
	return sum
}
