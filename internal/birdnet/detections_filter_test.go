package birdnet

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// seedFilterStore stores four June days of detections that differ in
// species, confidence and recording; 2026-06-10 is sunny, 2026-06-11 rainy.
func seedFilterStore(t *testing.T) (*SQLiteStore, time.Time) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "filter.db")
	day := time.Date(2026, 6, 9, 0, 0, 0, 0, time.UTC)
	species := [][2]string{{"Amsel", "Turdus merula"}, {"Kohlmeise", "Parus major"}, {"Unbekannt", ""}}
	var dets []Detection
	for i := 0; i < 48; i++ {
		sp := species[i%len(species)]
		d := Detection{
			CommonName: sp[0], ScientificName: sp[1],
			// 0.50 … 0.95, several rows per value, so ties need the tiebreak.
			Confidence: 0.5 + float64(i%10)*0.05,
			Timestamp:  day.Add(time.Duration(i) * 2 * time.Hour),
		}
		if i%4 == 0 {
			d.AudioPath = fmt.Sprintf("/clips/%d.wav", i)
		}
		dets = append(dets, d)
	}
	writeAndFlush(t, path, dets...)
	store := openForRead(t, path)
	for date, cond := range map[string]WeatherCondition{"2026-06-10": WeatherSunny, "2026-06-11": WeatherRain} {
		if _, err := store.SetWeather(WeatherDay{Date: date, Condition: cond}); err != nil {
			t.Fatal(err)
		}
	}
	return store, day
}

// directIDs runs a hand-written query, the reference for DetectionsFiltered.
func directIDs(t *testing.T, store *SQLiteStore, where, order string, args ...any) []int64 {
	t.Helper()
	rows, err := store.db.Query(`SELECT id FROM detections WHERE `+where+` ORDER BY `+order, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

// F-65: every filter and combination returns the rows of a direct database
// query, in its order; total matches and the pages add up to the whole list.
func TestDetectionsFilteredMatchesDirectQuery(t *testing.T) {
	store, day := seedFilterStore(t)
	from, to := day.Add(24*time.Hour), day.Add(72*time.Hour)
	sunny := WeatherFilter{Conditions: []WeatherCondition{WeatherSunny}}
	const sunnyDay = `date(timestamp, 'unixepoch') = '2026-06-10'`
	const newest, oldest, confident = `timestamp DESC, id DESC`, `timestamp ASC, id ASC`, `confidence DESC, timestamp DESC, id DESC`

	cases := []struct {
		name    string
		q       DetectionFilter
		weather WeatherFilter
		where   string
		order   string
		args    []any
		empty   bool
	}{
		{name: "no filter", where: `1`, order: newest},
		{name: "oldest first", q: DetectionFilter{Sort: SortOldest}, where: `1`, order: oldest},
		{name: "most confident first", q: DetectionFilter{Sort: SortConfidence}, where: `1`, order: confident},
		{name: "min confidence", q: DetectionFilter{MinConfidence: 0.75}, where: `confidence >= 0.75`, order: newest},
		{name: "with recording", q: DetectionFilter{HasAudio: true}, where: `audio_path <> ''`, order: newest},
		{name: "species", q: DetectionFilter{Species: "Parus major"}, where: `scientific_name = 'Parus major'`, order: newest},
		{name: "species by common name", q: DetectionFilter{Species: "Unbekannt"}, where: `common_name = 'Unbekannt'`, order: newest},
		{name: "time range", q: DetectionFilter{From: from, To: to}, where: `timestamp >= ? AND timestamp < ?`, order: newest, args: []any{from.Unix(), to.Unix()}},
		{name: "weather", weather: sunny, where: sunnyDay, order: newest},
		{name: "weather + confidence order", q: DetectionFilter{Sort: SortConfidence}, weather: sunny, where: sunnyDay, order: confident},
		{name: "weather + min confidence + recording", q: DetectionFilter{MinConfidence: 0.6, HasAudio: true}, weather: sunny,
			where: sunnyDay + ` AND confidence >= 0.6 AND audio_path <> ''`, order: newest},
		{name: "weather + species + time range", q: DetectionFilter{Species: "Turdus merula", From: from, To: to, Sort: SortOldest}, weather: sunny,
			where: sunnyDay + ` AND scientific_name = 'Turdus merula' AND timestamp >= ? AND timestamp < ?`, order: oldest, args: []any{from.Unix(), to.Unix()}},
		{name: "everything", q: DetectionFilter{Species: "Turdus merula", From: from, To: to.Add(24 * time.Hour), MinConfidence: 0.6, HasAudio: true, Sort: SortConfidence},
			where: `scientific_name = 'Turdus merula' AND timestamp >= ? AND timestamp < ? AND confidence >= 0.6 AND audio_path <> ''`, order: confident,
			args: []any{from.Unix(), to.Add(24 * time.Hour).Unix()}},
		{name: "nothing matches", q: DetectionFilter{Species: "Pica pica"}, where: `0`, order: newest, empty: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := directIDs(t, store, tc.where, tc.order, tc.args...)
			if (len(want) == 0) != tc.empty || (len(want) == 48 && tc.where != `1`) {
				t.Fatalf("test data: the reference query matches %d rows", len(want))
			}
			// Pages of 5 must add up to the reference, without overlap.
			var got []int64
			for offset := 0; ; offset += 5 {
				page, err := store.DetectionsFiltered(tc.q, 5, offset, tc.weather)
				if err != nil {
					t.Fatal(err)
				}
				if page.Total != len(want) {
					t.Fatalf("offset %d: total %d, want %d", offset, page.Total, len(want))
				}
				for _, d := range page.Items {
					got = append(got, d.ID)
				}
				if len(page.Items) < 5 {
					break
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("ids\n got %v\nwant %v", got, want)
			}
		})
	}
}

// Birds hidden by the range filter (F-32) stay out of every filtered list.
func TestDetectionsFilteredRespectsHiddenView(t *testing.T) {
	store, day := seedFilterStore(t)
	store.SetHidden([]string{fmt.Sprintf("Parus major|%d", BirdNETWeek(day))}, 0)
	page, err := store.DetectionsFiltered(DetectionFilter{Sort: SortConfidence, MinConfidence: 0.5}, 200, 0, WeatherFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 32 {
		t.Fatalf("total %d, want 32 (48 without the 16 of the hidden species)", page.Total)
	}
	for _, d := range page.Items {
		if d.ScientificName == "Parus major" {
			t.Fatalf("hidden species listed: %+v", d)
		}
	}
}

// The plan of "most confident first" is recorded in the changelog; this
// fails when a schema change alters it, so the entry gets measured again.
func TestConfidenceOrderQueryPlan(t *testing.T) {
	store, _ := seedFilterStore(t)
	rows, err := store.db.Query(`EXPLAIN QUERY PLAN SELECT ` + detectionColumns + ` FROM detections WHERE 1
		ORDER BY ` + detectionOrder(SortConfidence) + ` LIMIT 20 OFFSET 0`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if got, want := strings.Join(plan, " | "), "SCAN detections | USE TEMP B-TREE FOR ORDER BY"; got != want {
		t.Fatalf("query plan changed:\n got %s\nwant %s", got, want)
	}
}

func TestParseDetectionSort(t *testing.T) {
	for raw, want := range map[string]DetectionSort{"": SortNewest, "newest": SortNewest, "oldest": SortOldest, "confidence": SortConfidence} {
		if got, ok := ParseDetectionSort(raw); !ok || got != want {
			t.Errorf("%q: %q, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{"Newest", "random", "confidence desc"} {
		if _, ok := ParseDetectionSort(raw); ok {
			t.Errorf("%q accepted", raw)
		}
	}
}
