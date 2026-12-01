package system

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// NoticeLog keeps the notices the app raises itself (F-83): crashes, power
// loss, under-voltage, analysis and storage trouble, failed updates. It
// holds at most maxNotices entries and rewrites its JSON file only when a
// notice is added; every source throttles itself, so that happens a few
// times a day at most and the SD card barely notices. All methods are safe
// on a nil *NoticeLog (they do nothing), so callers need no checks.
type NoticeLog struct {
	mu     sync.Mutex
	path   string // "" keeps the log in memory only
	logger *log.Logger
	now    func() time.Time
	items  []Notice             // oldest first
	last   map[string]time.Time // throttle per code (Report)
}

// OpenNoticeLog loads the log from path; a missing or broken file starts an
// empty one (a broken file is replaced on the next notice).
func OpenNoticeLog(path string, logger *log.Logger) *NoticeLog {
	if logger == nil {
		logger = log.New(os.Stdout, "", 0)
	}
	l := &NoticeLog{path: path, logger: logger, now: time.Now, last: map[string]time.Time{}}
	if path == "" {
		return l
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return l
	}
	var items []Notice
	if err := json.Unmarshal(data, &items); err != nil {
		logger.Printf("warning: notices: %s unreadable, starting empty: %v", path, err)
		return l
	}
	if len(items) > maxNotices {
		items = items[len(items)-maxNotices:]
	}
	l.items = items
	return l
}

// Report adds a notice now. With every > 0 it is skipped while a notice of
// the same code was reported less than every ago by this process.
func (l *NoticeLog) Report(level, code string, params map[string]string, every time.Duration) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now().UTC()
	if every > 0 {
		if at, ok := l.last[code]; ok && now.Sub(at) < every {
			return
		}
	}
	l.last[code] = now
	l.addLocked(Notice{At: now, Level: level, Code: code, Params: params})
}

// AddOnce adds n unless the log already holds a notice with the same code
// and params, e.g. "under-voltage in boot X" or "update to v1.2 rolled
// back": a restart of the app must not report the same thing twice. A zero
// n.At means now. It reports whether n was added.
func (l *NoticeLog) AddOnce(n Notice) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, have := range l.items {
		if have.Code == n.Code && maps.Equal(have.Params, n.Params) {
			return false
		}
	}
	if n.At.IsZero() {
		n.At = l.now()
	}
	n.At = n.At.UTC()
	l.addLocked(n)
	return true
}

// List returns a copy of the notices, oldest first.
func (l *NoticeLog) List() []Notice {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Notice(nil), l.items...)
}

func (l *NoticeLog) addLocked(n Notice) {
	l.items = append(l.items, n)
	if len(l.items) > maxNotices {
		l.items = l.items[len(l.items)-maxNotices:]
	}
	l.logger.Printf("notice: %s %s %v", n.Level, n.Code, n.Params)
	if l.path == "" {
		return
	}
	if err := writeFileAtomic(l.path, l.items); err != nil {
		l.logger.Printf("warning: notices not saved: %v", err)
	}
}

// writeFileAtomic writes v as JSON via a temp file and rename, so a power
// cut leaves either the old or the new file, never half of one.
func writeFileAtomic(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
