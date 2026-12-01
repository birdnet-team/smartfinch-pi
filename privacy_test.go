package main

import (
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdnet-team/smartfinch-pi/internal/birdnet"
	"github.com/birdnet-team/smartfinch-pi/internal/update"
)

// Evidence for the verified properties in documentation/privacy.md §4:
// "external connections and remote access are off by default". The app has
// neither; this test keeps it that way. Only two places may open a
// connection: the client of the BirdNET sidecar (loopback) and the update
// from the UI (F-39, which contacts GitHub only on a button press, see
// TestNoConnectionWithoutCheckAndAnonymousRequest, and checks its own
// /healthz on loopback). An integration such as F-42 has to be added to
// this list on purpose.
func TestOutboundConnectionsOnlyFromSidecarClientAndUpdate(t *testing.T) {
	allowed := func(path string) bool {
		return path == "internal/birdnet/http_runner.go" || strings.HasPrefix(path, "internal/update/")
	}
	outbound := regexp.MustCompile(`\bhttp\.(Client|Transport|DefaultClient|DefaultTransport|Get|Head|Post|PostForm|NewRequest|NewRequestWithContext)\b` +
		`|\bnet\.(Dial\w*|Dialer)\b|\bDialContext\b|\btls\.(Dial\w*|Client)\b|\bwebsocket\b` +
		`|"net/(smtp|rpc|mail)"|"net/http/httputil"`)

	check := func(path string) {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if m := outbound.Find(src); m != nil && !allowed(path) {
			t.Errorf("%s opens a connection (%s): only the sidecar client and the update may (documentation/privacy.md P-1, P-4)", path, m)
		}
	}
	check("main.go")
	scanned := 0
	err := filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		scanned++
		check(filepath.ToSlash(path))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned == 0 {
		t.Fatal("no source files found under internal/")
	}

	// The two fixed targets stay on the device.
	for name, raw := range map[string]string{
		"birdnet.DefaultSidecarURL": birdnet.DefaultSidecarURL,
		"update.DefaultHealthURL":   update.DefaultHealthURL,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if ip := net.ParseIP(u.Hostname()); ip == nil || !ip.IsLoopback() {
			t.Errorf("%s = %q is not a loopback address", name, raw)
		}
	}

	// The sidecar listens on loopback only, and the app unit points there.
	for file, want := range map[string]string{
		"deploy/birdnet/birdnet-server.service": "--host 127.0.0.1 ",
		"deploy/systemd/smartfinch.service":     "SMARTFINCH_BIRDNET_URL=http://127.0.0.1:",
	} {
		data, err := os.ReadFile(filepath.FromSlash(file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s: %q not found", file, want)
		}
	}
}
