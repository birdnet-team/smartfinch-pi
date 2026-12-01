package birdnet

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseDetectionsCSV(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result.csv")
	content := "species_name,confidence\n" +
		"Poecile atricapillus_Black-capped Chickadee,0.91\n" +
		"Corvus corax_Common Raven,0.40\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write csv: %v", err)
	}
	now := time.Unix(100, 0).UTC()
	dets, err := parseDetectionsCSV(path, "hw:1,0", now, 0.5)
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(dets) != 1 {
		t.Fatalf("expected 1 detection, got %d", len(dets))
	}
	if dets[0].ScientificName != "Poecile atricapillus" {
		t.Fatalf("unexpected scientific name: %q", dets[0].ScientificName)
	}
	if dets[0].CommonName != "Black-capped Chickadee" {
		t.Fatalf("unexpected common name: %q", dets[0].CommonName)
	}
	if dets[0].SourceID != "hw:1,0" {
		t.Fatalf("unexpected source id: %q", dets[0].SourceID)
	}
}

func TestSplitSpecies(t *testing.T) {
	sci, common := splitSpecies("Corvus corax_Common Raven")
	if sci != "Corvus corax" || common != "Common Raven" {
		t.Fatalf("unexpected species split: %q %q", sci, common)
	}
}
