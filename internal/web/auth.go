package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// Settings access protection (F-41, F-72).
//
// Lightweight cookie sessions held in memory: sessions do not survive a
// process restart (acceptable — users simply sign in again) and nothing about
// them is persisted, in line with the data-minimisation principle
// (privacy.md). CSRF protection uses SameSite=Lax cookies plus a per-session
// token that clients must echo in the X-CSRF-Token header for state-changing
// requests.
//
// A session ends after 30 minutes without activity, at the latest after 12
// hours, and only counts from the IP address it was created from: a cookie
// read off the network cannot be replayed from another device. Login attempts
// are limited per client IP and, in addition, by a shared brake for all
// addresses (growing wait after failures, at most 60 s).
//
// With protection on, the protection level (config.DeviceConfig.OpenAreas)
// decides which areas visitors may use without a session; everything else
// answers 401, reads included (guard, accessFor, stateFor).
//
// Documented limitation (privacy.md P-6): there is no TLS, so password and
// session cookie cross the local network in clear text.

const (
	sessionCookieName  = "sf_session"
	sessionTTL         = 12 * time.Hour
	sessionIdleTimeout = 30 * time.Minute
	csrfHeaderName     = "X-CSRF-Token"
	// pollHeaderName marks background polls of the UI (status chips, live
	// panels): they do not count as activity, so an open tab does not keep
	// a session alive forever.
	pollHeaderName = "X-Smartfinch-Poll"

	// Login rate limit: at most loginMaxFailures failed attempts per client
	// IP within loginFailureWindow; further attempts get 429 until the
	// window expires.
	loginMaxFailures   = 10
	loginFailureWindow = 5 * time.Minute

	// Shared brake for all addresses: after n failed logins anywhere, the
	// next attempt waits brakeBase·2^(n-1), at most brakeMax. It is a delay,
	// not a lockout; it forgets the failures after brakeQuiet without one.
	brakeBase  = time.Second
	brakeMax   = 60 * time.Second
	brakeQuiet = 10 * time.Minute
)

type session struct {
	csrf     string
	ip       string
	created  time.Time
	lastSeen time.Time
}

type failureCounter struct {
	count       int
	windowStart time.Time
}

type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]session
	failures map[string]failureCounter
	// Shared brake: failed logins of all addresses.
	brakeFailures int
	brakeLast     time.Time
	// trusted holds addresses with a successful login within sessionTTL.
	// They skip the shared brake, so someone guessing once a minute cannot
	// keep the device's regular users out (per-IP limit still applies).
	trusted map[string]time.Time
	now     func() time.Time
}

func newSessionStore() *sessionStore {
	return &sessionStore{
		sessions: make(map[string]session),
		failures: make(map[string]failureCounter),
		trusted:  make(map[string]time.Time),
		now:      time.Now,
	}
}

// create issues a new session for ip and returns its opaque token plus CSRF
// token.
func (st *sessionStore) create(ip string) (token, csrf string) {
	token = randomToken()
	csrf = randomToken()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.pruneLocked()
	now := st.now()
	st.sessions[token] = session{csrf: csrf, ip: ip, created: now, lastSeen: now}
	return token, csrf
}

// validLocked reports whether sess is still usable at now; callers hold st.mu.
func validLocked(sess session, now time.Time) bool {
	return now.Sub(sess.created) <= sessionTTL && now.Sub(sess.lastSeen) <= sessionIdleTimeout
}

// get returns the session for token if it is valid and was created from ip.
// An expired session is dropped. A wrong address only fails the lookup:
// dropping the session would let anyone holding a copied cookie sign its
// owner out.
func (st *sessionStore) get(token, ip string) (session, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[token]
	if !ok {
		return session{}, false
	}
	if !validLocked(sess, st.now()) {
		delete(st.sessions, token)
		return session{}, false
	}
	if sess.ip != ip {
		return session{}, false
	}
	return sess, true
}

// touch records activity on a valid session of ip; it never revives an
// expired one.
func (st *sessionStore) touch(token, ip string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[token]
	if !ok || sess.ip != ip {
		return
	}
	now := st.now()
	if !validLocked(sess, now) {
		delete(st.sessions, token)
		return
	}
	sess.lastSeen = now
	st.sessions[token] = sess
}

func (st *sessionStore) delete(token string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.sessions, token)
}

// clear drops all sessions, e.g. after a password change.
func (st *sessionStore) clear() {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.sessions = make(map[string]session)
}

// pruneLocked removes expired sessions, trust entries and failure counters
// (privacy.md: client addresses stay in memory no longer than needed);
// callers must hold st.mu.
func (st *sessionStore) pruneLocked() {
	now := st.now()
	for token, sess := range st.sessions {
		if !validLocked(sess, now) {
			delete(st.sessions, token)
		}
	}
	for ip, at := range st.trusted {
		if now.Sub(at) > sessionTTL {
			delete(st.trusted, ip)
		}
	}
	for ip, counter := range st.failures {
		if now.Sub(counter.windowStart) > loginFailureWindow {
			delete(st.failures, ip)
		}
	}
}

// loginBlocked reports whether the client IP has exhausted its failure budget.
func (st *sessionStore) loginBlocked(ip string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	counter, ok := st.failures[ip]
	if !ok {
		return false
	}
	if st.now().Sub(counter.windowStart) > loginFailureWindow {
		delete(st.failures, ip)
		return false
	}
	return counter.count >= loginMaxFailures
}

// brakeWait returns how long ip must still wait before the next login
// attempt because of the shared brake; 0 means it may try now.
func (st *sessionStore) brakeWait(ip string) time.Duration {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	if at, ok := st.trusted[ip]; ok && now.Sub(at) <= sessionTTL {
		return 0
	}
	if st.brakeFailures == 0 {
		return 0
	}
	if now.Sub(st.brakeLast) > brakeQuiet {
		st.brakeFailures = 0
		return 0
	}
	if wait := st.brakeLast.Add(brakeDelay(st.brakeFailures)).Sub(now); wait > 0 {
		return wait
	}
	return 0
}

// brakeDelay is the wait after n shared failures: 1 s, 2 s, 4 s, … 60 s.
func brakeDelay(n int) time.Duration {
	if n <= 0 {
		return 0
	}
	if n > 7 {
		return brakeMax
	}
	return min(brakeBase<<(n-1), brakeMax)
}

func (st *sessionStore) registerLoginFailure(ip string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.pruneLocked()
	now := st.now()
	if now.Sub(st.brakeLast) > brakeQuiet {
		st.brakeFailures = 0
	}
	st.brakeFailures++
	st.brakeLast = now
	counter, ok := st.failures[ip]
	if !ok || now.Sub(counter.windowStart) > loginFailureWindow {
		st.failures[ip] = failureCounter{count: 1, windowStart: now}
		return
	}
	counter.count++
	st.failures[ip] = counter
}

// registerLoginSuccess resets the address's failure budget and trusts it for
// the shared brake.
func (st *sessionStore) registerLoginSuccess(ip string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.failures, ip)
	st.trusted[ip] = st.now()
}

func randomToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failing is unrecoverable for session security.
		panic("crypto/rand unavailable: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// clientIP is the address of the TCP peer. Forwarding headers are not
// trusted: the device is served directly in the LAN or its hotspot; how it
// would be reached from the internet (proxy, tunnel) is still open
// (features.md, clarification point 16).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// authRequired reports whether settings protection is active. It no longer
// depends on SetupCompleted (F-72): restarting the setup keeps a set
// password in force.
func authRequired(cfg config.Config) bool {
	return cfg.Device.ProtectionEnabled()
}

func (s *Server) sessionFromRequest(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return session{}, false
	}
	return s.sessions.get(cookie.Value, clientIP(r))
}

// trackActivity counts every request that carries a session cookie as
// activity of that session, except background polls (pollHeaderName) and the
// long-lived event stream.
func (s *Server) trackActivity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(pollHeaderName) == "" && r.URL.Path != "/events" {
			if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
				s.sessions.touch(cookie.Value, clientIP(r))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// access describes what the caller of one request may see and do.
type access struct {
	protected bool     // a settings password is set and on
	signedIn  bool     // the caller holds a valid session
	open      []string // areas the protection level opens without a session
}

// full reports whether the caller may use everything.
func (a access) full() bool { return !a.protected || a.signedIn }

// allows reports whether the caller may use at least one of areas.
func (a access) allows(areas ...string) bool {
	if a.full() {
		return true
	}
	for _, area := range areas {
		if slices.Contains(a.open, area) {
			return true
		}
	}
	return false
}

func (s *Server) accessFor(r *http.Request, cfg config.Config) access {
	acc := access{protected: authRequired(cfg)}
	if !acc.protected {
		return acc
	}
	_, acc.signedIn = s.sessionFromRequest(r)
	acc.open = cfg.Device.OpenAreas()
	return acc
}

// requireSettingsAuth guards endpoints that are always protected (F-41):
// network, security, power, update, setup, storage, time, location, preset,
// language, error log.
func (s *Server) requireSettingsAuth(next http.HandlerFunc) http.HandlerFunc {
	return s.guard(next)
}

// requireArea guards an endpoint of areas (F-72): with protection on it is
// open without a session if the protection level opens one of them.
func (s *Server) requireArea(next http.HandlerFunc, areas ...string) http.HandlerFunc {
	return s.guard(next, areas...)
}

// guard lets a request through when protection is off, when one of areas is
// open, or when the caller holds a session — then non-GET requests also
// need the matching CSRF header. Everything else gets 401, GET included.
func (s *Server) guard(next http.HandlerFunc, areas ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := s.store.Load()
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
			return
		}
		if !authRequired(cfg) {
			next(w, r)
			return
		}
		open := cfg.Device.OpenAreas()
		for _, area := range areas {
			if slices.Contains(open, area) {
				next(w, r)
				return
			}
		}
		sess, ok := s.sessionFromRequest(r)
		if !ok {
			s.writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			header := r.Header.Get(csrfHeaderName)
			if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(sess.csrf)) != 1 {
				s.writeError(w, http.StatusForbidden, "invalid CSRF token")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL / time.Second),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// Secure is intentionally not set: the device serves plain HTTP on
		// the local network (documented limitation, privacy.md P-6).
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// authStatus is the auth part shared by the auth endpoints: whether
// protection is on, the caller's session, and what visitors may use.
func (s *Server) authStatus(cfg config.Config, signedIn bool, csrf string) map[string]any {
	response := map[string]any{
		"authRequired":    authRequired(cfg),
		"authenticated":   signedIn,
		"protectionLevel": config.NormalizeProtectionLevel(cfg.Device.ProtectionLevel),
		"customAreas":     config.NormalizeAreas(cfg.Device.CustomOpenAreas),
		"openAreas":       config.NormalizeAreas(nil),
	}
	if authRequired(cfg) {
		response["openAreas"] = cfg.Device.OpenAreas()
	}
	if signedIn && csrf != "" {
		response["csrfToken"] = csrf
	}
	return response
}

// handleAuthStatus reports whether protection is active, whether the caller
// holds a valid session, and the protection level. The UI polls it (marked
// as poll) to notice an expired session.
func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	sess, authenticated := s.sessionFromRequest(r)
	// The session's CSRF token lets a reloaded client (valid cookie, but
	// in-memory token lost) resume state-changing requests without a fresh
	// login.
	s.writeJSON(w, http.StatusOK, s.authStatus(cfg, authenticated && authRequired(cfg), sess.csrf))
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	if !authRequired(cfg) {
		s.writeJSON(w, http.StatusOK, s.authStatus(cfg, false, ""))
		return
	}

	ip := clientIP(r)
	if s.sessions.loginBlocked(ip) {
		s.writeError(w, http.StatusTooManyRequests, "too many failed login attempts, try again later")
		return
	}
	if wait := s.sessions.brakeWait(ip); wait > 0 {
		seconds := int((wait + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		s.writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      "too many failed login attempts on this device, wait a moment",
			"code":       "login_wait",
			"retryAfter": seconds,
		})
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if !config.VerifySecret(req.Password, cfg.Device.WebPasswordHash) {
		s.sessions.registerLoginFailure(ip)
		s.writeError(w, http.StatusUnauthorized, "invalid password")
		return
	}

	s.sessions.registerLoginSuccess(ip)
	token, csrf := s.sessions.create(ip)
	s.setSessionCookie(w, token)
	s.writeJSON(w, http.StatusOK, s.authStatus(cfg, true, csrf))
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
		s.sessions.delete(cookie.Value)
	}
	s.clearSessionCookie(w)
	s.writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// protectionRequest is the protection level part of the password and
// protection endpoints; nil fields keep the stored value.
type protectionRequest struct {
	Level       *string   `json:"level"`
	CustomAreas *[]string `json:"customAreas"`
}

func (p protectionRequest) validate() error {
	if p.Level != nil && !config.IsProtectionLevel(*p.Level) {
		return errors.New("unknown protection level")
	}
	if p.CustomAreas != nil {
		for _, area := range *p.CustomAreas {
			if !slices.Contains(config.ProtectionAreas, area) {
				return errors.New("unknown protection area: " + area)
			}
		}
	}
	return nil
}

func (p protectionRequest) apply(d *config.DeviceConfig) {
	if p.Level != nil {
		d.ProtectionLevel = config.NormalizeProtectionLevel(*p.Level)
	}
	if p.CustomAreas != nil {
		d.CustomOpenAreas = config.NormalizeAreas(*p.CustomAreas)
	}
}

// handleSettingsPassword enables, disables, or changes the settings password,
// optionally together with the protection level. While protection is active
// the route sits behind requireSettingsAuth; the very first enablement (no
// protection yet) is intentionally open — it is the act of locking the
// device.
func (s *Server) handleSettingsPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Enabled     bool   `json:"enabled"`
		NewPassword string `json:"newPassword"`
		protectionRequest
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	if err := req.protectionRequest.validate(); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	current, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, "load config: "+err.Error())
		return
	}
	if req.Enabled && req.NewPassword == "" && current.Device.WebPasswordHash == "" {
		s.writeError(w, http.StatusBadRequest, "a password is required to enable settings protection")
		return
	}
	if req.NewPassword != "" {
		if err := config.ValidateSecret(req.NewPassword, false); err != nil {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	cfg, err := s.store.Save(func(cfg *config.Config) error {
		if req.NewPassword != "" {
			hash, err := config.HashSecret(req.NewPassword)
			if err != nil {
				return err
			}
			cfg.Device.WebPasswordHash = hash
		}
		cfg.Device.SettingsPasswordEnabled = req.Enabled
		req.protectionRequest.apply(&cfg.Device)
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Any password/protection change invalidates existing sessions. Keep the
	// caller signed in with a fresh session so enabling protection does not
	// lock them out mid-flow.
	s.sessions.clear()
	if authRequired(cfg) {
		token, csrf := s.sessions.create(clientIP(r))
		s.setSessionCookie(w, token)
		s.writeJSON(w, http.StatusOK, s.authStatus(cfg, true, csrf))
		return
	}
	s.clearSessionCookie(w)
	s.writeJSON(w, http.StatusOK, s.authStatus(cfg, false, ""))
}

// handleProtectionSettings sets the protection level and the areas of the
// "custom" level (F-72). Always protected; sessions stay valid.
func (s *Server) handleProtectionSettings(w http.ResponseWriter, r *http.Request) {
	var req protectionRequest
	if !s.readJSON(w, r, &req) {
		return
	}
	if req.Level == nil && req.CustomAreas == nil {
		s.writeError(w, http.StatusBadRequest, "level or customAreas is required")
		return
	}
	if err := req.validate(); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		req.apply(&cfg.Device)
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sess, ok := s.sessionFromRequest(r)
	s.writeJSON(w, http.StatusOK, s.authStatus(cfg, ok && authRequired(cfg), sess.csrf))
}
