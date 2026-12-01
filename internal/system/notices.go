package system

import (
	"bufio"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Notice is one entry under Settings > Device > Notices: something the
// device did or ran into that is worth reporting back from a test station
// (F-83). The UI builds the text from Code and Params, so the list stays
// translatable and free of raw log lines.
type Notice struct {
	At     time.Time         `json:"at"`
	Level  string            `json:"level"` // info, warning, error
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
}

const (
	NoticeInfo    = "info"
	NoticeWarning = "warning"
	NoticeError   = "error"
)

// DefaultWiFiWatchdogEvents is where the WLAN watchdog from
// deploy/tune-host.sh appends its events (SMARTFINCH_WIFI_WATCHDOG_EVENTS
// there, same default).
const DefaultWiFiWatchdogEvents = "/var/lib/smartfinch/wifi-watchdog.log"

// maxNotices bounds the app's own notice log; the watchdog file keeps as
// many lines (deploy/tune-host.sh). The list groups repeats (GroupNotices),
// so a long history stays one line per kind of notice.
const maxNotices = 200

// identityParams tell two notices of one code apart in GroupNotices: the
// Wi-Fi interface or the versions of an update. The other params (minutes,
// counts, temperature, error text) change from time to time; the group
// shows those of the newest occurrence.
var identityParams = []string{"iface", "version", "from", "to"}

// NoticeGroup is one line in the list: a notice once, with how often and
// when it happened. Without grouping a watchdog that fires every hour fills
// the list with the same line.
type NoticeGroup struct {
	Notice             // newest occurrence: At, Level, Code, Params
	Count  int         `json:"count"`
	First  time.Time   `json:"first"`
	Times  []time.Time `json:"times"` // every occurrence, newest first
}

// GroupNotices folds notices of the same code (and identity params) into
// one group each. Input and output are newest first; a group sorts by its
// newest occurrence.
func GroupNotices(notices []Notice) []NoticeGroup {
	groups := []NoticeGroup{}
	index := map[string]int{}
	for _, n := range notices {
		key := n.Code
		for _, p := range identityParams {
			key += "|" + n.Params[p]
		}
		i, ok := index[key]
		if !ok {
			index[key] = len(groups)
			groups = append(groups, NoticeGroup{Notice: n, Count: 1, First: n.At, Times: []time.Time{n.At}})
			continue
		}
		g := &groups[i]
		g.Count++
		g.First = n.At
		g.Times = append(g.Times, n.At)
	}
	return groups
}

// watchdogEvents maps the event names the watchdog writes to notice codes.
var watchdogEvents = map[string]struct{ code, level string }{
	"reassociate":        {"wifi_watchdog_reassociated", NoticeWarning},
	"rekey_reassociate":  {"wifi_watchdog_rekey_reassociated", NoticeWarning},
	"reassociate_failed": {"wifi_watchdog_failed", NoticeError},
	"reset":              {"wifi_watchdog_reset", NoticeWarning},
	"reset_failed":       {"wifi_watchdog_reset_failed", NoticeError},
	"still_stalled":      {"wifi_watchdog_still_stalled", NoticeError},
	"resumed":            {"wifi_watchdog_resumed", NoticeInfo},
}

// SetNoticeLog attaches the log of the notices the app raises itself.
func (a *Adapter) SetNoticeLog(l *NoticeLog) {
	a.noticesMu.Lock()
	defer a.noticesMu.Unlock()
	a.noticeLog = l
}

// SetWiFiWatchdogEvents points the adapter at the watchdog's event file.
// Real mode reads DefaultWiFiWatchdogEvents unless this overrides it; safe
// mode reads nothing until a path is set (tests, local preview).
func (a *Adapter) SetWiFiWatchdogEvents(path string) {
	a.noticesMu.Lock()
	defer a.noticesMu.Unlock()
	a.watchdogEvents = path
}

// Notices returns the device notices, newest first: the app's own log
// merged with the WLAN watchdog's event file.
func (a *Adapter) Notices() []Notice {
	a.noticesMu.Lock()
	path := a.watchdogEvents
	noticeLog := a.noticeLog
	a.noticesMu.Unlock()
	if path == "" && a.mode == "real" {
		path = DefaultWiFiWatchdogEvents
	}
	notices := noticeLog.List()
	if notices == nil {
		notices = []Notice{}
	}
	if path != "" {
		notices = append(notices, ReadWiFiWatchdogEvents(path)...)
	}
	sort.SliceStable(notices, func(i, j int) bool { return notices[i].At.After(notices[j].At) })
	return notices
}

// ReadWiFiWatchdogEvents parses the watchdog's event file, one event per
// line: "<epoch> <event> <iface> <minutes>". A missing file means the
// watchdog never fired (or is not installed); unreadable lines and unknown
// events are skipped so an older or newer script never breaks the page.
func ReadWiFiWatchdogEvents(path string) []Notice {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var notices []Notice
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		epoch, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || epoch <= 0 {
			continue
		}
		ev, ok := watchdogEvents[fields[1]]
		if !ok {
			continue
		}
		params := map[string]string{"iface": fields[2]}
		if len(fields) > 3 {
			if _, err := strconv.Atoi(fields[3]); err == nil {
				params["minutes"] = fields[3]
			}
		}
		notices = append(notices, Notice{
			At:     time.Unix(epoch, 0).UTC(),
			Level:  ev.level,
			Code:   ev.code,
			Params: params,
		})
	}
	return notices
}
