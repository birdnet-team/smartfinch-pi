package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testAsset = "smartfinch-linux-arm64"

// fakeGitHub serves releases/latest and the release files like GitHub.
type fakeGitHub struct {
	mu       sync.Mutex
	tag      string
	binary   []byte
	sums     string // "" = computed from binary
	status   int    // of releases/latest; 0 = 200
	assets   []string
	pre      bool
	requests []*http.Request
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Clone(context.Background()))
	f.mu.Unlock()
	switch r.URL.Path {
	case "/repos/" + DefaultRepo + "/releases/latest":
		if f.status != 0 {
			w.WriteHeader(f.status)
			return
		}
		assets := []map[string]any{}
		for _, name := range f.assets {
			assets = append(assets, map[string]any{"name": name, "size": len(f.binary)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     f.tag,
			"html_url":     "https://github.com/" + DefaultRepo + "/releases/tag/" + f.tag,
			"published_at": "2026-11-01T10:00:00Z",
			"prerelease":   f.pre,
			"assets":       assets,
		})
	case "/" + DefaultRepo + "/releases/download/" + f.tag + "/" + sumsAsset:
		sums := f.sums
		if sums == "" {
			sums = fmt.Sprintf("%x  install.sh\n%x  %s\n", sha256.Sum256([]byte("x")), sha256.Sum256(f.binary), testAsset)
		}
		fmt.Fprint(w, sums)
	case "/" + DefaultRepo + "/releases/download/" + f.tag + "/" + testAsset:
		w.Header().Set("Content-Length", fmt.Sprint(len(f.binary)))
		_, _ = w.Write(f.binary)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeGitHub) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

type fakeTrigger struct {
	mu        sync.Mutex
	calls     int
	simulated bool
	err       error
}

func (f *fakeTrigger) StartUpdate() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.simulated, f.err
}

func (f *fakeTrigger) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func newRelease(tag string) *fakeGitHub {
	return &fakeGitHub{tag: tag, binary: []byte("smartfinch " + tag), assets: []string{"install.sh", testAsset, sumsAsset}}
}

func newTestManager(t *testing.T, gh *fakeGitHub, current string, trigger Trigger) (*Manager, string) {
	t.Helper()
	ts := httptest.NewTLSServer(gh)
	t.Cleanup(ts.Close)
	dir := filepath.Join(t.TempDir(), "update")
	m, err := New(Options{
		Current:     current,
		Dir:         dir,
		Asset:       testAsset,
		Trigger:     trigger,
		APIURL:      ts.URL,
		DownloadURL: ts.URL,
		Client:      ts.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return m, dir
}

// waitInstall waits until the background download has ended.
func waitInstall(t *testing.T, m *Manager) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st := m.Status(); st.Install.State != InstallDownloading {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("download did not finish")
	return Status{}
}

// Acceptance criterion: without a click the Pi opens no connection to the
// release server; the check itself sends nothing about the device.
func TestNoConnectionWithoutCheckAndAnonymousRequest(t *testing.T) {
	gh := newRelease("v0.2.0")
	m, _ := newTestManager(t, gh, "v0.1.0", &fakeTrigger{})

	st := m.Status()
	if st.Current != "v0.1.0" || !st.Release || st.Check != nil || st.Install.State != InstallIdle || st.Last != nil {
		t.Fatalf("unexpected initial status %+v", st)
	}
	if n := gh.requestCount(); n != 0 {
		t.Fatalf("status made %d requests to the release server", n)
	}

	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := gh.requestCount(); n != 1 {
		t.Fatalf("check made %d requests, want 1", n)
	}
	req := gh.requests[0]
	if req.URL.RawQuery != "" || req.Header.Get("User-Agent") != userAgent || req.Header.Get("Cookie") != "" {
		t.Fatalf("request carries more than the request itself: %s, headers %v", req.URL, req.Header)
	}
	if strings.Contains(req.Header.Get("User-Agent"), "0.1.0") {
		t.Fatal("User-Agent reveals the installed version")
	}
}

func TestCheckFindsNewerRelease(t *testing.T) {
	m, _ := newTestManager(t, newRelease("v0.2.0"), "v0.1.0", &fakeTrigger{})
	st, err := m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c := st.Check
	if c == nil || !c.Available || c.Latest != "v0.2.0" || c.Code != "" {
		t.Fatalf("unexpected check %+v", c)
	}
	if c.NotesURL != "https://github.com/"+DefaultRepo+"/releases/tag/v0.2.0" {
		t.Fatalf("notes URL %q", c.NotesURL)
	}
	if c.PublishedAt == nil || !c.PublishedAt.Equal(time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("published %v", c.PublishedAt)
	}
}

func TestCheckUpToDateOffersNothing(t *testing.T) {
	m, _ := newTestManager(t, newRelease("v0.2.0"), "v0.2.0", &fakeTrigger{})
	st, err := m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Check.Available || st.Check.Latest != "v0.2.0" {
		t.Fatalf("unexpected check %+v", st.Check)
	}
	if _, err := m.Install("v0.2.0"); !errors.Is(err, ErrNotChecked) {
		t.Fatalf("install of the running version: %v, want ErrNotChecked", err)
	}
}

func TestCheckErrorCodes(t *testing.T) {
	notFound := newRelease("v0.2.0")
	notFound.status = http.StatusNotFound
	limited := newRelease("v0.2.0")
	limited.status = http.StatusForbidden
	noBinary := newRelease("v0.2.0")
	noBinary.assets = []string{"install.sh", "smartfinch-linux-armv7", sumsAsset}
	noSums := newRelease("v0.2.0")
	noSums.assets = []string{testAsset}
	pre := newRelease("v0.3.0-rc1")
	pre.pre = true

	for name, c := range map[string]struct {
		gh   *fakeGitHub
		code string
	}{
		"no stable release":   {notFound, CodeNoRelease},
		"rate limited":        {limited, CodeUnavailable},
		"no binary for arch":  {noBinary, CodeNoBinary},
		"no SHA256SUMS":       {noSums, CodeNoBinary},
		"pre-release offered": {pre, CodeUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newTestManager(t, c.gh, "v0.1.0", &fakeTrigger{})
			st, err := m.Check(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if st.Check.Code != c.code {
				t.Fatalf("code %q (%s), want %q", st.Check.Code, st.Check.Error, c.code)
			}
			if _, err := m.Install("v0.2.0"); !errors.Is(err, ErrNotChecked) {
				t.Fatalf("install after a failed check: %v, want ErrNotChecked", err)
			}
		})
	}
}

func TestCheckOffline(t *testing.T) {
	ts := httptest.NewTLSServer(newRelease("v0.2.0"))
	url := ts.URL
	ts.Close()
	m, err := New(Options{Current: "v0.1.0", Dir: t.TempDir(), Asset: testAsset, Trigger: &fakeTrigger{}, APIURL: url, DownloadURL: url})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := m.Check(context.Background())
	if st.Check.Code != CodeOffline {
		t.Fatalf("code %q (%s), want offline", st.Check.Code, st.Check.Error)
	}
}

// A Pi without RTC and without NTP yet may live in 1970: TLS then rejects
// the certificate as "not yet valid", which the UI explains as a clock
// problem.
func TestCheckWrongClock(t *testing.T) {
	ts := httptest.NewTLSServer(newRelease("v0.2.0"))
	t.Cleanup(ts.Close)
	transport := ts.Client().Transport.(*http.Transport).Clone()
	transport.TLSClientConfig = transport.TLSClientConfig.Clone()
	transport.TLSClientConfig.Time = func() time.Time { return time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC) }
	m, err := New(Options{
		Current: "v0.1.0", Dir: t.TempDir(), Asset: testAsset, Trigger: &fakeTrigger{},
		APIURL: ts.URL, DownloadURL: ts.URL, Client: &http.Client{Transport: transport},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := m.Check(context.Background())
	if st.Check.Code != CodeClock {
		t.Fatalf("code %q (%s), want clock", st.Check.Code, st.Check.Error)
	}
}

func TestInstallDownloadsVerifiesAndStartsUnit(t *testing.T) {
	gh := newRelease("v0.2.0")
	trigger := &fakeTrigger{}
	m, dir := newTestManager(t, gh, "v0.1.0", trigger)
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install("v0.3.0"); !errors.Is(err, ErrNotChecked) {
		t.Fatalf("install of a version not offered: %v", err)
	}
	st, err := m.Install("v0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if st.Install.State != InstallDownloading || st.Install.Version != "v0.2.0" {
		t.Fatalf("install state %+v", st.Install)
	}

	st = waitInstall(t, m)
	if st.Install.State != InstallRestarting || st.Install.ReceivedBytes != int64(len(gh.binary)) {
		t.Fatalf("install state %+v", st.Install)
	}
	if trigger.count() != 1 {
		t.Fatalf("update unit started %d times", trigger.count())
	}
	staged, err := os.ReadFile(filepath.Join(dir, stagedName))
	if err != nil || string(staged) != string(gh.binary) {
		t.Fatalf("staged binary %q, %v", staged, err)
	}
	var p pending
	if err := readJSON(filepath.Join(dir, pendingName), &p); err != nil {
		t.Fatal(err)
	}
	if p.Version != "v0.2.0" || p.From != "v0.1.0" || p.SHA256 != fmt.Sprintf("%x", sha256.Sum256(gh.binary)) {
		t.Fatalf("pending %+v", p)
	}
	if _, err := os.Stat(filepath.Join(dir, downloadName)); !os.IsNotExist(err) {
		t.Fatal("partial download left behind")
	}
	// The unit has not reported yet: a second install waits.
	if _, err := m.Install("v0.2.0"); !errors.Is(err, ErrBusy) {
		t.Fatalf("second install while restarting: %v, want ErrBusy", err)
	}
	if _, err := m.Check(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("check while restarting: %v, want ErrBusy", err)
	}

	// The unit reports a failed swap without restarting the service: the
	// attempt is over.
	if err := writeJSONAtomic(filepath.Join(dir, statusName), ApplyStatus{
		State: ApplyFailed, From: "v0.1.0", To: "v0.2.0", StartedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.Last == nil || st.Last.State != ApplyFailed {
		t.Fatalf("last %+v", st.Last)
	}
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatalf("check after the outcome: %v", err)
	}
}

func TestInstallRejectsChecksumMismatch(t *testing.T) {
	gh := newRelease("v0.2.0")
	gh.sums = fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("something else")), testAsset)
	trigger := &fakeTrigger{}
	m, dir := newTestManager(t, gh, "v0.1.0", trigger)
	failed := make(chan string, 1)
	m.opts.OnFailure = func(version, code string) { failed <- version + " " + code }
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install("v0.2.0"); err != nil {
		t.Fatal(err)
	}
	st := waitInstall(t, m)
	if st.Install.State != InstallFailed || st.Install.Code != CodeChecksum {
		t.Fatalf("install state %+v", st.Install)
	}
	// The device notices learn of it (F-83).
	select {
	case got := <-failed:
		if got != "v0.2.0 checksum" {
			t.Fatalf("OnFailure(%s)", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnFailure not called")
	}
	if trigger.count() != 0 {
		t.Fatal("update unit started for a damaged download")
	}
	for _, name := range []string{downloadName, stagedName, pendingName} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", name)
		}
	}
}

func TestInstallSimulatedAndUnitErrors(t *testing.T) {
	for name, c := range map[string]struct {
		trigger *fakeTrigger
		state   string
		code    string
	}{
		"safe mode":    {&fakeTrigger{simulated: true}, InstallSimulated, ""},
		"unit missing": {&fakeTrigger{err: errors.New("Unit smartfinch-update.service not found")}, InstallFailed, CodeStartFailed},
	} {
		t.Run(name, func(t *testing.T) {
			m, dir := newTestManager(t, newRelease("v0.2.0"), "v0.1.0", c.trigger)
			if _, err := m.Check(context.Background()); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Install("v0.2.0"); err != nil {
				t.Fatal(err)
			}
			st := waitInstall(t, m)
			if st.Install.State != c.state || st.Install.Code != c.code {
				t.Fatalf("install state %+v", st.Install)
			}
			// Nothing waits for a unit that does not run.
			for _, name := range []string{stagedName, pendingName} {
				if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Fatalf("%s left behind", name)
				}
			}
			if _, err := m.Install("v0.2.0"); errors.Is(err, ErrBusy) {
				t.Fatal("still busy after the attempt ended")
			} else if err != nil {
				t.Fatal(err)
			}
			// The second attempt downloads in the background as well. Before
			// it ends, the temp dir cleanup races its files and fails with
			// "directory not empty" (seen in CI).
			waitInstall(t, m)
		})
	}
}

// While the update unit swaps (status.json "applying"), nothing new starts;
// an "applying" left by a power loss expires.
func TestApplyingBlocksAndExpires(t *testing.T) {
	m, dir := newTestManager(t, newRelease("v0.2.0"), "v0.1.0", &fakeTrigger{})
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := filepath.Join(dir, statusName)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONAtomic(status, ApplyStatus{State: ApplyRunning, To: "v0.2.0", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install("v0.2.0"); !errors.Is(err, ErrBusy) {
		t.Fatalf("install while applying: %v, want ErrBusy", err)
	}
	if err := writeJSONAtomic(status, ApplyStatus{State: ApplyRunning, To: "v0.2.0", StartedAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.Last.State != ApplyInterrupted {
		t.Fatalf("stale applying reported as %q", st.Last.State)
	}
	if _, err := m.Install("v0.2.0"); err != nil {
		t.Fatalf("install after an interrupted swap: %v", err)
	}
	waitInstall(t, m)
}

func TestNewValidatesRepo(t *testing.T) {
	for _, repo := range []string{"owner", "a/b/c", "owner/na me", "../x"} {
		if _, err := New(Options{Repo: repo, Dir: t.TempDir(), Trigger: &fakeTrigger{}}); err == nil {
			t.Errorf("repo %q accepted", repo)
		}
	}
	if _, err := New(Options{Repo: "fork-owner/smartfinch-pi", Dir: t.TempDir(), Trigger: &fakeTrigger{}}); err != nil {
		t.Fatal(err)
	}
}

// A swap that did not install becomes a device notice (F-83).
func TestApplyStatusProblem(t *testing.T) {
	for state, want := range map[string]string{
		ApplyInstalled:   "",
		ApplyRunning:     "",
		ApplyFailed:      "update_failed",
		ApplyRolledBack:  "update_rolled_back",
		ApplyInterrupted: "update_interrupted",
	} {
		if got := (&ApplyStatus{State: state}).Problem(); got != want {
			t.Errorf("%s: Problem() = %q, want %q", state, got, want)
		}
	}
	var none *ApplyStatus
	if none.Problem() != "" {
		t.Error("nil status has no problem")
	}
}
