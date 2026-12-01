package web

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// repoReady reports whether detection storage is wired; handlers degrade
// gracefully (empty results) when it is not, e.g. in tests.
func (s *Server) repoReady() bool { return s.detections != nil }

func parseLimitOffset(r *http.Request, defLimit int) (int, int) {
	limit := defLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	offset := 0
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			offset = n
		}
	}
	return limit, offset
}

// weatherFilter parses the F-48 query parameters, answering 400 itself.
func (s *Server) weatherFilter(w http.ResponseWriter, r *http.Request) (birdnet.WeatherFilter, bool) {
	f, err := weatherFilterFromRequest(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return f, false
	}
	return f, true
}

func (s *Server) handleDetections(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, birdnet.Page{Items: []birdnet.Detection{}})
		return
	}
	f, ok := s.weatherFilter(w, r)
	if !ok {
		return
	}
	limit, offset := parseLimitOffset(r, 20)
	filter, err := detectionFilterFromRequest(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, err := s.detections.DetectionsFiltered(filter, limit, offset, f)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if page.Items == nil {
		page.Items = []birdnet.Detection{}
	}
	s.writeJSON(w, http.StatusOK, localizePage(s.speciesNameTable(), page))
}

// detectionFilterFromRequest parses the list filters of GET /api/detections
// (F-58, F-65): species, from+to (unix s, [from, to)), minConfidence (0–1),
// hasAudio (1) and sort (newest|oldest|confidence).
func detectionFilterFromRequest(r *http.Request) (birdnet.DetectionFilter, error) {
	q := r.URL.Query()
	filter := birdnet.DetectionFilter{Species: q.Get("species")}
	var err error
	if filter.From, filter.To, err = timeSpanFromRequest(r); err != nil {
		return filter, err
	}
	if raw := q.Get("minConfidence"); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		// The negated form also rejects NaN.
		if err != nil || !(v >= 0 && v <= 1) {
			return filter, errors.New("minConfidence must be a number from 0 to 1")
		}
		filter.MinConfidence = v
	}
	switch q.Get("hasAudio") {
	case "":
	case "1":
		filter.HasAudio = true
	default:
		return filter, errors.New("hasAudio must be 1")
	}
	sort, ok := birdnet.ParseDetectionSort(q.Get("sort"))
	if !ok {
		return filter, errors.New("sort must be newest, oldest or confidence")
	}
	filter.Sort = sort
	return filter, nil
}

// timeSpanFromRequest parses the optional from+to (unix seconds, [from, to))
// of the list endpoints; neither given is the zero span (all time).
func timeSpanFromRequest(r *http.Request) (time.Time, time.Time, error) {
	q := r.URL.Query()
	rawFrom, rawTo := q.Get("from"), q.Get("to")
	if rawFrom == "" && rawTo == "" {
		return time.Time{}, time.Time{}, nil
	}
	from, errFrom := strconv.ParseInt(rawFrom, 10, 64)
	to, errTo := strconv.ParseInt(rawTo, 10, 64)
	if errFrom != nil || errTo != nil || from < 0 || to <= from {
		return time.Time{}, time.Time{}, errors.New("from/to must be unix seconds with from < to")
	}
	return time.Unix(from, 0), time.Unix(to, 0), nil
}

func (s *Server) handleRecentDetections(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, map[string]any{"detections": []birdnet.Detection{}})
		return
	}
	limit, _ := parseLimitOffset(r, 10)
	if limit < 1 || limit > 50 {
		limit = 10
	}
	items, err := s.detections.RecentDetections(limit)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []birdnet.Detection{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"detections": localizeDetections(s.speciesNameTable(), items)})
}

func (s *Server) handleSpecies(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, map[string]any{"species": []birdnet.SpeciesCount{}})
		return
	}
	f, ok := s.weatherFilter(w, r)
	if !ok {
		return
	}
	from, to, err := timeSpanFromRequest(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	species, err := s.detections.AllSpecies(from, to, f)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if species == nil {
		species = []birdnet.SpeciesCount{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"species": localizeSpecies(s.speciesNameTable(), species)})
}

// handleSpeciesDetail serves the header of a species page (F-66): names,
// totals, days with a detection (local days of utcOffset, minutes east of
// UTC) and the best recordings. The key is the scientific name, else the
// common name; a species without visible detections is 404.
func (s *Server) handleSpeciesDetail(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeError(w, http.StatusNotFound, "species not found")
		return
	}
	f, ok := s.weatherFilter(w, r)
	if !ok {
		return
	}
	offsetMinutes, _ := strconv.Atoi(r.URL.Query().Get("utcOffset"))
	detail, err := s.detections.SpeciesDetail(r.PathValue("key"), offsetMinutes*60, f)
	if errors.Is(err, birdnet.ErrNotFound) {
		// Hidden by the species lists (F-26): the page explains it and
		// offers the way back.
		if v := s.speciesVerdict(r.PathValue("key")); v != "" {
			s.writeJSON(w, http.StatusNotFound, map[string]any{
				"error": "species hidden by the species lists", "code": "species_hidden", "reason": v,
			})
			return
		}
		s.writeError(w, http.StatusNotFound, "species not found")
		return
	}
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := s.speciesNameTable()
	detail.CommonName = names.Name(detail.ScientificName, detail.CommonName)
	detail.Best = localizeDetections(names, detail.Best)
	s.writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleSpeciesDetections(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, birdnet.Page{Items: []birdnet.Detection{}})
		return
	}
	f, ok := s.weatherFilter(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	limit, offset := parseLimitOffset(r, 20)
	page, err := s.detections.DetectionsBySpecies(key, limit, offset, f)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if page.Items == nil {
		page.Items = []birdnet.Detection{}
	}
	s.writeJSON(w, http.StatusOK, localizePage(s.speciesNameTable(), page))
}

func (s *Server) handleStatistics(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, map[string]any{"period": "daily", "buckets": []birdnet.StatsBucket{}})
		return
	}
	f, ok := s.weatherFilter(w, r)
	if !ok {
		return
	}
	period := r.URL.Query().Get("period")
	// utcOffset (minutes east of UTC, i.e. -Date.getTimezoneOffset()) puts
	// the bucket boundaries at the viewer's local midnight.
	offsetMinutes, _ := strconv.Atoi(r.URL.Query().Get("utcOffset"))
	// weekStart: US formats count weeks from Sunday, German ones from
	// Monday (F-49).
	weekStart := time.Monday
	switch r.URL.Query().Get("weekStart") {
	case "", "monday":
	case "sunday":
		weekStart = time.Sunday
	default:
		s.writeError(w, http.StatusBadRequest, "weekStart must be monday or sunday")
		return
	}
	buckets, err := s.detections.Statistics(period, offsetMinutes*60, weekStart, f)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if buckets == nil {
		buckets = []birdnet.StatsBucket{}
	}
	if period == "" {
		period = "daily"
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"period": period, "buckets": buckets})
}

// maxActivityRange bounds the species-activity range (a bit over a year, so
// a leap year's "last 12 months" fits).
const maxActivityRange = 367 * 24 * time.Hour

// sunMarks places sunrise and sunset on a sparkline, in minutes after local
// midnight of Date (the range's middle day, "YYYY-MM-DD").
type sunMarks struct {
	Date    string `json:"date"`
	Sunrise int    `json:"sunrise"`
	Sunset  int    `json:"sunset"`
}

// handleSpeciesActivity serves the activity overview (F-20): per species
// the detections in [from, to) (unix seconds) and their count per local hour,
// plus sunrise/sunset at the station on the range's middle day when its
// coordinates are set. utcOffset (minutes east of UTC) sets the local hours;
// the weather filter (F-48) applies like on the other statistics.
func (s *Server) handleSpeciesActivity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, errFrom := strconv.ParseInt(q.Get("from"), 10, 64)
	to, errTo := strconv.ParseInt(q.Get("to"), 10, 64)
	if errFrom != nil || errTo != nil || from < 0 || to <= from || time.Duration(to-from)*time.Second > maxActivityRange {
		s.writeError(w, http.StatusBadRequest, "from/to must be unix seconds with from < to, at most 367 days apart")
		return
	}
	f, ok := s.weatherFilter(w, r)
	if !ok {
		return
	}
	offsetMinutes, _ := strconv.Atoi(q.Get("utcOffset"))
	offset := offsetMinutes * 60

	var sun *sunMarks
	if cfg, err := s.store.Load(); err == nil {
		if lat, lon, ok := cfg.Runtime.Coordinates(); ok {
			mid := time.Unix((from+to)/2+int64(offset), 0).UTC()
			if rise, set, ok := birdnet.SunTimes(mid.Year(), mid.Month(), mid.Day(), lat, lon); ok {
				midnight := time.Date(mid.Year(), mid.Month(), mid.Day(), 0, 0, 0, 0, time.UTC).Unix() - int64(offset)
				local := func(t time.Time) int { return (int((t.Unix()-midnight)/60)%1440 + 1440) % 1440 }
				sun = &sunMarks{Date: mid.Format("2006-01-02"), Sunrise: local(rise), Sunset: local(set)}
			}
		}
	}

	species := []birdnet.SpeciesActivity{}
	if s.repoReady() {
		got, err := s.detections.SpeciesActivityRange(time.Unix(from, 0), time.Unix(to, 0), offset, f)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if got != nil {
			species = localizeActivity(s.speciesNameTable(), got)
		}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"species": species, "sun": sun})
}

// handleSummary serves the home page's "today" overview. since is a unix
// timestamp (seconds) — the client's local midnight, so "today" matches the
// viewer's time zone rather than the Pi's. The optional until (unix seconds,
// later than since) ends the range: the home page asks for yesterday up to
// the same time of day.
func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	since := time.Now().Add(-24 * time.Hour)
	if v := r.URL.Query().Get("since"); v != "" {
		unix, err := strconv.ParseInt(v, 10, 64)
		if err != nil || unix < 0 {
			s.writeError(w, http.StatusBadRequest, "since must be a unix timestamp in seconds")
			return
		}
		since = time.Unix(unix, 0)
	}
	var until time.Time
	if v := r.URL.Query().Get("until"); v != "" {
		unix, err := strconv.ParseInt(v, 10, 64)
		if err != nil || unix <= since.Unix() {
			s.writeError(w, http.StatusBadRequest, "until must be a unix timestamp in seconds after since")
			return
		}
		until = time.Unix(unix, 0)
	}
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, birdnet.Summary{Since: since.UTC(), Top: []birdnet.SpeciesCount{}})
		return
	}
	summary, err := s.detections.Summary(since, until, 3)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, localizeSummary(s.speciesNameTable(), summary))
}

// handleRecords serves the station's best values (F-78). utcOffset (minutes
// east of UTC) sets the local days and hours, like on the statistics.
func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, birdnet.Records{})
		return
	}
	offsetMinutes, _ := strconv.Atoi(r.URL.Query().Get("utcOffset"))
	records, err := s.detections.Records(offsetMinutes * 60)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, records)
}

// excludedSpecies is a stored species that the current animal-group filter
// drops — typically recorded before the filter existed (e.g. a night of
// "Siren" detections) or before a group was switched off.
type excludedSpecies struct {
	CommonName     string             `json:"commonName"`
	ScientificName string             `json:"scientificName"`
	Group          birdnet.TaxonGroup `json:"group"`
	Count          int                `json:"count"`
}

// excludedStored lists stored species outside the current filter.
func (s *Server) excludedStored() ([]excludedSpecies, int, error) {
	cfg, err := s.store.Load()
	if err != nil {
		return nil, 0, err
	}
	filter := birdnet.GroupFilterFromConfig(cfg.Runtime)
	species, err := s.detections.StoredSpecies()
	if err != nil {
		return nil, 0, err
	}
	out := []excludedSpecies{}
	total := 0
	for _, sp := range species {
		group := birdnet.ClassifyTaxon(sp.ScientificName)
		if filter.Keeps(group) {
			continue
		}
		out = append(out, excludedSpecies{CommonName: sp.CommonName, ScientificName: sp.ScientificName, Group: group, Count: sp.Count})
		total += sp.Count
	}
	return out, total, nil
}

// handleExcludedDetections: GET /api/detections/excluded → {total, species}.
func (s *Server) handleExcludedDetections(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeJSON(w, http.StatusOK, map[string]any{"total": 0, "species": []excludedSpecies{}})
		return
	}
	species, total, err := s.excludedStored()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Renamed only for display: deleting matches the stored names.
	names := s.speciesNameTable()
	for i := range species {
		species[i].CommonName = names.Name(species[i].ScientificName, species[i].CommonName)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"total": total, "species": species})
}

// handleDeleteExcludedDetections: DELETE /api/detections/excluded removes
// all stored detections outside the current filter, with their clips and
// cached spectrograms (protected, F-41).
func (s *Server) handleDeleteExcludedDetections(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeError(w, http.StatusServiceUnavailable, "detection storage unavailable")
		return
	}
	species, _, err := s.excludedStored()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	keys := make([]string, 0, len(species))
	for _, sp := range species {
		key := sp.ScientificName
		if key == "" {
			key = sp.CommonName
		}
		keys = append(keys, key)
	}
	deleted, err := s.deleteSpeciesKeys(keys)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

func detectionID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

func (s *Server) handleDetectionAudio(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		http.NotFound(w, r)
		return
	}
	id, ok := detectionID(r)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid detection id")
		return
	}
	det, err := s.detections.GetByID(id)
	if err != nil {
		s.writeNotFoundOrError(w, err)
		return
	}
	if det.AudioPath == "" {
		s.writeError(w, http.StatusNotFound, "no audio stored for this detection")
		return
	}
	f, err := os.Open(det.AudioPath)
	if err != nil {
		s.writeError(w, http.StatusNotFound, "audio file is no longer available")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	// The player gets a normalized copy (clipaudio.go); ?raw=1 serves the
	// clip as recorded. ServeContent handles Range requests either way, so
	// the player can seek without downloading the whole clip.
	if r.URL.Query().Get("raw") != "1" && info.Size() <= normalizeMaxBytes {
		if raw, err := io.ReadAll(f); err == nil {
			if louder, ok := normalizeWAV(raw); ok {
				raw = louder
			}
			http.ServeContent(w, r, filepath.Base(det.AudioPath), info.ModTime(), bytes.NewReader(raw))
			return
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	http.ServeContent(w, r, filepath.Base(det.AudioPath), info.ModTime(), f)
}

func (s *Server) handleDetectionSpectrogram(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		http.NotFound(w, r)
		return
	}
	id, ok := detectionID(r)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid detection id")
		return
	}
	det, err := s.detections.GetByID(id)
	if err != nil {
		s.writeNotFoundOrError(w, err)
		return
	}
	if det.AudioPath == "" {
		s.writeError(w, http.StatusNotFound, "no audio stored for this detection")
		return
	}

	// Serve from the on-disk cache when present (precomputed on first request).
	cachePath := s.spectrogramCachePath(id)
	if cachePath != "" {
		if data, err := os.ReadFile(cachePath); err == nil {
			s.writePNG(w, data)
			return
		}
	}
	if s.spectro == nil {
		s.writeError(w, http.StatusServiceUnavailable, "spectrogram service unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	png, err := s.spectro.Spectrogram(ctx, det.AudioPath, 0, 0)
	if err != nil {
		s.logger.Printf("spectrogram generation failed for detection %d: %v", id, err)
		s.writeError(w, http.StatusServiceUnavailable, "spectrogram generation failed")
		return
	}
	if cachePath != "" {
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err == nil {
			_ = os.WriteFile(cachePath, png, 0o644)
		}
	}
	s.writePNG(w, png)
}

func (s *Server) handleDeleteDetection(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeError(w, http.StatusServiceUnavailable, "detection storage unavailable")
		return
	}
	id, ok := detectionID(r)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid detection id")
		return
	}
	audioPath, err := s.detections.Delete(id)
	if err != nil {
		s.writeNotFoundOrError(w, err)
		return
	}
	s.removeAudioAndSpectrogram(audioPath, id)
	s.refreshStorage()
	s.writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleDeleteDetectionAudio(w http.ResponseWriter, r *http.Request) {
	if !s.repoReady() {
		s.writeError(w, http.StatusServiceUnavailable, "detection storage unavailable")
		return
	}
	id, ok := detectionID(r)
	if !ok {
		s.writeError(w, http.StatusBadRequest, "invalid detection id")
		return
	}
	audioPath, err := s.detections.ClearAudio(id)
	if err != nil {
		s.writeNotFoundOrError(w, err)
		return
	}
	s.removeAudioAndSpectrogram(audioPath, id)
	s.refreshStorage()
	s.writeJSON(w, http.StatusOK, map[string]any{"clearedAudio": id})
}

func (s *Server) handleBirdNETLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.birdnet == nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"errors": []any{}})
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"errors": s.birdnet.RecentErrors()})
}

// handleAnalysisControl serves /api/analysis/{start,stop,restart}. start/restart
// enable the duty-cycle worker; stop disables it. The worker reads this flag on
// each loop, so the change takes effect on the next cycle without a restart.
func (s *Server) handleAnalysisControl(w http.ResponseWriter, r *http.Request) {
	enable := !strings.HasSuffix(r.URL.Path, "/stop")
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		cfg.Runtime.AnalysisEnabled = enable
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

// spectrogramCacheSuffix names the rendering style of cached spectrograms.
// Bump it whenever the sidecar renders differently (and the ?v= of
// spectrogramURL in api.js with it): PruneSpectrogramCache then drops the
// images of the old style, so they are rendered again on the next view.
const spectrogramCacheSuffix = "-v4.png"

func (s *Server) spectrogramCachePath(id int64) string {
	if s.spectroDir == "" {
		return ""
	}
	return filepath.Join(s.spectroDir, strconv.FormatInt(id, 10)+spectrogramCacheSuffix)
}

func (s *Server) removeAudioAndSpectrogram(audioPath string, id int64) {
	if audioPath != "" {
		_ = os.Remove(audioPath)
	}
	if cache := s.spectrogramCachePath(id); cache != "" {
		_ = os.Remove(cache)
	}
}

// refreshStorage lets the system status show the space a delete freed
// without waiting for the janitor's next periodic pass.
func (s *Server) refreshStorage() {
	if s.birdnet != nil {
		s.birdnet.RefreshStorage()
	}
}

// PruneSpectrogramCache removes cached spectrograms whose detection no longer
// has a recording, and images of an older rendering style. Deletes in the UI
// remove their PNG directly; the retention janitor only knows clip files, so
// the BirdNET manager calls this after every eviction, and main once at start
// for leftovers of older builds.
func (s *Server) PruneSpectrogramCache() {
	if s.spectroDir == "" || !s.repoReady() {
		return
	}
	entries, err := os.ReadDir(s.spectroDir)
	if err != nil {
		return // no cache yet
	}
	ids := make([]int64, 0, len(entries))
	stale := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".png") {
			continue
		}
		if name, ok := strings.CutSuffix(e.Name(), spectrogramCacheSuffix); ok {
			if id, err := strconv.ParseInt(name, 10, 64); err == nil {
				ids = append(ids, id)
				continue
			}
		}
		if os.Remove(filepath.Join(s.spectroDir, e.Name())) == nil {
			stale++
		}
	}
	if stale > 0 {
		s.logger.Printf("info: spectrogram cache: removed %d images of an older rendering", stale)
	}
	if len(ids) == 0 {
		return
	}
	keep, err := s.detections.IDsWithAudio(ids)
	if err != nil {
		s.logger.Printf("warning: spectrogram cache: %v", err)
		return
	}
	removed := 0
	for _, id := range ids {
		if !keep[id] && os.Remove(s.spectrogramCachePath(id)) == nil {
			removed++
		}
	}
	if removed > 0 {
		s.logger.Printf("info: spectrogram cache: removed %d images without recording", removed)
	}
}

func (s *Server) writePNG(w http.ResponseWriter, data []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

func (s *Server) writeNotFoundOrError(w http.ResponseWriter, err error) {
	if errors.Is(err, birdnet.ErrNotFound) {
		s.writeError(w, http.StatusNotFound, "detection not found")
		return
	}
	s.writeError(w, http.StatusInternalServerError, err.Error())
}
