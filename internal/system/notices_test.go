package system

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadWiFiWatchdogEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wifi-watchdog.log")
	content := "1732190000 reassociate wlan0 5\n" +
		"garbage\n" +
		"1732190300 rekey_reassociate wlan0 2\n" +
		"1732190600 still_stalled wlan0 10\n" +
		"1732190650 reset wlan0 10\n" +
		"1732190660 reset_failed wlan0 10\n" +
		"1732190700 future_event wlan0 3\n" + // newer script: skipped
		"notanumber resumed wlan0 1\n" +
		"1732190900 resumed wlan0\n" + // older line without minutes
		"1732191000 reassociate_failed wlan0 x\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	got := ReadWiFiWatchdogEvents(path)
	want := []struct {
		code, level, minutes string
		at                   int64
	}{
		{"wifi_watchdog_reassociated", NoticeWarning, "5", 1732190000},
		{"wifi_watchdog_rekey_reassociated", NoticeWarning, "2", 1732190300},
		{"wifi_watchdog_still_stalled", NoticeError, "10", 1732190600},
		{"wifi_watchdog_reset", NoticeWarning, "10", 1732190650},
		{"wifi_watchdog_reset_failed", NoticeError, "10", 1732190660},
		{"wifi_watchdog_resumed", NoticeInfo, "", 1732190900},
		{"wifi_watchdog_failed", NoticeError, "", 1732191000},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d notices %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		n := got[i]
		if n.Code != w.code || n.Level != w.level || n.Params["minutes"] != w.minutes || n.Params["iface"] != "wlan0" || !n.At.Equal(time.Unix(w.at, 0)) {
			t.Errorf("notice %d = %+v, want %+v", i, n, w)
		}
	}
}

func TestReadWiFiWatchdogEventsMissingFile(t *testing.T) {
	if got := ReadWiFiWatchdogEvents(filepath.Join(t.TempDir(), "none.log")); len(got) != 0 {
		t.Fatalf("missing file: got %+v, want none", got)
	}
}

func TestAdapterNoticesNewestFirst(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	if got := a.Notices(); got == nil || len(got) != 0 {
		t.Fatalf("safe mode without a file: got %#v, want an empty list", got)
	}

	path := filepath.Join(t.TempDir(), "wifi-watchdog.log")
	if err := os.WriteFile(path, []byte("100 reassociate wlan0 5\n200 resumed wlan0 6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.SetWiFiWatchdogEvents(path)
	got := a.Notices()
	if len(got) != 2 || got[0].Code != "wifi_watchdog_resumed" || got[1].Code != "wifi_watchdog_reassociated" {
		t.Fatalf("got %+v, want resumed before reassociated", got)
	}
}

// An hourly watchdog must not fill the list: repeats of one notice become
// one group with count, first time and every time. Different interfaces or
// update versions stay apart; changing params (minutes) do not split.
func TestGroupNotices(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 11, 22, h, 0, 0, 0, time.UTC) }
	wd := func(h int, iface, minutes string) Notice {
		return Notice{At: at(h), Level: NoticeWarning, Code: "wifi_watchdog_reassociated", Params: map[string]string{"iface": iface, "minutes": minutes}}
	}
	upd := func(h int, to string) Notice {
		return Notice{At: at(h), Level: NoticeError, Code: "update_rolled_back", Params: map[string]string{"from": "v1", "to": to}}
	}
	in := []Notice{ // newest first, as Adapter.Notices returns them
		wd(9, "wlan0", "6"),
		upd(8, "v3"),
		wd(7, "wlan0", "5"),
		wd(6, "wlan1", "5"),
		upd(5, "v2"),
		wd(4, "wlan0", "5"),
	}
	got := GroupNotices(in)
	if len(got) != 4 {
		t.Fatalf("got %d groups %+v, want 4", len(got), got)
	}
	g := got[0]
	if g.Code != "wifi_watchdog_reassociated" || g.Params["iface"] != "wlan0" || g.Count != 3 ||
		!g.At.Equal(at(9)) || !g.First.Equal(at(4)) || g.Params["minutes"] != "6" {
		t.Fatalf("wlan0 group %+v", g)
	}
	if len(g.Times) != 3 || !g.Times[0].Equal(at(9)) || !g.Times[2].Equal(at(4)) {
		t.Fatalf("times %v", g.Times)
	}
	if got[1].Params["to"] != "v3" || got[2].Params["iface"] != "wlan1" || got[3].Params["to"] != "v2" {
		t.Fatalf("order or split wrong: %+v", got)
	}
	if empty := GroupNotices(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("no notices: %#v, want an empty list", empty)
	}
}
