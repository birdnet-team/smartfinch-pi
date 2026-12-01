package birdnet

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// F-66: the species list counts a time range and reports the first and last
// detection in it; the sum of its counts is the number of detections there.
func TestAllSpeciesInRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "range.db")
	day := at(t, "2026-10-10T00:00:00Z")
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(-48 * time.Hour)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(6 * time.Hour)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day.Add(9 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(7 * time.Hour)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.8, Timestamp: day.Add(30 * time.Hour)},
	)
	store := openForRead(t, path)

	all, err := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{})
	if err != nil || len(all) != 2 || all[0].Count != 3 || !all[0].FirstSeen.Equal(day.Add(-48*time.Hour)) {
		t.Fatalf("all time = %+v err=%v", all, err)
	}

	inDay, err := store.AllSpecies(day, day.Add(24*time.Hour), WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(inDay) != 2 {
		t.Fatalf("day = %+v, want two species", inDay)
	}
	amsel := inDay[0]
	if amsel.ScientificName != "Turdus merula" || amsel.Count != 2 ||
		!amsel.FirstSeen.Equal(day.Add(6*time.Hour)) || !amsel.LastSeen.Equal(day.Add(9*time.Hour)) {
		t.Fatalf("blackbird in the day = %+v", amsel)
	}
	page, _ := store.DetectionsFiltered(DetectionFilter{From: day, To: day.Add(24 * time.Hour)}, 1, 0, WeatherFilter{})
	if sum := inDay[0].Count + inDay[1].Count; sum != page.Total {
		t.Fatalf("species counts add up to %d, detections in the range %d", sum, page.Total)
	}
}

// F-66: the species page counts what "All detections" filtered by the
// species shows, its days by the viewer's local day, and picks the most
// confident detections with a recording.
func TestSpeciesDetail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "detail.db")
	day := at(t, "2026-10-10T00:00:00Z")
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.70, Timestamp: day.Add(-26 * time.Hour), AudioPath: "/a/1.wav"},
		// 23:30 UTC: the same local day as the next one in UTC+1, another in UTC.
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.95, Timestamp: day.Add(-30 * time.Minute), AudioPath: "/a/2.wav"},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.99, Timestamp: day.Add(time.Hour)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.80, Timestamp: day.Add(2 * time.Hour), AudioPath: "/a/3.wav"},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.75, Timestamp: day.Add(3 * time.Hour), AudioPath: "/a/4.wav"},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.9, Timestamp: day},
		Detection{CommonName: "Grünfink", Confidence: 0.9, Timestamp: day},
	)
	store := openForRead(t, path)

	d, err := store.SpeciesDetail("Turdus merula", 0, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if d.CommonName != "Amsel" || d.Total != 5 || d.Days != 3 {
		t.Fatalf("detail = %+v, want Amsel, 5 detections on 3 UTC days", d)
	}
	if !d.FirstSeen.Equal(day.Add(-26*time.Hour)) || !d.LastSeen.Equal(day.Add(3*time.Hour)) {
		t.Fatalf("first %v last %v", d.FirstSeen, d.LastSeen)
	}
	if len(d.Best) != 3 || d.Best[0].Confidence != 0.95 || d.Best[1].Confidence != 0.80 || d.Best[2].Confidence != 0.75 {
		t.Fatalf("best = %+v, want the three most confident with audio", d.Best)
	}
	page, _ := store.DetectionsFiltered(DetectionFilter{Species: "Turdus merula"}, 1, 0, WeatherFilter{})
	if page.Total != d.Total {
		t.Fatalf("detail total %d, filtered list %d", d.Total, page.Total)
	}

	if d, _ := store.SpeciesDetail("Turdus merula", 3600, WeatherFilter{}); d.Days != 2 {
		t.Fatalf("days in UTC+1 = %d, want 2", d.Days)
	}

	// A species without a scientific name is found by its common name.
	if d, err := store.SpeciesDetail("Grünfink", 0, WeatherFilter{}); err != nil || d.Total != 1 || d.ScientificName != "" {
		t.Fatalf("common-name key: %+v err=%v", d, err)
	}
	if _, err := store.SpeciesDetail("Corvus corax", 0, WeatherFilter{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown species: err=%v, want ErrNotFound", err)
	}
}

// Hidden detections (F-32) do not count; a species with only hidden ones
// has no page.
func TestSpeciesDetailSkipsHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hidden-detail.db")
	may := at(t, "2026-05-10T12:00:00Z")     // week 18
	october := at(t, "2026-10-10T12:00:00Z") // week 38
	writeAndFlush(t, path,
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: may},
		Detection{CommonName: "Kuckuck", ScientificName: "Cuculus canorus", Confidence: 0.9, Timestamp: october},
		Detection{CommonName: "Bronzeflügeltaube", ScientificName: "Phaps chalcoptera", Confidence: 0.9, Timestamp: october},
	)
	store := openForRead(t, path)
	if d, _ := store.SpeciesDetail("Cuculus canorus", 0, WeatherFilter{}); d.Total != 2 {
		t.Fatalf("before hiding: %d, want 2", d.Total) // fills the cache, which SetHidden must drop
	}
	store.SetHidden([]string{"Cuculus canorus|38", "Phaps chalcoptera|38"}, 0)

	d, err := store.SpeciesDetail("Cuculus canorus", 0, WeatherFilter{})
	if err != nil || d.Total != 1 || d.Days != 1 || !d.LastSeen.Equal(may) {
		t.Fatalf("cuckoo after hiding: %+v err=%v", d, err)
	}
	if _, err := store.SpeciesDetail("Phaps chalcoptera", 0, WeatherFilter{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hidden-only species: err=%v, want ErrNotFound", err)
	}
}
