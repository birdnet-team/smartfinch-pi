package system

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// F-39: safe mode never starts the update unit; the update package then
// reports the download as tested but not installed.
func TestStartUpdateSafeModeIsSimulated(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	simulated, err := a.StartUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if !simulated {
		t.Fatal("safe mode must report simulated=true")
	}
}

// The service stages into SMARTFINCH_UPDATE_DIR and the update unit reads
// the same directory; the unit, not the service, may write /opt, and it runs
// only on request.
func TestUpdateUnitMatchesService(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join("..", "..", "deploy", "systemd", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	service, unit := read(AppUnit), read(UpdateUnit)
	const dir = "Environment=SMARTFINCH_UPDATE_DIR=/var/lib/smartfinch/update"
	if !strings.Contains(service, dir) || !strings.Contains(unit, dir) {
		t.Fatalf("both units must set %s", dir)
	}
	if !strings.Contains(unit, "ExecStart=/opt/smartfinch/smartfinch apply-update") {
		t.Fatal("update unit does not run apply-update")
	}
	if !strings.Contains(unit, "ReadWritePaths=/opt/smartfinch /var/lib/smartfinch") {
		t.Fatal("update unit cannot write /opt/smartfinch")
	}
	for _, line := range strings.Split(service, "\n") {
		if strings.HasPrefix(line, "ReadWritePaths=") && strings.Contains(line, "/opt") {
			t.Fatalf("the app service must not write /opt: %s", line)
		}
	}
	if strings.Contains(unit, "\n[Install]") {
		t.Fatal("update unit must not start at boot")
	}
}
