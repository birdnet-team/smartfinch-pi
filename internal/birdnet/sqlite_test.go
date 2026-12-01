package birdnet

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// writeAndFlush writes detections through a fresh store at path and closes it,
// which flushes the buffered batch to disk. It returns the path for reopening.
func writeAndFlush(t *testing.T, path string, dets ...Detection) {
	t.Helper()
	store, err := NewSQLiteStore(nil, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	for _, d := range dets {
		if err := store.Write(d); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	if err := store.Close(); err != nil { // Close drains + flushes the batch.
		t.Fatalf("close: %v", err)
	}
}

func openForRead(t *testing.T, path string) *SQLiteStore {
	t.Helper()
	store, err := NewSQLiteStore(nil, path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestSQLiteStoreWriteAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	now := time.Now().UTC()

	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.91, Timestamp: now.Add(-2 * time.Minute), SourceID: "hw:1,0"},
		Detection{CommonName: "Sperling", ScientificName: "Passer domesticus", Confidence: 0.85, Timestamp: now.Add(-1 * time.Minute), SourceID: "hw:1,0"},
	)

	got, err := openForRead(t, path).RecentDetections(10)
	if err != nil {
		t.Fatalf("recent: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 detections, got %d", len(got))
	}
	if got[0].CommonName != "Sperling" { // newest first
		t.Fatalf("expected newest detection first, got %q", got[0].CommonName)
	}
	if got[0].ScientificName != "Passer domesticus" {
		t.Fatalf("scientific name round-trip mismatch: %q", got[0].ScientificName)
	}
	if got[0].Timestamp.Unix() != now.Add(-1*time.Minute).Unix() {
		t.Fatalf("timestamp round-trip mismatch: %v", got[0].Timestamp)
	}
}

func TestSQLiteStoreTopSpecies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	now := time.Now().UTC()

	// Amsel x3 and Sperling x1 inside the 24h window, plus one stale Amsel outside it.
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: now.Add(-10 * time.Minute)},
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: now.Add(-9 * time.Minute)},
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: now.Add(-8 * time.Minute)},
		Detection{CommonName: "Sperling", Confidence: 0.8, Timestamp: now.Add(-7 * time.Minute)},
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: now.Add(-48 * time.Hour)},
	)

	top, err := openForRead(t, path).TopSpecies(now.Add(-24*time.Hour), 10)
	if err != nil {
		t.Fatalf("top species: %v", err)
	}
	if len(top) != 2 {
		t.Fatalf("expected 2 species in window, got %d", len(top))
	}
	if top[0].CommonName != "Amsel" || top[0].Count != 3 {
		t.Fatalf("expected Amsel x3 first, got %q x%d", top[0].CommonName, top[0].Count)
	}
	if top[1].CommonName != "Sperling" || top[1].Count != 1 {
		t.Fatalf("expected Sperling x1 second, got %q x%d", top[1].CommonName, top[1].Count)
	}
}

func TestSQLitePaginationAndStats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.db")
	now := time.Now().UTC()

	var dets []Detection
	for i := 0; i < 25; i++ {
		dets = append(dets, Detection{
			CommonName:     "Amsel",
			ScientificName: "Turdus merula",
			Confidence:     0.9,
			Timestamp:      now.Add(time.Duration(-i) * time.Minute),
		})
	}
	dets = append(dets, Detection{CommonName: "Sperling", ScientificName: "Passer domesticus", Confidence: 0.8, Timestamp: now})
	writeAndFlush(t, path, dets...)
	store := openForRead(t, path)

	page, err := store.DetectionsPage(10, 0, WeatherFilter{})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if page.Total != 26 {
		t.Fatalf("expected total 26, got %d", page.Total)
	}
	if len(page.Items) != 10 {
		t.Fatalf("expected 10 items, got %d", len(page.Items))
	}
	if page.Items[0].ID == 0 {
		t.Fatal("expected non-zero IDs on read")
	}

	bySpecies, err := store.DetectionsBySpecies("Turdus merula", 50, 0, WeatherFilter{})
	if err != nil {
		t.Fatalf("by species: %v", err)
	}
	if bySpecies.Total != 25 {
		t.Fatalf("expected 25 Amsel detections, got %d", bySpecies.Total)
	}

	species, err := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{})
	if err != nil {
		t.Fatalf("all species: %v", err)
	}
	if len(species) != 2 || species[0].CommonName != "Amsel" || species[0].Count != 25 {
		t.Fatalf("unexpected species aggregation: %+v", species)
	}

	stats, err := store.Statistics("daily", 0, time.Monday, WeatherFilter{})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if len(stats) == 0 {
		t.Fatal("expected at least one daily bucket")
	}
}

func TestSQLiteDeleteAndClearAudio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "del.db")
	now := time.Now().UTC()
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: now, AudioPath: "/clips/a.wav"},
	)
	store := openForRead(t, path)

	page, _ := store.DetectionsPage(10, 0, WeatherFilter{})
	id := page.Items[0].ID
	if !page.Items[0].HasAudio {
		t.Fatal("expected HasAudio true")
	}

	if path, err := store.ClearAudio(id); err != nil || path != "/clips/a.wav" {
		t.Fatalf("clear audio: path=%q err=%v", path, err)
	}
	det, _ := store.GetByID(id)
	if det.HasAudio {
		t.Fatal("expected HasAudio false after clear")
	}

	if _, err := store.Delete(id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.GetByID(id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

// Regression: species detected in the same analysis window share one clip
// file. Deleting one detection (or only its audio) used to hand the shared
// path to the caller, which removed the file and left the other detection
// with hasAudio=true but a 404 on playback.
func TestSQLiteDeleteKeepsAudioSharedWithOtherDetections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.db")
	now := time.Now().UTC()
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: now, AudioPath: "/clips/shared.wav"},
		Detection{CommonName: "Kohlmeise", Confidence: 0.8, Timestamp: now, AudioPath: "/clips/shared.wav"},
		Detection{CommonName: "Blaumeise", Confidence: 0.85, Timestamp: now, AudioPath: "/clips/shared.wav"},
	)
	store := openForRead(t, path)
	page, err := store.DetectionsPage(10, 0, WeatherFilter{})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("seed: items=%d err=%v", len(page.Items), err)
	}
	a, b, c := page.Items[0].ID, page.Items[1].ID, page.Items[2].ID

	if got, err := store.ClearAudio(a); err != nil || got != "" {
		t.Fatalf("clear audio of a shared clip: path=%q err=%v, want empty (file still referenced)", got, err)
	}
	if got, err := store.Delete(b); err != nil || got != "" {
		t.Fatalf("delete with shared clip: path=%q err=%v, want empty (file still referenced)", got, err)
	}
	if det, err := store.GetByID(c); err != nil || !det.HasAudio {
		t.Fatalf("remaining detection lost its audio: %+v err=%v", det, err)
	}
	// The last reference releases the file.
	if got, err := store.Delete(c); err != nil || got != "/clips/shared.wav" {
		t.Fatalf("delete last reference: path=%q err=%v, want the clip path", got, err)
	}
	if _, err := store.Delete(c); err != ErrNotFound {
		t.Fatalf("delete missing row: err=%v, want ErrNotFound", err)
	}
}

// Regression: daily buckets were cut at UTC midnight, so in Germany (UTC+2 in
// summer) a bird heard at 01:30 local time counted for the previous day.
func TestStatisticsBucketsUseViewerLocalDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tz.db")
	// 2026-06-10 23:30 UTC = 2026-06-11 01:30 CEST.
	ts := time.Date(2026, 6, 10, 23, 30, 0, 0, time.UTC)
	writeAndFlush(t, path, Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: ts})
	store := openForRead(t, path)

	utc, err := store.Statistics("daily", 0, time.Monday, WeatherFilter{})
	if err != nil || len(utc) != 1 || utc[0].Label != "2026-06-10" {
		t.Fatalf("UTC bucket: %+v err=%v", utc, err)
	}
	local, err := store.Statistics("daily", 2*3600, time.Monday, WeatherFilter{})
	if err != nil || len(local) != 1 || local[0].Label != "2026-06-11" {
		t.Fatalf("CEST bucket: %+v err=%v, want label 2026-06-11", local, err)
	}
	// Absurd offsets fall back to UTC instead of shifting by days.
	if odd, _ := store.Statistics("daily", 99*3600, time.Monday, WeatherFilter{}); len(odd) != 1 || odd[0].Label != "2026-06-10" {
		t.Fatalf("out-of-range offset not ignored: %+v", odd)
	}
}

func TestSpeciesActivityRangeCountsLocalHours(t *testing.T) {
	path := filepath.Join(t.TempDir(), "activity.db")
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	writeAndFlush(t, path,
		// 03:10 and 03:40 UTC = 05 h CEST; 19:00 UTC = 21 h CEST.
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(3*time.Hour + 10*time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(3*time.Hour + 40*time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(19 * time.Hour)},
		// 22:30 UTC = 00 h CEST on the next day.
		Detection{CommonName: "Waldkauz", ScientificName: "Strix aluco", Confidence: 0.8, Timestamp: day.Add(22*time.Hour + 30*time.Minute)},
		// Outside the range.
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(-time.Hour)},
	)
	store := openForRead(t, path)

	got, err := store.SpeciesActivityRange(day, day.Add(24*time.Hour), 2*3600, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ScientificName != "Turdus merula" || got[0].Count != 3 {
		t.Fatalf("species order/counts: %+v", got)
	}
	if got[0].Hours[5] != 2 || got[0].Hours[21] != 1 {
		t.Fatalf("Amsel hours: %v", got[0].Hours)
	}
	if got[1].Hours[0] != 1 || got[1].Count != 1 {
		t.Fatalf("Waldkauz hours: %v", got[1].Hours)
	}
}

// First is the species' earliest detection in the range (F-76): the minimum
// over all its hours, not the first row; hidden detections and those before
// the range do not count.
func TestSpeciesActivityRangeFirstDetection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "first.db")
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	writeAndFlush(t, path,
		// Written out of order: the later hour comes first.
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(6*time.Hour + 5*time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(3*time.Hour + 42*time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(3*time.Hour + 50*time.Minute)},
		// Before the range: must not become the first one.
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(time.Hour)},
		Detection{CommonName: "Rotkehlchen", ScientificName: "Erithacus rubecula", Confidence: 0.8, Timestamp: day.Add(3*time.Hour + 10*time.Minute)},
		Detection{CommonName: "Rotkehlchen", ScientificName: "Erithacus rubecula", Confidence: 0.8, Timestamp: day.Add(4 * time.Hour)},
	)
	store := openForRead(t, path)
	from, to := day.Add(2*time.Hour), day.Add(8*time.Hour)

	first := func() map[string]time.Time {
		t.Helper()
		got, err := store.SpeciesActivityRange(from, to, 2*3600, WeatherFilter{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]time.Time{}
		for _, sp := range got {
			out[sp.ScientificName] = sp.First
		}
		return out
	}
	got := first()
	if want := day.Add(3*time.Hour + 42*time.Minute); !got["Turdus merula"].Equal(want) {
		t.Fatalf("Amsel first = %v, want %v", got["Turdus merula"], want)
	}
	if want := day.Add(3*time.Hour + 10*time.Minute); !got["Erithacus rubecula"].Equal(want) {
		t.Fatalf("Rotkehlchen first = %v, want %v", got["Erithacus rubecula"], want)
	}

	// A deleted detection is not the first one any more (the cache follows).
	page, err := store.DetectionsInRange("Erithacus rubecula", from, to, 10, 0, WeatherFilter{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("Rotkehlchen detections: %+v err=%v", page, err)
	}
	earliest := page.Items[0]
	for _, det := range page.Items {
		if det.Timestamp.Before(earliest.Timestamp) {
			earliest = det
		}
	}
	if _, err := store.Delete(earliest.ID); err != nil {
		t.Fatal(err)
	}
	if want := day.Add(4 * time.Hour); !first()["Erithacus rubecula"].Equal(want) {
		t.Fatalf("Rotkehlchen first after delete = %v, want %v", first()["Erithacus rubecula"], want)
	}

	// Hidden detections (F-56) do not count: 10 June is BirdNET week 22.
	store.SetHidden([]string{"Erithacus rubecula|22"}, 2*3600)
	if got := first(); len(got) != 1 || got["Turdus merula"].IsZero() {
		t.Fatalf("with Rotkehlchen hidden: %v", got)
	}
}

func TestDetectionsInRangeFiltersSpeciesAndTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "range.db")
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(5*time.Hour + 10*time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(5*time.Hour + 59*time.Minute)},
		// The end is exclusive.
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(6 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(5*time.Hour + 30*time.Minute)},
		// No scientific name: matched by common name.
		Detection{CommonName: "Unbekannt", Confidence: 0.8, Timestamp: day.Add(5*time.Hour + 20*time.Minute)},
	)
	store := openForRead(t, path)
	from, to := day.Add(5*time.Hour), day.Add(6*time.Hour)

	amsel, err := store.DetectionsInRange("Turdus merula", from, to, 10, 0, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if amsel.Total != 2 || len(amsel.Items) != 2 || !amsel.Items[0].Timestamp.After(amsel.Items[1].Timestamp) {
		t.Fatalf("Amsel 05–06 h: %+v", amsel)
	}
	if all, _ := store.DetectionsInRange("", from, to, 10, 0, WeatherFilter{}); all.Total != 4 {
		t.Fatalf("all species 05–06 h: total %d, want 4", all.Total)
	}
	if unknown, _ := store.DetectionsInRange("Unbekannt", from, to, 10, 0, WeatherFilter{}); unknown.Total != 1 {
		t.Fatalf("common-name key: total %d, want 1", unknown.Total)
	}
}

func TestSummaryCountsSinceAndReportsLatest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "summary.db")
	now := time.Now().UTC()
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-3 * time.Hour)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-2 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: now.Add(-1 * time.Hour)},
		Detection{CommonName: "Zaunkönig", ScientificName: "Troglodytes troglodytes", Confidence: 0.8, Timestamp: now.Add(-48 * time.Hour)},
	)
	store := openForRead(t, path)

	sum, err := store.Summary(now.Add(-6*time.Hour), time.Time{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Detections != 3 || sum.Species != 2 {
		t.Fatalf("counts: %+v", sum)
	}
	if len(sum.Top) != 2 || sum.Top[0].CommonName != "Amsel" || sum.Top[0].Count != 2 {
		t.Fatalf("top species: %+v", sum.Top)
	}
	if sum.Latest == nil || sum.Latest.CommonName != "Kohlmeise" {
		t.Fatalf("latest: %+v", sum.Latest)
	}

	quiet, err := store.Summary(now.Add(time.Hour), time.Time{}, 3)
	if err != nil || quiet.Detections != 0 || len(quiet.Top) != 0 || quiet.Latest == nil {
		t.Fatalf("quiet day must report zero counts but still the latest bird: %+v err=%v", quiet, err)
	}
}

// until ends the range for the counts and the top species (the end is
// exclusive); Latest stays the newest detection overall. Both ranges are
// cached under their own key.
func TestSummaryUntilLimitsCountsAndTopSpecies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "summary-until.db")
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(5 * time.Hour)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(6 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(7 * time.Hour)},
		// Exactly at until: outside.
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(8 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(9 * time.Hour)},
		Detection{CommonName: "Zaunkönig", ScientificName: "Troglodytes troglodytes", Confidence: 0.8, Timestamp: day.Add(20 * time.Hour)},
		// Before since.
		Detection{CommonName: "Uhu", ScientificName: "Bubo bubo", Confidence: 0.8, Timestamp: day.Add(-time.Hour)},
	)
	store := openForRead(t, path)

	// Twice: the second call is served from the cache.
	for i := 0; i < 2; i++ {
		part, err := store.Summary(day, day.Add(8*time.Hour), 3)
		if err != nil {
			t.Fatal(err)
		}
		if part.Detections != 3 || part.Species != 2 {
			t.Fatalf("until 08:00: %d detections of %d species, want 3 of 2", part.Detections, part.Species)
		}
		if len(part.Top) != 2 || part.Top[0].CommonName != "Amsel" || part.Top[0].Count != 2 || part.Top[1].Count != 1 {
			t.Fatalf("until 08:00: top species %+v, want Amsel x2, Kohlmeise x1", part.Top)
		}
		if part.Latest == nil || part.Latest.CommonName != "Zaunkönig" {
			t.Fatalf("until 08:00: latest %+v, want the newest detection overall", part.Latest)
		}

		whole, err := store.Summary(day, time.Time{}, 3)
		if err != nil {
			t.Fatal(err)
		}
		if whole.Detections != 6 || whole.Species != 3 {
			t.Fatalf("open end: %d detections of %d species, want 6 of 3", whole.Detections, whole.Species)
		}
		if len(whole.Top) != 3 || whole.Top[0].CommonName != "Kohlmeise" || whole.Top[0].Count != 3 {
			t.Fatalf("open end: top species %+v, want Kohlmeise x3 first", whole.Top)
		}
	}

	other, err := store.Summary(day, day.Add(6*time.Hour), 3)
	if err != nil || other.Detections != 1 {
		t.Fatalf("until 06:00: %+v err=%v, want 1 detection (own cache entry)", other, err)
	}
}

// The janitor's eviction is recorded so the UI can explain the missing
// recording; AudioClips reports the species per clip for the protection.
func TestClearAudioByPathMarksEvictedAndAudioClipsListSpecies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evict.db")
	now := time.Now().UTC()
	writeAndFlush(t, path,
		Detection{CommonName: "Uhu", ScientificName: "Bubo bubo", Confidence: 0.9, Timestamp: now, AudioPath: "/clips/w1.wav"},
		Detection{CommonName: "Waldkauz", ScientificName: "Strix aluco", Confidence: 0.8, Timestamp: now, AudioPath: "/clips/w1.wav"},
	)
	store := openForRead(t, path)

	clips, err := store.AudioClips()
	if err != nil || len(clips) != 1 || len(clips[0].Species) != 2 {
		t.Fatalf("audio clips: %+v err=%v", clips, err)
	}
	if err := store.ClearAudioByPath("/clips/w1.wav"); err != nil {
		t.Fatal(err)
	}
	page, _ := store.DetectionsPage(10, 0, WeatherFilter{})
	for _, d := range page.Items {
		if d.HasAudio || !d.AudioEvicted {
			t.Fatalf("after eviction: hasAudio=%v audioEvicted=%v", d.HasAudio, d.AudioEvicted)
		}
		if d.Group != GroupBird {
			t.Fatalf("group not derived: %q", d.Group)
		}
	}
}

// A detection is shown live in the UI the moment it is written, so it must be
// committed right away — not on a later timer or only on Close — or a crash
// or power loss right after loses it. A second connection stands in for the
// app after a restart.
func TestSQLiteStoreCommitsWithoutClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	store, err := NewSQLiteStore(nil, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.Write(Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: time.Now().UTC()}); err != nil {
		t.Fatalf("write: %v", err)
	}

	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open second connection: %v", err)
	}
	defer other.Close()

	deadline := time.Now().Add(2 * time.Second)
	for {
		var n int
		if err := other.QueryRow(`SELECT COUNT(*) FROM detections`).Scan(&n); err == nil && n == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("detection not committed within 2s of Write")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// F-49: weekly buckets start on Monday (German, ISO weeks) or Sunday (US)
// and carry the date of their first day. Up to 2026-10 they were labelled
// "%Y-W%W", which the UI showed as the calendar week although it is one
// lower than the ISO week in years like 2026.
func TestStatisticsWeeklyBucketsFollowWeekStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weeks.db")
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)}, // Saturday
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)}, // Sunday
		Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)}, // Monday
	)
	store := openForRead(t, path)

	labels := func(weekStart time.Weekday, offset int) map[string]int {
		t.Helper()
		buckets, err := store.Statistics("weekly", offset, weekStart, WeatherFilter{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, b := range buckets {
			out[b.Label] = b.Count
		}
		return out
	}
	if got := labels(time.Monday, 0); len(got) != 2 || got["2026-10-12"] != 2 || got["2026-10-19"] != 1 {
		t.Errorf("Monday weeks: %v", got)
	}
	// Same store, other week start: the cache must not answer with Mondays.
	if got := labels(time.Sunday, 0); len(got) != 2 || got["2026-10-11"] != 1 || got["2026-10-18"] != 2 {
		t.Errorf("Sunday weeks: %v", got)
	}
	// Unsupported week starts count as Monday.
	if got := labels(time.Wednesday, 0); got["2026-10-19"] != 1 {
		t.Errorf("Wednesday not treated as Monday: %v", got)
	}
}

func TestStatisticsWeeklyBucketsUseViewerLocalDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weeks-tz.db")
	// Sunday 23:30 UTC = Monday 01:30 CEST.
	writeAndFlush(t, path, Detection{CommonName: "Amsel", Confidence: 0.9, Timestamp: time.Date(2026, 10, 18, 23, 30, 0, 0, time.UTC)})
	store := openForRead(t, path)
	buckets, err := store.Statistics("weekly", 2*3600, time.Monday, WeatherFilter{})
	if err != nil || len(buckets) != 1 || buckets[0].Label != "2026-10-19" {
		t.Fatalf("CEST week: %+v err=%v, want 2026-10-19", buckets, err)
	}
}

// One species stored under two names (German and English labels) counts
// once in the statistics and the summary, like the merged species list.
func TestSpeciesCountsIgnoreStoredNameVariants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "variants.db")
	now := time.Now().UTC()
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-2 * time.Minute)},
		Detection{CommonName: "Eurasian Blackbird", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-time.Minute)},
	)
	store := openForRead(t, path)
	stats, err := store.Statistics("yearly", 0, time.Monday, WeatherFilter{})
	if err != nil || len(stats) != 1 || stats[0].Species != 1 {
		t.Fatalf("statistics species: %+v err=%v", stats, err)
	}
	sum, err := store.Summary(now.Add(-time.Hour), time.Time{}, 3)
	if err != nil || sum.Species != 1 {
		t.Fatalf("summary species: %+v err=%v", sum, err)
	}
}

// F-84: the tester report counts all, the last 24 h and 7 days, and lists
// the species of the last 7 days with mean and best confidence.
func TestDetectionReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.db")
	now := time.Now().UTC()
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-3 * time.Hour)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.7, Timestamp: now.Add(-50 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: now.Add(-1 * time.Hour)},
		Detection{CommonName: "Uhu", ScientificName: "Bubo bubo", Confidence: 0.6, Timestamp: now.Add(-10 * 24 * time.Hour)},
	)
	store := openForRead(t, path)

	rep, err := store.DetectionReport(now, 10)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Total != 4 || rep.Last24h != 2 || rep.Last7d != 3 || rep.Species7d != 2 {
		t.Fatalf("counts: %+v", rep)
	}
	if len(rep.Top7d) != 2 || rep.Top7d[0].CommonName != "Amsel" || rep.Top7d[0].Count != 2 {
		t.Fatalf("top: %+v", rep.Top7d)
	}
	if a := rep.Top7d[0]; a.MaxConfidence != 0.9 || a.MeanConfidence < 0.79 || a.MeanConfidence > 0.81 {
		t.Fatalf("confidence: %+v", a)
	}
	if rep.First == nil || rep.Latest == nil || !rep.First.Before(*rep.Latest) {
		t.Fatalf("first/latest: %v %v", rep.First, rep.Latest)
	}
	if rep.DatabaseBytes <= 0 {
		t.Fatalf("database size: %d", rep.DatabaseBytes)
	}

	empty, err := openForRead(t, filepath.Join(t.TempDir(), "empty.db")).DetectionReport(now, 10)
	if err != nil || empty.Total != 0 || empty.First != nil || len(empty.Top7d) != 0 {
		t.Fatalf("empty: %+v err=%v", empty, err)
	}
}
