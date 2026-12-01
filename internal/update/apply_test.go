package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeDevice stands in for systemd and the app: Restart "starts" whatever
// the installed binary file contains, /healthz answers for it.
//
//	"smartfinch v0.2.0"        healthy as v0.2.0
//	"smartfinch-crashy v0.2.0" healthy on the first request only
//	anything else              does not start
type fakeDevice struct {
	binary string

	mu       sync.Mutex
	running  string
	restarts int
	calls    int
}

func (d *fakeDevice) restart(context.Context) error {
	data, err := os.ReadFile(d.binary)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.running = string(data)
	d.restarts++
	d.calls = 0
	return nil
}

func (d *fakeDevice) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	running := d.running
	d.calls++
	calls := d.calls
	d.mu.Unlock()
	name, version, _ := strings.Cut(running, " ")
	healthy := name == "smartfinch" || (name == "smartfinch-crashy" && calls == 1)
	if !healthy {
		http.Error(w, "down", http.StatusBadGateway)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "version": version})
}

func (d *fakeDevice) restartCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.restarts
}

type applyFixture struct {
	dir, binary string
	device      *fakeDevice
	opts        ApplyOptions
}

// newApplyFixture installs "smartfinch v0.1.0" (running) and stages newBinary
// as the download of v0.2.0.
func newApplyFixture(t *testing.T, newBinary string) *applyFixture {
	t.Helper()
	root := t.TempDir()
	f := &applyFixture{dir: filepath.Join(root, "update"), binary: filepath.Join(root, "opt", "smartfinch")}
	for _, dir := range []string{f.dir, filepath.Dir(f.binary)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(f.binary, []byte("smartfinch v0.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.device = &fakeDevice{binary: f.binary, running: "smartfinch v0.1.0"}
	health := httptest.NewServer(f.device)
	t.Cleanup(health.Close)
	f.stage(t, newBinary, "")
	f.opts = ApplyOptions{
		Dir:          f.dir,
		Binary:       f.binary,
		HealthURL:    health.URL + "/healthz",
		Restart:      f.device.restart,
		StartTimeout: 200 * time.Millisecond,
		Settle:       20 * time.Millisecond,
		Poll:         10 * time.Millisecond,
	}
	return f
}

// stage writes the hand-over the service leaves; sum "" = the real one.
func (f *applyFixture) stage(t *testing.T, content, sum string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, stagedName), []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	if sum == "" {
		s := sha256.Sum256([]byte(content))
		sum = hex.EncodeToString(s[:])
	}
	if err := writeJSONAtomic(filepath.Join(f.dir, pendingName), pending{Version: "v0.2.0", From: "v0.1.0", SHA256: sum}); err != nil {
		t.Fatal(err)
	}
}

func (f *applyFixture) read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// assertHandOverGone: one attempt per download, whatever the outcome.
func (f *applyFixture) assertHandOverGone(t *testing.T) {
	t.Helper()
	for _, name := range []string{pendingName, stagedName} {
		if _, err := os.Stat(filepath.Join(f.dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", name)
		}
	}
}

func (f *applyFixture) status(t *testing.T) ApplyStatus {
	t.Helper()
	var st ApplyStatus
	if err := readJSON(filepath.Join(f.dir, statusName), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestApplyInstallsAndKeepsPreviousVersion(t *testing.T) {
	f := newApplyFixture(t, "smartfinch v0.2.0")
	st, err := Apply(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if st.State != ApplyInstalled || st.From != "v0.1.0" || st.To != "v0.2.0" || st.FinishedAt == nil {
		t.Fatalf("status %+v", st)
	}
	if got := f.read(t, f.binary); got != "smartfinch v0.2.0" {
		t.Fatalf("installed %q", got)
	}
	if got := f.read(t, f.binary+".old"); got != "smartfinch v0.1.0" {
		t.Fatalf(".old holds %q", got)
	}
	if info, err := os.Stat(f.binary); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0) {
		t.Fatalf("installed binary not executable: %v %v", info, err)
	}
	if f.device.restartCount() != 1 {
		t.Fatalf("%d restarts, want 1", f.device.restartCount())
	}
	if f.status(t).State != ApplyInstalled {
		t.Fatal("status.json does not report the install")
	}
	f.assertHandOverGone(t)
	for _, name := range []string{".new", ".old.tmp", ".rollback"} {
		if _, err := os.Stat(f.binary + name); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", name)
		}
	}
}

// Acceptance criterion: a failed update does not make the device unusable.
func TestApplyRollsBackWhenNewVersionDoesNotStart(t *testing.T) {
	f := newApplyFixture(t, "broken v0.2.0")
	st, err := Apply(context.Background(), f.opts)
	if err == nil {
		t.Fatal("a version that does not start must report an error")
	}
	if st.State != ApplyRolledBack || st.Error == "" {
		t.Fatalf("status %+v", st)
	}
	if got := f.read(t, f.binary); got != "smartfinch v0.1.0" {
		t.Fatalf("after the rollback %q is installed", got)
	}
	if f.device.restartCount() != 2 || f.device.running != "smartfinch v0.1.0" {
		t.Fatalf("restarts %d, running %q", f.device.restartCount(), f.device.running)
	}
	if f.status(t).State != ApplyRolledBack {
		t.Fatal("status.json does not report the rollback")
	}
	f.assertHandOverGone(t)
}

// A version that answers once and then crashes must not pass.
func TestApplyRollsBackWhenNewVersionCrashesAfterStart(t *testing.T) {
	f := newApplyFixture(t, "smartfinch-crashy v0.2.0")
	st, err := Apply(context.Background(), f.opts)
	if err == nil || st.State != ApplyRolledBack {
		t.Fatalf("status %+v, err %v", st, err)
	}
	if got := f.read(t, f.binary); got != "smartfinch v0.1.0" {
		t.Fatalf("after the rollback %q is installed", got)
	}
}

// The health check wants the new version, not just any answer: a binary
// that reports the old version is not the update.
func TestApplyRejectsWrongVersion(t *testing.T) {
	f := newApplyFixture(t, "smartfinch v0.1.9")
	st, err := Apply(context.Background(), f.opts)
	if err == nil || st.State != ApplyRolledBack {
		t.Fatalf("status %+v, err %v", st, err)
	}
}

func TestApplyRefusesChangedStagedFile(t *testing.T) {
	f := newApplyFixture(t, "smartfinch v0.2.0")
	sum := sha256.Sum256([]byte("what the service verified"))
	f.stage(t, "smartfinch v0.2.0", hex.EncodeToString(sum[:]))
	st, err := Apply(context.Background(), f.opts)
	if err == nil || st.State != ApplyFailed {
		t.Fatalf("status %+v, err %v", st, err)
	}
	if got := f.read(t, f.binary); got != "smartfinch v0.1.0" {
		t.Fatalf("installed binary changed to %q", got)
	}
	if f.device.restartCount() != 0 {
		t.Fatal("service restarted although nothing was installed")
	}
	f.assertHandOverGone(t)
}

func TestApplyReportsFailedRollback(t *testing.T) {
	f := newApplyFixture(t, "broken v0.2.0")
	// The previous version does not start either.
	if err := os.WriteFile(f.binary, []byte("broken v0.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := Apply(context.Background(), f.opts)
	if err == nil || st.State != ApplyFailed || !strings.Contains(st.Error, "rollback") {
		t.Fatalf("status %+v, err %v", st, err)
	}
}

func TestApplyWithoutPendingDoesNothing(t *testing.T) {
	f := newApplyFixture(t, "smartfinch v0.2.0")
	os.Remove(filepath.Join(f.dir, pendingName))
	st, err := Apply(context.Background(), f.opts)
	if st != nil || err != nil {
		t.Fatalf("status %+v, err %v", st, err)
	}
	if f.device.restartCount() != 0 {
		t.Fatal("restarted without an update")
	}
	if _, err := os.Stat(filepath.Join(f.dir, statusName)); !os.IsNotExist(err) {
		t.Fatal("status written without an update")
	}
}

// The service reads what the unit wrote, including the derived state for a
// swap a power loss cut short.
func TestReadApplyStatus(t *testing.T) {
	dir := t.TempDir()
	if readApplyStatus(dir, time.Now()) != nil {
		t.Fatal("status without a file")
	}
	started := time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)
	if err := writeJSONAtomic(filepath.Join(dir, statusName), ApplyStatus{State: ApplyRunning, To: "v0.2.0", StartedAt: started}); err != nil {
		t.Fatal(err)
	}
	if st := readApplyStatus(dir, started.Add(time.Minute)); st.State != ApplyRunning {
		t.Fatalf("fresh swap reported as %q", st.State)
	}
	if st := readApplyStatus(dir, started.Add(applyStaleAfter+time.Second)); st.State != ApplyInterrupted {
		t.Fatalf("stale swap reported as %q", st.State)
	}
}
