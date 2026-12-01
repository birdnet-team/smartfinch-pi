package config

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Species lists (F-26): which species the station stores.
const (
	SpeciesModeAll       = "all"       // every species except blocked ones (default)
	SpeciesModeAllowlist = "allowlist" // only species on the allow list, minus blocked ones

	SpeciesSourceManual    = "manual"    // settings: search, candidates, species page
	SpeciesSourceImport    = "import"    // imported text list
	SpeciesSourceDetection = "detection" // "Block <species>" in a detection's delete dialog

	MaxSpeciesListEntries = 1000
	maxSpeciesNameLength  = 100
)

// SpeciesLists narrows which species are stored (F-26). Blocked species are
// never stored; in mode "allowlist" only species on Allow are. Stored
// detections of excluded species are hidden, not deleted. Edited only via
// /api/species-lists.
type SpeciesLists struct {
	Mode  string             `json:"mode"`
	Allow []SpeciesListEntry `json:"allow"`
	Block []SpeciesListEntry `json:"block"`
}

// SpeciesListEntry is one species on a list: the BirdNET scientific name,
// when and how it was added. No free-text fields (privacy.md).
type SpeciesListEntry struct {
	ScientificName string    `json:"scientific_name"`
	AddedAt        time.Time `json:"added_at"`
	Source         string    `json:"source"`
}

// ValidSpeciesName reports whether name can be stored on a list: non-empty,
// valid UTF-8, at most 100 characters, no control characters and none of
// "|" (range keys), "/" (URL path segment) or "_" (label separator).
// Callers trim spaces first.
func ValidSpeciesName(name string) bool {
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxSpeciesNameLength {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '|' || r == '/' || r == '_' {
			return false
		}
	}
	return true
}

// ValidSpeciesSource reports whether s is a known entry source.
func ValidSpeciesSource(s string) bool {
	switch s {
	case SpeciesSourceManual, SpeciesSourceImport, SpeciesSourceDetection:
		return true
	}
	return false
}

// NormalizeSpeciesLists repairs lists from the config file: unknown mode →
// "all"; names trimmed, invalid ones dropped, duplicates dropped (the first
// entry wins); unknown source → "manual"; missing time → now; at most
// MaxSpeciesListEntries per list; "allowlist" with an empty allow list →
// "all"; nil slices become empty ones.
func NormalizeSpeciesLists(l *SpeciesLists, now time.Time) {
	if l.Mode != SpeciesModeAllowlist {
		l.Mode = SpeciesModeAll
	}
	l.Allow = normalizeSpeciesEntries(l.Allow, now)
	l.Block = normalizeSpeciesEntries(l.Block, now)
	if l.Mode == SpeciesModeAllowlist && len(l.Allow) == 0 {
		l.Mode = SpeciesModeAll
	}
}

func normalizeSpeciesEntries(in []SpeciesListEntry, now time.Time) []SpeciesListEntry {
	out := make([]SpeciesListEntry, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, e := range in {
		e.ScientificName = strings.TrimSpace(e.ScientificName)
		if !ValidSpeciesName(e.ScientificName) {
			continue
		}
		if _, dup := seen[e.ScientificName]; dup {
			continue
		}
		if len(out) == MaxSpeciesListEntries {
			break
		}
		seen[e.ScientificName] = struct{}{}
		if !ValidSpeciesSource(e.Source) {
			e.Source = SpeciesSourceManual
		}
		if e.AddedAt.IsZero() {
			e.AddedAt = now.UTC()
		}
		out = append(out, e)
	}
	return out
}
