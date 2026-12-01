package system

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

type fakeHotspotOps struct {
	active    string
	clients   bool
	profiles  []SavedWiFiProfile
	networks  []scannedNetwork
	scanErr   error
	failing   map[string]bool
	scans     int
	activated []string
}

func (f *fakeHotspotOps) activeConnection(context.Context) (string, error) { return f.active, nil }

func (f *fakeHotspotOps) hotspotHasClients(context.Context) (bool, error) { return f.clients, nil }

func (f *fakeHotspotOps) savedProfiles(context.Context) ([]SavedWiFiProfile, error) {
	return append([]SavedWiFiProfile(nil), f.profiles...), nil
}

func (f *fakeHotspotOps) scan(context.Context) ([]scannedNetwork, error) {
	f.scans++
	return f.networks, f.scanErr
}

func (f *fakeHotspotOps) activate(_ context.Context, name string) error {
	f.activated = append(f.activated, name)
	if f.failing[name] {
		f.active = ""
		return errors.New("Error: Connection activation failed")
	}
	f.active = name
	return nil
}

func onHotspot() *fakeHotspotOps {
	return &fakeHotspotOps{
		active: hotspotConnectionName,
		profiles: []SavedWiFiProfile{
			{Name: "hotspot", File: "hotspot.nmconnection", SSID: config.DefaultHotspotSSID},
			{Name: "Home", SSID: "Home-WiFi", Priority: 10},
		},
		networks: []scannedNetwork{{SSID: "Home-WiFi", SignalDBm: -60}},
	}
}

func newTestHotspotReturn(ops hotspotReturnOps, mutate func(*config.Config)) (*hotspotReturn, *bytes.Buffer) {
	cfg := config.DefaultConfig(time.Now())
	cfg.SetupCompleted = true
	if mutate != nil {
		mutate(&cfg)
	}
	var logs bytes.Buffer
	load := func() (config.Config, error) { return cfg, nil }
	return newHotspotReturn(log.New(&logs, "", 0), ops, load, 5*time.Minute), &logs
}

func TestHotspotReturnSwitchesToSavedWiFiInRange(t *testing.T) {
	ops := onHotspot()
	r, _ := newTestHotspotReturn(ops, nil)

	if wait := r.check(context.Background()); wait != 5*time.Minute {
		t.Fatalf("wait after switch = %s", wait)
	}
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v, want [Home]", ops.activated)
	}

	// Connected to the WLAN: later rounds neither scan nor switch.
	r.check(context.Background())
	if ops.scans != 1 || len(ops.activated) != 1 {
		t.Fatalf("scans=%d activated=%v after leaving the hotspot", ops.scans, ops.activated)
	}
}

func TestHotspotReturnLeavesOtherConnectionsAlone(t *testing.T) {
	ops := onHotspot()
	ops.active = "Home"
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background())
	if ops.scans != 0 || len(ops.activated) != 0 {
		t.Fatalf("scans=%d activated=%v while not on the hotspot", ops.scans, ops.activated)
	}
}

func TestHotspotReturnSkipsScanWithoutCandidates(t *testing.T) {
	tests := map[string]struct {
		profiles []SavedWiFiProfile
		mutate   func(*config.Config)
	}{
		"no saved WLAN": {
			profiles: []SavedWiFiProfile{{Name: "hotspot", SSID: config.DefaultHotspotSSID}},
		},
		"priority not above the hotspot": {
			profiles: []SavedWiFiProfile{{Name: "Home", SSID: "Home-WiFi", Priority: 4}},
			mutate:   func(cfg *config.Config) { cfg.Network.Hotspot.Priority = 4 },
		},
		"hidden WLAN": {
			profiles: []SavedWiFiProfile{{Name: "Home", SSID: "Home-WiFi", Priority: 10, Hidden: true}},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ops := onHotspot()
			ops.profiles = tc.profiles
			r, _ := newTestHotspotReturn(ops, tc.mutate)

			r.check(context.Background())
			if ops.scans != 0 || len(ops.activated) != 0 {
				t.Fatalf("scans=%d activated=%v", ops.scans, ops.activated)
			}
		})
	}
}

func TestHotspotReturnStaysForWeakOrMissingWiFi(t *testing.T) {
	for name, networks := range map[string][]scannedNetwork{
		"not in range": {{SSID: "Neighbour", SignalDBm: -40}},
		"too weak":     {{SSID: "Home-WiFi", SignalDBm: -88}},
	} {
		t.Run(name, func(t *testing.T) {
			ops := onHotspot()
			ops.networks = networks
			r, _ := newTestHotspotReturn(ops, nil)

			r.check(context.Background())
			if ops.scans != 1 || len(ops.activated) != 0 {
				t.Fatalf("scans=%d activated=%v", ops.scans, ops.activated)
			}
		})
	}
}

func TestHotspotReturnKeepsWizardVisitorConnected(t *testing.T) {
	ops := onHotspot()
	ops.clients = true
	r, _ := newTestHotspotReturn(ops, func(cfg *config.Config) { cfg.SetupCompleted = false })

	r.check(context.Background())
	if ops.scans != 0 || len(ops.activated) != 0 {
		t.Fatalf("scans=%d activated=%v while a device is in the setup", ops.scans, ops.activated)
	}

	// Nobody on the hotspot (e.g. the router was down at the first boot):
	// switch even though the setup is not finished.
	ops.clients = false
	r.check(context.Background())
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v, want [Home]", ops.activated)
	}
}

func TestHotspotReturnSwitchesAfterSetupDespiteClients(t *testing.T) {
	ops := onHotspot()
	ops.clients = true
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background())
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v, want [Home]", ops.activated)
	}
}

func TestHotspotReturnTriesCandidatesByPriority(t *testing.T) {
	ops := onHotspot()
	ops.profiles = []SavedWiFiProfile{
		{Name: "Garden", SSID: "Garden-Net", Priority: 5},
		{Name: "Home", SSID: "Home-WiFi", Priority: 9},
	}
	ops.networks = []scannedNetwork{{SSID: "Garden-Net", SignalDBm: -50}, {SSID: "Home-WiFi", SignalDBm: -70}}
	ops.failing = map[string]bool{"Home": true}
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background())
	if strings.Join(ops.activated, ",") != "Home,Garden" {
		t.Fatalf("activated %v, want [Home Garden]", ops.activated)
	}
	if ops.active != "Garden" {
		t.Fatalf("active = %q, want Garden", ops.active)
	}
}

func TestHotspotReturnRestoresHotspotAndBacksOff(t *testing.T) {
	ops := onHotspot()
	ops.failing = map[string]bool{"Home": true}
	r, logs := newTestHotspotReturn(ops, nil)

	want := []time.Duration{10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour, time.Hour}
	for i, wantWait := range want {
		if wait := r.check(context.Background()); wait != wantWait {
			t.Fatalf("round %d: wait = %s, want %s", i+1, wait, wantWait)
		}
		if ops.active != hotspotConnectionName {
			t.Fatalf("round %d: hotspot not restored, active = %q", i+1, ops.active)
		}
	}
	if !strings.Contains(logs.String(), "hotspot restored") {
		t.Fatalf("missing restore log:\n%s", logs.String())
	}

	// The WLAN is gone: the backoff starts over.
	ops.networks = nil
	if wait := r.check(context.Background()); wait != 5*time.Minute {
		t.Fatalf("wait without a WLAN in range = %s", wait)
	}
	ops.networks = []scannedNetwork{{SSID: "Home-WiFi", SignalDBm: -60}}
	if wait := r.check(context.Background()); wait != 10*time.Minute {
		t.Fatalf("wait after a fresh failure = %s", wait)
	}
}

func TestHotspotReturnLogsScanErrorOnce(t *testing.T) {
	ops := onHotspot()
	ops.scanErr = errors.New("scan for WLANs: exit status 161: command failed: Operation not supported (-95)")
	r, logs := newTestHotspotReturn(ops, nil)

	for i := 0; i < 3; i++ {
		if wait := r.check(context.Background()); wait != 5*time.Minute {
			t.Fatalf("wait after scan error = %s", wait)
		}
	}
	if n := strings.Count(logs.String(), "Operation not supported"); n != 1 {
		t.Fatalf("scan error logged %d times:\n%s", n, logs.String())
	}
	if len(ops.activated) != 0 {
		t.Fatalf("activated %v despite scan error", ops.activated)
	}
}

func TestParseIWScan(t *testing.T) {
	out := "BSS 34:31:c4:00:00:01(on wlan0)\n" +
		"\tTSF: 123 usec\n" +
		"\tfreq: 2412.0\n" +
		"\tsignal: -61.00 dBm\n" +
		"\tSSID: Home-WiFi\n" +
		"\tBSS Load:\n" +
		"\t\t * station count: 2\n" +
		"BSS 34:31:c4:00:00:02(on wlan0)\n" +
		"\tsignal: -48.25 dBm\n" +
		"\tSSID: \\x20Caf\\xc3\\xa9 Gast\\x5c\n" +
		"BSS 34:31:c4:00:00:03(on wlan0)\n" +
		"\tsignal: -40.00 dBm\n" +
		"\tSSID: \n" +
		"BSS 34:31:c4:00:00:04(on wlan0)\n" +
		"\tsignal: -42.00 dBm\n" +
		"\tSSID: \\x00\\x00\\x00\n"

	networks := parseIWScan(out)
	want := []scannedNetwork{{SSID: "Home-WiFi", SignalDBm: -61}, {SSID: ` Café Gast\`, SignalDBm: -48}}
	if len(networks) != len(want) {
		t.Fatalf("networks = %+v, want %+v", networks, want)
	}
	for i := range want {
		if networks[i] != want[i] {
			t.Fatalf("network %d = %+v, want %+v", i, networks[i], want[i])
		}
	}
}

func TestHotspotReturnInterval(t *testing.T) {
	logger := log.New(&bytes.Buffer{}, "", 0)
	for raw, want := range map[string]time.Duration{
		"":    5 * time.Minute,
		"2":   2 * time.Minute,
		"0":   0,
		"-1":  5 * time.Minute,
		"abc": 5 * time.Minute,
	} {
		t.Setenv("SMARTFINCH_HOTSPOT_RETURN_MIN", raw)
		if got := HotspotReturnInterval(logger); got != want {
			t.Fatalf("SMARTFINCH_HOTSPOT_RETURN_MIN=%q: got %s, want %s", raw, got, want)
		}
	}
}

func TestStartHotspotReturnSafeModeDoesNothing(t *testing.T) {
	adapter := NewAdapterWithMode(log.New(&bytes.Buffer{}, "", 0), time.Now(), "safe")
	adapter.StartHotspotReturn(time.Minute, func() (config.Config, error) { return config.DefaultConfig(time.Now()), nil })
	if adapter.stopHotspotReturn != nil {
		t.Fatal("hotspot return check started in safe mode")
	}
	adapter.Close()
}
