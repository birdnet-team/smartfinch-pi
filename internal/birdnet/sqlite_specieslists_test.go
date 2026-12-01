package birdnet

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// speciesViewStore holds two blackbirds, one great tit and one row from
// before scientific names (F-26 tests).
func speciesViewStore(t *testing.T) (*SQLiteStore, time.Time) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	now := time.Now().UTC().Truncate(time.Second)
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: now.Add(-4 * time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.8, Timestamp: now.Add(-3 * time.Minute)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.85, Timestamp: now.Add(-2 * time.Minute)},
		Detection{CommonName: "Amsel", ScientificName: "", Confidence: 0.7, Timestamp: now.Add(-1 * time.Minute)},
	)
	return openForRead(t, path), now
}

func recentNames(t *testing.T, store *SQLiteStore) (map[string]int, int) {
	t.Helper()
	got, err := store.RecentDetections(10)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	for _, d := range got {
		names[d.ScientificName]++
	}
	return names, len(got)
}

func TestSpeciesViewHidesBlockedSpecies(t *testing.T) {
	store, _ := speciesViewStore(t)
	store.SetSpeciesView(SpeciesFilter{Block: speciesSetOf("Parus major")})

	names, n := recentNames(t, store)
	if n != 3 || names["Parus major"] != 0 {
		t.Fatalf("recent = %v (%d rows), want 3 rows without the great tit", names, n)
	}
	all, err := store.AllSpecies(time.Time{}, time.Time{}, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, sc := range all {
		if sc.ScientificName == "Parus major" {
			t.Fatalf("AllSpecies lists the blocked great tit: %+v", all)
		}
	}
	stored, err := store.StoredSpecies()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sc := range stored {
		found = found || sc.ScientificName == "Parus major"
	}
	if !found {
		t.Fatalf("StoredSpecies must still list the great tit: %+v", stored)
	}
	if _, err := store.SpeciesDetail("Parus major", 0, WeatherFilter{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SpeciesDetail of a blocked species: err = %v, want ErrNotFound", err)
	}
}

func TestSpeciesViewAllowlist(t *testing.T) {
	store, _ := speciesViewStore(t)
	store.SetSpeciesView(SpeciesFilter{AllowOnly: true, Allow: speciesSetOf("Turdus merula")})
	names, n := recentNames(t, store)
	if n != 2 || names["Turdus merula"] != 2 {
		t.Fatalf("recent = %v (%d rows), want the two blackbirds with a scientific name only", names, n)
	}
}

func TestSpeciesViewCleared(t *testing.T) {
	store, _ := speciesViewStore(t)
	store.SetSpeciesView(SpeciesFilter{Block: speciesSetOf("Parus major")})
	store.SetSpeciesView(SpeciesFilter{})
	if _, n := recentNames(t, store); n != 4 {
		t.Fatalf("recent rows = %d, want all 4", n)
	}
}

// Regression: SetHidden used to replace the whole view and so dropped the
// species-list part at the next range pass (every 30 min).
func TestSetHiddenKeepsSpeciesView(t *testing.T) {
	store, now := speciesViewStore(t)
	store.SetSpeciesView(SpeciesFilter{Block: speciesSetOf("Parus major")})
	store.SetHidden([]string{"Turdus merula|1"}, 0)
	if names, _ := recentNames(t, store); names["Parus major"] != 0 {
		t.Fatalf("SetHidden showed the blocked great tit again: %v", names)
	}

	other, _ := speciesViewStore(t)
	other.SetHidden([]string{fmt.Sprintf("Turdus merula|%d", BirdNETWeek(now))}, 0)
	other.SetSpeciesView(SpeciesFilter{Block: speciesSetOf("Parus major")})
	names, n := recentNames(t, other)
	if n != 1 || names[""] != 1 {
		t.Fatalf("recent = %v (%d rows), want only the row without a scientific name", names, n)
	}
}

func TestSpeciesViewInvalidatesCache(t *testing.T) {
	store, now := speciesViewStore(t)
	since := now.Add(-time.Hour)
	before, err := store.Summary(since, time.Time{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	store.SetSpeciesView(SpeciesFilter{Block: speciesSetOf("Parus major")})
	after, err := store.Summary(since, time.Time{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if before.Detections != 4 || after.Detections != 3 {
		t.Fatalf("summary detections before/after = %d/%d, want 4/3", before.Detections, after.Detections)
	}
}
