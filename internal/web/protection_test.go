package web

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// Protection levels and protected reads (F-72).

type route struct {
	method, path string
	areas        []string // nil: always protected (or always open)
}

// alwaysProtectedRoutes answer 401 without a session at every level, reads
// included.
var alwaysProtectedRoutes = []route{
	{method: http.MethodGet, path: "/api/wifi/scan"},
	{method: http.MethodGet, path: "/api/birdnet/logs"},
	{method: http.MethodGet, path: "/api/system/time"},
	{method: http.MethodPost, path: "/api/system/time"},
	{method: http.MethodGet, path: "/api/system/update"},
	{method: http.MethodPost, path: "/api/system/update/check"},
	{method: http.MethodPost, path: "/api/system/update/install"},
	{method: http.MethodPost, path: "/api/system/reboot"},
	{method: http.MethodPost, path: "/api/system/shutdown"},
	{method: http.MethodPost, path: "/api/system/identify"},
	{method: http.MethodGet, path: "/api/presets"},
	{method: http.MethodPost, path: "/api/settings/preset"},
	{method: http.MethodPost, path: "/api/settings/runtime"},
	{method: http.MethodPost, path: "/api/settings/language"},
	{method: http.MethodPost, path: "/api/settings/password"},
	{method: http.MethodPost, path: "/api/settings/protection"},
	{method: http.MethodGet, path: "/api/setup/device"},
	{method: http.MethodPost, path: "/api/setup/device"},
	{method: http.MethodPost, path: "/api/setup/web-name"},
	{method: http.MethodGet, path: "/api/setup/hotspot"},
	{method: http.MethodPost, path: "/api/setup/hotspot"},
	{method: http.MethodGet, path: "/api/setup/hotspot/credentials"},
	{method: http.MethodGet, path: "/api/setup/network"},
	{method: http.MethodPost, path: "/api/setup/network"},
	{method: http.MethodPost, path: "/api/setup/network/priorities"},
	{method: http.MethodPost, path: "/api/setup/complete"},
	{method: http.MethodPost, path: "/api/setup/reset"},
}

// areaRoutes are open without a session exactly when the level opens one of
// their areas.
var areaRoutes = []route{
	{http.MethodPut, "/api/weather/2026-11-06", []string{config.AreaWeather}},
	{http.MethodDelete, "/api/weather/2026-11-06", []string{config.AreaWeather}},
	{http.MethodGet, "/api/audio/sources", []string{config.AreaDeviceCheck}},
	{http.MethodGet, "/api/audio/status", []string{config.AreaDeviceCheck}},
	{http.MethodPost, "/api/audio/test", []string{config.AreaDeviceCheck}},
	{http.MethodGet, "/api/system/notices", []string{config.AreaDeviceCheck}},
	{http.MethodGet, "/api/system/report", []string{config.AreaDeviceCheck}},
	{http.MethodPost, "/api/analysis/start", []string{config.AreaAnalysis}},
	{http.MethodPost, "/api/analysis/stop", []string{config.AreaAnalysis}},
	{http.MethodPost, "/api/analysis/restart", []string{config.AreaAnalysis}},
	{http.MethodPost, "/api/settings/analysis", []string{config.AreaAnalysis}},
	{http.MethodGet, "/api/birdnet/expected-species", []string{config.AreaAnalysis}},
	{http.MethodGet, "/api/detections/excluded", []string{config.AreaAnalysis, config.AreaDetectionDelete}},
	{http.MethodDelete, "/api/detections/excluded", []string{config.AreaDetectionDelete}},
	{http.MethodGet, "/api/species-lists", []string{config.AreaAnalysis}},
	{http.MethodPost, "/api/species-lists", []string{config.AreaAnalysis}},
	{http.MethodGet, "/api/species-lists/export?list=block", []string{config.AreaAnalysis}},
	{http.MethodGet, "/api/species-lists/catalog?q=amsel", []string{config.AreaAnalysis}},
	{http.MethodPost, "/api/species-lists/resolve", []string{config.AreaAnalysis}},
	{http.MethodDelete, "/api/species-lists/hidden", []string{config.AreaDetectionDelete}},
	{http.MethodPut, "/api/species-lists/block/Turdus%20merula", []string{config.AreaAnalysis}},
	{http.MethodDelete, "/api/species-lists/block/Turdus%20merula", []string{config.AreaAnalysis}},
	{http.MethodDelete, "/api/detections/1", []string{config.AreaDetectionDelete}},
	{http.MethodDelete, "/api/detections/1/audio", []string{config.AreaDetectionDelete}},
}

// openRoutes are the display pages' data: never 401.
var openRoutes = []route{
	{method: http.MethodGet, path: "/api/state"},
	{method: http.MethodGet, path: "/api/auth/status"},
	{method: http.MethodGet, path: "/api/i18n"},
	{method: http.MethodGet, path: "/api/detections"},
	{method: http.MethodGet, path: "/api/detections/recent"},
	{method: http.MethodGet, path: "/api/species"},
	{method: http.MethodGet, path: "/api/species/Turdus%20merula"},
	{method: http.MethodGet, path: "/api/statistics"},
	{method: http.MethodGet, path: "/api/statistics/records"},
	{method: http.MethodGet, path: "/api/summary"},
	{method: http.MethodGet, path: "/api/weather"},
	{method: http.MethodGet, path: "/api/birdnet/status"},
	{method: http.MethodGet, path: "/api/birdnet/health"},
	{method: http.MethodGet, path: "/api/birdnet/detections"},
	{method: http.MethodGet, path: "/api/portal"},
	{method: http.MethodGet, path: "/healthz"},
}

func statusWithoutSession(t *testing.T, baseURL string, rt route) int {
	t.Helper()
	var payload any = map[string]any{}
	if rt.method == http.MethodGet {
		payload = nil
	}
	resp := doJSON(t, rt.method, baseURL+rt.path, payload, nil, "")
	resp.Body.Close()
	return resp.StatusCode
}

// Acceptance (F-72): every level opens exactly its areas; everything else
// answers 401 without a session, reads included.
func TestProtectionLevelsOpenExactlyTheirAreas(t *testing.T) {
	levels := []struct {
		level  string
		custom []string
		open   []string
	}{
		{config.LevelViewOnly, nil, nil},
		{config.LevelStandard, nil, []string{config.AreaWeather, config.AreaDeviceCheck}},
		{config.LevelResearch, nil, config.ProtectionAreas},
		{config.LevelCustom, []string{config.AreaWeather, config.AreaDetectionDelete}, []string{config.AreaWeather, config.AreaDetectionDelete}},
		{config.LevelCustom, []string{config.AreaAnalysis}, []string{config.AreaAnalysis}},
	}
	for _, lv := range levels {
		t.Run(lv.level+strings.Join(lv.custom, "+"), func(t *testing.T) {
			ts, _, _ := newProtectedTestServer(t, lv.level, lv.custom)
			for _, rt := range alwaysProtectedRoutes {
				if got := statusWithoutSession(t, ts.URL, rt); got != http.StatusUnauthorized {
					t.Errorf("%s %s: status %d, want 401", rt.method, rt.path, got)
				}
			}
			for _, rt := range areaRoutes {
				open := slices.ContainsFunc(rt.areas, func(a string) bool { return slices.Contains(lv.open, a) })
				got := statusWithoutSession(t, ts.URL, rt)
				if open && got == http.StatusUnauthorized {
					t.Errorf("%s %s: 401 although %v is open", rt.method, rt.path, rt.areas)
				}
				if !open && got != http.StatusUnauthorized {
					t.Errorf("%s %s: status %d, want 401", rt.method, rt.path, got)
				}
			}
			for _, rt := range openRoutes {
				if got := statusWithoutSession(t, ts.URL, rt); got == http.StatusUnauthorized {
					t.Errorf("%s %s: 401 on a display route", rt.method, rt.path)
				}
			}
		})
	}
}

// With a session, an always-protected read passes again.
func TestProtectedReadPassesWithSession(t *testing.T) {
	ts, _ := newProtectedServer(t)
	cookie, _ := login(t, ts.URL)
	resp := doJSON(t, http.MethodGet, ts.URL+"/api/system/time", nil, cookie, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/system/time with session: status %d, want 200", resp.StatusCode)
	}
}

func getRaw(t *testing.T, url string, cookie *http.Cookie) string {
	t.Helper()
	resp := doJSON(t, http.MethodGet, url, nil, cookie, "")
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d %s", url, resp.StatusCode, body)
	}
	return string(body)
}

// Acceptance (F-72): /api/state without a session carries no WLAN, hotspot,
// address or coordinate data; open areas add their own values.
func TestRestrictedStateHidesProtectedData(t *testing.T) {
	for _, level := range []string{config.LevelViewOnly, config.LevelResearch} {
		t.Run(level, func(t *testing.T) {
			ts, store, _ := newProtectedTestServer(t, level, nil)
			if _, err := store.Save(func(cfg *config.Config) error {
				cfg.Network.SSID = "HeimWLAN-Geheim"
				cfg.Network.Hotspot.SSID = "Smartfinch-ABCD"
				cfg.Device.Hostname = "amselstation"
				cfg.Runtime.Location = "Gartenhaus"
				cfg.Runtime.SetCoordinates(52.52, 13.40)
				return nil
			}); err != nil {
				t.Fatal(err)
			}

			body := getRaw(t, ts.URL+"/api/state", nil)
			for _, secret := range []string{"HeimWLAN-Geheim", "Smartfinch-ABCD", "amselstation", "52.52", "latitude", "configPath", "profiles", "ipAddresses", "audioRetentionDays"} {
				if strings.Contains(body, secret) {
					t.Errorf("restricted state contains %q: %s", secret, body)
				}
			}
			for _, want := range []string{`"restricted":true`, `"location":"Gartenhaus"`, `"hasCoordinates":true`, `"visiblePages"`} {
				if !strings.Contains(body, want) {
					t.Errorf("restricted state lacks %s: %s", want, body)
				}
			}
			// The research level opens the analysis area and the device
			// check, view_only neither.
			research := level == config.LevelResearch
			if got := strings.Contains(body, `"recordSeconds"`); got != research {
				t.Errorf("recordSeconds present = %v, want %v", got, research)
			}
			if got := strings.Contains(body, `"uptimeSeconds"`); got != research {
				t.Errorf("uptimeSeconds present = %v, want %v", got, research)
			}

			// Signed in: the full state.
			cookie, _ := login(t, ts.URL)
			full := getRaw(t, ts.URL+"/api/state", cookie)
			for _, want := range []string{`"restricted":false`, "HeimWLAN-Geheim", `"configPath"`, `"latitude":52.52`} {
				if !strings.Contains(full, want) {
					t.Errorf("full state lacks %s", want)
				}
			}
		})
	}
}

// Visitors see whether the analysis runs, not its details or error text.
func TestBirdNETStatusIsCoarseWithoutDeviceCheck(t *testing.T) {
	ts, _, _ := newProtectedTestServer(t, config.LevelViewOnly, nil)
	var status map[string]any
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	if len(status) != 2 || status["restricted"] != true {
		t.Fatalf("restricted status: %v", status)
	}
	if _, ok := status["enabled"]; !ok {
		t.Fatalf("restricted status lacks enabled: %v", status)
	}
	var health map[string]any
	getJSON(t, ts.URL+"/api/birdnet/health", &health)
	if _, ok := health["lastError"]; ok {
		t.Fatalf("restricted health carries the error text: %v", health)
	}
	if _, ok := health["hasError"]; !ok {
		t.Fatalf("restricted health lacks hasError: %v", health)
	}

	// The device check (standard level) shows the details.
	ts, _, _ = newProtectedTestServer(t, config.LevelStandard, nil)
	status = nil
	getJSON(t, ts.URL+"/api/birdnet/status", &status)
	if _, ok := status["queueCapacity"]; !ok {
		t.Fatalf("device check status lacks details: %v", status)
	}
}

// The event stream sends the system status (networks, addresses) only with
// full access.
func TestEventStreamHidesStatusWithoutSession(t *testing.T) {
	firstLine := func(url string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		line, err := bufio.NewReader(resp.Body).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return line
	}

	ts, _ := newProtectedServer(t)
	if line := firstLine(ts.URL + "/events"); !strings.HasPrefix(line, ": ok") {
		t.Fatalf("restricted stream starts with %q, want a keep-alive comment", line)
	}

	open := newTestServer(t)
	if line := firstLine(open.URL + "/events"); !strings.HasPrefix(line, "event: status") {
		t.Fatalf("unprotected stream starts with %q, want the status", line)
	}
}

// Regression (F-72, setup gap): "Restart initial setup" switched
// the protection off until the wizard was finished; the password could then
// be removed without signing in.
func TestSetupResetKeepsProtection(t *testing.T) {
	ts, store := newProtectedServer(t)
	cookie, csrf := login(t, ts.URL)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/setup/reset", map[string]any{}, cookie, csrf)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup reset: status %d", resp.StatusCode)
	}
	cfg, _ := store.Load()
	if cfg.SetupCompleted || !authRequired(cfg) {
		t.Fatalf("after reset: setupCompleted=%v authRequired=%v, want false/true", cfg.SetupCompleted, authRequired(cfg))
	}

	for _, rt := range []route{
		{method: http.MethodPost, path: "/api/settings/password"},
		{method: http.MethodPost, path: "/api/setup/complete"},
		{method: http.MethodGet, path: "/api/setup/network"},
	} {
		if got := statusWithoutSession(t, ts.URL, rt); got != http.StatusUnauthorized {
			t.Fatalf("setup mode, %s %s without session: status %d, want 401", rt.method, rt.path, got)
		}
	}
	if body := getRaw(t, ts.URL+"/api/state", nil); !strings.Contains(body, `"restricted":true`) || !strings.Contains(body, `"setupMode":true`) {
		t.Fatalf("setup mode state without session: %s", body)
	}
}

// newClockedProtectedHandler serves a protected device through its handler
// directly, so tests choose the client address and the time.
func newClockedProtectedHandler(t *testing.T) (http.Handler, *testClock) {
	t.Helper()
	_, _, server := newProtectedTestServer(t, config.LevelViewOnly, nil)
	return server.Handler(), newTestClock(server.sessions)
}

// serveAs sends a request from client address ip:port.
func serveAs(h http.Handler, ip, method, path, body string, cookie *http.Cookie, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = ip + ":40000"
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginFrom(t *testing.T, h http.Handler, ip string) *http.Cookie {
	t.Helper()
	rec := serveAs(h, ip, http.MethodPost, "/api/auth/login", `{"password":"secret-123"}`, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("login from %s: status %d %s", ip, rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("login set no session cookie")
	return nil
}

// Acceptance (F-72): a session does not count from another IP address.
func TestSessionIsBoundToClientIP(t *testing.T) {
	h, _ := newClockedProtectedHandler(t)
	cookie := loginFrom(t, h, "192.168.2.10")

	if rec := serveAs(h, "192.168.2.66", http.MethodGet, "/api/system/time", "", cookie, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("copied cookie from another address: status %d, want 401", rec.Code)
	}
	// The owner's session survives the foreign attempt.
	if rec := serveAs(h, "192.168.2.10", http.MethodGet, "/api/system/time", "", cookie, nil); rec.Code != http.StatusOK {
		t.Fatalf("owner after foreign attempt: status %d, want 200", rec.Code)
	}
}

// Acceptance (F-72): 30 min without activity end the session; background
// polls are no activity.
func TestSessionEndsAfterInactivity(t *testing.T) {
	h, clock := newClockedProtectedHandler(t)
	ip := "192.168.2.10"
	cookie := loginFrom(t, h, ip)
	signedIn := func() bool {
		rec := serveAs(h, ip, http.MethodGet, "/api/auth/status", "", cookie, map[string]string{pollHeaderName: "1"})
		var st struct {
			Authenticated bool `json:"authenticated"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		return st.Authenticated
	}

	// A real request after 20 min keeps the session alive for another 30.
	clock.Advance(20 * time.Minute)
	serveAs(h, ip, http.MethodGet, "/api/state", "", cookie, nil)
	clock.Advance(20 * time.Minute)
	if !signedIn() {
		t.Fatal("session ended although the user was active 20 min ago")
	}
	// Only polls for the next 31 min: the session ends.
	for i := 0; i < 31; i++ {
		clock.Advance(time.Minute)
		serveAs(h, ip, http.MethodGet, "/api/birdnet/status", "", cookie, map[string]string{pollHeaderName: "1"})
	}
	if signedIn() {
		t.Fatal("background polls kept the session alive")
	}
}

func TestSessionLifetimeIsTwelveHoursAtMost(t *testing.T) {
	st := newSessionStore()
	clock := newTestClock(st)
	token, _ := st.create("10.0.0.1")
	for elapsed := time.Duration(0); elapsed < sessionTTL; elapsed += 20 * time.Minute {
		clock.Advance(20 * time.Minute)
		st.touch(token, "10.0.0.1")
	}
	clock.Advance(time.Minute)
	if _, ok := st.get(token, "10.0.0.1"); ok {
		t.Fatal("active session outlived 12 h")
	}
}

// Raten bremsen (F-72): failures of one address slow down all others; a
// delay, never a lockout, and addresses with a successful login skip it.
func TestSharedLoginBrake(t *testing.T) {
	st := newSessionStore()
	clock := newTestClock(st)
	st.registerLoginSuccess("10.0.0.9") // a regular user of the device

	st.registerLoginFailure("10.0.0.1")
	if wait := st.brakeWait("10.0.0.2"); wait != time.Second {
		t.Fatalf("after one failure elsewhere: wait %v, want 1s", wait)
	}
	if wait := st.brakeWait("10.0.0.9"); wait != 0 {
		t.Fatalf("trusted address braked: %v", wait)
	}
	for i := 0; i < 20; i++ {
		st.registerLoginFailure("10.0.0.1")
	}
	if wait := st.brakeWait("10.0.0.2"); wait != brakeMax {
		t.Fatalf("after many failures: wait %v, want the 60 s cap", wait)
	}
	clock.Advance(brakeMax)
	if wait := st.brakeWait("10.0.0.2"); wait != 0 {
		t.Fatalf("after waiting 60 s: wait %v, want 0", wait)
	}
	clock.Advance(brakeQuiet)
	st.registerLoginFailure("10.0.0.1")
	if wait := st.brakeWait("10.0.0.2"); wait != time.Second {
		t.Fatalf("after a quiet period the brake starts over: wait %v, want 1s", wait)
	}
}

func TestLoginBrakeAnswers429WithRetryAfter(t *testing.T) {
	h, _ := newClockedProtectedHandler(t)
	serveAs(h, "10.0.0.1", http.MethodPost, "/api/auth/login", `{"password":"wrong-guess"}`, nil, nil)
	rec := serveAs(h, "10.0.0.2", http.MethodPost, "/api/auth/login", `{"password":"secret-123"}`, nil, nil)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" || !strings.Contains(rec.Body.String(), "login_wait") {
		t.Fatalf("braked login: status %d Retry-After %q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
}

// The protection level is set when switching protection on and later via
// /api/settings/protection.
func TestProtectionLevelEndpoints(t *testing.T) {
	ts := newTestServer(t)
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/password", map[string]any{
		"enabled": true, "newPassword": "secret-123", "level": config.LevelViewOnly,
	}, nil, "")
	var enabled struct {
		ProtectionLevel string   `json:"protectionLevel"`
		OpenAreas       []string `json:"openAreas"`
		CSRFToken       string   `json:"csrfToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&enabled); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if enabled.ProtectionLevel != config.LevelViewOnly || len(enabled.OpenAreas) != 0 {
		t.Fatalf("enable with level: %+v", enabled)
	}
	cookie := sessionCookieFrom(t, resp)

	if got := statusWithoutSession(t, ts.URL, route{method: http.MethodPost, path: "/api/settings/analysis"}); got != http.StatusUnauthorized {
		t.Fatalf("view_only analysis without session: status %d", got)
	}
	for body, want := range map[string]int{
		`{"level":"open_for_all"}`:    http.StatusBadRequest,
		`{"customAreas":["network"]}`: http.StatusBadRequest,
		`{}`:                          http.StatusBadRequest,
		`{"level":"custom","customAreas":["analysis"]}`: http.StatusOK,
	} {
		var payload map[string]any
		_ = json.Unmarshal([]byte(body), &payload)
		resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/protection", payload, cookie, enabled.CSRFToken)
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("protection %s: status %d, want %d", body, resp.StatusCode, want)
		}
	}
	if got := statusWithoutSession(t, ts.URL, route{method: http.MethodPost, path: "/api/settings/analysis"}); got != http.StatusOK {
		t.Fatalf("custom analysis without session: status %d, want 200", got)
	}
	// Setting the level keeps the session.
	if rec := doJSON(t, http.MethodGet, ts.URL+"/api/system/time", nil, cookie, ""); rec.StatusCode != http.StatusOK {
		t.Fatalf("session after level change: status %d", rec.StatusCode)
	}
}

// An open analysis area changes the analysis values, not the protected rest
// of the runtime settings (storage, location, weather).
func TestOpenAnalysisAreaSavesOnlyAnalysisValues(t *testing.T) {
	ts, store, _ := newProtectedTestServer(t, config.LevelResearch, nil)
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/analysis", map[string]any{
		"confidenceThreshold": 0.7, "recordSeconds": 20, "includeInsects": true,
	}, nil, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"restricted":true`) || !strings.Contains(string(body), `"recordSeconds":20`) {
		t.Fatalf("anonymous analysis save: status %d %s", resp.StatusCode, body)
	}
	cfg, _ := store.Load()
	if cfg.Runtime.ConfidenceThreshold != 0.7 || cfg.Runtime.RecordSeconds != 20 || !cfg.Runtime.IncludeInsects {
		t.Fatalf("analysis values not saved: %+v", cfg.Runtime)
	}

	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/analysis", map[string]any{"recordSeconds": 2}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid analysis value: status %d, want 400", resp.StatusCode)
	}
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/analysis", map[string]any{"retainAudio": false}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("storage field on the analysis endpoint: status %d, want 400", resp.StatusCode)
	}
}

// newTestServer serves an unprotected, set-up device.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	ts := httptest.NewServer(NewServer(store, adapter, log.New(io.Discard, "", 0)).Handler())
	t.Cleanup(ts.Close)
	return ts
}
