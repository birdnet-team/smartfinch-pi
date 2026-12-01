package system

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Web name: a second .local name of the device (F-55).
//
// avahi-daemon announces <hostname>.local. The web name is a freely chosen
// second name for the same device, e.g. amsel.local next to smartfinch-pi,
// so links and QR codes keep working when the hostname changes and visitors
// get an address they can remember. It is announced as an extra address record
// by "avahi-publish --address" (package avahi-utils), which runs as long as
// the name is to be announced. The announcer restarts it when the device's
// address changes (WLAN ↔ hotspot) and when avahi-daemon restarts (hostname
// change). If another device already holds the name, avahi-publish would
// switch to name-2.local; the announcer stops it instead and reports the
// conflict, because every link and QR code names the chosen name.

// Web name states reported in Status.WebName.State.
const (
	WebNameOff         = "off"         // no own web name (empty or equal to the hostname)
	WebNameStarting    = "starting"    // avahi probes whether the name is free
	WebNamePublished   = "published"   // announced on the network
	WebNameConflict    = "conflict"    // another device holds the name
	WebNameNoAddress   = "no-address"  // the device has no IPv4 address yet
	WebNameUnavailable = "unavailable" // avahi-publish is not installed
	WebNameError       = "error"       // avahi-publish failed, retried
)

// WebNameStatus is the state of the web name announcement.
type WebNameStatus struct {
	Name      string `json:"name,omitempty"`
	State     string `json:"state"`
	Address   string `json:"address,omitempty"`
	Simulated bool   `json:"simulated,omitempty"`
}

const (
	webNamePollInterval  = 15 * time.Second
	webNameRetryDelay    = 15 * time.Second
	webNameMaxRetryDelay = 5 * time.Minute
	// webNameConflictWait: the other device may be switched off by then.
	webNameConflictWait = 5 * time.Minute
)

var (
	errNameConflict     = errors.New("name is already used on the network")
	errPublisherMissing = errors.New("avahi-publish not found (package avahi-utils)")
)

// addressPublisher announces name.local → addr until ctx ends or it fails.
// established is called once the name is confirmed on the network.
type addressPublisher interface {
	publish(ctx context.Context, name, addr string, established func()) error
}

// SetWebName sets the web name to announce ("" = none; a name equal to the
// hostname is announced by avahi-daemon already). The name must be
// normalized like a hostname. Real mode starts the announcer on the first
// call with a name; safe mode only records it.
func (a *Adapter) SetWebName(name string) {
	name = strings.TrimSpace(name)
	a.webNameMu.Lock()
	defer a.webNameMu.Unlock()
	a.webNameWant = name
	if a.mode != "real" {
		return
	}
	if a.webName == nil {
		if name == "" {
			return
		}
		a.webName = newWebNameAnnouncer(a.logger, avahiPublisher{}, webNameAddress, a.Hostname)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			a.webName.run(ctx)
		}()
		a.stopWebName = func() {
			cancel()
			<-done
		}
	}
	a.webName.set(name)
}

// WebNameStatus reports the web name announcement.
func (a *Adapter) WebNameStatus() WebNameStatus {
	a.webNameMu.Lock()
	want, announcer := a.webNameWant, a.webName
	a.webNameMu.Unlock()
	if a.mode != "real" {
		if want == "" || strings.EqualFold(want, a.Hostname()) {
			return WebNameStatus{State: WebNameOff}
		}
		return WebNameStatus{Name: want, State: WebNamePublished, Simulated: true}
	}
	if announcer == nil {
		return WebNameStatus{State: WebNameOff}
	}
	return announcer.snapshot()
}

// refreshWebName makes the announcer re-check name and address now, e.g.
// after a hostname change restarted avahi-daemon.
func (a *Adapter) refreshWebName() {
	a.webNameMu.Lock()
	announcer := a.webName
	a.webNameMu.Unlock()
	if announcer != nil {
		announcer.notify()
	}
}

func (a *Adapter) closeWebName() {
	a.webNameMu.Lock()
	stop := a.stopWebName
	a.stopWebName = nil
	a.webName = nil
	a.webNameMu.Unlock()
	if stop != nil {
		stop()
	}
}

type webNameAnnouncer struct {
	logger   *log.Logger
	pub      addressPublisher
	address  func() string // IPv4 address to announce ("" = none)
	hostname func() string

	poll, retry, maxRetry, conflictWait time.Duration

	wake chan struct{}

	mu     sync.Mutex
	want   string
	status WebNameStatus
	gen    int // counts publications; a late callback of an old one is ignored
}

func newWebNameAnnouncer(logger *log.Logger, pub addressPublisher, address, hostname func() string) *webNameAnnouncer {
	return &webNameAnnouncer{
		logger:       logger,
		pub:          pub,
		address:      address,
		hostname:     hostname,
		poll:         webNamePollInterval,
		retry:        webNameRetryDelay,
		maxRetry:     webNameMaxRetryDelay,
		conflictWait: webNameConflictWait,
		wake:         make(chan struct{}, 1),
		status:       WebNameStatus{State: WebNameOff},
	}
}

func (w *webNameAnnouncer) set(name string) {
	w.mu.Lock()
	w.want = name
	w.mu.Unlock()
	// The request that saved the name gets the new state at once; the loop
	// corrects it within moments (no address, conflict).
	if target := w.target(); target == "" {
		w.setStatus(WebNameStatus{State: WebNameOff})
	} else if w.snapshot().Name != target {
		w.setStatus(WebNameStatus{Name: target, State: WebNameStarting})
	}
	w.notify()
}

func (w *webNameAnnouncer) notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *webNameAnnouncer) snapshot() WebNameStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

func (w *webNameAnnouncer) setStatus(status WebNameStatus) {
	w.mu.Lock()
	w.status = status
	w.mu.Unlock()
}

// target is the name to announce: none without an own web name or when it
// equals the hostname, which avahi-daemon announces itself (a second record
// would be a local name collision).
func (w *webNameAnnouncer) target() string {
	w.mu.Lock()
	name := w.want
	w.mu.Unlock()
	if name == "" || strings.EqualFold(name, w.hostname()) {
		return ""
	}
	return name
}

type publication struct {
	name, addr string
	cancel     context.CancelFunc
	done       chan error
}

func (w *webNameAnnouncer) start(ctx context.Context, name, addr string) *publication {
	w.mu.Lock()
	w.gen++
	gen := w.gen
	w.status = WebNameStatus{Name: name, State: WebNameStarting, Address: addr}
	w.mu.Unlock()

	pubCtx, cancel := context.WithCancel(ctx)
	p := &publication{name: name, addr: addr, cancel: cancel, done: make(chan error, 1)}
	go func() {
		p.done <- w.pub.publish(pubCtx, name, addr, func() {
			w.mu.Lock()
			if w.gen == gen && w.status.State == WebNameStarting {
				w.status.State = WebNamePublished
			}
			w.mu.Unlock()
		})
	}()
	return p
}

func (w *webNameAnnouncer) run(ctx context.Context) {
	var cur *publication
	stop := func() {
		if cur != nil {
			cur.cancel()
			<-cur.done
			cur = nil
		}
	}
	defer stop()

	// After a failure, the same name and address wait until holdUntil; a
	// change of either retries right away.
	var holdKey string
	var holdUntil time.Time
	failures := 0
	lastLogged := ""

	for {
		name := w.target()
		addr := ""
		if name != "" {
			addr = w.address()
		}
		key := name + "|" + addr
		if cur != nil && (cur.name != name || cur.addr != addr) {
			stop()
		}
		switch {
		case name == "":
			w.setStatus(WebNameStatus{State: WebNameOff})
		case addr == "":
			w.setStatus(WebNameStatus{Name: name, State: WebNameNoAddress})
		case cur == nil && (key != holdKey || !time.Now().Before(holdUntil)):
			if key != holdKey {
				failures = 0
			}
			cur = w.start(ctx, name, addr)
		}

		var tick <-chan time.Time
		var timer *time.Timer
		if name != "" {
			timer = time.NewTimer(w.poll)
			tick = timer.C
		}
		var done <-chan error
		if cur != nil {
			done = cur.done
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-w.wake:
		case <-tick:
		case err := <-done:
			cur = nil
			holdKey = key
			status := WebNameStatus{Name: name, Address: addr}
			switch {
			case errors.Is(err, errNameConflict):
				status.State = WebNameConflict
				holdUntil = time.Now().Add(w.conflictWait)
			case errors.Is(err, errPublisherMissing):
				status.State = WebNameUnavailable
				holdUntil = time.Now().Add(100 * 365 * 24 * time.Hour) // until name or address change
			default:
				status.State = WebNameError
				delay := w.retry << min(failures, 8)
				holdUntil = time.Now().Add(min(delay, w.maxRetry))
				failures++
			}
			w.setStatus(status)
			// One line per kind of failure, not one per retry.
			if msg := fmt.Sprintf("web name %s.local: %v", name, err); msg != lastLogged {
				w.logger.Print(msg)
				lastLogged = msg
			}
		}
		if timer != nil {
			timer.Stop()
		}
	}
}

// webNameAddress returns the IPv4 address the web name points at: the
// device's primary address. avahi-publish announces one address on every
// interface.
func webNameAddress() string {
	return primaryIPv4(interfaceIPv4(wifiInterface()), localIPAddresses())
}

// primaryIPv4 picks the device's main IPv4 address from the WLAN interface's
// address (also in hotspot mode) and all local ones: the WLAN address, else
// the first private LAN address (Ethernet), else the first other one that is
// not link-local, so a VPN address (Tailscale 100.64.0.0/10) does not win over
// the LAN. The web name points at it and the address QR code names it (F-55).
func primaryIPv4(wifi string, all []string) string {
	if wifi != "" {
		return wifi
	}
	fallback := ""
	for _, raw := range all {
		ip := net.ParseIP(raw)
		if ip == nil || ip.IsLinkLocalUnicast() {
			continue
		}
		if ip.IsPrivate() {
			return raw
		}
		if fallback == "" {
			fallback = raw
		}
	}
	return fallback
}

func interfaceIPv4(name string) string {
	iface, err := net.InterfaceByName(name)
	if err != nil || iface.Flags&net.FlagUp == 0 {
		return ""
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ip, _, err := net.ParseCIDR(addr.String())
		if err != nil {
			continue
		}
		if v4 := ip.To4(); v4 != nil && !v4.IsLinkLocalUnicast() {
			return v4.String()
		}
	}
	return ""
}

// avahiPublisher runs "avahi-publish --address --no-reverse name.local addr".
// No reverse record: the address already maps back to the hostname, and a
// second PTR record for it would collide.
type avahiPublisher struct{}

func (avahiPublisher) publish(ctx context.Context, name, addr string, established func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, "avahi-publish", "--address", "--no-reverse", name+".local", addr)
	// SIGTERM lets avahi-publish withdraw the record (goodbye packet); a
	// killed one leaves it in the caches of other devices for two minutes.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	out, in, err := os.Pipe()
	if err != nil {
		return err
	}
	defer out.Close()
	cmd.Stdout, cmd.Stderr = in, in
	if err := cmd.Start(); err != nil {
		in.Close()
		if errors.Is(err, exec.ErrNotFound) {
			return errPublisherMissing
		}
		return err
	}
	in.Close()

	conflict := false
	last := ""
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		last = line
		switch {
		case strings.HasPrefix(line, "Established under name"):
			established()
		case strings.Contains(strings.ToLower(line), "collision"):
			// "Name collision, picking new name …": stop before the
			// alternative name is announced.
			conflict = true
			cancel()
		}
	}
	err = cmd.Wait()
	switch {
	case conflict:
		return errNameConflict
	case ctx.Err() != nil:
		return ctx.Err()
	case err == nil:
		return fmt.Errorf("avahi-publish exited: %s", last)
	default:
		return fmt.Errorf("avahi-publish: %w: %s", err, last)
	}
}
