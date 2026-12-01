package birdnet

import (
	"sort"
	"time"
)

// Cleanup strategy identifiers (mirror config.RuntimeConfig.AudioCleanupStrategy).
const (
	CleanupOldest           = "oldest"
	CleanupLowestConfidence = "lowest_confidence"
)

// clipMeta describes one retained audio clip for retention decisions.
type clipMeta struct {
	Path       string
	Time       time.Time // newest detection on this clip (or file mtime if orphan)
	Confidence float64   // best detection confidence on this clip (-1 if orphan)
	InDB       bool      // false for files on disk not referenced by any detection
	Species    []string  // species heard on this clip (DB clips only)
	Size       int64     // file size in bytes
}

// retentionLimits are the caps the janitor enforces on the retained clips.
type retentionLimits struct {
	Strategy string
	MaxClips int           // 0 = no count cap
	MaxAge   time.Duration // 0 = no age cap
	// FreeBytes is how much the free-space reserve still needs freed on
	// the SD card; 0 when enough is free.
	FreeBytes int64
}

// clipsToDelete decides which clips to evict so the retained set stays within
// the limits. New recordings are never blocked: this only ever selects
// existing clips for deletion.
//
// Order of decisions:
//  1. Age cap: any clip older than MaxAge is removed (when MaxAge > 0).
//  2. Count cap and free space: clips are removed in priority order until at
//     most MaxClips remain and FreeBytes are freed (age evictions count
//     towards it). Priority is set by the strategy; orphan files (not in the
//     DB) always go first, and the newest clip of every species last — a
//     frequent species must not push out the only recording of a rare one
//     (an eagle owl at night). Free space alone never evicts such a clip:
//     a few hundred of them weigh little, and a card filled by other data
//     must not cost the last recording of every species.
func clipsToDelete(clips []clipMeta, lim retentionLimits, now time.Time) []string {
	var deleted []string
	need := lim.FreeBytes
	evict := func(c clipMeta) {
		deleted = append(deleted, c.Path)
		need -= c.Size
	}
	remaining := make([]clipMeta, 0, len(clips))

	if lim.MaxAge > 0 {
		cutoff := now.Add(-lim.MaxAge)
		for _, c := range clips {
			if c.Time.Before(cutoff) {
				evict(c)
			} else {
				remaining = append(remaining, c)
			}
		}
	} else {
		remaining = append(remaining, clips...)
	}

	excess := 0
	if lim.MaxClips > 0 && len(remaining) > lim.MaxClips {
		excess = len(remaining) - lim.MaxClips
	}
	if excess == 0 && need <= 0 {
		return deleted
	}

	order := remaining
	protected := newestClipPerSpecies(order)
	// Sort so the first elements are the ones to delete first.
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		// Orphans (not referenced by any detection) always go first.
		if a.InDB != b.InDB {
			return !a.InDB
		}
		if pa, pb := protected[a.Path], protected[b.Path]; pa != pb {
			return !pa
		}
		if lim.Strategy == CleanupLowestConfidence {
			if a.Confidence != b.Confidence {
				return a.Confidence < b.Confidence
			}
			return a.Time.Before(b.Time) // tie-break: older first
		}
		// Default: oldest first.
		return a.Time.Before(b.Time)
	})
	for i, c := range order {
		// Protected clips sort last, so the first one ends the free-space
		// pass; the count cap may still take them.
		if i >= excess && (need <= 0 || protected[c.Path]) {
			break
		}
		evict(c)
	}
	return deleted
}

// newestClipPerSpecies returns the paths of the newest clip of each species.
func newestClipPerSpecies(clips []clipMeta) map[string]bool {
	newest := map[string]clipMeta{}
	for _, c := range clips {
		for _, sp := range c.Species {
			if cur, ok := newest[sp]; !ok || c.Time.After(cur.Time) {
				newest[sp] = c
			}
		}
	}
	out := make(map[string]bool, len(newest))
	for _, c := range newest {
		out[c.Path] = true
	}
	return out
}

func normalizeCleanupStrategy(s string) string {
	if s == CleanupLowestConfidence {
		return CleanupLowestConfidence
	}
	return CleanupOldest
}
