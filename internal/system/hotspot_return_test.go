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
	activeErr error
	clients   bool
	profiles  []SavedWiFiProfile
	networks  []scannedNetwork
	scanErr   error
	failing   map[string]bool
	scans     int
	activated []string
}

func (f *fakeHotspotOps) activeConnection(context.Context) (string, error) {
	return f.active, f.activeErr
}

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
		networks: []scannedNetwork{{SSID: "Home-WiFi", Signal: 67}},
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

	if wait := r.check(context.Background(), false); wait != linkPoll {
		t.Fatalf("wait after switch = %s", wait)
	}
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v, want [Home]", ops.activated)
	}

	// Connected to the WLAN: later rounds neither scan nor switch.
	r.check(context.Background(), false)
	if ops.scans != 1 || len(ops.activated) != 1 {
		t.Fatalf("scans=%d activated=%v after leaving the hotspot", ops.scans, ops.activated)
	}
}

func TestHotspotReturnLeavesOtherConnectionsAlone(t *testing.T) {
	ops := onHotspot()
	ops.active = "Home"
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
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
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ops := onHotspot()
			ops.profiles = tc.profiles
			r, _ := newTestHotspotReturn(ops, tc.mutate)

			r.check(context.Background(), false)
			if ops.scans != 0 || len(ops.activated) != 0 {
				t.Fatalf("scans=%d activated=%v", ops.scans, ops.activated)
			}
		})
	}
}

func TestHotspotReturnStaysForWeakOrMissingWiFi(t *testing.T) {
	for name, networks := range map[string][]scannedNetwork{
		"not in range": {{SSID: "Neighbour", Signal: 100}},
		"too weak":     {{SSID: "Home-WiFi", Signal: 20}},
	} {
		t.Run(name, func(t *testing.T) {
			ops := onHotspot()
			ops.networks = networks
			r, _ := newTestHotspotReturn(ops, nil)

			r.check(context.Background(), false)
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

	r.check(context.Background(), false)
	if ops.scans != 0 || len(ops.activated) != 0 {
		t.Fatalf("scans=%d activated=%v while a device is in the setup", ops.scans, ops.activated)
	}

	// Nobody on the hotspot (e.g. the router was down at the first boot):
	// switch even though the setup is not finished.
	ops.clients = false
	r.check(context.Background(), false)
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v, want [Home]", ops.activated)
	}
}

func TestHotspotReturnSwitchesAfterSetupDespiteClients(t *testing.T) {
	ops := onHotspot()
	ops.clients = true
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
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
	ops.networks = []scannedNetwork{{SSID: "Garden-Net", Signal: 83}, {SSID: "Home-WiFi", Signal: 50}}
	ops.failing = map[string]bool{"Home": true}
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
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
		if wait := r.check(context.Background(), false); wait != wantWait {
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
	if wait := r.check(context.Background(), false); wait != 5*time.Minute {
		t.Fatalf("wait without a WLAN in range = %s", wait)
	}
	ops.networks = []scannedNetwork{{SSID: "Home-WiFi", Signal: 67}}
	if wait := r.check(context.Background(), false); wait != 10*time.Minute {
		t.Fatalf("wait after a fresh failure = %s", wait)
	}
}

// scanFailed is a scan that says nothing about the networks in range.
var scanFailed = errors.New("scan for WLANs: exit status 8: Error: NetworkManager is not running.")

func TestHotspotReturnLogsScanErrorOnceWhileHotspotInUse(t *testing.T) {
	ops := onHotspot()
	ops.scanErr = scanFailed
	ops.clients = true
	r, logs := newTestHotspotReturn(ops, nil)

	for i := 0; i < 3; i++ {
		if wait := r.check(context.Background(), false); wait != 5*time.Minute {
			t.Fatalf("wait after scan error = %s", wait)
		}
	}
	if n := strings.Count(logs.String(), "NetworkManager is not running"); n != 1 {
		t.Fatalf("scan error logged %d times:\n%s", n, logs.String())
	}
	if len(ops.activated) != 0 {
		t.Fatalf("activated %v while a device uses the hotspot", ops.activated)
	}
}

// Regression: a failed scan (before: "iw ... scan ap-force", which the Pis'
// brcmfmac chips do not support) left the Pi in the hotspot for good. Without
// a scan the saved WLAN is joined directly while the hotspot is free.
func TestHotspotReturnJoinsWithoutScanWhenScanFails(t *testing.T) {
	ops := onHotspot()
	ops.scanErr = scanFailed
	r, _ := newTestHotspotReturn(ops, nil)

	if wait := r.check(context.Background(), false); wait != linkPoll {
		t.Fatalf("wait after switch = %s", wait)
	}
	if strings.Join(ops.activated, ",") != "Home" || ops.active != "Home" {
		t.Fatalf("activated %v, active %q; want Home", ops.activated, ops.active)
	}
}

func TestHotspotReturnBlindFailureRestoresHotspotAndBacksOff(t *testing.T) {
	ops := onHotspot()
	ops.scanErr = scanFailed
	ops.failing = map[string]bool{"Home": true}
	r, _ := newTestHotspotReturn(ops, nil)

	for i, want := range []time.Duration{10 * time.Minute, 20 * time.Minute} {
		if wait := r.check(context.Background(), false); wait != want {
			t.Fatalf("round %d: wait = %s, want %s", i+1, wait, want)
		}
		if ops.active != hotspotConnectionName {
			t.Fatalf("round %d: hotspot not restored, active = %q", i+1, ops.active)
		}
	}
}

func TestHotspotReturnTriggerJoinsDespiteClients(t *testing.T) {
	ops := onHotspot()
	ops.scanErr = scanFailed
	ops.clients = true
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
	if len(ops.activated) != 0 {
		t.Fatalf("activated %v without a trigger", ops.activated)
	}
	r.check(context.Background(), true)
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v after a trigger, want [Home]", ops.activated)
	}
}

func TestHotspotReturnTriggerResetsBackoff(t *testing.T) {
	ops := onHotspot()
	ops.failing = map[string]bool{"Home": true}
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
	r.check(context.Background(), false)
	// A saved password may be the fix: the trigger starts the backoff over.
	if wait := r.check(context.Background(), true); wait != 10*time.Minute {
		t.Fatalf("wait after a triggered failure = %s, want 10m", wait)
	}
}

func TestHotspotReturnJoinsHiddenWiFiWithoutScan(t *testing.T) {
	ops := onHotspot()
	ops.profiles = []SavedWiFiProfile{{Name: "Home", SSID: "Home-WiFi", Priority: 10, Hidden: true}}
	ops.clients = true
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
	if ops.scans != 0 || len(ops.activated) != 0 {
		t.Fatalf("scans=%d activated=%v while a device uses the hotspot", ops.scans, ops.activated)
	}
	ops.clients = false
	r.check(context.Background(), false)
	if ops.scans != 0 || strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("scans=%d activated=%v, want no scan and [Home]", ops.scans, ops.activated)
	}
}

// Regression: NetworkManager started the hotspot itself. Now nothing starts
// it unless the interface stays without a connection.
func TestHotspotReturnStartsHotspotWhenNoWiFiConnected(t *testing.T) {
	ops := onHotspot()
	ops.active = ""
	r, logs := newTestHotspotReturn(ops, nil)

	if wait := r.check(context.Background(), false); wait != disconnectedGrace || len(ops.activated) != 0 {
		t.Fatalf("first check: wait=%s activated=%v, want grace and nothing", wait, ops.activated)
	}
	if wait := r.check(context.Background(), false); wait != 5*time.Minute {
		t.Fatalf("wait after starting the hotspot = %s", wait)
	}
	if strings.Join(ops.activated, ",") != hotspotConnectionName {
		t.Fatalf("activated %v, want the hotspot", ops.activated)
	}
	if !strings.Contains(logs.String(), "hotspot started") {
		t.Fatalf("missing log:\n%s", logs.String())
	}
}

func TestHotspotReturnGraceRestartsWhenWiFiAppears(t *testing.T) {
	ops := onHotspot()
	ops.active = ""
	r, _ := newTestHotspotReturn(ops, nil)

	r.check(context.Background(), false)
	ops.active = "Home" // NetworkManager joined in between
	r.check(context.Background(), false)
	ops.active = ""
	r.check(context.Background(), false)
	if len(ops.activated) != 0 {
		t.Fatalf("activated %v; the grace must start over after a connection", ops.activated)
	}
}

func TestHotspotReturnWaitsForWiFiInterface(t *testing.T) {
	ops := onHotspot()
	ops.activeErr = errors.New("Error: Device 'wlan0' not found.")
	r, _ := newTestHotspotReturn(ops, nil)

	for i := 0; i < 3; i++ {
		if wait := r.check(context.Background(), false); wait != linkPoll {
			t.Fatalf("wait without interface = %s", wait)
		}
	}
	if len(ops.activated) != 0 {
		t.Fatalf("activated %v without an interface", ops.activated)
	}
}

func TestHotspotReturnPrefersHotspotOverLowerWiFi(t *testing.T) {
	tests := map[string]struct {
		wifiPriority, hotspotPriority int
		wantHotspot                   bool
	}{
		"below the hotspot":   {wifiPriority: 4, hotspotPriority: 5, wantHotspot: true},
		"same as the hotspot": {wifiPriority: 5, hotspotPriority: 5, wantHotspot: true},
		"above the hotspot":   {wifiPriority: 9, hotspotPriority: 5},
		"hotspot priority 0":  {wifiPriority: 0, hotspotPriority: 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ops := onHotspot()
			ops.active = "Home"
			ops.profiles = []SavedWiFiProfile{{Name: "Home", SSID: "Home-WiFi", Priority: tc.wifiPriority}}
			r, _ := newTestHotspotReturn(ops, func(cfg *config.Config) { cfg.Network.Hotspot.Priority = tc.hotspotPriority })

			r.check(context.Background(), false)
			if got := ops.active == hotspotConnectionName; got != tc.wantHotspot {
				t.Fatalf("hotspot started = %v, want %v (activated %v)", got, tc.wantHotspot, ops.activated)
			}
		})
	}
}

func TestHotspotReturnDisabledOnlyOnTrigger(t *testing.T) {
	ops := onHotspot()
	r, _ := newTestHotspotReturn(ops, nil)
	r.interval = 0

	r.check(context.Background(), false)
	if ops.scans != 0 || len(ops.activated) != 0 {
		t.Fatalf("scans=%d activated=%v with returning disabled", ops.scans, ops.activated)
	}
	r.check(context.Background(), true)
	if strings.Join(ops.activated, ",") != "Home" {
		t.Fatalf("activated %v after a trigger, want [Home]", ops.activated)
	}

	// Without any connection the hotspot starts all the same.
	ops.active, ops.activated = "", nil
	r.check(context.Background(), false)
	r.check(context.Background(), false)
	if strings.Join(ops.activated, ",") != hotspotConnectionName {
		t.Fatalf("activated %v, want the hotspot", ops.activated)
	}
}

func TestHotspotReturnCandidatesBelowDefaultHotspot(t *testing.T) {
	profiles := []SavedWiFiProfile{
		{Name: "hotspot", File: "hotspot.nmconnection", SSID: config.DefaultHotspotSSID},
		{Name: "preconfigured", SSID: "Home-WiFi", Priority: 0},
	}
	if got := hotspotReturnCandidates(profiles, config.DefaultHotspotSSID, 0); len(got) != 1 || got[0].Name != "preconfigured" {
		t.Fatalf("candidates = %+v, want the Imager profile", got)
	}
	if got := hotspotReturnCandidates(profiles, config.DefaultHotspotSSID, 1); len(got) != 0 {
		t.Fatalf("candidates = %+v with hotspot priority 1", got)
	}
}

// signalingOps reports every activation on a channel, for tests of the loop.
type signalingOps struct {
	*fakeHotspotOps
	activations chan string
}

func (s signalingOps) activate(ctx context.Context, name string) error {
	err := s.fakeHotspotOps.activate(ctx, name)
	s.activations <- name
	return err
}

func TestHotspotReturnTriggerRunsForcedRound(t *testing.T) {
	ops := onHotspot()
	ops.scanErr = scanFailed
	ops.clients = true
	signaling := signalingOps{fakeHotspotOps: ops, activations: make(chan string, 4)}
	cfg := config.DefaultConfig(time.Now())
	cfg.SetupCompleted = true
	r := newHotspotReturn(log.New(&bytes.Buffer{}, "", 0), signaling, func() (config.Config, error) { return cfg, nil }, 5*time.Minute)
	r.firstCheck, r.triggerDelay = time.Hour, 0

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.run(ctx)
	}()
	r.trigger()
	r.trigger() // absorbed by the pending one

	select {
	case name := <-signaling.activations:
		if name != "Home" {
			t.Fatalf("activated %q, want Home", name)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("trigger did not start a round")
	}
	cancel()
	<-done
}

func TestTriggerHotspotReturnWithoutSupervisor(t *testing.T) {
	var logs bytes.Buffer
	adapter := NewAdapterWithMode(log.New(&logs, "", 0), time.Now(), "safe")
	adapter.TriggerHotspotReturn()
	if !strings.Contains(logs.String(), "not triggered") {
		t.Fatalf("missing log:\n%s", logs.String())
	}
	adapter.Close()
}

func TestHotspotReturnSignalThreshold(t *testing.T) {
	candidates := []SavedWiFiProfile{{Name: "Home", SSID: "Home-WiFi", Priority: 10}}
	for signal, want := range map[int]int{25: 1, 24: 0} {
		targets := returnTargetsInRange(candidates, []scannedNetwork{{SSID: "Home-WiFi", Signal: signal}})
		if len(targets) != want {
			t.Fatalf("signal %d%%: %d targets, want %d", signal, len(targets), want)
		}
	}
}

func TestHotspotReturnTriggerStaysWhenWiFiNotInRange(t *testing.T) {
	ops := onHotspot()
	ops.clients = true
	ops.networks = []scannedNetwork{{SSID: "Neighbour", Signal: 90}}
	r, _ := newTestHotspotReturn(ops, nil)

	// The scan worked and did not see the WLAN: the devices in the hotspot
	// keep it, trigger or not.
	r.check(context.Background(), true)
	if ops.scans != 1 || len(ops.activated) != 0 {
		t.Fatalf("scans=%d activated=%v", ops.scans, ops.activated)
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
