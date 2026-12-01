package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// SetWeatherStore wires the per-day weather entries (F-47).
func (s *Server) SetWeatherStore(repo birdnet.WeatherRepository) {
	s.weather = repo
}

// weatherFilterFromRequest reads the F-48 filter of the overview endpoints:
// weather=sunny,cloudy (conditions), tempMin/tempMax (°C) and utcOffset
// (minutes east of UTC, which local day a detection belongs to).
func weatherFilterFromRequest(r *http.Request) (birdnet.WeatherFilter, error) {
	q := r.URL.Query()
	var f birdnet.WeatherFilter
	for _, c := range strings.Split(q.Get("weather"), ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if !birdnet.ValidWeatherCondition(c) {
			return f, errors.New("unknown weather condition " + strconv.Quote(c))
		}
		f.Conditions = append(f.Conditions, birdnet.WeatherCondition(c))
	}
	for _, p := range []struct {
		name string
		dst  **float64
	}{{"tempMin", &f.MinTempC}, {"tempMax", &f.MaxTempC}} {
		v := q.Get(p.name)
		if v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return f, errors.New(p.name + " must be a number (°C)")
		}
		*p.dst = &n
	}
	offsetMinutes, _ := strconv.Atoi(q.Get("utcOffset"))
	f.UTCOffsetSeconds = offsetMinutes * 60
	return f, nil
}

// handleWeatherList: GET /api/weather?from=&to= → {days, conditions}.
func (s *Server) handleWeatherList(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	for _, d := range []string{from, to} {
		if d == "" {
			continue
		}
		if _, err := birdnet.ParseWeatherDate(d); err != nil {
			s.writeError(w, http.StatusBadRequest, "from/to must be YYYY-MM-DD")
			return
		}
	}
	days := []birdnet.WeatherDay{}
	if s.weather != nil {
		stored, err := s.weather.WeatherDays(from, to)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if stored != nil {
			days = stored
		}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"days": days, "conditions": birdnet.WeatherConditions})
}

type weatherRequest struct {
	Condition    string   `json:"condition"`
	TemperatureC *float64 `json:"temperatureC"`
}

// handleWeatherPut: PUT /api/weather/{date} sets the day's entry, last write
// wins. Everyone edits it in the station's UI, so it is not behind the settings
// password; the weather switch (runtime weather_enabled) and the active
// preset (allow_weather_input, F-45) decide whether entering weather is
// allowed.
func (s *Server) handleWeatherPut(w http.ResponseWriter, r *http.Request) {
	date, ok := s.weatherWriteAllowed(w, r)
	if !ok {
		return
	}
	var req weatherRequest
	if !s.readJSON(w, r, &req) {
		return
	}
	day, err := s.weather.SetWeather(birdnet.WeatherDay{
		Date:         date,
		Condition:    birdnet.WeatherCondition(req.Condition),
		TemperatureC: req.TemperatureC,
	})
	if err != nil {
		if errors.Is(err, birdnet.ErrInvalidWeather) {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, day)
}

// handleWeatherDelete: DELETE /api/weather/{date} removes a mistaken entry.
func (s *Server) handleWeatherDelete(w http.ResponseWriter, r *http.Request) {
	date, ok := s.weatherWriteAllowed(w, r)
	if !ok {
		return
	}
	if err := s.weather.DeleteWeather(date); err != nil {
		if errors.Is(err, birdnet.ErrNotFound) {
			s.writeError(w, http.StatusNotFound, "no weather entry for this day")
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"deleted": date})
}

// weatherDateSlack lets a viewer far east of the Pi's clock enter "today".
const weatherDateSlack = 36 * time.Hour

// weatherWriteAllowed checks storage, the weather switch, the preset flag and the path date
// shared by PUT and DELETE; it writes the error response itself.
func (s *Server) weatherWriteAllowed(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.weather == nil {
		s.writeError(w, http.StatusServiceUnavailable, "weather storage unavailable")
		return "", false
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return "", false
	}
	if !cfg.Runtime.WeatherEnabled {
		s.writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "weather is switched off in the settings",
			"code":  "weather_disabled",
		})
		return "", false
	}
	if allowed, ok := cfg.Preset.Flags[config.FlagAllowWeatherInput]; ok && !allowed {
		s.writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "the active preset does not allow weather input",
			"code":  "weather_input_disabled",
		})
		return "", false
	}
	date := r.PathValue("date")
	d, err := birdnet.ParseWeatherDate(date)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return "", false
	}
	if d.After(time.Now().Add(weatherDateSlack)) {
		s.writeError(w, http.StatusBadRequest, "weather cannot be entered for future days")
		return "", false
	}
	return date, true
}
