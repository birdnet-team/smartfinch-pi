package web

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/i18n"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// newProtectedServer returns a test server whose settings are protected by
// the password "secret-123" (setup completed, protection enabled) at the
// strictest level, "view_only": no area is open without a session.
func newProtectedServer(t *testing.T) (*httptest.Server, *config.Store) {
	t.Helper()
	ts, store, _ := newProtectedTestServer(t, config.LevelViewOnly, nil)
	return ts, store
}

// newProtectedTestServer is newProtectedServer at the given protection level
// (customAreas for "custom"); it also returns the server, whose session store
// clock tests can replace (testClock).
func newProtectedTestServer(t *testing.T, level string, customAreas []string) (*httptest.Server, *config.Store, *Server) {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	hash, err := config.HashSecret("secret-123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = true
		cfg.Device.WebPasswordHash = hash
		cfg.Device.SettingsPasswordEnabled = true
		cfg.Device.ProtectionLevel = level
		cfg.Device.CustomOpenAreas = customAreas
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts, store, server
}

// testClock is a settable clock for the session store.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock(st *sessionStore) *testClock {
	c := &testClock{now: time.Date(2026, 11, 6, 8, 0, 0, 0, time.UTC)}
	st.now = c.Now
	return c
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// doJSON sends a JSON request with optional session cookie and CSRF header
// and returns the response (caller closes the body).
func doJSON(t *testing.T, method, url string, payload any, cookie *http.Cookie, csrf string) *http.Response {
	t.Helper()
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf != "" {
		req.Header.Set(csrfHeaderName, csrf)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func sessionCookieFrom(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("response carries no session cookie")
	return nil
}

// State-changing settings endpoints without a session answer 401 when
// protection is enabled.
func TestProtectedEndpointsReturn401WithoutSession(t *testing.T) {
	ts, _ := newProtectedServer(t)

	endpoints := []struct{ method, path string }{
		{http.MethodPost, "/api/settings/runtime"},
		{http.MethodPost, "/api/settings/language"},
		{http.MethodPost, "/api/settings/password"},
		{http.MethodPost, "/api/setup/reset"},
		{http.MethodPost, "/api/setup/device"},
		{http.MethodPost, "/api/analysis/stop"},
		{http.MethodPost, "/api/audio/test"},
		{http.MethodPost, "/api/settings/preset"},
		{http.MethodPost, "/api/system/reboot"},
		{http.MethodPost, "/api/system/shutdown"},
		{http.MethodPost, "/api/system/identify"},
		// Update from the UI (F-39): the check contacts the release server.
		{http.MethodPost, "/api/system/update/check"},
		{http.MethodPost, "/api/system/update/install"},
		{http.MethodPost, "/api/setup/web-name"},
		// Reading, too: the answer contains the hotspot password (F-55).
		{http.MethodGet, "/api/setup/hotspot/credentials"},
		// Regression: deleting detections was open even with protection on.
		{http.MethodDelete, "/api/detections/1"},
		{http.MethodDelete, "/api/detections/1/audio"},
		{http.MethodDelete, "/api/detections/excluded"},
		// Species lists (F-26).
		{http.MethodGet, "/api/species-lists"},
		{http.MethodPost, "/api/species-lists"},
		{http.MethodGet, "/api/species-lists/export?list=allow"},
		{http.MethodGet, "/api/species-lists/catalog?q=amsel"},
		{http.MethodPost, "/api/species-lists/resolve"},
		{http.MethodDelete, "/api/species-lists/hidden"},
		{http.MethodPut, "/api/species-lists/block/Turdus%20merula"},
		{http.MethodDelete, "/api/species-lists/block/Turdus%20merula"},
	}
	for _, ep := range endpoints {
		resp := doJSON(t, ep.method, ts.URL+ep.path, map[string]any{}, nil, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s without session: status %d, want 401", ep.method, ep.path, resp.StatusCode)
		}
	}
}

func TestLoginSessionAndCSRFFlow(t *testing.T) {
	ts, store, server := newProtectedTestServer(t, config.LevelViewOnly, nil)
	clock := newTestClock(server.sessions)

	// Wrong password → 401, no cookie.
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", map[string]any{"password": "wrong"}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: status %d, want 401", resp.StatusCode)
	}
	// The shared brake asks for one second after a failure.
	clock.Advance(brakeDelay(1))

	// Correct password → 200 + session cookie + CSRF token.
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", map[string]any{"password": "secret-123"}, nil, "")
	var login struct {
		Authenticated bool   `json:"authenticated"`
		CSRFToken     string `json:"csrfToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&login); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !login.Authenticated || login.CSRFToken == "" {
		t.Fatalf("login failed: status %d, %+v", resp.StatusCode, login)
	}
	cookie := sessionCookieFrom(t, resp)

	runtimePayload := map[string]any{
		"analysisEnabled": true, "recordSeconds": 15, "pauseSeconds": 5,
		"confidenceThreshold": 0.5,
	}

	// Session without CSRF header → 403.
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/runtime", runtimePayload, cookie, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing CSRF: status %d, want 403", resp.StatusCode)
	}

	// Session + CSRF → 200 and the setting persists.
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/runtime", runtimePayload, cookie, login.CSRFToken)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorized save: status %d, want 200", resp.StatusCode)
	}
	if cfg, _ := store.Load(); !cfg.Runtime.AnalysisEnabled {
		t.Fatal("authorized save did not persist")
	}

	// Logout invalidates the session.
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/auth/logout", map[string]any{}, cookie, login.CSRFToken)
	resp.Body.Close()
	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/runtime", runtimePayload, cookie, login.CSRFToken)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after logout: status %d, want 401", resp.StatusCode)
	}
}

func TestLoginRateLimitBlocksAfterTooManyFailures(t *testing.T) {
	ts, _, server := newProtectedTestServer(t, config.LevelViewOnly, nil)
	clock := newTestClock(server.sessions)

	for i := 0; i < loginMaxFailures; i++ {
		resp := doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", map[string]any{"password": "wrong"}, nil, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status %d, want 401", i+1, resp.StatusCode)
		}
		// Wait out the shared brake between attempts; all ten stay inside
		// the per-IP window (1+2+4+…+60 s < 5 min).
		if i < loginMaxFailures-1 {
			clock.Advance(brakeDelay(i + 1))
		}
	}
	if total := clock.Now().Sub(time.Date(2026, 11, 6, 8, 0, 0, 0, time.UTC)); total >= loginFailureWindow {
		t.Fatalf("test waited %v, beyond the per-IP window", total)
	}
	// Budget exhausted: even the CORRECT password is rejected with 429 until
	// the window expires — by the per-IP limit (checked first), not the
	// shared brake.
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", map[string]any{"password": "secret-123"}, nil, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests || strings.Contains(string(body), "login_wait") {
		t.Fatalf("after %d failures: status %d %s, want 429 of the per-IP limit", loginMaxFailures, resp.StatusCode, body)
	}
}

// Protection disabled (default): settings endpoints stay open — the existing
// wizard/settings flows must keep working without a password.
func TestSettingsOpenWhenProtectionDisabled(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/runtime", map[string]any{
		"analysisEnabled": false, "recordSeconds": 15, "pauseSeconds": 5,
		"confidenceThreshold": 0.5,
	}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unprotected save: status %d, want 200", resp.StatusCode)
	}
}

// Enabling protection via the password endpoint locks the device and keeps
// the caller signed in with a fresh session.
func TestEnableProtectionViaPasswordEndpoint(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	// First enablement is open by design (it is the act of locking).
	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/password", map[string]any{
		"enabled": true, "newPassword": "secret-123",
	}, nil, "")
	var enable struct {
		AuthRequired bool   `json:"authRequired"`
		CSRFToken    string `json:"csrfToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&enable); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !enable.AuthRequired || enable.CSRFToken == "" {
		t.Fatalf("enable protection: status %d, %+v", resp.StatusCode, enable)
	}
	cookie := sessionCookieFrom(t, resp)

	// Without session: now locked.
	unauth := doJSON(t, http.MethodPost, ts.URL+"/api/analysis/stop", map[string]any{}, nil, "")
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("after enabling: status %d, want 401", unauth.StatusCode)
	}

	// The enabling caller keeps working with the issued session.
	authed := doJSON(t, http.MethodPost, ts.URL+"/api/analysis/stop", map[string]any{}, cookie, enable.CSRFToken)
	authed.Body.Close()
	if authed.StatusCode != http.StatusOK {
		t.Fatalf("issued session rejected: status %d, want 200", authed.StatusCode)
	}

	// Config no longer contains the clear-text password anywhere.
	cfg, _ := store.Load()
	if cfg.Device.WebPasswordHash == "" || cfg.Device.WebPasswordHash == "secret-123" {
		t.Fatalf("password must be stored as hash, got %q", cfg.Device.WebPasswordHash)
	}
}

func TestAuthStatusEndpoint(t *testing.T) {
	ts, _ := newProtectedServer(t)

	var status struct {
		AuthRequired  bool `json:"authRequired"`
		Authenticated bool `json:"authenticated"`
	}
	getJSON(t, ts.URL+"/api/auth/status", &status)
	if !status.AuthRequired || status.Authenticated {
		t.Fatalf("unexpected auth status: %+v", status)
	}
}

// After login, /api/auth/status returns the session's CSRF token so a
// reloaded client (valid cookie, in-memory token lost) can resume writes.
func TestAuthStatusReturnsCSRFForAuthenticatedSession(t *testing.T) {
	ts, _ := newProtectedServer(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", map[string]any{"password": "secret-123"}, nil, "")
	var login struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&login); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	cookie := sessionCookieFrom(t, resp)

	statusResp := doJSON(t, http.MethodGet, ts.URL+"/api/auth/status", nil, cookie, "")
	var status struct {
		Authenticated bool   `json:"authenticated"`
		CSRFToken     string `json:"csrfToken"`
	}
	if err := json.NewDecoder(statusResp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	statusResp.Body.Close()
	if !status.Authenticated {
		t.Fatal("expected authenticated status with session cookie")
	}
	if status.CSRFToken == "" || status.CSRFToken != login.CSRFToken {
		t.Fatalf("status CSRF token mismatch: login=%q status=%q", login.CSRFToken, status.CSRFToken)
	}
}

// --- i18n + data-driven UI state (gate criteria 2 and 4) --------------------

func newServerWithTranslator(t *testing.T) (*httptest.Server, *config.Store) {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	server := NewServer(store, adapter, log.New(io.Discard, "", 0))
	server.SetTranslator(i18n.New(log.New(io.Discard, "", 0)))
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts, store
}

func TestI18nEndpointServesBundleForConfiguredLanguage(t *testing.T) {
	ts, store := newServerWithTranslator(t)

	var bundle struct {
		Language  string            `json:"language"`
		Languages []string          `json:"languages"`
		Strings   map[string]string `json:"strings"`
	}
	getJSON(t, ts.URL+"/api/i18n", &bundle)
	if bundle.Language != "de" {
		t.Fatalf("default language: got %q, want de", bundle.Language)
	}
	if bundle.Strings["nav.detections"] != "Erkennungen" {
		t.Fatalf("german bundle missing nav key: %q", bundle.Strings["nav.detections"])
	}

	// Explicit override serves English.
	getJSON(t, ts.URL+"/api/i18n?lang=en", &bundle)
	if bundle.Language != "en" || bundle.Strings["nav.detections"] != "Detections" {
		t.Fatalf("english bundle wrong: lang=%q nav.detections=%q", bundle.Language, bundle.Strings["nav.detections"])
	}

	// Persisted language switch changes the default bundle.
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.Device.UILanguage = "en"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	getJSON(t, ts.URL+"/api/i18n", &bundle)
	if bundle.Language != "en" {
		t.Fatalf("configured language not honoured: %q", bundle.Language)
	}
}

func TestLanguageSettingsEndpointPersistsAndValidates(t *testing.T) {
	ts, store := newServerWithTranslator(t)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/settings/language", map[string]any{"language": "en"}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("set language: status %d", resp.StatusCode)
	}
	if cfg, _ := store.Load(); cfg.Device.UILanguage != "en" {
		t.Fatalf("language not persisted: %q", cfg.Device.UILanguage)
	}

	resp = doJSON(t, http.MethodPost, ts.URL+"/api/settings/language", map[string]any{"language": "klingon"}, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unsupported language: status %d, want 400", resp.StatusCode)
	}
}

// The client navigation is data-driven from the server state — /api/state
// carries ui.language and ui.visiblePages.
func TestStateCarriesUILanguageAndVisiblePages(t *testing.T) {
	ts, _ := newServerWithTranslator(t)

	state := getState(t, ts.URL)
	if state.Config.UI.Language != "de" {
		t.Fatalf("ui.language: got %q, want de", state.Config.UI.Language)
	}
	want := []string{"home", "detections", "species", "statistics", "settings"}
	if len(state.Config.UI.VisiblePages) != len(want) {
		t.Fatalf("ui.visiblePages: got %v, want %v", state.Config.UI.VisiblePages, want)
	}
	for i, page := range want {
		if state.Config.UI.VisiblePages[i] != page {
			t.Fatalf("ui.visiblePages[%d]: got %q, want %q", i, state.Config.UI.VisiblePages[i], page)
		}
	}
}

// login signs in to a protected test server and returns the session cookie
// and CSRF token.
func login(t *testing.T, baseURL string) (*http.Cookie, string) {
	t.Helper()
	resp := doJSON(t, http.MethodPost, baseURL+"/api/auth/login", map[string]any{"password": "secret-123"}, nil, "")
	defer resp.Body.Close()
	var body struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login: status %d err=%v", resp.StatusCode, err)
	}
	return sessionCookieFrom(t, resp), body.CSRFToken
}

// Regression: saving the device name set settings_password_enabled=false, so
// renaming the device silently removed the settings protection.
func TestSetupDeviceKeepsSettingsProtection(t *testing.T) {
	ts, store := newProtectedServer(t)
	cookie, csrf := login(t, ts.URL)

	resp := doJSON(t, http.MethodPost, ts.URL+"/api/setup/device", map[string]any{"localName": "vogelstation"}, cookie, csrf)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save device: status %d, want 200", resp.StatusCode)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Device.Hostname != "vogelstation" {
		t.Fatalf("hostname not saved: %q", cfg.Device.Hostname)
	}
	if !cfg.Device.SettingsPasswordEnabled || !authRequired(cfg) {
		t.Fatal("saving the device name disabled the settings protection")
	}
}

// Regression: with the settings password off (the default) any web page could
// change the device via a cross-site "simple" request (text/plain POST, no
// preflight). Cross-origin writes must be rejected; same-origin ones pass.
func TestCrossOriginWritesAreRejected(t *testing.T) {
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

	send := func(headers map[string]string) int {
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/setup/reset", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "text/plain")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	for name, headers := range map[string]map[string]string{
		"Sec-Fetch-Site cross-site": {"Sec-Fetch-Site": "cross-site"},
		"foreign Origin":            {"Origin": "http://evil.example"},
	} {
		if status := send(headers); status != http.StatusForbidden {
			t.Fatalf("%s: status %d, want 403", name, status)
		}
		if cfg, _ := store.Load(); !cfg.SetupCompleted {
			t.Fatalf("%s: cross-origin request reset the setup", name)
		}
	}

	// The device's own UI (same origin) keeps working.
	if status := send(map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": ts.URL}); status != http.StatusOK {
		t.Fatalf("same-origin write: status %d, want 200", status)
	}
	if cfg, _ := store.Load(); cfg.SetupCompleted {
		t.Fatal("same-origin reset did not apply")
	}
}
