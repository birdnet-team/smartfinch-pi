package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Hand-over between the service and the update unit, all inside the staging
// directory (/var/lib/smartfinch/update; the service may not write /opt):
//
//	smartfinch.download  download in progress (service)
//	smartfinch.new       verified binary (service → unit)
//	pending.json         what to install (service → unit)
//	status.json          progress and result of the swap (unit → service)
const (
	downloadName = "smartfinch.download"
	stagedName   = "smartfinch.new"
	pendingName  = "pending.json"
	statusName   = "status.json"
)

// pending tells the update unit what the service downloaded and checked.
type pending struct {
	Version string `json:"version"`
	From    string `json:"from"`
	SHA256  string `json:"sha256"`
}

// States of the swap, written by the update unit.
const (
	ApplyRunning    = "applying"
	ApplyInstalled  = "installed"
	ApplyRolledBack = "rolled_back"
	ApplyFailed     = "failed"
	// ApplyInterrupted is derived, never written: "applying" for longer
	// than the unit may run (power loss during the swap).
	ApplyInterrupted = "interrupted"
)

// applyStaleAfter exceeds the unit's TimeoutStartSec (5 min).
const applyStaleAfter = 10 * time.Minute

// ApplyStatus is the outcome of the last swap.
type ApplyStatus struct {
	State      string     `json:"state"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// Problem names the device notice (F-83) for a swap that did not install,
// "" if there is nothing to report.
func (s *ApplyStatus) Problem() string {
	if s == nil {
		return ""
	}
	switch s.State {
	case ApplyFailed:
		return "update_failed"
	case ApplyRolledBack:
		return "update_rolled_back"
	case ApplyInterrupted:
		return "update_interrupted"
	}
	return ""
}

// readApplyStatus returns nil if no update ran yet.
func readApplyStatus(dir string, now time.Time) *ApplyStatus {
	var st ApplyStatus
	if err := readJSON(filepath.Join(dir, statusName), &st); err != nil {
		return nil
	}
	if st.State == ApplyRunning && now.Sub(st.StartedAt) > applyStaleAfter {
		st.State = ApplyInterrupted
	}
	return &st
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// writeJSONAtomic replaces path in one rename, so a reader or a power loss
// never sees half a file.
func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

// syncDir makes a rename in dir durable across a power loss. Best effort:
// Windows (development) cannot sync a directory.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}
