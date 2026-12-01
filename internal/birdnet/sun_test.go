package birdnet

import (
	"testing"
	"time"
)

func TestSunTimesBerlin(t *testing.T) {
	const lat, lon = 52.52, 13.405
	cases := []struct {
		month           time.Month
		day             int
		riseUTC, setUTC string // published almanac times, UTC
	}{
		{time.June, 21, "02:43", "19:33"},
		{time.December, 21, "07:15", "14:54"},
		{time.March, 20, "05:04", "17:17"},
	}
	for _, c := range cases {
		rise, set, ok := SunTimes(2026, c.month, c.day, lat, lon)
		if !ok {
			t.Fatalf("%v %d: no sunrise", c.month, c.day)
		}
		for _, p := range []struct {
			got  time.Time
			want string
		}{{rise, c.riseUTC}, {set, c.setUTC}} {
			want, _ := time.Parse("15:04", p.want)
			wantT := time.Date(2026, c.month, c.day, want.Hour(), want.Minute(), 0, 0, time.UTC)
			if d := p.got.Sub(wantT); d > 10*time.Minute || d < -10*time.Minute {
				t.Errorf("%v %d: got %s, want %s ±10 min", c.month, c.day, p.got.Format("15:04"), p.want)
			}
		}
	}
}

func TestSunTimesPolar(t *testing.T) {
	// Tromsø: polar night in December, midnight sun in June.
	if _, _, ok := SunTimes(2026, time.December, 21, 69.65, 18.96); ok {
		t.Error("expected no sunrise during polar night")
	}
	if _, _, ok := SunTimes(2026, time.June, 21, 69.65, 18.96); ok {
		t.Error("expected no sunset during midnight sun")
	}
}
