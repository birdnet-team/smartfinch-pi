package web

import (
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// Evidence for the verified properties in documentation/privacy.md §4.

// registeredRoutes is every pattern Handler registers, as written in
// server.go. None of them takes personal notes or other free text written by a
// user (privacy.md P-3; F-51 keeps notes on the user's own device). A new
// route belongs here only after that check.
var registeredRoutes = []string{
	"/",
	"/setup",
	"/styles/",
	"/icons/",
	"/app/",
	"/manifest.webmanifest",
	"/service-worker.js",
	"/icon.svg",
	"/healthz",
	"/events",
	"/api/state",
	"/api/wifi/scan",
	"/api/audio/sources",
	"/api/audio/status",
	"POST /api/audio/test",
	"/api/birdnet/detections",
	"/api/birdnet/status",
	"/api/birdnet/health",
	"/api/birdnet/logs",
	"GET /api/birdnet/expected-species",
	"GET /api/detections",
	"GET /api/detections/recent",
	"GET /api/detections/{id}/audio",
	"GET /api/detections/{id}/spectrogram",
	"GET /api/detections/excluded",
	"DELETE /api/detections/excluded",
	"GET /api/species-lists",
	"POST /api/species-lists",
	"GET /api/species-lists/export",
	"GET /api/species-lists/catalog",
	"POST /api/species-lists/resolve",
	"DELETE /api/species-lists/hidden",
	"PUT /api/species-lists/{list}/{name}",
	"DELETE /api/species-lists/{list}/{name}",
	"DELETE /api/detections/{id}",
	"DELETE /api/detections/{id}/audio",
	"GET /api/species",
	"GET /api/species/{key}",
	"GET /api/species/{key}/detections",
	"GET /api/statistics",
	"GET /api/statistics/species-activity",
	"GET /api/statistics/records",
	"GET /api/summary",
	"GET /api/weather",
	"PUT /api/weather/{date}",
	"DELETE /api/weather/{date}",
	"POST /api/analysis/start",
	"POST /api/analysis/stop",
	"POST /api/analysis/restart",
	"POST /api/settings/analysis",
	"/api/setup/device",
	"POST /api/setup/web-name",
	"/api/setup/hotspot",
	"GET /api/setup/hotspot/credentials",
	"/api/setup/network",
	"/api/setup/network/priorities",
	"/api/setup/complete",
	"/api/setup/reset",
	"/api/settings/runtime",
	"/api/settings/language",
	"/api/settings/password",
	"POST /api/settings/protection",
	"GET /api/presets",
	"POST /api/settings/preset",
	"/api/auth/login",
	"/api/auth/logout",
	"/api/auth/status",
	"/api/i18n",
	"GET /api/system/time",
	"POST /api/system/time",
	"POST /api/system/reboot",
	"POST /api/system/shutdown",
	"POST /api/system/identify",
	"GET /api/system/notices",
	"GET /api/system/report",
	"GET /api/system/update",
	"POST /api/system/update/check",
	"POST /api/system/update/install",
	"GET /api/portal",
	"POST /api/portal/accept",
	"/api/",
}

// Checklist: "no endpoint transfers personal notes to the Pi". The mux cannot
// list its routes, so the test reads them from the source: a route added
// without a look at privacy.md fails here.
func TestRouteTableIsPinned(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	literal := regexp.MustCompile(`mux\.Handle(?:Func)?\("([^"]+)"`)
	var got []string
	calls := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		calls += strings.Count(string(src), "mux.Handle")
		for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
			got = append(got, m[1])
		}
	}
	// The one registration without a literal pattern is the loop over
	// captivePortalPaths (connectivity checks of the client systems, F-02).
	if calls != len(got)+1 {
		t.Fatalf("%d mux.Handle calls, %d with a literal pattern: a route is registered in a way this test cannot read", calls, len(got))
	}
	for _, pattern := range got {
		if !slices.Contains(registeredRoutes, pattern) {
			t.Errorf("new route %q: check it against documentation/privacy.md §4, then add it to registeredRoutes", pattern)
		}
	}
	for _, pattern := range registeredRoutes {
		if !slices.Contains(got, pattern) {
			t.Errorf("route %q is pinned but no longer registered", pattern)
		}
	}
	if m := regexp.MustCompile(`(?i)note|notiz|journal|diary|tagebuch`).FindString(strings.Join(got, "\n")); m != "" {
		t.Errorf("a route mentions %q: personal notes must not reach the Pi (privacy.md P-3)", m)
	}
}

// Checklist: "passwords do not appear in clear text in config or logs".
// Hotspot, WLAN and settings password pass through the API; afterwards
// neither a file in the config directory nor the log of server and system
// adapter contains one of them. The adapter runs in safe mode: what
// NetworkManager stores itself is outside the app (privacy.md P-6).
func TestPasswordsStayOutOfConfigAndLog(t *testing.T) {
	const (
		hotspotPassword  = "hotspot-pw-4711"
		wifiPassword     = "wlan-pw-4711"
		settingsPassword = "settings-pw-4711"
		wrongPassword    = "wrong-pw-4711"
	)
	dir := t.TempDir()
	store := config.NewStore(filepath.Join(dir, "config.json"))
	var logs lockedBuffer
	logger := log.New(&logs, "", 0)
	adapter := system.NewAdapterWithMode(logger, time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, logger).Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/hotspot", map[string]any{
		"ssid": "Smartfinch-Test", "password": hotspotPassword, "passwordConfirm": hotspotPassword,
	}, http.StatusOK)
	postJSON(t, ts.URL+"/api/setup/network", map[string]any{"ssid": "Heim-WLAN", "password": wifiPassword}, http.StatusOK)
	postJSON(t, ts.URL+"/api/settings/password", map[string]any{"enabled": true, "newPassword": settingsPassword}, http.StatusOK)
	// The failed attempt comes last: it starts the login brake.
	postJSON(t, ts.URL+"/api/auth/login", map[string]any{"password": settingsPassword}, http.StatusOK)
	postJSON(t, ts.URL+"/api/auth/login", map[string]any{"password": wrongPassword}, http.StatusUnauthorized)

	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Network.Hotspot.PasswordConfigured || !cfg.Network.PasswordConfigured || cfg.Device.WebPasswordHash == "" {
		t.Fatalf("the passwords did not arrive: %+v / %+v", cfg.Network, cfg.Device)
	}
	if logs.String() == "" {
		t.Fatal("nothing was logged: the test does not see the log")
	}

	secrets := []string{hotspotPassword, wifiPassword, settingsPassword, wrongPassword}
	check := func(where, text string) {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Errorf("%s contains the clear-text password %q", where, secret)
			}
		}
	}
	check("the log", logs.String())
	files := 0
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		check(path, string(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no config file was written")
	}
}
