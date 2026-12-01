package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Principle 4 in documentation/architecture.md §2: programs that change or
// use the OS (nmcli, hostnamectl, systemctl, arecord, ...) are started only
// from internal/system and internal/audio. The one exception is the external
// analysis command (SMARTFINCH_BIRDNET_CMD) in internal/birdnet/io.go: it is
// an analysis backend like the sidecar, not an OS action.
func TestProcessesStartOnlyBehindTheOSBoundary(t *testing.T) {
	allowed := func(path string) bool {
		return strings.HasPrefix(path, "internal/system/") ||
			strings.HasPrefix(path, "internal/audio/") ||
			path == "internal/birdnet/io.go"
	}
	starts := regexp.MustCompile(`"os/exec"|\bos\.StartProcess\b|\bsyscall\.(Exec|ForkExec|StartProcess)\b`)

	var files []string
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, matches...)
	err = filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".go") {
			files = append(files, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	scanned := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		scanned++
		src, err := os.ReadFile(filepath.FromSlash(path))
		if err != nil {
			t.Fatal(err)
		}
		if m := starts.Find(src); m != nil && !allowed(path) {
			t.Errorf("%s starts a process (%s): only internal/system and internal/audio may (documentation/architecture.md §2, principle 4)", path, m)
		}
		// The exception covers the analysis command only, not ALSA.
		if strings.HasPrefix(path, "internal/birdnet/") && strings.Contains(string(src), `"arecord"`) {
			t.Errorf("%s starts arecord: recording belongs in internal/audio", path)
		}
	}
	if scanned == 0 {
		t.Fatal("no source files found")
	}
}
