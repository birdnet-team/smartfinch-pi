package birdnet

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifyTaxon(t *testing.T) {
	cases := map[string]TaxonGroup{
		"Garrulus glandarius":  GroupBird, // Eichelhäher
		"Bubo bubo":            GroupBird, // Uhu
		"Turdus merula":        GroupBird,
		"Podargus strigoides":  GroupBird, // Tawny Frogmouth — "Frog" in the name, still a bird
		"Merops apiaster":      GroupBird, // European Bee-eater
		"Siren":                GroupNoise,
		"Engine":               GroupNoise,
		"Power tools":          GroupNoise,
		"Human vocal":          GroupHuman,
		"Dog":                  GroupMammal,
		"Canis lupus":          GroupMammal,
		"Lithobates clamitans": GroupAmphibian, // Green Frog
		"Pseudacris crucifer":  GroupAmphibian,
		"Oecanthus fultoni":    GroupInsect,
		"Apis mellifera":       GroupInsect,
		"":                     GroupBird,
	}
	for name, want := range cases {
		if got := ClassifyTaxon(name); got != want {
			t.Errorf("ClassifyTaxon(%q) = %s, want %s", name, got, want)
		}
	}
}

func TestGroupFilterNeverKeepsHumanOrNoise(t *testing.T) {
	all := GroupFilter{Mammals: true, Insects: true, Amphibians: true}
	if all.Keeps(GroupHuman) || all.Keeps(GroupNoise) {
		t.Fatal("human and noise classes must never be kept")
	}
	none := GroupFilter{}
	if !none.Keeps(GroupBird) || none.Keeps(GroupMammal) || none.Keeps(GroupInsect) || none.Keeps(GroupAmphibian) {
		t.Fatal("default filter must keep birds only")
	}
}

// The tables must match the real label set: no typos, and every listed
// genus consists of non-birds only. The German label file only translates
// birds, so a non-bird's German name equals its English one. The model files
// are not in git; the test runs where they are present (developer machines).
func TestTaxonTablesMatchBirdNETLabels(t *testing.T) {
	dir := filepath.Join("..", "..", "data", "BirdNET_v2.4_tflite_fp16", "labels")
	en := readLabels(t, filepath.Join(dir, "en_us.txt"))
	de := readLabels(t, filepath.Join(dir, "de.txt"))
	if en == nil || de == nil {
		t.Skip("BirdNET label files not present")
	}

	for name := range labelGroups {
		if _, ok := en[name]; !ok {
			t.Errorf("labelGroups entry %q is not a BirdNET class", name)
		}
	}
	seen := map[string]bool{}
	for sci, common := range en {
		genus, _, _ := strings.Cut(sci, " ")
		if _, listed := genusGroups[genus]; !listed {
			continue
		}
		seen[genus] = true
		if de[sci] != common {
			t.Errorf("%s (%s) has a German name %q — looks like a bird, not a non-bird genus", sci, common, de[sci])
		}
	}
	for genus := range genusGroups {
		if !seen[genus] {
			t.Errorf("genusGroups entry %q matches no BirdNET class", genus)
		}
	}
}

// readLabels returns scientific → common name, or nil if the file is missing.
func readLabels(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sci, common, _ := strings.Cut(strings.TrimSpace(sc.Text()), "_")
		if sci != "" {
			out[sci] = common
		}
	}
	return out
}
