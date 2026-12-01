package birdnet

import (
	"errors"
	"time"
)

// ErrNotFound is returned by repository reads when no row matches.
var ErrNotFound = errors.New("detection not found")

// DetectionPersister abstracts detection storage so the write path is
// decoupled from the concrete backend (SQLite in production, no-op in tests).
type DetectionPersister interface {
	// Write persists a detection. Implementations should be non-blocking.
	Write(d Detection) error
	// Close flushes pending writes and releases resources.
	Close() error
}

// DetectionRepository is the read/delete side of detection storage used by the
// web layer. SQLiteStore implements it; keeping it an interface lets the API
// layer stay decoupled from the concrete backend.
type DetectionRepository interface {
	RecentDetections(limit int) ([]Detection, error)
	DetectionsBySpecies(key string, limit, offset int, f WeatherFilter) (Page, error)
	DetectionsFiltered(q DetectionFilter, limit, offset int, f WeatherFilter) (Page, error)
	AllSpecies(from, to time.Time, f WeatherFilter) ([]SpeciesCount, error)
	SpeciesDetail(key string, utcOffsetSeconds int, f WeatherFilter) (SpeciesDetail, error)
	StoredSpecies() ([]SpeciesCount, error)
	TopSpecies(since time.Time, limit int) ([]SpeciesCount, error)
	Statistics(period string, utcOffsetSeconds int, weekStart time.Weekday, f WeatherFilter) ([]StatsBucket, error)
	SpeciesActivityRange(from, to time.Time, utcOffsetSeconds int, f WeatherFilter) ([]SpeciesActivity, error)
	Summary(since, until time.Time, topN int) (Summary, error)
	Records(utcOffsetSeconds int) (Records, error)
	DetectionReport(now time.Time, topN int) (DetectionReport, error)
	GetByID(id int64) (Detection, error)
	Delete(id int64) (string, error)
	ClearAudio(id int64) (string, error)
	DeleteSpecies(keys []string) (ids []int64, orphanAudio []string, err error)
	IDsWithAudio(ids []int64) (map[int64]bool, error)
}

// WeatherRepository stores the per-day weather entries (F-47).
type WeatherRepository interface {
	WeatherDays(from, to string) ([]WeatherDay, error)
	SetWeather(day WeatherDay) (WeatherDay, error)
	DeleteWeather(date string) error
}

// NoOpPersister discards detections. Used as a fallback when persistence is
// unavailable or explicitly disabled.
type NoOpPersister struct{}

func (n *NoOpPersister) Write(d Detection) error { return nil }
func (n *NoOpPersister) Close() error            { return nil }
