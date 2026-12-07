package system

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// Emergency hotspot supervision (F-02).
//
// NetworkManager never starts the hotspot itself: its profile has autoconnect
// off. NetworkManager may autoconnect an access point at any moment, but a
// saved WLAN only once a scan has seen it, so with autoconnect on the hotspot
// won the race at every boot, and later starts recreated it, and the Pi never
// joined its WLAN. NetworkManager still joins reachable saved WLANs on its
// own; this supervisor does the rest:
//
//   - The WLAN interface stays without a connection (boot without a WLAN in
//     range, WLAN lost): it starts the hotspot.
//   - A WLAN that does not rank above the hotspot (hotspot priority) gets
//     connected: it starts the hotspot, as the configured order says.
//   - The hotspot is up and a saved WLAN ranks above it: it asks
//     NetworkManager for a scan, which runs with the access point up (seen
//     on a Pi Zero 2 W: the settings' search lists current networks in the
//     hotspot; devices in it may lose it for a moment, as the search warns),
//     and joins only a WLAN in range, also with devices in the hotspot.
//     Hidden WLANs never show up in a scan, and a failed scan says
//     nothing: then it joins without a scan, which takes the hotspot down
//     for up to a minute per WLAN, so only while no device is connected to
//     the hotspot. If joining fails, the hotspot comes back and the next try
//     waits longer each time.
//   - A trigger (setup completed, WLAN saved) makes it try within seconds,
//     even with devices in the hotspot: the user asked for the switch.

const (
	defaultHotspotReturnInterval = 5 * time.Minute
	// maxHotspotReturnWait caps the backoff after failed switches (wrong
	// password, network gone again).
	maxHotspotReturnWait = time.Hour
	// minReturnSignal (NetworkManager's signal in percent; it maps -85 dBm
	// to 25) keeps the hotspot for a WLAN at the edge of its range: joining
	// would likely fail or drop again and bounce the hotspot.
	minReturnSignal = 25
	// linkPoll is the pause between checks while a WLAN is connected or none
	// is: a lost WLAN gets the hotspot within about a minute.
	linkPoll = time.Minute
	// firstCheckDelay is the pause after the start of the app. The service
	// starts after network-online.target, so NetworkManager has normally
	// joined a reachable WLAN by then.
	firstCheckDelay = 15 * time.Second
	// disconnectedGrace is how long the interface must stay without a
	// connection before the hotspot starts, so the supervisor does not cut
	// in while NetworkManager is between two attempts.
	disconnectedGrace = 20 * time.Second
	// triggerDelay lets the HTTP response that asked for the switch reach
	// the browser before the hotspot may go down.
	triggerDelay = 10 * time.Second
)

// HotspotReturnInterval is the pause between tries to leave the hotspot for a
// saved WLAN: SMARTFINCH_HOTSPOT_RETURN_MIN minutes, default 5, 0 = never
// leave the hotspot on its own (it still starts when no WLAN is connected).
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

// StartHotspotReturn starts the hotspot supervisor; load reads the current
// config (hotspot priority and SSID, setup state). It does nothing in safe
// mode (no radio). interval <= 0 only stops it from leaving the hotspot on
// its own. Close stops it.
func (a *Adapter) StartHotspotReturn(interval time.Duration, load func() (config.Config, error)) {
	if a.mode != "real" {
		a.logger.Printf("safe mode: hotspot supervisor not started")
		return
	}
	a.hotspotMu.Lock()
	defer a.hotspotMu.Unlock()
	if a.stopHotspotReturn != nil {
		return
	}
	if interval <= 0 {
		a.logger.Printf("hotspot return disabled (SMARTFINCH_HOTSPOT_RETURN_MIN=0): the hotspot still starts when no WLAN is connected")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ops := nmHotspotOps{iface: wifiInterface()}
	r := newHotspotReturn(a.logger, ops, load, interval)
	go func() {
		defer close(done)
		// A protected hotspot keeps the profile written by an older version
		// (only an open one is rewritten at every start).
		if err := ops.disableAutoconnect(ctx); err != nil {
			a.logger.Printf("hotspot supervisor: %v", err)
		}
		r.run(ctx)
	}()
	a.hotspotReturn = r
	a.stopHotspotReturn = func() {
		cancel()
		<-done
	}
}

// TriggerHotspotReturn makes the supervisor try the saved WLANs within
// seconds, even with devices in the hotspot: the setup was completed or a
// WLAN saved, and the user expects the switch. Nothing changes while a WLAN
// is connected.
func (a *Adapter) TriggerHotspotReturn() {
	a.hotspotMu.Lock()
	r := a.hotspotReturn
	a.hotspotMu.Unlock()
	if r == nil {
		a.logger.Printf("%s mode: hotspot supervisor not running, switch to a saved WLAN not triggered", a.mode)
		return
	}
	r.trigger()
}

// hotspotReturnOps are the OS operations of the supervisor; tests fake them.
type hotspotReturnOps interface {
	// activeConnection names the connection on the WLAN interface ("" if
	// none, also while NetworkManager is between two attempts).
	activeConnection(ctx context.Context) (string, error)
	// hotspotHasClients reports whether a device is connected to the hotspot.
	hotspotHasClients(ctx context.Context) (bool, error)
	savedProfiles(ctx context.Context) ([]SavedWiFiProfile, error)
	scan(ctx context.Context) ([]scannedNetwork, error)
	activate(ctx context.Context, name string) error
}

// scannedNetwork is one network from a scan.
type scannedNetwork struct {
	SSID string
	// Signal of its strongest access point in percent, as NetworkManager
	// reports it.
	Signal int
}

type returnTarget struct {
	profile SavedWiFiProfile
	signal  int
	// blind: joined without a scan result (scan failed, hidden WLAN).
	blind bool
}

type hotspotReturn struct {
	logger *log.Logger
	ops    hotspotReturnOps
	load   func() (config.Config, error)
	// interval between tries to leave the hotspot; <= 0: only on a trigger.
	interval time.Duration
	// firstCheck and triggerDelay are the constants of the same name; tests
	// shorten them.
	firstCheck   time.Duration
	triggerDelay time.Duration
	kick         chan struct{}

	// Loop state, touched only by the loop goroutine.
	onHotspot    bool   // hotspot was active at the last check (logs the transition)
	failures     int    // failed switches in a row (backoff)
	lastErr      string // last logged error (not repeated every round)
	disconnected int    // checks in a row without a connection
	lastActive   string // connection at the last check (priority check on change)
}

func newHotspotReturn(logger *log.Logger, ops hotspotReturnOps, load func() (config.Config, error), interval time.Duration) *hotspotReturn {
	return &hotspotReturn{
		logger:       logger,
		ops:          ops,
		load:         load,
		interval:     interval,
		firstCheck:   firstCheckDelay,
		triggerDelay: triggerDelay,
		kick:         make(chan struct{}, 1),
	}
}

// trigger asks the loop for a forced round; a pending request absorbs more.
func (r *hotspotReturn) trigger() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

func (r *hotspotReturn) run(ctx context.Context) {
	timer := time.NewTimer(r.firstCheck)
	defer timer.Stop()
	for {
		force := false
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-r.kick:
			if !sleepContext(ctx, r.triggerDelay) {
				return
			}
			force = true
		}
		timer.Reset(r.check(ctx, force))
	}
}

// check runs one round and returns the wait until the next one. force: a
// trigger asked for the switch.
func (r *hotspotReturn) check(ctx context.Context, force bool) time.Duration {
	active, err := r.ops.activeConnection(ctx)
	if err != nil {
		// No WLAN interface (yet): the Zero 2 W's chip can show up late.
		r.onHotspot, r.disconnected = false, 0
		return linkPoll
	}
	switch active {
	case hotspotConnectionName:
		r.disconnected, r.lastActive = 0, active
		return r.checkHotspot(ctx, force)
	case "":
		r.onHotspot, r.lastActive = false, ""
		return r.checkDisconnected(ctx)
	default:
		r.onHotspot, r.disconnected, r.failures = false, 0, 0
		if active != r.lastActive {
			r.lastActive = active
			r.lastErr = ""
			r.checkClientPriority(ctx, active)
		}
		return linkPoll
	}
}

// checkDisconnected starts the hotspot once the interface was found without
// a connection twice in a row, disconnectedGrace apart.
func (r *hotspotReturn) checkDisconnected(ctx context.Context) time.Duration {
	r.disconnected++
	if r.disconnected < 2 {
		return disconnectedGrace
	}
	r.disconnected = 0
	if err := r.ops.activate(ctx, hotspotConnectionName); err != nil {
		r.fail(fmt.Errorf("start hotspot: %w", err))
		return linkPoll
	}
	r.lastErr = ""
	r.logger.Printf("no WLAN connected: hotspot started")
	return r.cadence()
}

// checkClientPriority starts the hotspot when the connected WLAN does not
// rank above it. NetworkManager joins any saved WLAN now that the hotspot no
// longer autoconnects, while a hotspot priority above 0 prefers the hotspot
// over the WLANs at or below it.
func (r *hotspotReturn) checkClientPriority(ctx context.Context, active string) {
	cfg, err := r.load()
	if err != nil {
		r.fail(fmt.Errorf("load config: %w", err))
		return
	}
	hotspotPriority := normalizeHotspotPriority(cfg.Network.Hotspot.Priority)
	if hotspotPriority == 0 {
		return
	}
	profiles, err := r.ops.savedProfiles(ctx)
	if err != nil {
		r.fail(err)
		return
	}
	for _, profile := range profiles {
		if profile.Name != active || isHotspotProfile(profile, cfg.Network.Hotspot.SSID) {
			continue
		}
		if profile.Priority > hotspotPriority {
			return
		}
		r.logger.Printf("WLAN %q has priority %d, not above the hotspot's %d: starting the hotspot", profile.SSID, profile.Priority, hotspotPriority)
		if err := r.ops.activate(ctx, hotspotConnectionName); err != nil {
			r.logger.Printf("starting the hotspot failed: %v", err)
		}
		return
	}
}

// checkHotspot tries to leave the active hotspot for a saved WLAN.
func (r *hotspotReturn) checkHotspot(ctx context.Context, force bool) time.Duration {
	if !r.onHotspot {
		r.onHotspot = true
		if r.interval > 0 {
			r.logger.Printf("hotspot active: looking for a saved WLAN every %s", r.interval)
		}
	}
	if r.interval <= 0 && !force {
		return r.cadence()
	}
	if force {
		r.failures = 0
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
		return r.cadence()
	}
	// During the first setup a connected device most likely runs the wizard;
	// leaving the hotspot would cut it off halfway.
	if !cfg.SetupCompleted && !force && r.hotspotBusy(ctx) {
		return r.cadence()
	}
	targets, heldBack := r.returnTargets(ctx, candidates, force)
	if len(targets) == 0 {
		if !heldBack {
			r.failures = 0
		}
		return r.cadence()
	}

	for _, target := range targets {
		if target.blind {
			r.logger.Printf("hotspot active: trying saved WLAN %q without a scan", target.profile.SSID)
		} else {
			r.logger.Printf("hotspot active: saved WLAN %q in range (signal %d%%), switching", target.profile.SSID, target.signal)
		}
		err := r.ops.activate(ctx, target.profile.Name)
		if err == nil {
			r.logger.Printf("left the hotspot for WLAN %q", target.profile.SSID)
			r.onHotspot, r.failures = false, 0
			return linkPoll
		}
		if ctx.Err() != nil {
			return r.cadence()
		}
		r.logger.Printf("joining WLAN %q failed: %v", target.profile.SSID, err)
	}
	r.restoreHotspot(ctx)
	r.failures++
	wait := r.backoff()
	r.logger.Printf("no saved WLAN joined; next check in %s", wait)
	return wait
}

// returnTargets picks the WLANs to try, best first. A visible candidate needs
// a scan that sees it; a hidden one, and every candidate when the scan
// fails, is joined blind, which takes the hotspot down: only while no device
// uses the hotspot, or when forced. heldBack reports blind targets left out
// for the devices in the hotspot.
func (r *hotspotReturn) returnTargets(ctx context.Context, candidates []SavedWiFiProfile, force bool) (targets []returnTarget, heldBack bool) {
	var visible, blind []SavedWiFiProfile
	for _, candidate := range candidates {
		if candidate.Hidden {
			blind = append(blind, candidate)
		} else {
			visible = append(visible, candidate)
		}
	}
	if len(visible) > 0 {
		networks, err := r.ops.scan(ctx)
		if err != nil {
			r.fail(fmt.Errorf("%w; joining saved WLANs without a scan while no device uses the hotspot", err))
			blind = candidates
		} else {
			r.lastErr = ""
			targets = returnTargetsInRange(visible, networks)
		}
	}
	if len(targets) > 0 || len(blind) == 0 {
		return targets, false
	}
	if !force && r.hotspotBusy(ctx) {
		return nil, true
	}
	for _, profile := range blind {
		targets = append(targets, returnTarget{profile: profile, blind: true})
	}
	return targets, false
}

// hotspotBusy reports whether a device uses the hotspot; an unreadable
// station list counts as busy.
func (r *hotspotReturn) hotspotBusy(ctx context.Context) bool {
	busy, err := r.ops.hotspotHasClients(ctx)
	return err != nil || busy
}

// cadence is the pause between rounds on the hotspot: the interval, or the
// default while returning is disabled (the round then only watches).
func (r *hotspotReturn) cadence() time.Duration {
	if r.interval > 0 {
		return r.interval
	}
	return defaultHotspotReturnInterval
}

// fail logs err unless the previous round failed the same way, so a lasting
// problem does not fill the journal every few minutes.
func (r *hotspotReturn) fail(err error) time.Duration {
	if msg := err.Error(); msg != r.lastErr {
		r.lastErr = msg
		r.logger.Printf("hotspot return check: %v", err)
	}
	return r.cadence()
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

// backoff doubles the cadence per failed switch, up to an hour (or the
// cadence itself, if that is longer).
func (r *hotspotReturn) backoff() time.Duration {
	base := r.cadence()
	limit := maxHotspotReturnWait
	if base > limit {
		limit = base
	}
	wait := base
	for i := 0; i < r.failures && wait < limit; i++ {
		wait *= 2
	}
	if wait > limit {
		wait = limit
	}
	return wait
}

// hotspotReturnCandidates returns the saved WLANs worth leaving the hotspot
// for, best first: a priority above the hotspot's. Hotspot priority 0, the
// default, ranks below every saved WLAN, also below a profile with priority
// 0 that Raspberry Pi Imager wrote.
func hotspotReturnCandidates(profiles []SavedWiFiProfile, hotspotSSID string, hotspotPriority int) []SavedWiFiProfile {
	hotspotPriority = normalizeHotspotPriority(hotspotPriority)
	var candidates []SavedWiFiProfile
	for _, profile := range profiles {
		if isHotspotProfile(profile, hotspotSSID) || strings.TrimSpace(profile.Name) == "" {
			continue
		}
		if hotspotPriority > 0 && profile.Priority <= hotspotPriority {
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
		if current, ok := strongest[network.SSID]; !ok || network.Signal > current {
			strongest[network.SSID] = network.Signal
		}
	}
	var targets []returnTarget
	for _, profile := range candidates {
		signal, ok := strongest[profile.SSID]
		if !ok || signal < minReturnSignal {
			continue
		}
		targets = append(targets, returnTarget{profile: profile, signal: signal})
	}
	return targets
}

// sleepContext waits d; false if ctx ended first.
func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// nmHotspotOps implements the supervisor with NetworkManager (nmcli) and iw
// (hotspot clients).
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
	// The same scan as the settings' search (ScanWiFi), which lists current
	// networks with the hotspot up on a Pi Zero 2 W. The "iw ... scan
	// ap-force" used before needs a driver feature the Pis' Broadcom chips
	// (brcmfmac) do not announce.
	// "--rescan auto" scans unless the list is under 30 s old, e.g. from a
	// search in the settings right before saving the WLAN.
	out, err := runWithTimeout(ctx, 30*time.Second, "nmcli", "-t", "--escape", "yes", "-f", "SSID,SIGNAL,SECURITY",
		"device", "wifi", "list", "ifname", o.iface, "--rescan", "auto")
	if err != nil {
		return nil, fmt.Errorf("scan for WLANs: %w", err)
	}
	networks := parseNMCLIWiFi(out)
	scanned := make([]scannedNetwork, 0, len(networks))
	for _, network := range networks {
		scanned = append(scanned, scannedNetwork{SSID: network.SSID, Signal: network.Signal})
	}
	return scanned, nil
}

func (o nmHotspotOps) activate(ctx context.Context, name string) error {
	// nmcli waits up to 60 s for the connection; a wrong password or a
	// network that is gone again fails within that time.
	if _, err := runWithTimeout(ctx, 75*time.Second, "nmcli", "--wait", "60", "connection", "up", "id", name, "ifname", o.iface); err != nil {
		return fmt.Errorf("activate %s: %w", name, err)
	}
	return nil
}

// disableAutoconnect switches NetworkManager's autoconnect off in a hotspot
// profile from an older version, which NetworkManager would start on its own.
func (o nmHotspotOps) disableAutoconnect(ctx context.Context) error {
	out, err := runWithTimeout(ctx, 10*time.Second, "nmcli", "-g", "connection.autoconnect", "connection", "show", "id", hotspotConnectionName)
	if err != nil {
		return fmt.Errorf("read hotspot profile: %w", err)
	}
	if strings.TrimSpace(out) == "no" {
		return nil
	}
	if _, err := runWithTimeout(ctx, 10*time.Second, "nmcli", "connection", "modify", "id", hotspotConnectionName, "connection.autoconnect", "no"); err != nil {
		return fmt.Errorf("switch hotspot autoconnect off: %w", err)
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
