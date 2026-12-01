package birdnet

import (
	"sort"
	"testing"
	"time"
)

func paths(metas []string) map[string]bool {
	m := make(map[string]bool, len(metas))
	for _, p := range metas {
		m[p] = true
	}
	return m
}

func TestClipsToDeleteOldestFirst(t *testing.T) {
	now := time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "a", Time: now.Add(-3 * time.Hour), Confidence: 0.9, InDB: true},
		{Path: "b", Time: now.Add(-2 * time.Hour), Confidence: 0.5, InDB: true},
		{Path: "c", Time: now.Add(-1 * time.Hour), Confidence: 0.7, InDB: true},
	}
	// Cap to 1 -> the two oldest (a, b) are deleted.
	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupOldest, MaxClips: 1}, now))
	if len(del) != 2 || !del["a"] || !del["b"] {
		t.Fatalf("oldest-first cap=1 should delete a,b; got %v", del)
	}
}

func TestClipsToDeleteLowestConfidenceFirst(t *testing.T) {
	now := time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "a", Time: now.Add(-3 * time.Hour), Confidence: 0.9, InDB: true},
		{Path: "b", Time: now.Add(-2 * time.Hour), Confidence: 0.5, InDB: true},
		{Path: "c", Time: now.Add(-1 * time.Hour), Confidence: 0.7, InDB: true},
	}
	// Cap to 1 -> lowest confidence (b=0.5, c=0.7) deleted, best (a=0.9) kept.
	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupLowestConfidence, MaxClips: 1}, now))
	if len(del) != 2 || !del["b"] || !del["c"] {
		t.Fatalf("lowest-confidence cap=1 should delete b,c; got %v", del)
	}
	if del["a"] {
		t.Fatal("highest-confidence clip a must be kept")
	}
}

func TestClipsToDeleteOrphansFirst(t *testing.T) {
	now := time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "orphan", Time: now.Add(-30 * time.Minute), Confidence: -1, InDB: false},
		{Path: "kept", Time: now.Add(-3 * time.Hour), Confidence: 0.4, InDB: true},
	}
	// Cap to 1 -> the orphan goes first even though it is newer / no confidence.
	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupLowestConfidence, MaxClips: 1}, now))
	if len(del) != 1 || !del["orphan"] {
		t.Fatalf("orphan should be deleted first; got %v", del)
	}
}

func TestClipsToDeleteAgeCap(t *testing.T) {
	now := time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "old", Time: now.Add(-48 * time.Hour), Confidence: 0.9, InDB: true},
		{Path: "fresh", Time: now.Add(-1 * time.Hour), Confidence: 0.2, InDB: true},
	}
	// Age cap of 24h removes "old" regardless of high confidence; count cap off.
	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupLowestConfidence, MaxAge: 24 * time.Hour}, now))
	if len(del) != 1 || !del["old"] {
		t.Fatalf("age cap should delete only the old clip; got %v", del)
	}
}

func TestClipsToDeleteUnderCapKeepsAll(t *testing.T) {
	now := time.Now().UTC()
	clips := []clipMeta{
		{Path: "a", Time: now.Add(-2 * time.Hour), Confidence: 0.3, InDB: true},
		{Path: "b", Time: now.Add(-1 * time.Hour), Confidence: 0.2, InDB: true},
	}
	if del := clipsToDelete(clips, retentionLimits{Strategy: CleanupOldest, MaxClips: 5}, now); len(del) != 0 {
		sort.Strings(del)
		t.Fatalf("under cap should delete nothing; got %v", del)
	}
}

// Reported from the field: an eagle owl (Uhu) and a jay had no recording the
// next morning — hundreds of newer clips of one frequent class had pushed
// them over the count cap. The newest clip of every species goes last.
func TestClipsToDeleteKeepsNewestClipOfEverySpecies(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "uhu", Time: now.Add(-10 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Bubo bubo"}},
		{Path: "jay-old", Time: now.Add(-9 * time.Hour), Confidence: 0.8, InDB: true, Species: []string{"Garrulus glandarius"}},
		{Path: "jay", Time: now.Add(-8 * time.Hour), Confidence: 0.88, InDB: true, Species: []string{"Garrulus glandarius"}},
	}
	for i := 0; i < 10; i++ {
		clips = append(clips, clipMeta{Path: "amsel-" + string(rune('a'+i)), Time: now.Add(-time.Duration(60-i) * time.Minute), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}})
	}

	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupOldest, MaxClips: 5}, now))
	if del["uhu"] || del["jay"] {
		t.Fatalf("the only/newest clip of a rare species was evicted: %v", del)
	}
	if !del["jay-old"] {
		t.Fatal("an older second clip of the jay should go before the newest blackbird clips")
	}
	if len(del) != len(clips)-5 {
		t.Fatalf("cap not enforced: deleted %d of %d", len(del), len(clips))
	}
	if del["amsel-j"] {
		t.Fatal("the newest blackbird clip is protected too")
	}
}

// Free space on the SD card bounds the clips now (no fixed count): clips go
// in priority order until enough is freed, and never the newest clip of a
// species — a card filled by other data must not cost every last recording.
func TestClipsToDeleteFreesSpaceInPriorityOrder(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "orphan", Time: now.Add(-time.Hour), Confidence: -1, Size: 100},
		{Path: "amsel-old", Time: now.Add(-5 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}, Size: 100},
		{Path: "amsel-mid", Time: now.Add(-4 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}, Size: 100},
		{Path: "amsel", Time: now.Add(-3 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}, Size: 100},
		{Path: "uhu", Time: now.Add(-10 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Bubo bubo"}, Size: 100},
	}

	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupOldest, FreeBytes: 150}, now))
	if len(del) != 2 || !del["orphan"] || !del["amsel-old"] {
		t.Fatalf("150 bytes to free should take the orphan and the oldest unprotected clip; got %v", del)
	}

	del = paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupOldest, FreeBytes: 1 << 40}, now))
	if len(del) != 3 || del["amsel"] || del["uhu"] {
		t.Fatalf("free space must never take the newest clip of a species; got %v", del)
	}
}

// Clips removed by the age cap count towards the space to free.
func TestClipsToDeleteAgeEvictionCountsTowardsFreeSpace(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 0, 0, time.UTC)
	clips := []clipMeta{
		{Path: "old", Time: now.Add(-48 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}, Size: 200},
		{Path: "a", Time: now.Add(-2 * time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}, Size: 200},
		{Path: "b", Time: now.Add(-time.Hour), Confidence: 0.9, InDB: true, Species: []string{"Turdus merula"}, Size: 200},
	}
	del := paths(clipsToDelete(clips, retentionLimits{Strategy: CleanupOldest, MaxAge: 24 * time.Hour, FreeBytes: 150}, now))
	if len(del) != 1 || !del["old"] {
		t.Fatalf("the age eviction already frees enough; got %v", del)
	}
}

func TestReserveBytes(t *testing.T) {
	const gib = uint64(1 << 30)
	cases := []struct {
		total   uint64
		percent int
		want    uint64
	}{
		{100 * gib, 10, 10 * gib}, // percentage of a large card
		{4 * gib, 10, gib},        // at least 1 GB
		{gib, 10, gib / 2},        // at most half of a tiny volume
		{100 * gib, 0, gib},       // unset percentage: the floor
	}
	for _, c := range cases {
		if got := reserveBytes(c.total, c.percent); got != c.want {
			t.Errorf("reserveBytes(%d GiB, %d%%) = %d MiB, want %d MiB", c.total/gib, c.percent, got>>20, c.want>>20)
		}
	}
}
