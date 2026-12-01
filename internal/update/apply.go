package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Apply is the swap, run as root by smartfinch-update.service
// ("smartfinch apply-update"). The binary that runs it is the installed,
// known-good version; renaming the new file over it does not disturb the
// running process.

const (
	// DefaultBinary is the installed app (smartfinch.service ExecStart).
	DefaultBinary = "/opt/smartfinch/smartfinch"
	// DefaultHealthURL: the service always listens on 8080 as well as 80.
	DefaultHealthURL = "http://127.0.0.1:8080/healthz"
)

// ApplyOptions configures Apply.
type ApplyOptions struct {
	Dir       string // staging directory, as for the Manager
	Binary    string // DefaultBinary if empty
	HealthURL string // DefaultHealthURL if empty
	// Restart restarts the app service and waits for the start job.
	Restart func(ctx context.Context) error
	Logger  *log.Logger

	// Tests shorten these; zero values select the defaults.
	StartTimeout time.Duration // new version must answer within (90 s)
	Settle       time.Duration // and still answer after (15 s)
	Poll         time.Duration // health poll interval (2 s)
	Client       *http.Client
	Now          func() time.Time
}

type applier struct {
	ApplyOptions
}

// Apply installs the staged binary, restarts the service and checks that the
// new version answers /healthz; otherwise it restores the previous binary
// and restarts again. It returns nil, nil when nothing is staged. The
// outcome is also written to status.json for the service; the error is
// non-nil unless the new version is installed and running.
func Apply(ctx context.Context, opts ApplyOptions) (*ApplyStatus, error) {
	a := applier{opts}
	if a.Binary == "" {
		a.Binary = DefaultBinary
	}
	if a.HealthURL == "" {
		a.HealthURL = DefaultHealthURL
	}
	if a.Logger == nil {
		a.Logger = log.New(io.Discard, "", 0)
	}
	if a.StartTimeout == 0 {
		a.StartTimeout = 90 * time.Second
	}
	if a.Settle == 0 {
		a.Settle = 15 * time.Second
	}
	if a.Poll == 0 {
		a.Poll = 2 * time.Second
	}
	if a.Client == nil {
		a.Client = &http.Client{Timeout: 3 * time.Second}
	}
	if a.Now == nil {
		a.Now = time.Now
	}
	if a.Restart == nil {
		return nil, errors.New("update: restart function missing")
	}

	var p pending
	pendingPath := filepath.Join(a.Dir, pendingName)
	if err := readJSON(pendingPath, &p); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			a.Logger.Printf("nothing to install")
			return nil, nil
		}
		os.Remove(pendingPath)
		return nil, fmt.Errorf("read %s: %w", pendingPath, err)
	}
	// One attempt per download: a crash or power loss halfway must not
	// start the swap again on the next run.
	os.Remove(pendingPath)
	staged := filepath.Join(a.Dir, stagedName)
	defer os.Remove(staged)

	st := &ApplyStatus{State: ApplyRunning, From: p.From, To: p.Version, StartedAt: a.Now().UTC()}
	a.write(st)
	a.Logger.Printf("installing %s (running %s)", p.Version, p.From)

	if err := a.swap(staged, p.SHA256); err != nil {
		// The installed binary is untouched; the service keeps running.
		return a.finish(st, ApplyFailed, err)
	}
	err := a.Restart(ctx)
	if err == nil {
		err = a.waitHealthy(ctx, p.Version)
	}
	if err == nil {
		return a.finish(st, ApplyInstalled, nil)
	}
	a.Logger.Printf("%s did not come up: %v; restoring the previous version", p.Version, err)
	if rerr := a.rollback(ctx); rerr != nil {
		return a.finish(st, ApplyFailed, fmt.Errorf("%v; rollback: %w", err, rerr))
	}
	return a.finish(st, ApplyRolledBack, err)
}

// swap copies the staged file next to the binary, checking it once more,
// keeps the installed binary as .old and renames the new one over it.
func (a applier) swap(staged, wantHex string) error {
	want, err := hex.DecodeString(wantHex)
	if err != nil || len(want) != sha256.Size {
		return fmt.Errorf("pending update has no valid checksum")
	}
	next := a.Binary + ".new"
	h := sha256.New()
	if err := copyFile(staged, next, h); err != nil {
		os.Remove(next)
		return err
	}
	if got := h.Sum(nil); !bytes.Equal(got, want) {
		os.Remove(next)
		return fmt.Errorf("staged binary changed after the download (sha256 %x)", got)
	}
	if err := a.keepOld(); err != nil {
		os.Remove(next)
		return err
	}
	if err := os.Rename(next, a.Binary); err != nil {
		os.Remove(next)
		return err
	}
	syncDir(filepath.Dir(a.Binary))
	return nil
}

// keepOld saves the installed binary as .old, replacing an older one. A hard
// link costs no space and leaves the binary itself in place.
func (a applier) keepOld() error {
	tmp := a.Binary + ".old.tmp"
	os.Remove(tmp)
	if err := os.Link(a.Binary, tmp); err != nil {
		if err := copyFile(a.Binary, tmp, nil); err != nil {
			os.Remove(tmp)
			return fmt.Errorf("keep previous binary: %w", err)
		}
	}
	return os.Rename(tmp, a.Binary+".old")
}

// rollback puts .old back and waits for the service to answer again, in
// whatever version that binary reports.
func (a applier) rollback(ctx context.Context) error {
	tmp := a.Binary + ".rollback"
	os.Remove(tmp)
	if err := copyFile(a.Binary+".old", tmp, nil); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, a.Binary); err != nil {
		os.Remove(tmp)
		return err
	}
	syncDir(filepath.Dir(a.Binary))
	if err := a.Restart(ctx); err != nil {
		return err
	}
	return a.waitHealthy(ctx, "")
}

// waitHealthy waits until /healthz reports version ("" = any) and checks
// once more after Settle, so a version that crashes right after its start
// does not pass.
func (a applier) waitHealthy(ctx context.Context, version string) error {
	deadline := a.Now().Add(a.StartTimeout)
	for {
		got, err := a.health(ctx)
		if err == nil && version != "" && got != version {
			err = fmt.Errorf("answers as %s", got)
		}
		if err == nil {
			break
		}
		if !a.Now().Before(deadline) {
			return fmt.Errorf("no answer from %s within %s: %w", a.HealthURL, a.StartTimeout, err)
		}
		if err := sleep(ctx, a.Poll); err != nil {
			return err
		}
	}
	if err := sleep(ctx, a.Settle); err != nil {
		return err
	}
	got, err := a.health(ctx)
	if err == nil && version != "" && got != version {
		err = fmt.Errorf("answers as %s", got)
	}
	if err != nil {
		return fmt.Errorf("stopped answering after its start: %w", err)
	}
	return nil
}

// health returns the version /healthz reports.
func (a applier) health(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.HealthURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := a.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %s", resp.Status)
	}
	var body struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body); err != nil {
		return "", err
	}
	if !body.OK {
		return "", errors.New("not ok")
	}
	return body.Version, nil
}

func (a applier) finish(st *ApplyStatus, state string, err error) (*ApplyStatus, error) {
	now := a.Now().UTC()
	st.State = state
	st.FinishedAt = &now
	if err != nil {
		st.Error = err.Error()
	}
	a.write(st)
	a.Logger.Printf("update %s → %s: %s", st.From, st.To, state)
	return st, err
}

func (a applier) write(st *ApplyStatus) {
	if err := writeJSONAtomic(filepath.Join(a.Dir, statusName), st); err != nil {
		a.Logger.Printf("write update status: %v", err)
	}
}

// copyFile writes an executable copy of src to dst and syncs it; h, if set,
// sees every byte.
func copyFile(src, dst string, h hash.Hash) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	w := io.Writer(out)
	if h != nil {
		w = io.MultiWriter(out, h)
	}
	_, err = io.Copy(w, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		// The umask may have narrowed the mode.
		err = os.Chmod(dst, 0o755)
	}
	return err
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
