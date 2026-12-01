package system

import (
	"context"
	"errors"
	"io"
	"log"
	"sync"
	"testing"
	"time"
)

// fakePublisher hands every publication to the test, which ends it by
// sending its result (or lets it run until the announcer cancels it).
type fakePublisher struct {
	calls chan *fakePublication
}

type fakePublication struct {
	name, addr  string
	established func()
	result      chan error
	ended       chan struct{}
}

func (f *fakePublisher) publish(ctx context.Context, name, addr string, established func()) error {
	p := &fakePublication{name: name, addr: addr, established: established, result: make(chan error, 1), ended: make(chan struct{})}
	defer close(p.ended)
	f.calls <- p
	select {
	case err := <-p.result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type webNameFixture struct {
	t        *testing.T
	pub      *fakePublisher
	w        *webNameAnnouncer
	mu       sync.Mutex
	addr     string
	hostname string
	cancel   context.CancelFunc
	done     chan struct{}
}

func newWebNameFixture(t *testing.T) *webNameFixture {
	t.Helper()
	f := &webNameFixture{t: t, pub: &fakePublisher{calls: make(chan *fakePublication, 8)}, addr: "192.168.2.117", hostname: "smartfinch-pi"}
	f.w = newWebNameAnnouncer(log.New(io.Discard, "", 0), f.pub,
		func() string { f.mu.Lock(); defer f.mu.Unlock(); return f.addr },
		func() string { f.mu.Lock(); defer f.mu.Unlock(); return f.hostname })
	f.w.poll = 10 * time.Millisecond
	f.w.retry = 20 * time.Millisecond
	f.w.maxRetry = 50 * time.Millisecond
	f.w.conflictWait = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.done = cancel, make(chan struct{})
	go func() {
		defer close(f.done)
		f.w.run(ctx)
	}()
	t.Cleanup(func() {
		f.cancel()
		<-f.done
	})
	return f
}

func (f *webNameFixture) setAddr(addr string) {
	f.mu.Lock()
	f.addr = addr
	f.mu.Unlock()
}

func (f *webNameFixture) nextCall() *fakePublication {
	f.t.Helper()
	select {
	case p := <-f.pub.calls:
		return p
	case <-time.After(2 * time.Second):
		f.t.Fatal("avahi-publish was not started")
		return nil
	}
}

func (f *webNameFixture) noCall(wait time.Duration) {
	f.t.Helper()
	select {
	case p := <-f.pub.calls:
		f.t.Fatalf("unexpected publication of %s → %s", p.name, p.addr)
	case <-time.After(wait):
	}
}

func (f *webNameFixture) waitState(state string) WebNameStatus {
	f.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		st := f.w.snapshot()
		if st.State == state {
			return st
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("web name state %q, want %q", st.State, state)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitEnded(t *testing.T, p *fakePublication) {
	t.Helper()
	select {
	case <-p.ended:
	case <-time.After(2 * time.Second):
		t.Fatalf("publication of %s → %s was not stopped", p.name, p.addr)
	}
}

func TestWebNameIsPublishedUntilConfirmed(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")

	p := f.nextCall()
	if p.name != "amsel" || p.addr != "192.168.2.117" {
		t.Fatalf("published %s → %s", p.name, p.addr)
	}
	f.waitState(WebNameStarting)
	p.established()
	st := f.waitState(WebNamePublished)
	if st.Name != "amsel" || st.Address != "192.168.2.117" {
		t.Fatalf("status %+v", st)
	}
	// Running and unchanged: polling must not restart it.
	f.noCall(50 * time.Millisecond)
}

func TestWebNameEqualToHostnameIsNotPublished(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("smartfinch-pi")
	f.noCall(50 * time.Millisecond)
	f.waitState(WebNameOff)

	// The hostname changes away from the web name: now it needs its own record.
	f.mu.Lock()
	f.hostname = "vogelstation"
	f.mu.Unlock()
	f.w.notify()
	if p := f.nextCall(); p.name != "smartfinch-pi" {
		t.Fatalf("published %q", p.name)
	}
}

func TestWebNameFollowsAddressChange(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")
	first := f.nextCall()

	// WLAN gone, hotspot up: the name must point at the hotspot address.
	f.setAddr(HotspotAddress)
	waitEnded(t, first)
	if p := f.nextCall(); p.addr != HotspotAddress {
		t.Fatalf("republished with %s", p.addr)
	}
}

func TestWebNameWithoutAddressWaits(t *testing.T) {
	f := newWebNameFixture(t)
	f.setAddr("")
	f.w.set("amsel")
	f.waitState(WebNameNoAddress)
	f.noCall(30 * time.Millisecond)
	f.setAddr("10.0.0.5")
	if p := f.nextCall(); p.addr != "10.0.0.5" {
		t.Fatalf("published with %s", p.addr)
	}
}

func TestWebNameConflictIsReportedAndNotRetried(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")
	f.nextCall().result <- errNameConflict
	st := f.waitState(WebNameConflict)
	if st.Name != "amsel" {
		t.Fatalf("status %+v", st)
	}
	// No retry under the same name: avahi would only pick amsel-2.
	f.noCall(60 * time.Millisecond)

	// A new name is tried right away.
	f.w.set("buchfink")
	if p := f.nextCall(); p.name != "buchfink" {
		t.Fatalf("published %q", p.name)
	}
}

func TestWebNameMissingPublisherIsUnavailable(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")
	f.nextCall().result <- errPublisherMissing
	f.waitState(WebNameUnavailable)
	f.noCall(60 * time.Millisecond)
}

func TestWebNameFailureIsRetried(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")
	// avahi-daemon restarted (hostname change): avahi-publish exits.
	f.nextCall().result <- errors.New("client failure")
	f.waitState(WebNameError)
	if p := f.nextCall(); p.name != "amsel" {
		t.Fatalf("retried with %q", p.name)
	}
}

func TestWebNameClearedStopsPublisher(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")
	p := f.nextCall()
	f.w.set("")
	waitEnded(t, p)
	f.waitState(WebNameOff)
}

func TestWebNameStopEndsPublisher(t *testing.T) {
	f := newWebNameFixture(t)
	f.w.set("amsel")
	p := f.nextCall()
	f.cancel()
	<-f.done
	waitEnded(t, p)
}

func TestSafeModeWebNameIsSimulated(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Now(), "safe")
	defer a.Close()
	if st := a.WebNameStatus(); st.State != WebNameOff {
		t.Fatalf("without web name: %+v", st)
	}
	a.SetWebName("amsel")
	st := a.WebNameStatus()
	if st.State != WebNamePublished || st.Name != "amsel" || !st.Simulated {
		t.Fatalf("safe mode status %+v", st)
	}
	if a.webName != nil {
		t.Fatal("safe mode must not start avahi-publish")
	}
	if err := a.SetHostname(context.Background(), "amsel"); err != nil {
		t.Fatal(err)
	}
	if st := a.WebNameStatus(); st.State != WebNameOff {
		t.Fatalf("web name equal to hostname: %+v", st)
	}
}

func TestPrimaryIPv4PrefersWiFiAndSkipsLinkLocal(t *testing.T) {
	all := []string{"10.42.0.1", "169.254.3.7", "192.168.1.57"}
	for _, tc := range []struct {
		name, wifi string
		all        []string
		want       string
	}{
		{"wifi address wins", "192.168.1.57", all, "192.168.1.57"},
		{"first other address", "", []string{"169.254.3.7", "192.168.1.57"}, "192.168.1.57"},
		{"LAN before VPN", "", []string{"100.105.33.97", "169.254.3.7", "192.168.2.124"}, "192.168.2.124"},
		{"only a public address", "", []string{"169.254.3.7", "100.105.33.97"}, "100.105.33.97"},
		{"only link-local", "", []string{"169.254.3.7"}, ""},
		{"no address", "", nil, ""},
	} {
		if got := primaryIPv4(tc.wifi, tc.all); got != tc.want {
			t.Errorf("%s: primaryIPv4(%q, %v) = %q, want %q", tc.name, tc.wifi, tc.all, got, tc.want)
		}
	}
}
