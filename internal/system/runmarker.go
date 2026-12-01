package system

import (
	"os"
	"strings"
)

// RecordPreviousRun tells from a marker file whether the last run of the app
// ended without a clean shutdown (F-83). The marker holds the boot ID and is
// written at every start; a clean shutdown (SIGTERM from systemd, also on
// reboot, shutdown and updates) removes it with the returned func.
//
// Marker left behind in the same boot: the process died (crash, OOM kill)
// and systemd restarted it. Marker from an earlier boot: the device went
// down without shutting down (power cut, plug pulled, system hang). Without
// boot IDs both count as a crash.
func RecordPreviousRun(l *NoticeLog, path, bootID string) (clean func()) {
	if data, err := os.ReadFile(path); err == nil {
		prev := strings.TrimSpace(string(data))
		if prev != "" && bootID != "" && prev != bootID {
			l.Report(NoticeError, "unclean_shutdown", nil, 0)
		} else {
			l.Report(NoticeError, "app_crashed", nil, 0)
		}
	}
	if err := os.WriteFile(path, []byte(bootID+"\n"), 0o644); err != nil {
		return func() {}
	}
	return func() { _ = os.Remove(path) }
}
