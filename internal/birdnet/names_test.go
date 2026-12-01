package birdnet

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeLabels(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// F-31: names come from the label files by scientific name; whatever is
// missing (language, file, species) keeps the stored name.
func TestSpeciesNamesResolveByScientificName(t *testing.T) {
	dir := t.TempDir()
	writeLabels(t, dir, "de.txt", "Turdus merula_Amsel\r\nParus major_Kohlmeise\n\nbroken line\n")
	writeLabels(t, dir, "en_us.txt", "Turdus merula_Eurasian Blackbird\nParus major_Great Tit\n")
	names := NewSpeciesNames(dir, log.New(io.Discard, "", 0))

	en := names.Table("en")
	if got := en.Name("Turdus merula", "Amsel"); got != "Eurasian Blackbird" {
		t.Errorf("en name %q", got)
	}
	if got := names.Table("de").Name("Parus major", "Great Tit"); got != "Kohlmeise" {
		t.Errorf("de name %q (CRLF or blank lines not handled?)", got)
	}
	if got := en.Name("Pica pica", "Elster"); got != "Elster" {
		t.Errorf("unknown species: %q, want stored name", got)
	}
	if got := names.Table("fr").Name("Turdus merula", "Amsel"); got != "Amsel" {
		t.Errorf("unknown language: %q, want stored name", got)
	}
	var none *SpeciesNames
	if got := none.Table("en").Name("Turdus merula", "Amsel"); got != "Amsel" || none.Available("en") {
		t.Errorf("nil lookup: %q", got)
	}
}

// A Pi whose sidecar was installed with only de.txt shows stored names in
// English mode; once en_us.txt is installed, the names appear without an
// app restart (after the retry interval).
func TestSpeciesNamesMissingFileIsRetried(t *testing.T) {
	dir := t.TempDir()
	names := NewSpeciesNames(dir, log.New(io.Discard, "", 0))
	if names.Available("en") || names.Table("en") != nil {
		t.Fatal("en reported without a label file")
	}
	writeLabels(t, dir, "en_us.txt", "Turdus merula_Eurasian Blackbird\n")
	if !names.Available("en") {
		t.Fatal("Available must see the new file")
	}
	if names.Table("en") != nil {
		t.Fatal("missing file looked up again before the retry interval")
	}
	names.missing["en"] = time.Now().Add(-2 * speciesNamesRetry)
	if got := names.Table("en").Name("Turdus merula", "Amsel"); got != "Eurasian Blackbird" {
		t.Fatalf("after retry: %q", got)
	}
}

// Available only checks for the file: the settings page asks for both
// languages, which must not load a table nobody uses.
func TestSpeciesNamesAvailableDoesNotLoad(t *testing.T) {
	dir := t.TempDir()
	writeLabels(t, dir, "de.txt", "Turdus merula_Amsel\n")
	writeLabels(t, dir, "en_uk.txt", "Turdus merula_Common Blackbird\n")
	names := NewSpeciesNames(dir, log.New(io.Discard, "", 0))
	if !names.Available("de") || !names.Available("en") {
		t.Fatal("installed languages not reported")
	}
	if len(names.tables) != 0 {
		t.Fatalf("Available loaded tables: %v", names.tables)
	}
	// en_uk is the fallback when en_us is not installed.
	if got := names.Table("en").Name("Turdus merula", ""); got != "Common Blackbird" {
		t.Fatalf("en_uk fallback: %q", got)
	}
}
