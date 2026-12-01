package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The WLAN watchdog is a shell script embedded in deploy/tune-host.sh. These
// tests run it under sh with fakes for every command it calls: each fake
// "sleep 60" is one minute, and the n-th line of the trace is what the n-th
// check sees ("down" = not associated, otherwise the multicast counter, with
// " rekey" when wpa_supplicant logged a group rekey since the last check).
func TestWifiWatchdog(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh in PATH")
	}
	script := watchdogScript(t)

	flow := func(from, n int) []string {
		var lines []string
		for i := 0; i < n; i++ {
			lines = append(lines, strconv.Itoa(from+i))
		}
		return lines
	}
	join := func(parts ...[]string) []string {
		var lines []string
		for _, p := range parts {
			lines = append(lines, p...)
		}
		return lines
	}

	tests := []struct {
		name    string
		trace   []string
		opts    watchdogOpts
		reassoc []int // checks at which the watchdog reassociates
		reset   []int // checks at which it reloads the driver
	}{
		// Regression: deploy-pi.ps1 restarted the watchdog during an
		// outage. It armed only after the counter moved, which it never
		// did again, so the Pi stayed unreachable until a manual fix.
		{"started during an outage", stall(4876, 20), watchdogOpts{}, []int{6}, []int{11}},
		{"multicast flows", flow(100, 30), watchdogOpts{}, nil, nil},
		{"outage after flow", join(flow(100, 5), stall(104, 10)), watchdogOpts{}, []int{10}, []int{15}},
		{"two outages", join(flow(100, 5), stall(104, 8), flow(105, 5), stall(109, 8)), watchdogOpts{}, []int{10, 23}, nil},
		// Regression: a reassociation that did not bring multicast back
		// was the last thing the watchdog did, and the Pi stayed deaf until
		// a manual fix. Now driver reloads follow, with doubling gaps.
		{"no multicast at all", stall(7, 40), watchdogOpts{}, []int{6}, []int{11, 21}},
		{"gaps are capped at an hour", stall(7, 150), watchdogOpts{}, []int{6}, []int{11, 21, 41, 81, 141}},
		// A failed reassociation escalates as well.
		{"reassociation fails", stall(7, 12), watchdogOpts{wpaFails: true}, []int{6}, []int{11}},
		// Its own reloads disconnect: that must not restart the count.
		{"reconnects do not re-arm", join(stall(7, 8), []string{"down"}, stall(7, 8), []string{"down"}, stall(7, 8)), watchdogOpts{}, []int{6}, []int{13, 25}},
		{"disconnect restarts the count", join(stall(7, 3), []string{"down"}, stall(7, 8)), watchdogOpts{}, []int{10}, nil},
		// A group rekey that leaves the chip deaf: two checks without
		// multicast after it are enough, not the full five.
		{"deaf after a rekey", join(flow(100, 5), []string{"104 rekey"}, stall(104, 10)), watchdogOpts{}, []int{8}, []int{13}},
		{"rekey after multicast in the same check", join(flow(100, 5), []string{"105 rekey"}, stall(105, 10)), watchdogOpts{}, []int{8}, []int{13}},
		{"multicast flows after a rekey", join(flow(100, 5), []string{"105 rekey"}, flow(106, 10)), watchdogOpts{}, nil, nil},
		{"one quiet minute after a rekey", join(flow(100, 3), []string{"103 rekey", "103"}, flow(104, 10)), watchdogOpts{}, nil, nil},
		// Regression: the reassociation landed on the
		// other band half a minute before its rekey. The frames in between
		// looked like "resumed", and the Pi stayed deaf another 5 minutes.
		{"reassociation runs into the next rekey", join(flow(100, 5), []string{"104 rekey", "104", "104", "105 rekey", "105", "105"}, flow(106, 5)), watchdogOpts{}, []int{8, 11}, nil},
		// A new association brings a fresh group key.
		{"disconnect clears a pending rekey", join(flow(100, 5), []string{"104 rekey", "down"}, stall(104, 4)), watchdogOpts{}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runWatchdog(t, sh, script, tc.trace, tc.opts)
			if !reflect.DeepEqual(got.reassoc, tc.reassoc) {
				t.Errorf("reassociated at checks %v, want %v", got.reassoc, tc.reassoc)
			}
			if !reflect.DeepEqual(got.reset, tc.reset) {
				t.Errorf("reset the link at checks %v, want %v", got.reset, tc.reset)
			}
		})
	}
}

// The driver reload takes the modules holding the driver out with it and
// loads all of them again. Without a driver module (the default fakes) the
// interface goes down and up instead.
func TestWifiWatchdogReloadsDriver(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh in PATH")
	}
	got := runWatchdog(t, sh, watchdogScript(t), stall(7, 12), watchdogOpts{driver: "brcmfmac", holders: "brcmfmac_wcc"})
	want := []string{"-r brcmfmac_wcc brcmfmac", "brcmfmac", "brcmfmac_wcc"}
	if !reflect.DeepEqual(got.modprobe, want) {
		t.Errorf("modprobe calls %q, want %q", got.modprobe, want)
	}
	if !reflect.DeepEqual(got.reset, []int{11}) {
		t.Errorf("reset at checks %v, want [11]", got.reset)
	}
}

// The watchdog writes what it does to the event file the web UI shows
// (Settings > Device > Notices): event, interface, minutes without multicast.
func TestWifiWatchdogEvents(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh in PATH")
	}
	var trace []string
	for i := 0; i < 5; i++ {
		trace = append(trace, strconv.Itoa(100+i))
	}
	trace = append(trace, stall(104, 20)...)
	trace = append(trace, "105", "106")

	got := runWatchdog(t, sh, watchdogScript(t), trace, watchdogOpts{})
	want := []string{"reassociate wlan0 5", "reset wlan0 10", "still_stalled wlan0 20", "reset wlan0 20", "resumed wlan0 20"}
	if !reflect.DeepEqual(got.events, want) {
		t.Errorf("events %q, want %q", got.events, want)
	}

	trace = append(stall(7, 3), "8 rekey", "8", "8", "9")
	got = runWatchdog(t, sh, watchdogScript(t), trace, watchdogOpts{})
	want = []string{"rekey_reassociate wlan0 2", "resumed wlan0 2"}
	if !reflect.DeepEqual(got.events, want) {
		t.Errorf("rekey: events %q, want %q", got.events, want)
	}

	got = runWatchdog(t, sh, watchdogScript(t), stall(7, 12), watchdogOpts{wpaFails: true, ipFails: true})
	want = []string{"reassociate wlan0 5", "reassociate_failed wlan0 5", "reset wlan0 10", "reset_failed wlan0 10"}
	if !reflect.DeepEqual(got.events, want) {
		t.Errorf("failing commands: events %q, want %q", got.events, want)
	}
}

// stall returns n checks that all see the same multicast counter.
func stall(value, n int) []string {
	var lines []string
	for i := 0; i < n; i++ {
		lines = append(lines, strconv.Itoa(value))
	}
	return lines
}

// watchdogScript cuts the installed script out of tune-host.sh's here-doc.
func watchdogScript(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "deploy", "tune-host.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	const open, end = "<<'WATCHDOG'\n", "\nWATCHDOG\n"
	start := strings.Index(text, open)
	if start < 0 {
		t.Fatal("watchdog here-doc not found in tune-host.sh")
	}
	body := text[start+len(open):]
	stop := strings.Index(body, end)
	if stop < 0 {
		t.Fatal("watchdog here-doc is not closed")
	}
	return body[:stop+1]
}

// watchdogOpts shapes the fake system: failing wpa_cli (nmcli always fails)
// and ip, and the driver module behind the interface with the modules
// holding it.
type watchdogOpts struct {
	wpaFails, ipFails bool
	driver, holders   string
}

// watchdogRun is what the watchdog did: the checks at which it reassociated
// and reset the link, its modprobe calls, and the event file lines without
// the epoch.
type watchdogRun struct {
	reassoc, reset   []int
	modprobe, events []string
}

// runWatchdog runs the script over the trace with fakes for every command
// it calls. Only "sleep 60" is a check; the short sleeps inside the driver
// reload return at once.
func runWatchdog(t *testing.T, sh, script string, trace []string, opts watchdogOpts) watchdogRun {
	t.Helper()
	dir := t.TempDir()
	d := filepath.ToSlash(dir)
	write := func(name, content string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("watchdog.sh", script, 0o755)
	write("trace", strings.Join(trace, "\n")+"\n", 0o644)
	write("step", "0\n", 0o644)

	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// The fakes read their state with the read builtin: cat is faked too.
	step := `read -r step < "` + d + `/step"` + "\n"
	line := step + `line=$(sed -n "${step}p" "` + d + `/trace")` + "\n"
	wpa := "echo OK\n"
	if opts.wpaFails {
		wpa = "exit 1\n"
	}
	ipExit := "exit 0\n"
	if opts.ipFails {
		ipExit = "exit 1\n"
	}
	readlink := "exit 1\n"
	if opts.driver != "" {
		readlink = "echo ../../../../module/" + opts.driver + "\n"
	}
	fakes := map[string]string{
		"sleep": `[ "$1" = 60 ] || exit 0` + "\n" + step + `step=$((step + 1)); echo "$step" > "` + d + `/step"` + "\n" +
			`[ "$step" -le ` + strconv.Itoa(len(trace)) + ` ]` + "\n",
		"cat": line + `[ "$line" != down ] && echo "${line%% *}"` + "\n",
		// The start call (-n 0) only places the cursor. The supplicant
		// writes other lines too, and rekeys on other interfaces count not.
		"journalctl": `case "$*" in *"-n 0"*) exit 0 ;; esac` + "\n" + line +
			`echo "wlan0: CTRL-EVENT-SIGNAL-CHANGE above=1"; echo "wlan1: WPA: Group rekeying completed with 02:00:00:00:00:50 [GTK=CCMP]"` + "\n" +
			`case "$line" in *rekey) echo "wlan0: WPA: Group rekeying completed with 02:00:00:00:00:58 [GTK=CCMP]" ;; esac` + "\n",
		"iw":       line + `[ "$line" != down ] && echo "Connected to 02:00:00:00:00:58 (on wlan0)"; exit 0` + "\n",
		"wpa_cli":  step + `echo "$step" >> "` + d + `/reassoc"` + "\n" + wpa,
		"nmcli":    "exit 1\n",
		"readlink": readlink,
		"ls":       "echo " + opts.holders + "\n",
		"modprobe": step + `echo "$*" >> "` + d + `/modprobe"; [ "$1" = -r ] && echo "$step" >> "` + d + `/reset"; exit 0` + "\n",
		"ip":       step + `[ "$5" = down ] && echo "$step" >> "` + d + `/reset"` + "\n" + ipExit,
	}
	for name, body := range fakes {
		write(filepath.Join("bin", name), "#!/bin/sh\n"+body, 0o755)
	}

	cmd := exec.Command(sh, filepath.Join(dir, "watchdog.sh"))
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"SMARTFINCH_WIFI_IFACE=wlan0",
		"SMARTFINCH_WIFI_WATCHDOG_STALL_MIN=5",
		"SMARTFINCH_WIFI_WATCHDOG_EVENTS="+d+"/events",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("watchdog failed: %v\n%s", err, out)
	}
	t.Logf("watchdog output:\n%s", out)

	run := watchdogRun{
		reassoc:  readSteps(t, filepath.Join(dir, "reassoc")),
		reset:    readSteps(t, filepath.Join(dir, "reset")),
		modprobe: readLines(filepath.Join(dir, "modprobe")),
	}
	for _, l := range readLines(filepath.Join(dir, "events")) {
		if _, rest, ok := strings.Cut(l, " "); ok {
			run.events = append(run.events, rest)
		}
	}
	return run
}

// readSteps reads a log of check numbers, one per line.
func readSteps(t *testing.T, path string) []int {
	t.Helper()
	var steps []int
	for _, f := range readLines(path) {
		n, err := strconv.Atoi(f)
		if err != nil {
			t.Fatalf("bad step log %s: %q", path, f)
		}
		steps = append(steps, n)
	}
	return steps
}

// readLines returns the non-empty lines of a file; a missing file has none.
func readLines(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}
