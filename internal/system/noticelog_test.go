package system

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func testNoticeLog(t *testing.T, path string) (*NoticeLog, *time.Time) {
	t.Helper()
	l := OpenNoticeLog(path, log.New(io.Discard, "", 0))
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	return l, &now
}

func TestNoticeLogReportThrottlesPerCode(t *testing.T) {
	l, now := testNoticeLog(t, "")
	l.Report(NoticeWarning, "captures_dropped", map[string]string{"n": "1"}, time.Hour)
	*now = now.Add(30 * time.Minute)
	l.Report(NoticeWarning, "captures_dropped", map[string]string{"n": "5"}, time.Hour) // throttled
	l.Report(NoticeError, "storage_low", nil, time.Hour)                                // other code
	*now = now.Add(31 * time.Minute)
	l.Report(NoticeWarning, "captures_dropped", map[string]string{"n": "9"}, time.Hour)
	l.Report(NoticeError, "app_crashed", nil, 0)
	l.Report(NoticeError, "app_crashed", nil, 0) // every = 0: always

	got := l.List()
	want := []string{"captures_dropped/1", "storage_low/", "captures_dropped/9", "app_crashed/", "app_crashed/"}
	if len(got) != len(want) {
		t.Fatalf("got %d notices %+v, want %d", len(got), got, len(want))
	}
	for i, n := range got {
		if s := n.Code + "/" + n.Params["n"]; s != want[i] {
			t.Errorf("notice %d = %s, want %s", i, s, want[i])
		}
	}
}

func TestNoticeLogAddOnceAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	l, _ := testNoticeLog(t, path)
	boot := map[string]string{"boot": "abc"}
	if !l.AddOnce(Notice{Level: NoticeError, Code: "undervoltage", Params: boot}) {
		t.Fatal("first AddOnce must add")
	}
	if l.AddOnce(Notice{Level: NoticeError, Code: "undervoltage", Params: map[string]string{"boot": "abc"}}) {
		t.Fatal("same code and params added twice")
	}
	if !l.AddOnce(Notice{Level: NoticeError, Code: "undervoltage", Params: map[string]string{"boot": "def"}}) {
		t.Fatal("a new boot must add again")
	}

	// A restart reads the file back; AddOnce still knows the old entries.
	again, _ := testNoticeLog(t, path)
	if got := again.List(); len(got) != 2 || got[0].Params["boot"] != "abc" {
		t.Fatalf("reloaded %+v", got)
	}
	if again.AddOnce(Notice{Level: NoticeError, Code: "undervoltage", Params: boot}) {
		t.Fatal("after a restart the same boot must not be reported again")
	}
}

func TestNoticeLogKeepsTheNewest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	l, _ := testNoticeLog(t, path)
	for i := 0; i < maxNotices+7; i++ {
		l.Report(NoticeInfo, "clock_jump", map[string]string{"minutes": strconv.Itoa(i)}, 0)
	}
	got := l.List()
	if len(got) != maxNotices || got[0].Params["minutes"] != "7" {
		t.Fatalf("kept %d, first %+v", len(got), got[0])
	}
	if again, _ := testNoticeLog(t, path); len(again.List()) != maxNotices {
		t.Fatal("file not bounded")
	}
}

func TestNoticeLogBrokenFileAndNil(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, _ := testNoticeLog(t, path)
	if len(l.List()) != 0 {
		t.Fatal("broken file must start empty")
	}
	l.Report(NoticeInfo, "analysis_recovered", nil, 0)
	if again, _ := testNoticeLog(t, path); len(again.List()) != 1 {
		t.Fatal("broken file not replaced")
	}

	var none *NoticeLog
	none.Report(NoticeInfo, "x", nil, 0)
	if none.AddOnce(Notice{Code: "x"}) || none.List() != nil {
		t.Fatal("nil log must do nothing")
	}
}

func TestAdapterNoticesMergeLogAndWatchdog(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	l, _ := testNoticeLog(t, "")
	l.Report(NoticeError, "app_crashed", nil, 0) // 2026-11-21
	a.SetNoticeLog(l)
	path := filepath.Join(t.TempDir(), "wifi-watchdog.log")
	if err := os.WriteFile(path, []byte("100 reassociate wlan0 5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.SetWiFiWatchdogEvents(path)
	got := a.Notices()
	if len(got) != 2 || got[0].Code != "app_crashed" || got[1].Code != "wifi_watchdog_reassociated" {
		t.Fatalf("got %+v", got)
	}
}
