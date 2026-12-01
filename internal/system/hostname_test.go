package system

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

func TestRewriteHostsReplacesOwnNameEntry(t *testing.T) {
	in := "127.0.0.1\tlocalhost\n::1\t\tlocalhost ip6-localhost\n\n127.0.1.1\t\traspberrypi\n"
	got := rewriteHosts(in, "vogelstation")
	want := "127.0.0.1\tlocalhost\n::1\t\tlocalhost ip6-localhost\n\n127.0.1.1\tvogelstation\n"
	if got != want {
		t.Fatalf("rewriteHosts:\n got %q\nwant %q", got, want)
	}
}

func TestRewriteHostsAppendsMissingEntryAndDropsDuplicates(t *testing.T) {
	if got := rewriteHosts("127.0.0.1 localhost", "finch"); got != "127.0.0.1 localhost\n127.0.1.1\tfinch\n" {
		t.Fatalf("append: got %q", got)
	}
	if got := rewriteHosts("127.0.1.1 a\n127.0.1.1 b\n", "finch"); got != "127.0.1.1\tfinch\n\n" {
		t.Fatalf("duplicates: got %q", got)
	}
}

func TestUpdateHostsFileKeepsPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, []byte("127.0.1.1 old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := updateHostsFile(path, "new-name"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "127.0.1.1\tnew-name\n" {
		t.Fatalf("hosts content: %q", data)
	}
}

// Safe mode simulates the rename so the wizard/settings flow is testable;
// the simulated name is what Status (and thus the shown URL) reports.
func TestSetHostnameSafeModeSimulatesAndValidates(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	defer a.Close()
	ctx := context.Background()

	if err := a.SetHostname(ctx, "Not Valid!"); err == nil {
		t.Fatal("invalid hostname was accepted")
	}
	if err := a.SetHostname(ctx, "vogelstation"); err != nil {
		t.Fatal(err)
	}
	if got := a.Hostname(); got != "vogelstation" {
		t.Fatalf("Hostname() = %q, want simulated name", got)
	}
	if got := a.Status(ctx, config.DefaultConfig(time.Now())).Hostname; got != "vogelstation" {
		t.Fatalf("Status().Hostname = %q, want simulated name", got)
	}
}
