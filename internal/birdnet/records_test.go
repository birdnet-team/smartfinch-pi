package birdnet

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func blackbird(ts time.Time) Detection {
	return Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: ts}
}

func recordsStore(t *testing.T, dets ...Detection) *SQLiteStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "records.db")
	writeAndFlush(t, path, dets...)
	return openForRead(t, path)
}

// An empty database reports nothing: the page shows an empty state, not zeros.
func TestRecordsEmptyDatabase(t *testing.T) {
	got, err := recordsStore(t).Records(0)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Records{}) {
		t.Fatalf("records of an empty database = %+v, want the zero value", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"speciesTotal":0,"daysActive":0,"busiestDay":null,"richestDay":null,"currentStreak":0,"longestStreak":0,"busiestHour":null}`
	if string(raw) != want {
		t.Fatalf("JSON = %s\nwant   %s", raw, want)
	}
}

func TestRecordsStreakAcrossMidnight(t *testing.T) {
	store := recordsStore(t,
		blackbird(at(t, "2026-06-10T23:50:00Z")),
		blackbird(at(t, "2026-06-11T00:10:00Z")),
	)
	got, err := store.recordsAt(0, at(t, "2026-06-11T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got.DaysActive != 2 || got.CurrentStreak != 2 || got.LongestStreak != 2 {
		t.Fatalf("days %d, current %d, longest %d, want 2/2/2", got.DaysActive, got.CurrentStreak, got.LongestStreak)
	}
}

// A day without a detection ends a streak. Today may still be empty: the
// current streak then ends yesterday. Two empty days end it.
func TestRecordsStreakGapAndEmptyToday(t *testing.T) {
	store := recordsStore(t,
		blackbird(at(t, "2026-06-01T08:00:00Z")),
		blackbird(at(t, "2026-06-02T08:00:00Z")),
		blackbird(at(t, "2026-06-03T08:00:00Z")),
		// 2026-06-04: nothing
		blackbird(at(t, "2026-06-05T08:00:00Z")),
		blackbird(at(t, "2026-06-06T08:00:00Z")),
	)
	for _, tc := range []struct {
		now     string
		current int
	}{
		{"2026-06-06T20:00:00Z", 2}, // detection today
		{"2026-06-07T10:00:00Z", 2}, // nothing yet today
		{"2026-06-08T00:30:00Z", 0}, // nothing yesterday either
	} {
		got, err := store.recordsAt(0, at(t, tc.now))
		if err != nil {
			t.Fatal(err)
		}
		if got.CurrentStreak != tc.current || got.LongestStreak != 3 || got.DaysActive != 5 {
			t.Errorf("now %s: current %d, longest %d, days %d, want %d/3/5", tc.now, got.CurrentStreak, got.LongestStreak, got.DaysActive, tc.current)
		}
		// All days are equal: the earliest keeps the record.
		if got.BusiestDay == nil || *got.BusiestDay != (RecordDay{Date: "2026-06-01", Count: 1}) {
			t.Errorf("now %s: busiest day %+v, want 2026-06-01 with 1", tc.now, got.BusiestDay)
		}
	}
}

// The UTC offset moves detections to the viewer's local day and hour.
func TestRecordsOffsetShiftsDayAndHour(t *testing.T) {
	store := recordsStore(t,
		blackbird(at(t, "2026-06-10T23:30:00Z")), // 2026-06-11 01:30 CEST
		blackbird(at(t, "2026-06-11T06:10:00Z")),
		blackbird(at(t, "2026-06-11T06:40:00Z")),
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: at(t, "2026-06-11T10:00:00Z")},
		// Older than 30 days: counts for the days, not for the busiest hour.
		blackbird(at(t, "2026-04-01T15:00:00Z")),
		blackbird(at(t, "2026-04-01T15:10:00Z")),
		blackbird(at(t, "2026-04-01T15:20:00Z")),
	)
	now := at(t, "2026-06-11T12:00:00Z")

	utc, err := store.recordsAt(0, now)
	if err != nil {
		t.Fatal(err)
	}
	if utc.DaysActive != 3 || utc.CurrentStreak != 2 || utc.SpeciesTotal != 2 {
		t.Fatalf("UTC: %+v, want 3 days, a streak of 2, 2 species", utc)
	}
	if utc.BusiestHour == nil || *utc.BusiestHour != (RecordHour{Hour: 6, Count: 2}) {
		t.Fatalf("UTC busiest hour %+v, want 6 with 2", utc.BusiestHour)
	}
	if utc.RichestDay == nil || *utc.RichestDay != (RecordSpeciesDay{Date: "2026-06-11", Species: 2}) {
		t.Fatalf("UTC richest day %+v, want 2026-06-11 with 2", utc.RichestDay)
	}

	cest, err := store.recordsAt(2*3600, now)
	if err != nil {
		t.Fatal(err)
	}
	if cest.DaysActive != 2 || cest.CurrentStreak != 1 {
		t.Fatalf("CEST: %d days, streak %d, want 2 and 1", cest.DaysActive, cest.CurrentStreak)
	}
	if cest.BusiestDay == nil || *cest.BusiestDay != (RecordDay{Date: "2026-06-11", Count: 4}) {
		t.Fatalf("CEST busiest day %+v, want 2026-06-11 with 4", cest.BusiestDay)
	}
	if cest.BusiestHour == nil || *cest.BusiestHour != (RecordHour{Hour: 8, Count: 2}) {
		t.Fatalf("CEST busiest hour %+v, want 8 with 2", cest.BusiestHour)
	}
}

// Hidden detections (F-32, F-56) do not count; the cached answer follows the
// hidden set.
func TestRecordsIgnoreHiddenSpecies(t *testing.T) {
	cuckoo := func(ts string) Detection {
		return Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: at(t, ts)}
	}
	store := recordsStore(t,
		blackbird(at(t, "2026-10-09T12:00:00Z")),
		cuckoo("2026-10-10T12:00:00Z"), // week 38
		cuckoo("2026-10-10T12:01:00Z"),
		cuckoo("2026-10-10T12:02:00Z"),
		blackbird(at(t, "2026-10-11T12:00:00Z")),
	)
	before, err := store.Records(0)
	if err != nil {
		t.Fatal(err)
	}
	if before.SpeciesTotal != 2 || before.DaysActive != 3 || before.LongestStreak != 3 ||
		before.BusiestDay == nil || *before.BusiestDay != (RecordDay{Date: "2026-10-10", Count: 3}) {
		t.Fatalf("before hiding: %+v (busiest %+v)", before, before.BusiestDay)
	}

	store.SetHidden([]string{"Cuculus canorus|38"}, 0)

	after, err := store.Records(0)
	if err != nil {
		t.Fatal(err)
	}
	if after.SpeciesTotal != 1 || after.DaysActive != 2 || after.LongestStreak != 1 {
		t.Fatalf("after hiding: %+v, want 1 species, 2 days, longest streak 1", after)
	}
	if after.BusiestDay == nil || *after.BusiestDay != (RecordDay{Date: "2026-10-09", Count: 1}) {
		t.Fatalf("after hiding: busiest day %+v, want 2026-10-09 with 1", after.BusiestDay)
	}
}
