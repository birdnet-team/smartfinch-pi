package birdnet

import (
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"
)

func ptr(v float64) *float64 { return &v }

// F-47: one entry per day, last write wins, temperatures validated.
func TestWeatherDaysLastWriteWins(t *testing.T) {
	store := openForRead(t, filepath.Join(t.TempDir(), "test.db"))

	if _, err := store.SetWeather(WeatherDay{Date: "2026-06-10", Condition: WeatherRain, TemperatureC: ptr(12)}); err != nil {
		t.Fatal(err)
	}
	got, err := store.SetWeather(WeatherDay{Date: "2026-06-10", Condition: WeatherSunny, TemperatureC: ptr(21.256)})
	if err != nil {
		t.Fatal(err)
	}
	if *got.TemperatureC != 21.26 || got.UpdatedAt.IsZero() {
		t.Fatalf("stored entry: %+v", got)
	}
	if _, err := store.SetWeather(WeatherDay{Date: "2026-06-11", Condition: WeatherCloudy}); err != nil {
		t.Fatal(err)
	}

	days, err := store.WeatherDays("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 || days[0].Condition != WeatherSunny || days[1].TemperatureC != nil {
		t.Fatalf("days: %+v", days)
	}
	if only, _ := store.WeatherDays("2026-06-11", "2026-06-11"); len(only) != 1 || only[0].Date != "2026-06-11" {
		t.Fatalf("range: %+v", only)
	}

	for name, day := range map[string]WeatherDay{
		"bad date":       {Date: "2026-6-1", Condition: WeatherSunny},
		"no condition":   {Date: "2026-06-12"},
		"free text":      {Date: "2026-06-12", Condition: "very nice"},
		"too hot":        {Date: "2026-06-12", Condition: WeatherSunny, TemperatureC: ptr(51)},
		"too cold":       {Date: "2026-06-12", Condition: WeatherSnow, TemperatureC: ptr(-41)},
		"impossible day": {Date: "2026-02-30", Condition: WeatherSunny},
	} {
		if _, err := store.SetWeather(day); !errors.Is(err, ErrInvalidWeather) {
			t.Errorf("%s: want ErrInvalidWeather, got %v", name, err)
		}
	}

	if err := store.DeleteWeather("2026-06-11"); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteWeather("2026-06-11"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

// F-48: the weather filter keeps detections on matching days only; days
// without an entry (or without a temperature, for temperature bounds) drop
// out, and the local day follows the viewer's UTC offset.
func TestWeatherFilterNarrowsQueries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	day := func(d int, hour int) time.Time { return time.Date(2026, 6, d, hour, 0, 0, 0, time.UTC) }
	writeAndFlush(t, path,
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day(10, 9)},
		Detection{CommonName: "Amsel", ScientificName: "Turdus merula", Confidence: 0.9, Timestamp: day(11, 9)},
		Detection{CommonName: "Kohlmeise", ScientificName: "Parus major", Confidence: 0.9, Timestamp: day(11, 10)},
		Detection{CommonName: "Star", ScientificName: "Sturnus vulgaris", Confidence: 0.9, Timestamp: day(12, 9)},
		// 23:30 UTC on the 12th is the 13th in CEST (+2 h).
		Detection{CommonName: "Rotkehlchen", ScientificName: "Erithacus rubecula", Confidence: 0.9, Timestamp: day(12, 23).Add(30 * time.Minute)},
	)
	store := openForRead(t, path)
	for _, w := range []WeatherDay{
		{Date: "2026-06-10", Condition: WeatherSunny, TemperatureC: ptr(24)},
		{Date: "2026-06-11", Condition: WeatherRain, TemperatureC: ptr(14)},
		{Date: "2026-06-13", Condition: WeatherSunny}, // no temperature
		// 2026-06-12: no entry
	} {
		if _, err := store.SetWeather(w); err != nil {
			t.Fatal(err)
		}
	}

	if all, _ := store.DetectionsPage(50, 0, WeatherFilter{}); all.Total != 5 {
		t.Fatalf("inactive filter must keep all: %d", all.Total)
	}

	sunnyUTC, _ := store.DetectionsPage(50, 0, WeatherFilter{Conditions: []WeatherCondition{WeatherSunny}})
	if sunnyUTC.Total != 1 || sunnyUTC.Items[0].Timestamp != day(10, 9) {
		t.Fatalf("sunny in UTC: %+v", sunnyUTC.Items)
	}
	sunnyCEST, _ := store.DetectionsPage(50, 0, WeatherFilter{Conditions: []WeatherCondition{WeatherSunny}, UTCOffsetSeconds: 7200})
	if sunnyCEST.Total != 2 {
		t.Fatalf("sunny in CEST must include the late robin: %+v", sunnyCEST.Items)
	}

	warm := WeatherFilter{MinTempC: ptr(20), UTCOffsetSeconds: 7200}
	if page, _ := store.DetectionsPage(50, 0, warm); page.Total != 1 {
		t.Fatalf("> 20 °C must skip days without a temperature: %+v", page.Items)
	}
	cool := WeatherFilter{MaxTempC: ptr(15)}
	species, err := store.AllSpecies(time.Time{}, time.Time{}, cool)
	if err != nil {
		t.Fatal(err)
	}
	if len(species) != 2 {
		t.Fatalf("species on cool days: %+v", species)
	}
	if amsel, _ := store.DetectionsBySpecies("Turdus merula", 50, 0, cool); amsel.Total != 1 {
		t.Fatalf("amsel on cool days: %d", amsel.Total)
	}

	rainy := WeatherFilter{Conditions: []WeatherCondition{WeatherRain, WeatherCloudy}}
	stats, err := store.Statistics("daily", 0, time.Monday, rainy)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 || stats[0].Label != "2026-06-11" || stats[0].Count != 2 || stats[0].Species != 2 {
		t.Fatalf("rainy stats: %+v", stats)
	}
	// A weather edit must invalidate cached, filtered statistics.
	if _, err := store.SetWeather(WeatherDay{Date: "2026-06-10", Condition: WeatherCloudy}); err != nil {
		t.Fatal(err)
	}
	if stats, _ := store.Statistics("daily", 0, time.Monday, rainy); len(stats) != 2 {
		t.Fatalf("stats after weather edit: %+v", stats)
	}
}

// Regression (F-49): rounding to 0.1 °C turned 71 °F into 21.7 °C, shown
// back as 71.1 °F. At 0.01 °C every °F value typed with one decimal comes
// back unchanged.
func TestWeatherKeepsFahrenheitEntries(t *testing.T) {
	store := openForRead(t, filepath.Join(t.TempDir(), "test.db"))
	for tenths := -400; tenths <= 1220; tenths++ {
		f := float64(tenths) / 10
		got, err := store.SetWeather(WeatherDay{Date: "2026-06-10", Condition: WeatherSunny, TemperatureC: ptr((f - 32) * 5 / 9)})
		if err != nil {
			t.Fatalf("%.1f °F: %v", f, err)
		}
		if back := math.Round((*got.TemperatureC*9/5+32)*10) / 10; back != f {
			t.Fatalf("%.1f °F stored as %v °C, shown as %.1f °F", f, *got.TemperatureC, back)
		}
	}
}
