package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every install path must bring every unit in deploy/systemd to the device.
// "make deploy-pi" once left out smartfinch-reset.service and the host
// tuning: a device set up that way had no way back after a forgotten
// settings password (F-72).
func TestEveryInstallPathInstallsEveryUnit(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(parts ...string) string {
		data, err := os.ReadFile(filepath.Join(append([]string{root}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// Run on the device or against it.
	installers := map[string]string{
		"Makefile":                     read("Makefile"),
		"deploy/deploy-pi.ps1":         read("deploy", "deploy-pi.ps1"),
		"deploy/install-smartfinch.sh": read("deploy", "install-smartfinch.sh"),
	}
	// The release bundle only has to carry the files.
	carriers := map[string]string{"deploy/release/package.sh": read("deploy", "release", "package.sh")}
	for name, text := range installers {
		carriers[name] = text
	}

	units, err := filepath.Glob(filepath.Join(root, "deploy", "systemd", "*.service"))
	if err != nil {
		t.Fatal(err)
	}
	if len(units) == 0 {
		t.Fatal("no units found in deploy/systemd")
	}
	for _, path := range units {
		unit := filepath.Base(path)
		for name, text := range carriers {
			if !strings.Contains(text, unit) {
				t.Errorf("%s does not install %s", name, unit)
			}
		}
		// A unit with an [Install] section starts at boot only when enabled.
		// The app unit is enabled through a variable in two of the files.
		if unit == AppUnit || !strings.Contains(read("deploy", "systemd", unit), "\n[Install]") {
			continue
		}
		for name, text := range installers {
			if !enablesUnit(text, unit) {
				t.Errorf("%s does not enable %s", name, unit)
			}
		}
	}

	for name, text := range carriers {
		if !strings.Contains(text, "tune-host.sh") {
			t.Errorf("%s leaves out tune-host.sh", name)
		}
	}
}

func enablesUnit(text, unit string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "systemctl enable") && strings.Contains(line, unit) {
			return true
		}
	}
	return false
}
