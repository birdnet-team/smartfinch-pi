package system

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// Return from the emergency hotspot (F-02).
//
// NetworkManager weighs the saved WLANs against the hotspot by autoconnect
// priority only while the interface is free. Once the hotspot is up, it stays
// up even after a saved WLAN is back: after a power cut the router usually
// boots slower than the Pi, which then sat in the hotspot until the next
// reboot. While the hotspot is active, a background check therefore looks for
// a saved WLAN with a higher priority than the hotspot and activates it. The
// scan runs with the access point up ("iw ... scan ap-force"; NetworkManager
// does not scan in AP mode), so hotspot clients only lose the connection when
// a WLAN was actually found. If joining fails, the hotspot comes back and the
// check waits longer each time.

const (
	defaultHotspotReturnInterval = 5 * time.Minute
	// maxHotspotReturnWait caps the backoff after failed switches (wrong
	// password, network gone again).
	maxHotspotReturnWait = time.Hour
	// minReturnSignalDBm keeps the hotspot for a WLAN at the edge of its
	// range: joining would likely fail or drop again and bounce the hotspot.
	minReturnSignalDBm = -85
)

// HotspotReturnInterval is the pause between checks while the hotspot is
// active: SMARTFINCH_HOTSPOT_RETURN_MIN minutes, default 5, 0 = never leave
// the hotspot on its own.
func HotspotReturnInterval(logger *log.Logger) time.Duration {
	raw := strings.TrimSpace(os.Getenv("SMARTFINCH_HOTSPOT_RETURN_MIN"))
	if raw == "" {
		return defaultHotspotReturnInterval
	}
	minutes, err := strconv.Atoi(raw)
	if err != nil || minutes < 0 {
		logger.Printf("SMARTFINCH_HOTSPOT_RETURN_MIN=%q is not a number of minutes; using %s", raw, defaultHotspotReturnInterval)
		return defaultHotspotReturnInterval
	}
	return time.Duration(minutes) * time.Minute
}

// StartHotspotReturn starts the background check; load reads the current
// config (hotspot priority and SSID, setup state). It does nothing in safe
// mode (no radio) or with interval <= 0. Close stops it.
func (a *Adapter) StartHotspotReturn(interval time.Duration, load func() (config.Config, error)) {
	if a.mode != "real" {
		a.logger.Printf("safe mode: hotspot return check not started")
		return
	}
	if interval <= 0 {
		a.logger.Printf("hotspot return check disabled (SMARTFINCH_HOTSPOT_RETURN_MIN=0)")
		return
	}
	if a.stopHotspotReturn != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	r := newHotspotReturn(a.logger, nmHotspotOps{iface: wifiInterface()}, load, interval)
	go func() {
		defer close(done)
		r.run(ctx)
	}()
	a.stopHotspotReturn = func() {
		cancel()
		<-done
	}
}

// hotspotReturnOps are the OS operations of the check; tests fake them.
type hotspotReturnOps interface {
	// activeConnection names the connection on the WLAN interface ("" if none).
	activeConnection(ctx context.Context) (string, error)
	// hotspotHasClients reports whether a device is connected to the hotspot.
	hotspotHasClients(ctx context.Context) (bool, error)
	savedProfiles(ctx context.Context) ([]SavedWiFiProfile, error)
	scan(ctx context.Context) ([]scannedNetwork, error)
	activate(ctx context.Context, name string) error
}

// scannedNetwork is one access point from a scan.
type scannedNetwork struct {
	SSID      string
	SignalDBm int
}

type returnTarget struct {
	profile   SavedWiFiProfile
	signalDBm int
}

type hotspotReturn struct {
	logger   *log.Logger
	ops      hotspotReturnOps
	load     func() (config.Config, error)
	interval time.Duration

	// Loop state, touched only by the loop goroutine.
	onHotspot bool   // hotspot was active at the last check (logs the transition)
	failures  int    // failed switches in a row (backoff)
	lastErr   string // last logged error (not repeated every round)
}

func newHotspotReturn(logger *log.Logger, ops hotspotReturnOps, load func() (config.Config, error), interval time.Duration) *hotspotReturn {
	return &hotspotReturn{logger: logger, ops: ops, load: load, interval: interval}
}

func (r *hotspotReturn) run(ctx context.Context) {
	timer := time.NewTimer(r.interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		timer.Reset(r.check(ctx))
	}
}

// check runs one round and returns the wait until the next one.
func (r *hotspotReturn) check(ctx context.Context) time.Duration {
	active, err := r.ops.activeConnection(ctx)
	if err != nil || active != hotspotConnectionName {
		r.onHotspot, r.failures, r.lastErr = false, 0, ""
		return r.interval
	}
	if !r.onHotspot {
		r.onHotspot = true
		r.logger.Printf("hotspot active: looking for a saved WLAN every %s", r.interval)
	}

	cfg, err := r.load()
	if err != nil {
		return r.fail(fmt.Errorf("load config: %w", err))
	}
	profiles, err := r.ops.savedProfiles(ctx)
	if err != nil {
		return r.fail(err)
	}
	candidates := hotspotReturnCandidates(profiles, cfg.Network.Hotspot.SSID, cfg.Network.Hotspot.Priority)
	if len(candidates) == 0 {
		r.failures = 0
		return r.interval
	}
	// During the first setup a connected device most likely runs the wizard;
	// leaving the hotspot would cut it off halfway.
	if !cfg.SetupCompleted {
		if busy, err := r.ops.hotspotHasClients(ctx); err != nil || busy {
			return r.interval
		}
	}
	networks, err := r.ops.scan(ctx)
	if err != nil {
		return r.fail(err)
	}
	r.lastErr = ""
	targets := returnTargetsInRange(candidates, networks)
	if len(targets) == 0 {
		r.failures = 0
		return r.interval
	}

	for _, target := range targets {
		r.logger.Printf("hotspot active: saved WLAN %q in range (%d dBm), switching", target.profile.SSID, target.signalDBm)
		err := r.ops.activate(ctx, target.profile.Name)
		if err == nil {
			r.logger.Printf("left the hotspot for WLAN %q", target.profile.SSID)
			r.onHotspot, r.failures = false, 0
			return r.interval
		}
		if ctx.Err() != nil {
			return r.interval
		}
		r.logger.Printf("joining WLAN %q failed: %v", target.profile.SSID, err)
	}
	r.restoreHotspot(ctx)
	r.failures++
	wait := r.backoff()
	r.logger.Printf("no saved WLAN joined; next check in %s", wait)
	return wait
}

// fail logs err unless the previous round failed the same way, so a lasting
// problem does not fill the journal every few minutes.
func (r *hotspotReturn) fail(err error) time.Duration {
	if msg := err.Error(); msg != r.lastErr {
		r.lastErr = msg
		r.logger.Printf("hotspot return check: %v", err)
	}
	return r.interval
}

// restoreHotspot brings the hotspot back after failed switches, unless
// NetworkManager has already activated a connection on its own.
func (r *hotspotReturn) restoreHotspot(ctx context.Context) {
	if active, err := r.ops.activeConnection(ctx); err == nil && active != "" {
		return
	}
	if err := r.ops.activate(ctx, hotspotConnectionName); err != nil {
		r.logger.Printf("restoring the hotspot failed: %v", err)
		return
	}
	r.logger.Printf("hotspot restored")
}

// backoff doubles the interval per failed switch, up to an hour (or the
// interval itself, if that is longer).
func (r *hotspotReturn) backoff() time.Duration {
	limit := maxHotspotReturnWait
	if r.interval > limit {
		limit = r.interval
	}
	wait := r.interval
	for i := 0; i < r.failures && wait < limit; i++ {
		wait *= 2
	}
	if wait > limit {
		wait = limit
	}
	return wait
}

// hotspotReturnCandidates returns the saved WLANs worth leaving the hotspot
// for, best first: a higher priority than the hotspot (the order
// NetworkManager applies at boot) and not hidden (a hidden network's name is
// missing from the scan).
func hotspotReturnCandidates(profiles []SavedWiFiProfile, hotspotSSID string, hotspotPriority int) []SavedWiFiProfile {
	hotspotPriority = normalizeHotspotPriority(hotspotPriority)
	var candidates []SavedWiFiProfile
	for _, profile := range profiles {
		if isHotspotProfile(profile, hotspotSSID) || profile.Hidden ||
			profile.Priority <= hotspotPriority || strings.TrimSpace(profile.Name) == "" {
			continue
		}
		candidates = append(candidates, profile)
	}
	sortSavedWiFiProfiles(candidates)
	return candidates
}

// returnTargetsInRange keeps the candidates the scan saw with a usable
// signal, in candidate order.
func returnTargetsInRange(candidates []SavedWiFiProfile, networks []scannedNetwork) []returnTarget {
	strongest := map[string]int{}
	for _, network := range networks {
		if current, ok := strongest[network.SSID]; !ok || network.SignalDBm > current {
			strongest[network.SSID] = network.SignalDBm
		}
	}
	var targets []returnTarget
	for _, profile := range candidates {
		signal, ok := strongest[profile.SSID]
		if !ok || signal < minReturnSignalDBm {
			continue
		}
		targets = append(targets, returnTarget{profile: profile, signalDBm: signal})
	}
	return targets
}

// parseIWScan reads "iw dev <iface> scan" output: a "BSS <mac>" line per
// access point, followed by tab-indented fields such as "signal: -52.00 dBm"
// and "SSID: <name>". Deeper-indented lines belong to information elements
// ("BSS Load:" among them). Hidden networks (empty name) are skipped.
func parseIWScan(out string) []scannedNetwork {
	var networks []scannedNetwork
	var bss scannedNetwork
	inBSS, haveSSID := false, false
	flush := func() {
		if inBSS && strings.Trim(bss.SSID, "\x00") != "" {
			networks = append(networks, bss)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "BSS "):
			flush()
			bss, inBSS, haveSSID = scannedNetwork{}, true, false
		case strings.HasPrefix(line, "\tsignal:"):
			bss.SignalDBm = parseIWSignal(strings.TrimPrefix(line, "\tsignal:"))
		case strings.HasPrefix(line, "\tSSID:") && !haveSSID:
			haveSSID = true
			bss.SSID = decodeIWSSID(strings.TrimPrefix(strings.TrimPrefix(line, "\tSSID:"), " "))
		}
	}
	flush()
	return networks
}

// parseIWSignal reads " -52.00 dBm"; 0 (no filter effect) if unreadable.
func parseIWSignal(value string) int {
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "dBm"))
	dbm, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return int(math.Round(dbm))
}

// decodeIWSSID undoes iw's escaping: bytes outside printable ASCII, the
// backslash and leading or trailing spaces appear as \xNN.
func decodeIWSSID(s string) string {
	if !strings.Contains(s, `\x`) {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if v, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b = append(b, byte(v))
				i += 3
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}

// nmHotspotOps implements the check with NetworkManager (nmcli) and iw.
type nmHotspotOps struct {
	iface string
}

func (o nmHotspotOps) activeConnection(ctx context.Context) (string, error) {
	out, err := runWithTimeout(ctx, 10*time.Second, "nmcli", "-g", "GENERAL.CONNECTION", "device", "show", o.iface)
	if err != nil {
		return "", fmt.Errorf("read active connection: %w", err)
	}
	if name := strings.TrimSpace(out); name != "--" {
		return name, nil
	}
	return "", nil
}

func (o nmHotspotOps) hotspotHasClients(ctx context.Context) (bool, error) {
	out, err := runWithTimeout(ctx, 10*time.Second, "iw", "dev", o.iface, "station", "dump")
	if err != nil {
		return false, fmt.Errorf("list hotspot clients: %w", err)
	}
	return strings.Contains(out, "Station "), nil
}

func (o nmHotspotOps) savedProfiles(ctx context.Context) ([]SavedWiFiProfile, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	profiles, err := networkManagerWiFiProfiles(ctx)
	if len(profiles) == 0 && err != nil {
		return nil, err
	}
	return profiles, nil
}

func (o nmHotspotOps) scan(ctx context.Context) ([]scannedNetwork, error) {
	// ap-force: scan although the interface is an access point; the radio
	// leaves the hotspot channel only briefly, clients stay connected.
	out, err := runWithTimeout(ctx, 30*time.Second, "iw", "dev", o.iface, "scan", "ap-force")
	if err != nil {
		return nil, fmt.Errorf("scan for WLANs: %w", err)
	}
	return parseIWScan(out), nil
}

func (o nmHotspotOps) activate(ctx context.Context, name string) error {
	// nmcli waits up to 60 s for the connection; a wrong password or a
	// network that is gone again fails within that time.
	if _, err := runWithTimeout(ctx, 75*time.Second, "nmcli", "--wait", "60", "connection", "up", "id", name, "ifname", o.iface); err != nil {
		return fmt.Errorf("activate %s: %w", name, err)
	}
	return nil
}

// runWithTimeout runs a command and returns its combined output; errors carry
// the output, which is where nmcli and iw explain themselves.
func runWithTimeout(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
