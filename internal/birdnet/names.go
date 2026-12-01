package birdnet

import (
	"bufio"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SpeciesNames maps scientific names to common names in a display language
// (F-31). The names come from the BirdNET label files the sidecar ships with
// ("Scientific_Common" per line, same order and names as the model), so the
// lookup works for every class the model knows. Detections store the
// sidecar's common name; resolving by scientific name at read time renames
// stored detections too, without touching the database. A missing file or
// species falls back to the stored name.
//
// A label file is read on first use and kept in memory (~6500 entries,
// well under 1 MB per language).
type SpeciesNames struct {
	dir    string
	logger *log.Logger

	mu     sync.Mutex
	tables map[string]SpeciesNameTable
	// missing remembers when a language's file was not found, so a request
	// burst does not hit the SD card; the file is looked for again after
	// speciesNamesRetry (installed later without restarting the app).
	missing map[string]time.Time

	// catalog is the search catalog (F-26, catalog.go), built on first use
	// from the tables with catalogDE/catalogEN entries; guarded by catalogMu.
	catalogMu sync.Mutex
	catalog   *Catalog
	catalogDE int
	catalogEN int
}

// speciesLabelFiles lists the label files per display language, in order of
// preference. English is US English, like the UI (F-30).
var speciesLabelFiles = map[string][]string{
	"de": {"de.txt"},
	"en": {"en_us.txt", "en_uk.txt"},
}

const speciesNamesRetry = time.Minute

// SpeciesNameTable is one language's lookup; a nil table resolves nothing.
type SpeciesNameTable map[string]string

// Name returns the common name of scientificName, or fallback (the stored
// name) when the species is not in the table.
func (t SpeciesNameTable) Name(scientificName, fallback string) string {
	if name, ok := t[scientificName]; ok && name != "" {
		return name
	}
	return fallback
}

// NewSpeciesNames reads label files from dir (e.g. the sidecar's
// model/labels directory).
func NewSpeciesNames(dir string, logger *log.Logger) *SpeciesNames {
	if logger == nil {
		logger = log.New(os.Stderr, "", log.LstdFlags)
	}
	return &SpeciesNames{
		dir:     dir,
		logger:  logger,
		tables:  map[string]SpeciesNameTable{},
		missing: map[string]time.Time{},
	}
}

// Table returns the names for lang, loading its label file on first use.
// It is nil when the language is unknown or its file is not installed.
func (n *SpeciesNames) Table(lang string) SpeciesNameTable {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if t, ok := n.tables[lang]; ok {
		return t
	}
	if at, ok := n.missing[lang]; ok && time.Since(at) < speciesNamesRetry {
		return nil
	}
	files, ok := speciesLabelFiles[lang]
	if !ok {
		return nil
	}
	for _, name := range files {
		t, err := readSpeciesLabels(filepath.Join(n.dir, name))
		if err == nil && len(t) > 0 {
			n.tables[lang] = t
			delete(n.missing, lang)
			return t
		}
		if err != nil && !os.IsNotExist(err) {
			n.logger.Printf("warning: species names %s: %v", name, err)
		}
	}
	if _, logged := n.missing[lang]; !logged {
		n.logger.Printf("info: no species names for %q in %s; showing stored names", lang, n.dir)
	}
	n.missing[lang] = time.Now()
	return nil
}

// Available reports whether names for lang are installed. It only checks
// for the file, so asking does not load a language nobody uses.
func (n *SpeciesNames) Available(lang string) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	_, loaded := n.tables[lang]
	n.mu.Unlock()
	if loaded {
		return true
	}
	for _, name := range speciesLabelFiles[lang] {
		if info, err := os.Stat(filepath.Join(n.dir, name)); err == nil && info.Size() > 0 {
			return true
		}
	}
	return false
}

// readSpeciesLabels parses a BirdNET label file like the sidecar does
// (split at the first "_"); lines without one are skipped.
func readSpeciesLabels(path string) (SpeciesNameTable, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	t := SpeciesNameTable{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sci, common, ok := strings.Cut(strings.TrimSpace(sc.Text()), "_")
		if !ok || sci == "" || common == "" {
			continue
		}
		t[sci] = common
	}
	return t, sc.Err()
}
