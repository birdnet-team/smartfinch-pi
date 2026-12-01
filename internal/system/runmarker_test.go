package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecordPreviousRun(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "running")
	l, _ := testNoticeLog(t, "")

	// First start ever, then a clean shutdown: nothing to report.
	clean := RecordPreviousRun(l, marker, "boot1")
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("marker not written")
	}
	clean()
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("clean shutdown must remove the marker")
	}
	RecordPreviousRun(l, marker, "boot1") // starts, then dies
	if len(l.List()) != 0 {
		t.Fatalf("clean run reported: %v", codes(l))
	}

	// Same boot: the process died and was restarted.
	RecordPreviousRun(l, marker, "boot1")
	// Other boot: the device went down without shutting down.
	RecordPreviousRun(l, marker, "boot2")
	// No boot IDs: counts as a crash.
	RecordPreviousRun(l, marker, "")
	got := codes(l)
	want := []string{"app_crashed", "unclean_shutdown", "app_crashed"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
