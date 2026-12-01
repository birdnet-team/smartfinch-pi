// Package update installs a new app version from the UI (F-39).
//
// Only on request: Check asks the release server for the newest stable
// release; Install downloads this architecture's binary into the staging
// directory, checks it against the release's SHA256SUMS and starts the
// update unit (smartfinch-update.service). The service itself may not write
// /opt (ProtectSystem=strict); the unit runs Apply as root: it swaps the
// binary in with one rename, keeps the previous one as .old, restarts the
// service and puts the old binary back if the new version does not answer
// /healthz. Nothing runs in the background and nothing contacts the release
// server without one of the two calls (privacy.md P-1).
package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Trigger starts the update unit (system.Adapter, with safe-mode simulation).
type Trigger interface {
	// StartUpdate starts the unit without waiting for it; simulated reports
	// that safe mode did nothing.
	StartUpdate() (simulated bool, err error)
}

// Options configures a Manager.
type Options struct {
	Current string // running version (main.version)
	Repo    string // GitHub owner/name; DefaultRepo if empty
	Dir     string // staging directory (SMARTFINCH_UPDATE_DIR)
	Asset   string // binary of this platform; AssetName(GOOS, GOARCH) if empty
	Trigger Trigger
	Logger  *log.Logger
	// OnFailure, if set, learns of a failed download or hand-over to the
	// update unit (device notices, F-83). Called outside the lock.
	OnFailure func(version, code string)

	// Tests replace these; zero values select production defaults.
	APIURL      string
	DownloadURL string
	Client      *http.Client
	Now         func() time.Time
}

// Install states.
const (
	InstallIdle        = "idle"
	InstallDownloading = "downloading"
	// InstallRestarting: the update unit runs; it restarts the service.
	InstallRestarting = "restarting"
	InstallSimulated  = "simulated"
	InstallFailed     = "failed"
)

var (
	// ErrBusy: a download or swap is under way.
	ErrBusy = errors.New("an update is already in progress")
	// ErrNotChecked: Install names a version the last check did not offer.
	ErrNotChecked = errors.New("check for updates first; only the version found can be installed")
)

const (
	checkTimeout    = 20 * time.Second
	downloadTimeout = 15 * time.Minute
)

// CheckResult is the answer of the last check.
type CheckResult struct {
	CheckedAt   time.Time  `json:"checkedAt"`
	Latest      string     `json:"latest,omitempty"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	NotesURL    string     `json:"notesUrl,omitempty"`
	Available   bool       `json:"available"`
	Code        string     `json:"code,omitempty"`
	Error       string     `json:"error,omitempty"`
}

// InstallState is the download and hand-over in this process.
type InstallState struct {
	State         string `json:"state"`
	Version       string `json:"version,omitempty"`
	ReceivedBytes int64  `json:"receivedBytes"`
	TotalBytes    int64  `json:"totalBytes"`
	Code          string `json:"code,omitempty"`
	Error         string `json:"error,omitempty"`
}

// Status is everything the settings panel shows.
type Status struct {
	Current string       `json:"current"`
	Release bool         `json:"release"` // false: development build
	Check   *CheckResult `json:"check"`
	Install InstallState `json:"install"`
	Last    *ApplyStatus `json:"last"` // last swap, from the update unit
}

// Manager runs checks and downloads; safe for concurrent use.
type Manager struct {
	opts   Options
	client releaseClient

	mu          sync.Mutex
	check       *CheckResult
	release     *Release // installable release of the last check
	install     InstallState
	triggeredAt time.Time
	received    atomic.Int64
}

// New validates opts and fills in the defaults.
func New(opts Options) (*Manager, error) {
	if opts.Repo == "" {
		opts.Repo = DefaultRepo
	}
	if !validRepo(opts.Repo) {
		return nil, fmt.Errorf("invalid release repository %q", opts.Repo)
	}
	if opts.Dir == "" || opts.Trigger == nil {
		return nil, errors.New("update: staging directory and trigger are required")
	}
	if opts.Asset == "" {
		opts.Asset = AssetName(runtime.GOOS, runtime.GOARCH)
	}
	if opts.Logger == nil {
		opts.Logger = log.New(io.Discard, "", 0)
	}
	if opts.APIURL == "" {
		opts.APIURL = GitHubAPI
	}
	if opts.DownloadURL == "" {
		opts.DownloadURL = GitHubDownloads
	}
	if opts.Client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSHandshakeTimeout = 15 * time.Second
		transport.ResponseHeaderTimeout = 30 * time.Second
		opts.Client = &http.Client{Transport: transport}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Manager{
		opts: opts,
		client: releaseClient{
			http:      opts.Client,
			api:       strings.TrimRight(opts.APIURL, "/"),
			downloads: strings.TrimRight(opts.DownloadURL, "/"),
			repo:      opts.Repo,
			asset:     opts.Asset,
		},
		install: InstallState{State: InstallIdle},
	}, nil
}

// Status reports the current state without contacting the release server.
func (m *Manager) Status() Status {
	last := readApplyStatus(m.opts.Dir, m.opts.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked(last)
}

func (m *Manager) statusLocked(last *ApplyStatus) Status {
	st := Status{
		Current: m.opts.Current,
		Release: IsRelease(m.opts.Current),
		Install: m.install,
		Last:    last,
	}
	if st.Install.State == InstallDownloading {
		st.Install.ReceivedBytes = m.received.Load()
	}
	if m.check != nil {
		c := *m.check
		st.Check = &c
	}
	return st
}

// busyLocked: a download runs, or the update unit has not reported an
// outcome for the attempt this process started (given up after
// applyStaleAfter, e.g. when the unit died before writing anything).
func (m *Manager) busyLocked(last *ApplyStatus) bool {
	if last != nil && last.State == ApplyRunning {
		return true
	}
	switch m.install.State {
	case InstallDownloading:
		return true
	case InstallRestarting:
		if last != nil && last.To == m.install.Version && !last.StartedAt.Before(m.triggeredAt) {
			return false
		}
		return m.opts.Now().Sub(m.triggeredAt) < applyStaleAfter
	}
	return false
}

// Check asks the release server for the newest stable release. Failures end
// up in the result (Check.Code), not in the error; ErrBusy while an update
// runs.
func (m *Manager) Check(ctx context.Context) (Status, error) {
	if st, busy := m.busyStatus(); busy {
		return st, ErrBusy
	}

	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	rel, err := m.client.latest(ctx)
	res := CheckResult{CheckedAt: m.opts.Now().UTC()}
	var installable *Release
	if err != nil {
		res.Code, res.Error = codeOf(err), err.Error()
		m.opts.Logger.Printf("update check failed: %v", err)
	} else {
		res.Latest = rel.Version
		res.NotesURL = rel.NotesURL
		if !rel.PublishedAt.IsZero() {
			published := rel.PublishedAt.UTC()
			res.PublishedAt = &published
		}
		res.Available = Newer(rel.Version, m.opts.Current)
		switch {
		case !res.Available:
		case rel.BinaryURL == "" || rel.SumsURL == "":
			res.Code = CodeNoBinary
			res.Error = fmt.Sprintf("release %s lacks %s or %s", rel.Version, m.opts.Asset, sumsAsset)
		default:
			installable = &rel
		}
		m.opts.Logger.Printf("update check: latest release %s, installed %s", rel.Version, m.opts.Current)
	}

	last := readApplyStatus(m.opts.Dir, m.opts.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	m.check = &res
	m.release = installable
	return m.statusLocked(last), nil
}

func (m *Manager) busyStatus() (Status, bool) {
	last := readApplyStatus(m.opts.Dir, m.opts.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked(last), m.busyLocked(last)
}

// Install starts downloading version, which must be the one the last check
// offered, and returns at once; Status follows the progress.
func (m *Manager) Install(version string) (Status, error) {
	last := readApplyStatus(m.opts.Dir, m.opts.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busyLocked(last) {
		return m.statusLocked(last), ErrBusy
	}
	if m.release == nil || m.release.Version != version {
		return m.statusLocked(last), ErrNotChecked
	}
	rel := *m.release
	m.install = InstallState{State: InstallDownloading, Version: rel.Version, TotalBytes: rel.BinarySize}
	m.received.Store(0)
	m.opts.Logger.Printf("update to %s requested", rel.Version)
	go m.run(rel)
	return m.statusLocked(last), nil
}

// run downloads and verifies rel, then hands it to the update unit.
func (m *Manager) run(rel Release) {
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()

	sum, err := m.download(ctx, rel)
	if err == nil {
		err = writeJSONAtomic(m.path(pendingName), pending{
			Version: rel.Version,
			From:    m.opts.Current,
			SHA256:  hex.EncodeToString(sum),
		})
	}
	if err != nil {
		m.removeStaged()
		m.finish(InstallFailed, err)
		return
	}
	m.opts.Logger.Printf("update %s downloaded, sha256 %x verified; starting the update unit", rel.Version, sum)

	simulated, err := m.opts.Trigger.StartUpdate()
	switch {
	case err != nil:
		m.removeStaged()
		m.finish(InstallFailed, &Error{CodeStartFailed, err})
	case simulated:
		m.removeStaged()
		m.finish(InstallSimulated, nil)
	default:
		m.mu.Lock()
		m.triggeredAt = m.opts.Now()
		m.mu.Unlock()
		m.finish(InstallRestarting, nil)
	}
}

func (m *Manager) finish(state string, err error) {
	m.mu.Lock()
	m.install.State = state
	m.install.ReceivedBytes = m.received.Load()
	version, code := m.install.Version, ""
	if err != nil {
		m.install.Code, m.install.Error = codeOf(err), err.Error()
		code = m.install.Code
		m.opts.Logger.Printf("update to %s failed: %v", m.install.Version, err)
	}
	m.mu.Unlock()
	if state == InstallFailed && m.opts.OnFailure != nil {
		m.opts.OnFailure(version, code)
	}
}

// download writes the binary to the staging directory while hashing it and
// returns its SHA-256 once it matches SHA256SUMS.
func (m *Manager) download(ctx context.Context, rel Release) ([]byte, error) {
	if err := os.MkdirAll(m.opts.Dir, 0o750); err != nil {
		return nil, &Error{CodeFailed, err}
	}
	m.removeStaged()
	want, err := m.client.checksum(ctx, rel)
	if err != nil {
		return nil, err
	}
	resp, err := m.client.get(ctx, rel.BinaryURL, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxBinarySize {
		return nil, &Error{CodeFailed, fmt.Errorf("binary too large: %d bytes", resp.ContentLength)}
	}
	if resp.ContentLength > 0 {
		m.mu.Lock()
		m.install.TotalBytes = resp.ContentLength
		m.mu.Unlock()
	}

	path := m.path(downloadName)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return nil, &Error{CodeFailed, err}
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, progress{&m.received}), io.LimitReader(resp.Body, maxBinarySize+1))
	if err == nil && n > maxBinarySize {
		err = &Error{CodeFailed, errors.New("binary too large")}
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		// Write errors (disk full) carry the path; read errors are the
		// connection.
		var pathErr *fs.PathError
		if _, coded := err.(*Error); !coded && !errors.As(err, &pathErr) {
			err = &Error{CodeOffline, err}
		}
		return nil, err
	}
	got := h.Sum(nil)
	if !bytes.Equal(got, want) {
		os.Remove(path)
		return nil, &Error{CodeChecksum, fmt.Errorf("sha256 %x, SHA256SUMS lists %x", got, want)}
	}
	if err := os.Rename(path, m.path(stagedName)); err != nil {
		os.Remove(path)
		return nil, &Error{CodeFailed, err}
	}
	return got, nil
}

func (m *Manager) path(name string) string {
	return filepath.Join(m.opts.Dir, name)
}

func (m *Manager) removeStaged() {
	for _, name := range []string{pendingName, stagedName, downloadName} {
		os.Remove(m.path(name))
	}
}

// progress counts downloaded bytes for Status.
type progress struct{ n *atomic.Int64 }

func (p progress) Write(b []byte) (int, error) {
	p.n.Add(int64(len(b)))
	return len(b), nil
}
