package birdnet

import (
	"math"
	"time"
)

// SunTimes returns sunrise and sunset (UTC) on the given calendar day at
// lat/lon (degrees, longitude positive east), computed locally with NOAA's
// general solar position equations: accurate to a few minutes between the
// polar circles, which is enough for the activity sparklines (F-20). ok is
// false during polar day or night, when the sun does not cross the horizon.
func SunTimes(year int, month time.Month, day int, lat, lon float64) (sunrise, sunset time.Time, ok bool) {
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	// Fractional year at local solar noon, in radians.
	noonHour := 12 - lon/15
	g := 2 * math.Pi / 365 * (float64(midnight.YearDay()-1) + (noonHour-12)/24)
	eqTime := 229.18 * (0.000075 + 0.001868*math.Cos(g) - 0.032077*math.Sin(g) -
		0.014615*math.Cos(2*g) - 0.040849*math.Sin(2*g))
	decl := 0.006918 - 0.399912*math.Cos(g) + 0.070257*math.Sin(g) -
		0.006758*math.Cos(2*g) + 0.000907*math.Sin(2*g) -
		0.002697*math.Cos(3*g) + 0.00148*math.Sin(3*g)

	phi := lat * math.Pi / 180
	// 90.833°: refraction plus the sun's radius, the official zenith.
	cosHA := math.Cos(90.833*math.Pi/180)/(math.Cos(phi)*math.Cos(decl)) - math.Tan(phi)*math.Tan(decl)
	if cosHA < -1 || cosHA > 1 || math.IsNaN(cosHA) {
		return time.Time{}, time.Time{}, false
	}
	ha := math.Acos(cosHA) * 180 / math.Pi

	riseMin := 720 - 4*(lon+ha) - eqTime
	setMin := 720 - 4*(lon-ha) - eqTime
	minutes := func(m float64) time.Time { return midnight.Add(time.Duration(m * float64(time.Minute))) }
	return minutes(riseMin), minutes(setMin), true
}
