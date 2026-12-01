package birdnet

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// SpeciesCount is an aggregated detection count for a single species,
// used by dashboard read-side queries (e.g. "Top 10 species, last 24h").
type SpeciesCount struct {
	CommonName     string    `json:"commonName"`
	ScientificName string    `json:"scientificName"`
	Count          int       `json:"count"`
	LastSeen       time.Time `json:"lastSeen,omitempty"`
	// FirstSeen is the earliest detection in the queried range; only the
	// species list (F-66) fills it.
	FirstSeen time.Time `json:"firstSeen,omitempty"`
}

// StatsBucket is one time-bucketed detection count (a day, week, month, or
// year) used by the statistics page.
type StatsBucket struct {
	Label   string    `json:"label"`
	Start   time.Time `json:"start"`
	Count   int       `json:"count"`
	Species int       `json:"species"`
}

// Page wraps a paginated detection result.
type Page struct {
	Items  []Detection `json:"items"`
	Total  int         `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
}

const sqliteSchema = `
CREATE TABLE IF NOT EXISTS detections (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	timestamp       INTEGER NOT NULL,
	common_name     TEXT    NOT NULL,
	scientific_name TEXT    NOT NULL DEFAULT '',
	confidence      REAL    NOT NULL,
	source_id       TEXT    NOT NULL DEFAULT '',
	audio_path      TEXT,
	is_favorite     INTEGER NOT NULL DEFAULT 0,
	window_seconds  REAL    NOT NULL DEFAULT 3.0,
	overlap_used    REAL    NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_detections_timestamp ON detections(timestamp);
CREATE INDEX IF NOT EXISTS idx_detections_scientific ON detections(scientific_name);
CREATE INDEX IF NOT EXISTS idx_detections_common ON detections(common_name);
`

// sqliteMigrations adds columns to databases created before those columns
// existed. ALTER TABLE ADD COLUMN is a no-op error when the column is present,
// so failures are ignored.
var sqliteMigrations = []string{
	`ALTER TABLE detections ADD COLUMN window_seconds REAL NOT NULL DEFAULT 3.0`,
	`ALTER TABLE detections ADD COLUMN overlap_used REAL NOT NULL DEFAULT 0`,
	// 1 when the retention janitor removed the clip (storage cap), so the UI
	// can say why a detection has no recording.
	`ALTER TABLE detections ADD COLUMN audio_evicted INTEGER NOT NULL DEFAULT 0`,
}

// sqliteWriteBatch is the maximum number of detections committed in one
// transaction. Every detection is committed as soon as it arrives — the UI
// already shows it live, so it must survive a crash or power loss right
// after. Detections that queued up meanwhile share one transaction; the
// repeat cooldown keeps the rate (and SD-card fsyncs) low anyway.
const sqliteWriteBatch = 64

// statsCacheTTL bounds how long aggregated statistics are cached. Aggregations
// scan the table, so caching avoids recomputing them on every dashboard poll.
const statsCacheTTL = 60 * time.Second

// SQLiteStore persists detections to a SQLite database and exposes read-side
// aggregation queries for dashboards. It implements DetectionPersister and
// DetectionRepository.
//
// Writes are buffered on a channel and committed in batched transactions by a
// background goroutine, so the inference loop never blocks on disk I/O.
type SQLiteStore struct {
	logger *log.Logger
	db     *sql.DB

	ch   chan Detection
	done chan struct{}
	wg   sync.WaitGroup

	mu     sync.Mutex
	closed bool
	// notice reports write errors as device notices (F-83); guarded by mu.
	notice NoticeFunc

	cacheMu sync.Mutex
	cache   map[string]cacheEntry

	// view hides out-of-range birds (F-32, rangeview.go) and species the
	// species lists exclude (F-26) from the read queries; guarded by viewMu.
	viewMu sync.RWMutex
	view   hiddenView
}

// hiddenView is the display-side filter: for the range filter a JSON array
// of "scientific name|week" keys to hide and the UTC offset that turns a
// timestamp into its BirdNET week; for the species lists the blocked and
// allowed names; and a generation that keys the caches.
type hiddenView struct {
	keysJSON string
	offset   int
	// Species lists (F-26): sorted JSON arrays of scientific names;
	// "" = no condition. allowJSON is set only in allowlist mode.
	blockJSON string
	allowJSON string
	gen       int
}

type cacheEntry struct {
	value   any
	expires time.Time
}

// NewSQLiteStore opens (or creates) the database at path, applies the schema,
// and starts the background writer. The parent directory is created if needed.
func NewSQLiteStore(logger *log.Logger, path string) (*SQLiteStore, error) {
	if logger == nil {
		logger = log.New(os.Stdout, "birdnet:sqlite: ", log.LstdFlags|log.LUTC)
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// A single connection serializes access, which avoids "database is locked"
	// contention and is more than enough for this low-throughput store.
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		// FULL: with WAL, NORMAL does not fsync on commit, so a power loss can
		// roll back detections the UI already showed. Commits are rare.
		"PRAGMA synchronous=FULL",
		"PRAGMA busy_timeout=5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %q: %w", pragma, err)
		}
	}
	if _, err := db.Exec(sqliteSchema + weatherSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	// Best-effort column migrations for pre-existing databases.
	for _, m := range sqliteMigrations {
		_, _ = db.Exec(m)
	}

	s := &SQLiteStore{
		logger: logger,
		db:     db,
		ch:     make(chan Detection, 256),
		done:   make(chan struct{}),
		cache:  make(map[string]cacheEntry),
	}
	s.wg.Add(1)
	go s.writeLoop()
	return s, nil
}

// Write queues a detection for asynchronous persistence. Non-blocking: if the
// buffer is full the detection is dropped (logged) rather than stalling the
// inference loop.
func (s *SQLiteStore) Write(d Detection) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("sqlite store is closed")
	}
	s.mu.Unlock()

	select {
	case s.ch <- d:
		return nil
	default:
		s.logger.Printf("warning: detection buffer full, dropping detection for %q", d.CommonName)
		return nil
	}
}

// SetNoticeFunc wires write errors to the device notices (F-83).
func (s *SQLiteStore) SetNoticeFunc(fn NoticeFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notice = fn
}

func (s *SQLiteStore) raise(level, code string, params map[string]string, every time.Duration) {
	s.mu.Lock()
	fn := s.notice
	s.mu.Unlock()
	if fn != nil {
		fn(level, code, params, every)
	}
}

// Close flushes pending writes and closes the database.
func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	close(s.done)
	s.wg.Wait()
	return s.db.Close()
}

func (s *SQLiteStore) writeLoop() {
	defer s.wg.Done()

	batch := make([]Detection, 0, sqliteWriteBatch)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := s.insertBatch(batch); err != nil {
			s.logger.Printf("sqlite batch insert error: %v", err)
			s.raise("error", "database_error", map[string]string{"error": shortError(err)}, time.Hour)
		} else {
			s.invalidateCache()
		}
		batch = batch[:0]
	}

	for {
		select {
		case <-s.done:
			// Drain anything still buffered, then flush and exit.
			for {
				select {
				case d := <-s.ch:
					batch = append(batch, d)
				default:
					flush()
					return
				}
			}
		case d := <-s.ch:
			batch = append(batch, d)
			// Take whatever else is already queued, then commit at once.
		drain:
			for len(batch) < sqliteWriteBatch {
				select {
				case d := <-s.ch:
					batch = append(batch, d)
				default:
					break drain
				}
			}
			flush()
		}
	}
}

func (s *SQLiteStore) insertBatch(batch []Detection) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO detections
		(timestamp, common_name, scientific_name, confidence, source_id, audio_path, window_seconds, overlap_used)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	for _, d := range batch {
		var audioPath any
		if d.AudioPath != "" {
			audioPath = d.AudioPath
		}
		window := d.WindowSeconds
		if window <= 0 {
			window = 3.0
		}
		if _, err := stmt.Exec(
			d.Timestamp.UTC().Unix(),
			d.CommonName,
			d.ScientificName,
			d.Confidence,
			d.SourceID,
			audioPath,
			window,
			d.OverlapUsed,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

const detectionColumns = `id, timestamp, common_name, scientific_name, confidence, source_id, audio_path, window_seconds, overlap_used, audio_evicted`

func scanDetections(rows *sql.Rows) ([]Detection, error) {
	var out []Detection
	for rows.Next() {
		var (
			unix  int64
			audio sql.NullString
			d     Detection
		)
		if err := rows.Scan(&d.ID, &unix, &d.CommonName, &d.ScientificName, &d.Confidence, &d.SourceID, &audio, &d.WindowSeconds, &d.OverlapUsed, &d.AudioEvicted); err != nil {
			return nil, err
		}
		d.Timestamp = time.Unix(unix, 0).UTC()
		if d.WindowSeconds <= 0 {
			d.WindowSeconds = 3.0
		}
		d.AudioPath = audio.String
		d.HasAudio = audio.Valid && audio.String != ""
		d.Group = ClassifyTaxon(d.ScientificName)
		out = append(out, d)
	}
	return out, rows.Err()
}

// speciesIdentitySQL identifies a row's species for distinct counts: the
// scientific name, else the common name. Counting by both names counted one
// species twice when it was stored under two names (the sidecar's label
// language changed), while the lists merge them by scientific name (F-31).
const speciesIdentitySQL = `CASE WHEN scientific_name <> '' THEN scientific_name ELSE common_name END`

// birdnetWeekSQL is BirdNETWeek of a row's timestamp in SQL (four weeks per
// month: days 1–7, 8–14, 15–21, 22–end), the timestamp shifted by a UTC
// offset that is bound to both placeholders.
const birdnetWeekSQL = `((CAST(strftime('%m', timestamp + ?, 'unixepoch') AS INTEGER) - 1) * 4 + ` +
	`MIN(4, (CAST(strftime('%d', timestamp + ?, 'unixepoch') AS INTEGER) - 1) / 7 + 1))`

// visible returns the condition that hides out-of-range birds (F-32) and
// species the species lists exclude (F-26) plus its arguments, or "1" while
// nothing is hidden. It reads only the row's own columns, so callers AND it
// into any WHERE clause. scientific_name is NOT NULL; rows without one
// (empty string) are hidden in allowlist mode (they match no allow entry).
func (s *SQLiteStore) visible() (string, []any) {
	s.viewMu.RLock()
	defer s.viewMu.RUnlock()
	var conds []string
	var args []any
	if s.view.keysJSON != "" {
		conds = append(conds, `(scientific_name || '|' || `+birdnetWeekSQL+`) NOT IN (SELECT value FROM json_each(?))`)
		args = append(args, s.view.offset, s.view.offset, s.view.keysJSON)
	}
	if s.view.blockJSON != "" {
		conds = append(conds, `scientific_name NOT IN (SELECT value FROM json_each(?))`)
		args = append(args, s.view.blockJSON)
	}
	if s.view.allowJSON != "" {
		conds = append(conds, `scientific_name IN (SELECT value FROM json_each(?))`)
		args = append(args, s.view.allowJSON)
	}
	if len(conds) == 0 {
		return "1", nil
	}
	return "(" + strings.Join(conds, " AND ") + ")", args
}

// viewGen identifies the current hidden set in cache keys.
func (s *SQLiteStore) viewGen() int {
	s.viewMu.RLock()
	defer s.viewMu.RUnlock()
	return s.view.gen
}

// SetHidden hides detections whose "scientific name|week" key is listed,
// the week computed like SpeciesWeeks with the same offset; no keys shows
// everything. Lists, counts, statistics and the summary apply it; a single
// detection (GetByID, audio, spectrogram) stays reachable.
func (s *SQLiteStore) SetHidden(keys []string, utcOffsetSeconds int) {
	keysJSON := ""
	if len(keys) > 0 {
		raw, err := json.Marshal(keys)
		if err != nil {
			return
		}
		keysJSON = string(raw)
	}
	s.viewMu.Lock()
	changed := keysJSON != s.view.keysJSON || (keysJSON != "" && utcOffsetSeconds != s.view.offset)
	if changed {
		// Only the range part: the species-list part (SetSpeciesView) stays.
		s.view.keysJSON, s.view.offset = keysJSON, utcOffsetSeconds
		s.view.gen++
	}
	s.viewMu.Unlock()
	if changed {
		s.invalidateCache()
	}
}

// SetSpeciesView hides stored detections of blocked species and, in
// allowlist mode, of every species not on the allow list (F-26). Nothing
// is deleted; a changed view drops the read cache.
func (s *SQLiteStore) SetSpeciesView(f SpeciesFilter) {
	blockJSON := namesJSON(f.Block)
	allowJSON := ""
	if f.AllowOnly {
		allowJSON = namesJSON(f.Allow)
	}
	s.viewMu.Lock()
	changed := blockJSON != s.view.blockJSON || allowJSON != s.view.allowJSON
	if changed {
		s.view.blockJSON, s.view.allowJSON = blockJSON, allowJSON
		s.view.gen++
	}
	s.viewMu.Unlock()
	if changed {
		s.invalidateCache()
	}
}

// namesJSON is a sorted JSON array of the names, "" when there are none
// (sorted, so an unchanged set compares equal).
func namesJSON(set map[string]struct{}) string {
	if len(set) == 0 {
		return ""
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	b, _ := json.Marshal(names)
	return string(b)
}

// SpeciesWeek counts the stored detections of one species in one BirdNET week.
type SpeciesWeek struct {
	ScientificName string
	Week           int
	Count          int
}

// SpeciesWeeks counts all stored detections (hidden ones too) per species
// and BirdNET week, the week taken from the timestamp shifted by
// utcOffsetSeconds: the input of the display-side range filter.
func (s *SQLiteStore) SpeciesWeeks(utcOffsetSeconds int) ([]SpeciesWeek, error) {
	rows, err := s.db.Query(`SELECT scientific_name, `+birdnetWeekSQL+` AS week, COUNT(*)
		FROM detections WHERE scientific_name != ''
		GROUP BY scientific_name, week
		ORDER BY scientific_name, week`, utcOffsetSeconds, utcOffsetSeconds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SpeciesWeek
	for rows.Next() {
		var sw SpeciesWeek
		if err := rows.Scan(&sw.ScientificName, &sw.Week, &sw.Count); err != nil {
			return nil, err
		}
		out = append(out, sw)
	}
	return out, rows.Err()
}

// RecentDetections returns up to limit most-recent detections, newest first.
func (s *SQLiteStore) RecentDetections(limit int) ([]Detection, error) {
	if limit < 1 {
		limit = 1
	}
	cond, args := s.visible()
	rows, err := s.db.Query(`SELECT `+detectionColumns+`
		FROM detections WHERE `+cond+` ORDER BY timestamp DESC, id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDetections(rows)
}

// DetectionsPage returns a page of detections (newest first) plus the total
// count, for the paginated "All Detections" view, restricted to the days the
// weather filter matches (F-48).
func (s *SQLiteStore) DetectionsPage(limit, offset int, f WeatherFilter) (Page, error) {
	return s.DetectionsFiltered(DetectionFilter{}, limit, offset, f)
}

// DetectionsBySpecies returns a page of detections for one species, matched by
// scientific name when non-empty, otherwise by common name, restricted to
// the days the weather filter matches.
func (s *SQLiteStore) DetectionsBySpecies(key string, limit, offset int, f WeatherFilter) (Page, error) {
	cond, viewArgs := s.filtered(f)
	return s.detectionsWhere(speciesCond+` AND `+cond, append([]any{key, key}, viewArgs...), detectionOrder(SortNewest), limit, offset)
}

// DetectionsInRange returns a page of detections in [from, to), of one
// species when key is non-empty (matched like DetectionsBySpecies), for the
// heatmap's cells (F-58), restricted to the days the weather filter matches.
func (s *SQLiteStore) DetectionsInRange(key string, from, to time.Time, limit, offset int, f WeatherFilter) (Page, error) {
	return s.DetectionsFiltered(DetectionFilter{Species: key, From: from, To: to}, limit, offset, f)
}

// DetectionSort orders a detection list.
type DetectionSort string

const (
	SortNewest     DetectionSort = "newest" // default
	SortOldest     DetectionSort = "oldest"
	SortConfidence DetectionSort = "confidence" // most confident first, then newest
)

// ParseDetectionSort reads a sort name; "" is SortNewest.
func ParseDetectionSort(raw string) (DetectionSort, bool) {
	switch DetectionSort(raw) {
	case "", SortNewest:
		return SortNewest, true
	case SortOldest, SortConfidence:
		return DetectionSort(raw), true
	}
	return "", false
}

// DetectionFilter narrows and orders the "All Detections" list (F-65). The
// zero value keeps everything, newest first.
type DetectionFilter struct {
	Species       string    // matched like DetectionsBySpecies; "" = all
	From, To      time.Time // [From, To); both zero = any time
	MinConfidence float64   // 0 = any
	HasAudio      bool      // only detections with a recording
	Sort          DetectionSort
}

// DetectionsFiltered returns a page of the detections matching q, in its
// order, plus their total count, restricted to the days the weather filter
// matches.
func (s *SQLiteStore) DetectionsFiltered(q DetectionFilter, limit, offset int, f WeatherFilter) (Page, error) {
	where, args := s.filtered(f)
	and := func(cond string, condArgs ...any) {
		where = cond + ` AND ` + where
		args = append(condArgs, args...)
	}
	if q.HasAudio {
		and(`audio_path IS NOT NULL AND audio_path <> ''`)
	}
	if q.MinConfidence > 0 {
		and(`confidence >= ?`, q.MinConfidence)
	}
	if !q.From.IsZero() || !q.To.IsZero() {
		and(`timestamp >= ? AND timestamp < ?`, q.From.UTC().Unix(), q.To.UTC().Unix())
	}
	if q.Species != "" {
		and(speciesCond, q.Species, q.Species)
	}
	return s.detectionsWhere(where, args, detectionOrder(q.Sort), limit, offset)
}

// detectionOrder is the ORDER BY of a sort; id breaks ties so pages never
// overlap. The confidence order has no index on purpose: SQLite scans the
// matching rows and keeps only the top LIMIT+OFFSET in its sorter. Measured
// on 100 000 rows, an index on (confidence, timestamp) was slower in the
// worst case (with "has audio" at a deep offset), and every insert stays one
// index write cheaper (changelog 2026-11-16).
func detectionOrder(sort DetectionSort) string {
	switch sort {
	case SortOldest:
		return `timestamp ASC, id ASC`
	case SortConfidence:
		return `confidence DESC, timestamp DESC, id DESC`
	}
	return `timestamp DESC, id DESC`
}

// speciesCond matches one species by scientific name, or by common name for
// rows without one; it takes the key twice.
const speciesCond = `(scientific_name = ? OR (scientific_name = '' AND common_name = ?))`

// detectionsWhere returns a page of the detections matching where, ordered
// by order, plus their total count.
func (s *SQLiteStore) detectionsWhere(where string, args []any, order string, limit, offset int) (Page, error) {
	limit, offset = clampPage(limit, offset)
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM detections WHERE `+where, args...).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := s.db.Query(`SELECT `+detectionColumns+`
		FROM detections WHERE `+where+`
		ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items, err := scanDetections(rows)
	if err != nil {
		return Page{}, err
	}
	return Page{Items: items, Total: total, Limit: limit, Offset: offset}, nil
}

// AllSpecies returns every detected species with its count, first and last
// detection in [from, to) (both zero: all time), ordered by count
// descending; hidden detections and days outside the weather filter do not
// count. Cached.
func (s *SQLiteStore) AllSpecies(from, to time.Time, f WeatherFilter) ([]SpeciesCount, error) {
	return s.speciesCounts(true, from, to, f)
}

// StoredSpecies is AllSpecies including hidden detections, for the settings
// views that explain what the filters drop. Cached.
func (s *SQLiteStore) StoredSpecies() ([]SpeciesCount, error) {
	return s.speciesCounts(false, time.Time{}, time.Time{}, WeatherFilter{})
}

func (s *SQLiteStore) speciesCounts(onlyVisible bool, from, to time.Time, f WeatherFilter) ([]SpeciesCount, error) {
	cond, args := "1", []any(nil)
	key := "species:stored"
	if onlyVisible {
		cond, args = s.filtered(f)
		key = fmt.Sprintf("species:visible:%d:%d:%d:%s", from.Unix(), to.Unix(), s.viewGen(), f.key())
		if !from.IsZero() || !to.IsZero() {
			span, spanArgs := timeRange(from, to)
			cond, args = span+` AND `+cond, append(spanArgs, args...)
		}
	}
	if v, ok := s.cacheGet(key); ok {
		return v.([]SpeciesCount), nil
	}
	rows, err := s.db.Query(`SELECT common_name, scientific_name, COUNT(*) AS c, MIN(timestamp), MAX(timestamp)
		FROM detections WHERE `+cond+`
		GROUP BY common_name, scientific_name
		ORDER BY c DESC, common_name ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SpeciesCount
	for rows.Next() {
		var (
			sc          SpeciesCount
			first, last int64
		)
		if err := rows.Scan(&sc.CommonName, &sc.ScientificName, &sc.Count, &first, &last); err != nil {
			return nil, err
		}
		sc.FirstSeen = time.Unix(first, 0).UTC()
		sc.LastSeen = time.Unix(last, 0).UTC()
		out = append(out, sc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.cacheSet(key, out)
	return out, nil
}

// SpeciesDetail is the header of a species page (F-66): its names, totals
// and up to three best recordings.
type SpeciesDetail struct {
	CommonName     string      `json:"commonName"`
	ScientificName string      `json:"scientificName"`
	Total          int         `json:"total"`
	FirstSeen      *time.Time  `json:"firstSeen"`
	LastSeen       *time.Time  `json:"lastSeen"`
	Days           int         `json:"days"`
	Best           []Detection `json:"best"`
}

// speciesBest is how many recordings a species page shows.
const speciesBest = 3

// SpeciesDetail summarises one species, matched like DetectionsBySpecies:
// visible detections on the days the weather filter matches, the days with
// a detection counted by the local day of utcOffsetSeconds, and the most
// confident detections with a recording. The names come from the newest
// visible detection, whatever the weather filter, so a filter without
// matches still shows the species with zeros. A key without visible
// detections is ErrNotFound. Cached.
func (s *SQLiteStore) SpeciesDetail(key string, utcOffsetSeconds int, f WeatherFilter) (SpeciesDetail, error) {
	if utcOffsetSeconds > maxUTCOffsetSeconds || utcOffsetSeconds < -maxUTCOffsetSeconds {
		utcOffsetSeconds = 0
	}
	cacheKey := fmt.Sprintf("species:detail:%s:%d:%d:%s", key, utcOffsetSeconds, s.viewGen(), f.key())
	if v, ok := s.cacheGet(cacheKey); ok {
		return v.(SpeciesDetail), nil
	}
	var d SpeciesDetail
	vis, visArgs := s.visible()
	err := s.db.QueryRow(`SELECT common_name, scientific_name FROM detections
		WHERE `+speciesCond+` AND `+vis+` ORDER BY timestamp DESC, id DESC LIMIT 1`,
		append([]any{key, key}, visArgs...)...).Scan(&d.CommonName, &d.ScientificName)
	if errors.Is(err, sql.ErrNoRows) {
		return SpeciesDetail{}, ErrNotFound
	}
	if err != nil {
		return SpeciesDetail{}, err
	}

	cond, args := s.filtered(f)
	var first, last sql.NullInt64
	err = s.db.QueryRow(`SELECT COUNT(*), MIN(timestamp), MAX(timestamp),
		COUNT(DISTINCT date(timestamp + ?, 'unixepoch'))
		FROM detections WHERE `+speciesCond+` AND `+cond,
		append([]any{utcOffsetSeconds, key, key}, args...)...).Scan(&d.Total, &first, &last, &d.Days)
	if err != nil {
		return SpeciesDetail{}, err
	}
	if first.Valid {
		at := time.Unix(first.Int64, 0).UTC()
		d.FirstSeen = &at
	}
	if last.Valid {
		at := time.Unix(last.Int64, 0).UTC()
		d.LastSeen = &at
	}
	best, err := s.DetectionsFiltered(DetectionFilter{Species: key, HasAudio: true, Sort: SortConfidence}, speciesBest, 0, f)
	if err != nil {
		return SpeciesDetail{}, err
	}
	d.Best = best.Items
	if d.Best == nil {
		d.Best = []Detection{}
	}
	s.cacheSet(cacheKey, d)
	return d, nil
}

// TopSpecies returns the most frequently detected species since the given time,
// ordered by descending count. This powers the "Top 10 species (24h)" view.
func (s *SQLiteStore) TopSpecies(since time.Time, limit int) ([]SpeciesCount, error) {
	return s.topSpecies(since, time.Time{}, limit)
}

// timeRange is the SQL condition and arguments for timestamps in
// [since, until); a zero until leaves the end open.
func timeRange(since, until time.Time) (string, []any) {
	if until.IsZero() {
		return "timestamp >= ?", []any{since.UTC().Unix()}
	}
	return "timestamp >= ? AND timestamp < ?", []any{since.UTC().Unix(), until.UTC().Unix()}
}

// topSpecies is TopSpecies limited to [since, until) (zero until: open end).
func (s *SQLiteStore) topSpecies(since, until time.Time, limit int) ([]SpeciesCount, error) {
	if limit < 1 {
		limit = 1
	}
	span, args := timeRange(since, until)
	cond, viewArgs := s.visible()
	args = append(append(args, viewArgs...), limit)
	rows, err := s.db.Query(`SELECT common_name, scientific_name, COUNT(*) AS c
		FROM detections WHERE `+span+` AND `+cond+`
		GROUP BY common_name, scientific_name
		ORDER BY c DESC, common_name ASC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SpeciesCount
	for rows.Next() {
		var sc SpeciesCount
		if err := rows.Scan(&sc.CommonName, &sc.ScientificName, &sc.Count); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// maxUTCOffsetSeconds bounds client-supplied UTC offsets (UTC-12 … UTC+14).
const maxUTCOffsetSeconds = 14 * 3600

// Statistics returns time-bucketed detection counts for the given period
// ("daily", "weekly", "monthly", "yearly"), newest bucket first.
// utcOffsetSeconds shifts the bucket boundaries into the viewer's local time
// (e.g. +7200 for CEST): with plain UTC buckets, detections between midnight
// and 2 a.m. in Germany landed on the previous day. Weekly buckets start on
// weekStart (time.Monday, or time.Sunday for US formats, F-49; any other day
// counts as Monday) and are labelled with that day ("2026-10-19"); the client
// derives the ISO week number from it. Results are cached per period,
// offset, week start and weather filter for statsCacheTTL and invalidated on
// write/delete (weather writes included).
func (s *SQLiteStore) Statistics(period string, utcOffsetSeconds int, weekStart time.Weekday, f WeatherFilter) ([]StatsBucket, error) {
	period = normalizePeriod(period)
	if utcOffsetSeconds > maxUTCOffsetSeconds || utcOffsetSeconds < -maxUTCOffsetSeconds {
		utcOffsetSeconds = 0
	}
	if weekStart != time.Sunday {
		weekStart = time.Monday
	}
	key := fmt.Sprintf("stats:%s:%d:%d:%d:%s", period, utcOffsetSeconds, weekStart, s.viewGen(), f.key())
	if v, ok := s.cacheGet(key); ok {
		return v.([]StatsBucket), nil
	}

	// The bucket label of each offset-shifted unix timestamp. A week is the
	// date of its first day: go back six days, then forward to the next
	// weekStart (SQLite's "weekday N" keeps a date that already is one).
	var bucket string
	switch period {
	case "weekly":
		bucket = fmt.Sprintf(`date(timestamp + ?, 'unixepoch', '-6 days', 'weekday %d')`, int(weekStart))
	case "monthly":
		bucket = `strftime('%Y-%m', timestamp + ?, 'unixepoch')`
	case "yearly":
		bucket = `strftime('%Y', timestamp + ?, 'unixepoch')`
	default: // daily
		bucket = `strftime('%Y-%m-%d', timestamp + ?, 'unixepoch')`
	}

	cond, viewArgs := s.filtered(f)
	rows, err := s.db.Query(`SELECT `+bucket+` AS bucket,
		COUNT(*) AS c,
		COUNT(DISTINCT `+speciesIdentitySQL+`) AS species,
		MIN(timestamp) AS start
		FROM detections WHERE `+cond+`
		GROUP BY bucket
		ORDER BY start DESC`, append([]any{utcOffsetSeconds}, viewArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StatsBucket
	for rows.Next() {
		var (
			b     StatsBucket
			start int64
		)
		if err := rows.Scan(&b.Label, &b.Count, &b.Species, &start); err != nil {
			return nil, err
		}
		b.Start = time.Unix(start, 0).UTC()
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.cacheSet(key, out)
	return out, nil
}

// SpeciesActivity is one species' detections in a time range: the total,
// the count per local hour of day (0–23) for the activity sparklines (F-20)
// and the earliest detection in the range (F-76).
type SpeciesActivity struct {
	CommonName     string    `json:"commonName"`
	ScientificName string    `json:"scientificName"`
	Count          int       `json:"count"`
	Hours          [24]int   `json:"hours"`
	First          time.Time `json:"first"`
}

// SpeciesActivityRange counts the visible detections in [from, to) per
// species and hour of day, the hour taken from the timestamp shifted by
// utcOffsetSeconds (the viewer's local time, like Statistics). First is the
// species' earliest detection in the range. Species are ordered by count
// descending. Cached like the statistics.
func (s *SQLiteStore) SpeciesActivityRange(from, to time.Time, utcOffsetSeconds int, f WeatherFilter) ([]SpeciesActivity, error) {
	if utcOffsetSeconds > maxUTCOffsetSeconds || utcOffsetSeconds < -maxUTCOffsetSeconds {
		utcOffsetSeconds = 0
	}
	key := fmt.Sprintf("activity:%d:%d:%d:%d:%s", from.Unix(), to.Unix(), utcOffsetSeconds, s.viewGen(), f.key())
	if v, ok := s.cacheGet(key); ok {
		return v.([]SpeciesActivity), nil
	}
	cond, viewArgs := s.filtered(f)
	args := append([]any{utcOffsetSeconds, from.UTC().Unix(), to.UTC().Unix()}, viewArgs...)
	rows, err := s.db.Query(`SELECT common_name, scientific_name,
		CAST(strftime('%H', timestamp + ?, 'unixepoch') AS INTEGER) AS hour, COUNT(*), MIN(timestamp)
		FROM detections WHERE timestamp >= ? AND timestamp < ? AND `+cond+`
		GROUP BY common_name, scientific_name, hour`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	index := map[[2]string]int{}
	var out []SpeciesActivity
	for rows.Next() {
		var (
			common, scientific string
			hour, count        int
			first              int64
		)
		if err := rows.Scan(&common, &scientific, &hour, &count, &first); err != nil {
			return nil, err
		}
		k := [2]string{common, scientific}
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, SpeciesActivity{CommonName: common, ScientificName: scientific})
		}
		out[i].Count += count
		// The species' first detection is the earliest of its hours.
		if at := time.Unix(first, 0).UTC(); out[i].First.IsZero() || at.Before(out[i].First) {
			out[i].First = at
		}
		if hour >= 0 && hour < 24 {
			out[i].Hours[hour] += count
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].CommonName < out[j].CommonName
	})
	s.cacheSet(key, out)
	return out, nil
}

// Summary is the home page's "today" overview: totals of a time range, its
// most frequent species and the latest detection.
type Summary struct {
	Since      time.Time      `json:"since"`
	Detections int            `json:"detections"`
	Species    int            `json:"species"`
	Top        []SpeciesCount `json:"top"`
	Latest     *Detection     `json:"latest"`
}

// Summary aggregates detections in [since, until) (the client passes its
// local midnight, so "today" follows the viewer's time zone). A zero until
// leaves the end open; with an end the home page compares today with
// yesterday up to the same time of day. Latest is the newest detection
// overall, whatever the range, so the page can say "last bird: 2 days ago"
// on a quiet day. Cached like the statistics.
func (s *SQLiteStore) Summary(since, until time.Time, topN int) (Summary, error) {
	if topN < 1 {
		topN = 3
	}
	end := "open"
	if !until.IsZero() {
		end = strconv.FormatInt(until.Unix(), 10)
	}
	key := fmt.Sprintf("summary:%d:%s:%d:%d", since.Unix(), end, topN, s.viewGen())
	if v, ok := s.cacheGet(key); ok {
		return v.(Summary), nil
	}
	out := Summary{Since: since.UTC(), Top: []SpeciesCount{}}
	span, args := timeRange(since, until)
	cond, viewArgs := s.visible()
	if err := s.db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT `+speciesIdentitySQL+`)
		FROM detections WHERE `+span+` AND `+cond, append(args, viewArgs...)...).Scan(&out.Detections, &out.Species); err != nil {
		return Summary{}, err
	}
	top, err := s.topSpecies(since, until, topN)
	if err != nil {
		return Summary{}, err
	}
	if top != nil {
		out.Top = top
	}
	latest, err := s.RecentDetections(1)
	if err != nil {
		return Summary{}, err
	}
	if len(latest) > 0 {
		out.Latest = &latest[0]
	}
	s.cacheSet(key, out)
	return out, nil
}

// ReportSpecies is one species of the tester report (F-84): how often it
// was heard and how sure BirdNET was, to judge false detections.
type ReportSpecies struct {
	CommonName     string  `json:"commonName"`
	ScientificName string  `json:"scientificName"`
	Count          int     `json:"count"`
	MeanConfidence float64 `json:"meanConfidence"`
	MaxConfidence  float64 `json:"maxConfidence"`
}

// DetectionReport is the detection part of the tester report (F-84), over
// the visible detections (what the tester sees in the app).
type DetectionReport struct {
	Total         int             `json:"total"`
	Last24h       int             `json:"last24h"`
	Last7d        int             `json:"last7d"`
	Species7d     int             `json:"species7d"`
	Top7d         []ReportSpecies `json:"top7d"`
	First         *time.Time      `json:"first,omitempty"`
	Latest        *time.Time      `json:"latest,omitempty"`
	DatabaseBytes int64           `json:"databaseBytes"`
}

// DetectionReport aggregates the detections for the tester report: counts
// for all time, the last 24 hours and 7 days, and the topN species of the
// last 7 days with mean and best confidence. Read only on demand (button
// press), so it is not cached; every query uses the timestamp index or one
// pass over the table.
func (s *SQLiteStore) DetectionReport(now time.Time, topN int) (DetectionReport, error) {
	if topN < 1 {
		topN = 1
	}
	out := DetectionReport{Top7d: []ReportSpecies{}}
	cond, viewArgs := s.visible()
	var first, latest sql.NullInt64
	if err := s.db.QueryRow(`SELECT COUNT(*), MIN(timestamp), MAX(timestamp) FROM detections WHERE `+cond,
		viewArgs...).Scan(&out.Total, &first, &latest); err != nil {
		return DetectionReport{}, err
	}
	if first.Valid {
		t := time.Unix(first.Int64, 0).UTC()
		out.First = &t
	}
	if latest.Valid {
		t := time.Unix(latest.Int64, 0).UTC()
		out.Latest = &t
	}
	day, week := now.Add(-24*time.Hour).UTC().Unix(), now.Add(-7*24*time.Hour).UTC().Unix()
	if err := s.db.QueryRow(`SELECT COALESCE(SUM(timestamp >= ?), 0), COUNT(*), COUNT(DISTINCT `+speciesIdentitySQL+`)
		FROM detections WHERE timestamp >= ? AND `+cond, append([]any{day, week}, viewArgs...)...).
		Scan(&out.Last24h, &out.Last7d, &out.Species7d); err != nil {
		return DetectionReport{}, err
	}
	rows, err := s.db.Query(`SELECT common_name, scientific_name, COUNT(*) AS c, AVG(confidence), MAX(confidence)
		FROM detections WHERE timestamp >= ? AND `+cond+`
		GROUP BY common_name, scientific_name
		ORDER BY c DESC, common_name ASC LIMIT ?`, append(append([]any{week}, viewArgs...), topN)...)
	if err != nil {
		return DetectionReport{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var r ReportSpecies
		if err := rows.Scan(&r.CommonName, &r.ScientificName, &r.Count, &r.MeanConfidence, &r.MaxConfidence); err != nil {
			return DetectionReport{}, err
		}
		out.Top7d = append(out.Top7d, r)
	}
	if err := rows.Err(); err != nil {
		return DetectionReport{}, err
	}
	var pages, pageSize int64
	if s.db.QueryRow(`PRAGMA page_count`).Scan(&pages) == nil && s.db.QueryRow(`PRAGMA page_size`).Scan(&pageSize) == nil {
		out.DatabaseBytes = pages * pageSize
	}
	return out, nil
}

// RecordDay is a local day ("YYYY-MM-DD") and its number of detections.
type RecordDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// RecordSpeciesDay is a local day ("YYYY-MM-DD") and its number of species.
type RecordSpeciesDay struct {
	Date    string `json:"date"`
	Species int    `json:"species"`
}

// RecordHour is a local hour of day (0–23) and its number of detections.
type RecordHour struct {
	Hour  int `json:"hour"`
	Count int `json:"count"`
}

// Records are the station's best values (F-78). The three pointers are nil
// (JSON null) while there is nothing to report.
type Records struct {
	SpeciesTotal  int               `json:"speciesTotal"`
	DaysActive    int               `json:"daysActive"`
	BusiestDay    *RecordDay        `json:"busiestDay"`
	RichestDay    *RecordSpeciesDay `json:"richestDay"`
	CurrentStreak int               `json:"currentStreak"`
	LongestStreak int               `json:"longestStreak"`
	BusiestHour   *RecordHour       `json:"busiestHour"`
}

// recordsHourWindow is the range the busiest hour is taken from.
const recordsHourWindow = 30 * 24 * time.Hour

// Records returns the station's best values over all visible detections,
// days and hours in the viewer's local time (utcOffsetSeconds, like
// Statistics). No weather filter: records belong to the station. Cached like
// the statistics.
func (s *SQLiteStore) Records(utcOffsetSeconds int) (Records, error) {
	if utcOffsetSeconds > maxUTCOffsetSeconds || utcOffsetSeconds < -maxUTCOffsetSeconds {
		utcOffsetSeconds = 0
	}
	key := fmt.Sprintf("records:%d:%d", utcOffsetSeconds, s.viewGen())
	if v, ok := s.cacheGet(key); ok {
		return v.(Records), nil
	}
	out, err := s.recordsAt(utcOffsetSeconds, time.Now())
	if err != nil {
		return Records{}, err
	}
	s.cacheSet(key, out)
	return out, nil
}

// recordsAt is Records for a given "now" (uncached; utcOffsetSeconds already
// bounded). A streak is a run of consecutive local days with at least one
// detection; the current one ends today or yesterday, so a today without a
// detection yet does not break it. On a tie the earlier day keeps the record.
func (s *SQLiteStore) recordsAt(utcOffsetSeconds int, now time.Time) (Records, error) {
	var out Records
	days, err := s.Statistics("daily", utcOffsetSeconds, time.Monday, WeatherFilter{})
	if err != nil {
		return Records{}, err
	}
	if len(days) == 0 {
		return out, nil
	}
	out.DaysActive = len(days)

	const layout = "2006-01-02"
	var (
		run     int       // length of the run that ends at the previous (newer) day
		prev    time.Time // that day
		newest  time.Time
		current int // the run that starts at the newest day
	)
	for i, d := range days { // newest first
		if out.BusiestDay == nil || d.Count >= out.BusiestDay.Count {
			out.BusiestDay = &RecordDay{Date: d.Label, Count: d.Count}
		}
		if out.RichestDay == nil || d.Species >= out.RichestDay.Species {
			out.RichestDay = &RecordSpeciesDay{Date: d.Label, Species: d.Species}
		}
		day, err := time.Parse(layout, d.Label)
		if err != nil {
			return Records{}, fmt.Errorf("daily bucket label %q: %w", d.Label, err)
		}
		if i == 0 {
			newest = day
		}
		if i > 0 && prev.AddDate(0, 0, -1).Equal(day) {
			run++
		} else {
			if i > 0 && current == 0 {
				current = run // the newest run just ended
			}
			run = 1
		}
		prev = day
		if run > out.LongestStreak {
			out.LongestStreak = run
		}
	}
	if current == 0 {
		current = run // one single run
	}
	local := now.UTC().Add(time.Duration(utcOffsetSeconds) * time.Second)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if !newest.Before(today.AddDate(0, 0, -1)) {
		out.CurrentStreak = current
	}

	cond, viewArgs := s.visible()
	if err := s.db.QueryRow(`SELECT COUNT(DISTINCT `+speciesIdentitySQL+`)
		FROM detections WHERE `+cond, viewArgs...).Scan(&out.SpeciesTotal); err != nil {
		return Records{}, err
	}

	// The timestamp condition keeps this to the index range of the last days.
	args := append([]any{utcOffsetSeconds, now.Add(-recordsHourWindow).UTC().Unix()}, viewArgs...)
	var hour RecordHour
	err = s.db.QueryRow(`SELECT CAST(strftime('%H', timestamp + ?, 'unixepoch') AS INTEGER) AS hour, COUNT(*) AS c
		FROM detections WHERE timestamp >= ? AND `+cond+`
		GROUP BY hour ORDER BY c DESC, hour ASC LIMIT 1`, args...).Scan(&hour.Hour, &hour.Count)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return Records{}, err
	default:
		out.BusiestHour = &hour
	}
	return out, nil
}

// GetByID returns a single detection by id.
func (s *SQLiteStore) GetByID(id int64) (Detection, error) {
	rows, err := s.db.Query(`SELECT `+detectionColumns+` FROM detections WHERE id = ?`, id)
	if err != nil {
		return Detection{}, err
	}
	defer rows.Close()
	items, err := scanDetections(rows)
	if err != nil {
		return Detection{}, err
	}
	if len(items) == 0 {
		return Detection{}, ErrNotFound
	}
	return items[0], nil
}

// Delete removes a detection row. It returns the audio path the row
// referenced only when no other detection still uses that file, so the
// caller may delete it; species detected in the same analysis window share
// one clip (retainSegments). Returns ErrNotFound if absent.
func (s *SQLiteStore) Delete(id int64) (string, error) {
	path, err := s.detachAudio(id, `DELETE FROM detections WHERE id = ?`)
	if err != nil {
		return "", err
	}
	s.invalidateCache()
	return path, nil
}

// ClearAudio nulls the audio_path for a detection (keeping the record). Like
// Delete, it returns the previous path only when the file is no longer
// referenced by any other detection.
func (s *SQLiteStore) ClearAudio(id int64) (string, error) {
	return s.detachAudio(id, `UPDATE detections SET audio_path = NULL WHERE id = ?`)
}

// detachAudio runs stmt (which drops row id's audio reference) in one
// transaction and reports the row's former audio path if it is now orphaned,
// or "" if the row had none or another detection still references the file.
func (s *SQLiteStore) detachAudio(id int64, stmt string) (string, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var audio sql.NullString
	if err := tx.QueryRow(`SELECT audio_path FROM detections WHERE id = ?`, id).Scan(&audio); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if _, err := tx.Exec(stmt, id); err != nil {
		return "", err
	}
	path := ""
	if audio.Valid && audio.String != "" {
		var refs int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM detections WHERE audio_path = ?`, audio.String).Scan(&refs); err != nil {
			return "", err
		}
		if refs == 0 {
			path = audio.String
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return path, nil
}

// DeleteSpecies removes every detection of the given species, matched like
// DetectionsBySpecies (scientific name, or common name for rows without
// one). It returns the removed row ids (for cached spectrograms) and the
// audio files no other detection references any more, so the caller can
// delete them.
func (s *SQLiteStore) DeleteSpecies(keys []string) ([]int64, []string, error) {
	if len(keys) == 0 {
		return nil, nil, nil
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")
	where := `scientific_name IN (` + in + `) OR (scientific_name = '' AND common_name IN (` + in + `))`
	args := make([]any, 0, 2*len(keys))
	for _, k := range keys {
		args = append(args, k)
	}
	args = append(args, args...)

	tx, err := s.db.Begin()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT id, audio_path FROM detections WHERE `+where, args...)
	if err != nil {
		return nil, nil, err
	}
	var ids []int64
	paths := map[string]bool{}
	for rows.Next() {
		var (
			id    int64
			audio sql.NullString
		)
		if err := rows.Scan(&id, &audio); err != nil {
			rows.Close()
			return nil, nil, err
		}
		ids = append(ids, id)
		if audio.Valid && audio.String != "" {
			paths[audio.String] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(`DELETE FROM detections WHERE `+where, args...); err != nil {
		return nil, nil, err
	}
	var orphans []string
	for p := range paths {
		var refs int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM detections WHERE audio_path = ?`, p).Scan(&refs); err != nil {
			return nil, nil, err
		}
		if refs == 0 {
			orphans = append(orphans, p)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	s.invalidateCache()
	return ids, orphans, nil
}

// AudioClip is per-clip metadata used by the retention janitor to order
// evictions: the newest detection time and best confidence on that clip.
type AudioClip struct {
	Path          string
	NewestUnix    int64
	MaxConfidence float64
	// Species on this clip (scientific, else common name) — the janitor
	// keeps the newest clip of every species until last.
	Species []string
}

// AudioClips returns one row per distinct stored audio file with its newest
// detection timestamp, best confidence and the species heard on it.
func (s *SQLiteStore) AudioClips() ([]AudioClip, error) {
	rows, err := s.db.Query(`SELECT audio_path, MAX(timestamp), MAX(confidence),
		GROUP_CONCAT(DISTINCT ` + speciesIdentitySQL + `)
		FROM detections
		WHERE audio_path IS NOT NULL AND audio_path <> ''
		GROUP BY audio_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AudioClip
	for rows.Next() {
		var (
			c       AudioClip
			species sql.NullString
		)
		if err := rows.Scan(&c.Path, &c.NewestUnix, &c.MaxConfidence, &species); err != nil {
			return nil, err
		}
		if species.String != "" {
			c.Species = strings.Split(species.String, ",")
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// IDsWithAudio reports which of the given detections still reference a
// recording. The web layer uses it to prune its spectrogram cache.
func (s *SQLiteStore) IDsWithAudio(ids []int64) (map[int64]bool, error) {
	const chunk = 500 // well below SQLite's bound-parameter limit
	out := make(map[int64]bool, len(ids))
	for start := 0; start < len(ids); start += chunk {
		part := ids[start:min(start+chunk, len(ids))]
		args := make([]any, len(part))
		for i, id := range part {
			args[i] = id
		}
		in := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		rows, err := s.db.Query(`SELECT id FROM detections
			WHERE audio_path IS NOT NULL AND audio_path <> '' AND id IN (`+in+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			out[id] = true
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ClearAudioByPath nulls audio_path for every row referencing a given file
// and marks the rows as evicted. Used by the retention janitor after it
// deletes the file from disk.
func (s *SQLiteStore) ClearAudioByPath(path string) error {
	if path == "" {
		return nil
	}
	_, err := s.db.Exec(`UPDATE detections SET audio_path = NULL, audio_evicted = 1 WHERE audio_path = ?`, path)
	return err
}

func (s *SQLiteStore) cacheGet(key string) (any, bool) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	e, ok := s.cache[key]
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.value, true
}

func (s *SQLiteStore) cacheSet(key string, value any) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	s.cache[key] = cacheEntry{value: value, expires: time.Now().Add(statsCacheTTL)}
}

func (s *SQLiteStore) invalidateCache() {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	s.cache = make(map[string]cacheEntry)
}

func clampPage(limit, offset int) (int, int) {
	if limit < 1 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func normalizePeriod(period string) string {
	switch period {
	case "weekly", "monthly", "yearly", "daily":
		return period
	default:
		return "daily"
	}
}
