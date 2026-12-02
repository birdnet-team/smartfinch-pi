package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// 32-bit Raspberry Pi OS with Python 3.12 or newer (Trixie) has no TFLite
// runtime for the sidecar on PyPI. install.sh used to install and start the
// app and then fail in pip. Both installers must stop on that system before
// they install anything, and only there.
func TestInstallersStopOn32BitWithoutTFLiteRuntime(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh in PATH")
	}
	root := filepath.Join("..", "..")
	read := func(parts ...string) string {
		data, err := os.ReadFile(filepath.Join(append([]string{root}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	// As package.sh fills it in: the template itself refuses to run.
	installer := strings.NewReplacer("__SMARTFINCH_VERSION__", "v9.9.9", "__SMARTFINCH_REPO__", "owner/name").
		Replace(read("deploy", "install.sh"))
	// next is the first output after the check: install.sh goes on with the
	// packages, install-birdnet.sh with the model (missing here).
	scripts := []struct{ name, text, next string }{
		{"install.sh", installer, "==> Smartfinch v9.9.9 for"},
		{"install-birdnet.sh", read("deploy", "birdnet", "install-birdnet.sh"), "Model not found"},
	}

	tests := []struct {
		name, arch, python string
		stops              bool
	}{
		{"32-bit Trixie", "armhf", "3.13.5", true},
		{"32-bit Bookworm", "armhf", "3.11.2", false},
		{"64-bit Trixie", "arm64", "3.13.5", false},
		{"64-bit Bookworm", "arm64", "3.11.2", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, s := range scripts {
				out := runInstaller(t, sh, s.text, tc.arch, tc.python)
				rejected := strings.Contains(out, "Python "+tc.python+" is not supported")
				switch {
				case rejected != tc.stops:
					t.Errorf("%s: rejected = %v, want %v; output:\n%s", s.name, rejected, tc.stops, out)
				case tc.stops && strings.Contains(out, s.next):
					t.Errorf("%s went on after rejecting the system; output:\n%s", s.name, out)
				case !tc.stops && !strings.Contains(out, s.next):
					t.Errorf("%s stopped before %q; output:\n%s", s.name, s.next, out)
				}
			}
		})
	}
}

// runInstaller runs an install script as root on a faked Raspberry Pi OS:
// dpkg reports arch, python3 the version. Everything that could change the
// host or download fails, and the release directory is empty, so a script
// that gets past the checks stops at its next step.
func runInstaller(t *testing.T, sh, script, arch, python string) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	release := filepath.Join(dir, "release")
	for _, d := range []string{bin, release} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// python3 -c is the scripts' check for Python 3.12 or newer.
	newer := "1"
	if parts := strings.Split(python, "."); len(parts) > 1 {
		if minor, err := strconv.Atoi(parts[1]); err == nil && minor >= 12 {
			newer = "0"
		}
	}
	fakes := map[string]string{
		"id":         "echo 0\n",
		"dpkg":       "echo " + arch + "\n",
		"uname":      "echo armv7l\n",
		"python3":    `case "$1" in -V) echo "Python ` + python + `" ;; -c) exit ` + newer + " ;; esac\n",
		"systemctl":  "exit 0\n",
		"nmcli":      "exit 0\n",
		"dpkg-query": "echo 'install ok installed'\n",
		"apt-get":    "exit 1\n",
		"curl":       "exit 1\n",
		"install":    "exit 1\n",
	}
	for name, body := range fakes {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// Both scripts exit non-zero in every case; the output tells where.
	cmd := exec.Command(sh, path, filepath.ToSlash(filepath.Join(dir, "no-model")))
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"SMARTFINCH_RELEASE_DIR="+filepath.ToSlash(release),
		"SMARTFINCH_TUNE_HOST=0",
	)
	out, _ := cmd.CombinedOutput()
	return string(out)
}
