package birdnet

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Weather days (F-47): one structured entry per local calendar day for this
// station, shared by everyone who uses it. The schema holds no free text and no
// names (privacy.md) — only a condition from a closed set and an optional
// temperature, canonically in °C (clarification point 12; °F is converted in the
// presentation layer, F-49). Editing is "last write wins"; updated_at is
// shown in the UI without a person and without history.

// WeatherCondition is the closed set of conditions a day can have.
type WeatherCondition string

const (
	WeatherSunny        WeatherCondition = "sunny"
	WeatherPartlyCloudy WeatherCondition = "partly_cloudy"
	WeatherCloudy       WeatherCondition = "cloudy"
	WeatherRain         WeatherCondition = "rain"
	WeatherSnow         WeatherCondition = "snow"
	WeatherFog          WeatherCondition = "fog"
	WeatherStorm        WeatherCondition = "storm"
)

// WeatherConditions lists the valid conditions in display order.
var WeatherConditions = []WeatherCondition{
	WeatherSunny, WeatherPartlyCloudy, WeatherCloudy, WeatherRain, WeatherSnow, WeatherFog, WeatherStorm,
}

// ValidWeatherCondition reports whether c is one of WeatherConditions.
func ValidWeatherCondition(c string) bool {
	for _, known := range WeatherConditions {
		if string(known) == c {
			return true
		}
	}
	return false
}

// Plausible temperature range for an outdoor station, in °C.
const (
	MinWeatherTempC = -40.0
	MaxWeatherTempC = 50.0
)

// WeatherDateLayout is the format of WeatherDay.Date (a local calendar day).
const WeatherDateLayout = "2006-01-02"

// ErrInvalidWeather reports a weather entry that fails validation.
var ErrInvalidWeather = errors.New("invalid weather entry")

// WeatherDay is the weather entry of one local calendar day.
type WeatherDay struct {
	Date         string           `json:"date"`
	Condition    WeatherCondition `json:"condition"`
	TemperatureC *float64         `json:"temperatureC"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

const weatherSchema = `
CREATE TABLE IF NOT EXISTS weather_days (
	date          TEXT    PRIMARY KEY,
	condition     TEXT    NOT NULL,
	temperature_c REAL,
	updated_at    INTEGER NOT NULL
);
`

// ParseWeatherDate validates a "YYYY-MM-DD" day.
func ParseWeatherDate(s string) (time.Time, error) {
	d, err := time.Parse(WeatherDateLayout, s)
	if err != nil || d.Format(WeatherDateLayout) != s {
		return time.Time{}, fmt.Errorf("%w: date must be YYYY-MM-DD", ErrInvalidWeather)
	}
	return d, nil
}

// ValidateWeather checks a day before it is stored.
func ValidateWeather(day WeatherDay) error {
	if _, err := ParseWeatherDate(day.Date); err != nil {
		return err
	}
	if !ValidWeatherCondition(string(day.Condition)) {
		return fmt.Errorf("%w: unknown condition %q", ErrInvalidWeather, day.Condition)
	}
	if t := day.TemperatureC; t != nil {
		if math.IsNaN(*t) || *t < MinWeatherTempC || *t > MaxWeatherTempC {
			return fmt.Errorf("%w: temperature must be between %g and %g °C", ErrInvalidWeather, MinWeatherTempC, MaxWeatherTempC)
		}
	}
	return nil
}

// WeatherDays returns the entries from..to (inclusive, "YYYY-MM-DD"; empty
// means open-ended), oldest first.
func (s *SQLiteStore) WeatherDays(from, to string) ([]WeatherDay, error) {
	where, args := []string{"1"}, []any{}
	if from != "" {
		where, args = append(where, "date >= ?"), append(args, from)
	}
	if to != "" {
		where, args = append(where, "date <= ?"), append(args, to)
	}
	rows, err := s.db.Query(`SELECT date, condition, temperature_c, updated_at
		FROM weather_days WHERE `+strings.Join(where, " AND ")+` ORDER BY date`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WeatherDay
	for rows.Next() {
		var (
			d       WeatherDay
			temp    sql.NullFloat64
			updated int64
		)
		if err := rows.Scan(&d.Date, &d.Condition, &temp, &updated); err != nil {
			return nil, err
		}
		if temp.Valid {
			d.TemperatureC = &temp.Float64
		}
		d.UpdatedAt = time.Unix(updated, 0).UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}

// SetWeather stores the entry of day.Date, replacing an existing one (last
// write wins), and returns it with its new updated_at.
func (s *SQLiteStore) SetWeather(day WeatherDay) (WeatherDay, error) {
	if err := ValidateWeather(day); err != nil {
		return WeatherDay{}, err
	}
	day.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	var temp any
	if day.TemperatureC != nil {
		// 0.01 °C, not 0.1: a °F entry (F-49) converted to °C must come back
		// as the typed value; at 0.1 °C, 71 °F would read 71.1 °F.
		rounded := math.Round(*day.TemperatureC*100) / 100
		day.TemperatureC = &rounded
		temp = rounded
	}
	if _, err := s.db.Exec(`INSERT INTO weather_days (date, condition, temperature_c, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(date) DO UPDATE SET condition = excluded.condition,
			temperature_c = excluded.temperature_c, updated_at = excluded.updated_at`,
		day.Date, string(day.Condition), temp, day.UpdatedAt.Unix()); err != nil {
		return WeatherDay{}, err
	}
	s.invalidateCache() // weather-filtered statistics depend on it
	return day, nil
}

// DeleteWeather removes the entry of one day; ErrNotFound if there is none.
func (s *SQLiteStore) DeleteWeather(date string) error {
	res, err := s.db.Exec(`DELETE FROM weather_days WHERE date = ?`, date)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.invalidateCache()
	return nil
}

// WeatherFilter restricts the detection read queries to days whose weather
// entry matches (F-48). The zero value filters nothing. While a filter is
// active, days without a weather entry are left out — and with a
// temperature bound, so are days without a temperature: nothing is known
// about them, so they cannot match "only sunny" or "> X °C".
type WeatherFilter struct {
	Conditions []WeatherCondition
	MinTempC   *float64
	MaxTempC   *float64
	// UTCOffsetSeconds turns a detection timestamp into the local calendar
	// day the weather entry belongs to (the viewer's offset, like Statistics).
	UTCOffsetSeconds int
}

// Active reports whether the filter restricts anything.
func (f WeatherFilter) Active() bool {
	return len(f.Conditions) > 0 || f.MinTempC != nil || f.MaxTempC != nil
}

// key identifies the filter in cache keys ("" when inactive).
func (f WeatherFilter) key() string {
	if !f.Active() {
		return ""
	}
	raw, _ := json.Marshal(f)
	return string(raw)
}

// cond returns the SQL condition (and its arguments) that keeps detections
// on matching days, or "1" when the filter is inactive. Like visible() it
// reads only the row's own columns, so callers AND it into any WHERE clause.
func (f WeatherFilter) cond() (string, []any) {
	if !f.Active() {
		return "1", nil
	}
	offset := f.UTCOffsetSeconds
	if offset > maxUTCOffsetSeconds || offset < -maxUTCOffsetSeconds {
		offset = 0
	}
	where, args := []string{}, []any{}
	if len(f.Conditions) > 0 {
		where = append(where, "condition IN ("+strings.TrimSuffix(strings.Repeat("?,", len(f.Conditions)), ",")+")")
		for _, c := range f.Conditions {
			args = append(args, string(c))
		}
	}
	if f.MinTempC != nil {
		where, args = append(where, "temperature_c >= ?"), append(args, *f.MinTempC)
	}
	if f.MaxTempC != nil {
		where, args = append(where, "temperature_c <= ?"), append(args, *f.MaxTempC)
	}
	return `date(timestamp + ?, 'unixepoch') IN (SELECT date FROM weather_days WHERE ` + strings.Join(where, " AND ") + `)`,
		append([]any{offset}, args...)
}

// filtered combines the range view (F-32) with a weather filter.
func (s *SQLiteStore) filtered(f WeatherFilter) (string, []any) {
	cond, args := s.visible()
	wcond, wargs := f.cond()
	return cond + " AND " + wcond, append(args, wargs...)
}
