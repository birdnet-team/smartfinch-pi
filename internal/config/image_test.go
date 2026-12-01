package config

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The SD image ships with the default device name as OS hostname. If the two
// drift apart, a new device is reachable under the image's name only until
// the wizard renames it to the configured default.
func TestImageHostnameIsDefault(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "deploy", "image", "build-image.sh"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^hostname="([^"]*)"$`).FindSubmatch(data)
	if m == nil {
		t.Fatal(`build-image.sh has no line hostname="..."`)
	}
	if got := string(m[1]); got != DefaultHostname {
		t.Fatalf("image hostname %q, want config.DefaultHostname %q", got, DefaultHostname)
	}
	if err := ValidateHostname(DefaultHostname); err != nil {
		t.Fatalf("DefaultHostname invalid: %v", err)
	}
}
