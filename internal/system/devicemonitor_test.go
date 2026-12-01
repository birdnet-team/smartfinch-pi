package system

import (
	"path/filepath"
	"testing"
	"time"
)

func codes(l *NoticeLog) []string {
	var out []string
	for _, n := range l.List() {
		out = append(out, n.Code)
	}
	return out
}

func TestParseThrottled(t *testing.T) {
	for in, want := range map[string]uint32{
		"throttled=0x50005\n": 0x50005,
		"50000\n":             0x50000,
		"0x0":                 0,
	} {
		got, err := parseThrottled(in)
		if err != nil || got != want {
			t.Errorf("parseThrottled(%q) = %x, %v; want %x", in, got, err, want)
		}
	}
	if _, err := parseThrottled("throttled=nope"); err == nil {
		t.Error("garbage must fail")
	}
}

// Under-voltage and throttling are reported once per boot, also across
// restarts of the app (the flags stay set until the next boot).
func TestDeviceMonitorThrottleOncePerBoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notices.json")
	l, _ := testNoticeLog(t, path)
	flags := uint32(0)
	m := &deviceMonitor{log: l, probe: deviceProbe{
		throttled: func() (uint32, bool) { return flags, true },
		bootID:    "b1",
	}}
	start := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	m.check(start, 0)
	if len(l.List()) != 0 {
		t.Fatal("no flags, no notice")
	}
	flags = throttleUndervoltNow | throttleUndervoltSeen
	m.check(start.Add(time.Minute), time.Minute)
	flags = throttleUndervoltSeen | throttledSeen
	m.check(start.Add(2*time.Minute), 2*time.Minute)
	m.check(start.Add(3*time.Minute), 3*time.Minute)
	if got := codes(l); len(got) != 2 || got[0] != "undervoltage" || got[1] != "throttled" {
		t.Fatalf("got %v, want undervoltage then throttled", got)
	}

	// App restart in the same boot: nothing new. Next boot: again.
	l2, _ := testNoticeLog(t, path)
	m2 := &deviceMonitor{log: l2, probe: m.probe}
	m2.check(start.Add(4*time.Minute), 0)
	if len(l2.List()) != 2 {
		t.Fatalf("same boot reported again: %v", codes(l2))
	}
	m2.probe.bootID = "b2"
	m2.check(start.Add(5*time.Minute), time.Minute)
	if len(l2.List()) != 4 {
		t.Fatalf("new boot not reported: %v", codes(l2))
	}
}

func TestDeviceMonitorTemperatureHysteresis(t *testing.T) {
	l, now := testNoticeLog(t, "")
	temp := 70.0
	m := &deviceMonitor{log: l, probe: deviceProbe{temperature: func() *float64 { v := temp; return &v }}}
	wall := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	step := func(c float64) {
		temp = c
		*now = now.Add(2 * time.Hour) // past the hourly throttle
		wall = wall.Add(time.Minute)
		m.check(wall, time.Duration(len(l.List()))) // mono irrelevant here
		m.lastWall = time.Time{}                    // no clock-step checks
	}
	step(81)
	step(85) // still hot: no second notice
	step(78) // between the limits: stays hot
	step(82)
	step(74) // cooled down: re-armed
	step(80.4)
	got := l.List()
	if len(got) != 2 || got[0].Params["celsius"] != "81" || got[1].Params["celsius"] != "80" {
		t.Fatalf("got %+v", got)
	}
}

func TestDeviceMonitorClock(t *testing.T) {
	l, _ := testNoticeLog(t, "")
	synced := false
	m := &deviceMonitor{log: l, probe: deviceProbe{ntpSynced: func() bool { return synced }, bootID: "b1"}}
	wall := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	mono := time.Duration(0)
	tick := func(wallStep time.Duration) {
		mono += time.Minute
		wall = wall.Add(wallStep)
		m.check(wall, mono)
	}
	m.check(wall, 0)
	for i := 0; i < 14; i++ {
		tick(time.Minute)
	}
	if len(l.List()) != 0 {
		t.Fatalf("before 15 min: %v", codes(l))
	}
	tick(time.Minute) // 15 min, not synced
	tick(time.Minute)
	if got := codes(l); len(got) != 1 || got[0] != "clock_unsynced" {
		t.Fatalf("got %v, want one clock_unsynced", got)
	}
	tick(time.Minute + 90*time.Second) // 90 s step: below the limit
	tick(time.Minute + 3*time.Hour)    // sync sets the clock 3 h ahead
	got := l.List()
	if len(got) != 2 || got[1].Code != "clock_jump" || got[1].Params["minutes"] != "+180" {
		t.Fatalf("got %+v", got)
	}
}
