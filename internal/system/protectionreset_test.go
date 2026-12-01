package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConsumeResetFilesRemovesEveryResetFile(t *testing.T) {
	firmware, boot := t.TempDir(), t.TempDir()
	for _, path := range []string{
		filepath.Join(firmware, "smartfinch-reset.txt"), // as Windows saves it
		filepath.Join(boot, "smartfinch-reset"),
		filepath.Join(boot, "config.txt"), // untouched
	} {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	found, err := ConsumeResetFiles([]string{firmware, boot})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("found %v, want both reset files", found)
	}
	for _, path := range found {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", path)
		}
	}
	if _, err := os.Stat(filepath.Join(boot, "config.txt")); err != nil {
		t.Fatalf("other boot file removed: %v", err)
	}

	// The next start finds nothing.
	if found, err := ConsumeResetFiles([]string{firmware, boot}); err != nil || len(found) != 0 {
		t.Fatalf("second run: %v %v", found, err)
	}
}

func TestConsumeResetFilesIgnoresDirectoriesAndMissingDirs(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "smartfinch-reset"), 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := ConsumeResetFiles([]string{dir, filepath.Join(dir, "missing")})
	if err != nil || len(found) != 0 {
		t.Fatalf("got %v %v, want nothing", found, err)
	}
}
