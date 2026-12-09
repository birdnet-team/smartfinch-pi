package web

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

// Reaching the device: addresses, web name, hotspot QR codes (F-55) and the
// captive portal of the hotspot (F-02).

// defaultURLPort is the port of the addresses the app shows when SetURLPort
// was not called (tests, a dev run without port 80).
const defaultURLPort = 8080

// SetURLPort sets the port of the addresses shown in the app, QR codes and
// the captive portal redirect: 80 gives http://amsel.local without a port.
func (s *Server) SetURLPort(port int) {
	s.urlPort = port
}

// origin returns "http://host" plus ":port" unless the port is 80.
func (s *Server) origin(host string) string {
	port := s.urlPort
	if port <= 0 {
		port = defaultURLPort
	}
	if port == 80 {
		return "http://" + host
	}
	return "http://" + host + ":" + strconv.Itoa(port)
}

func (s *Server) httpPort() int {
	if s.urlPort <= 0 {
		return defaultURLPort
	}
	return s.urlPort
}

// devicePublic fills the addresses of the device: the web name once it is
// announced (or being announced), else the current hostname.
func (s *Server) devicePublic(cfg config.Config, status system.Status) publicDevice {
	host := strings.TrimSpace(cfg.Device.Hostname)
	if h := strings.TrimSpace(status.Hostname); h != "" {
		host = h
	}
	local := host
	switch status.WebName.State {
	case system.WebNamePublished, system.WebNameStarting:
		local = status.WebName.Name
	}
	ipURL := ""
	if ip := strings.TrimSpace(status.PrimaryIP); ip != "" {
		ipURL = s.origin(ip)
	}
	routerURL := ""
	if name := strings.TrimSpace(status.RouterName); name != "" {
		routerURL = s.origin(name)
	}
	return publicDevice{
		Hostname:        cfg.Device.Hostname,
		CurrentHostname: status.Hostname,
		WebName:         cfg.Device.WebName,
		LocalURL:        s.origin(local + ".local"),
		HostnameURL:     s.origin(host + ".local"),
		HotspotURL:      s.origin(system.HotspotAddress),
		IPURL:           ipURL,
		RouterURL:       routerURL,
		HTTPPort:        s.httpPort(),
	}
}

// handleSetupWebName sets the web name: POST {webName}. An empty name, or the
// device name itself, leaves only the hostname.
func (s *Server) handleSetupWebName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WebName string `json:"webName"`
	}
	if !s.readJSON(w, r, &req) {
		return
	}
	name := config.NormalizeHostname(req.WebName)
	if strings.TrimSpace(req.WebName) != "" {
		if err := config.ValidateHostname(name); err != nil {
			s.writeError(w, http.StatusBadRequest, "web name: "+err.Error())
			return
		}
	}
	cfg, err := s.store.Save(func(cfg *config.Config) error {
		if name == cfg.Device.Hostname {
			name = ""
		}
		cfg.Device.WebName = name
		return nil
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.adapter.SetWebName(cfg.Device.WebName)
	s.writeJSON(w, http.StatusOK, s.stateFor(r, cfg))
}

// handleHotspotCredentials returns what a Wi-Fi QR code for the hotspot needs:
// SSID, password and the WIFI: payload. The password lives only in the
// NetworkManager profile; it is read on request, never logged or cached.
func (s *Server) handleHotspotCredentials(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.Load()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	hotspot := cfg.Network.Hotspot
	// An open hotspot needs no password, so nothing is simulated either.
	password, simulated := "", false
	if hotspot.PasswordConfigured {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		password, simulated, err = s.adapter.HotspotPassword(ctx)
		if err != nil {
			s.writeError(w, http.StatusBadGateway, err.Error())
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, http.StatusOK, map[string]any{
		"ssid":      hotspot.SSID,
		"password":  password,
		"open":      password == "",
		"wifi":      system.WiFiJoinURI(hotspot.SSID, password),
		"simulated": simulated,
	})
}

// captivePortal makes phones and laptops open the app when they join the
// hotspot (F-02). In the hotspot the DNS drop-in answers every name with the
// device's address, so the connectivity checks (captive.apple.com,
// connectivitycheck.gstatic.com, www.msftconnecttest.com, …) arrive here.
// Answering them with a redirect instead of "online" makes the system open
// its login window on the redirect target: the app's start page, before the
// setup the wizard. A phone whose user tapped "Unlock the normal browser" in
// that window (POST /api/portal/accept) gets "online" instead, so it closes
// the window and the normal browser can use the hotspot. Only requests that
// came in through the hotspot address are handled here; in a WLAN nothing
// changes.
func (s *Server) captivePortal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !viaHotspot(r) {
			next.ServeHTTP(w, r)
			return
		}
		// Every request keeps a confirmed phone confirmed while it uses the app.
		accepted := s.portal.seen(clientIP(r))
		check := isConnectivityCheck(r)
		if !check && !isForeignHost(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		home := s.origin(system.HotspotAddress) + "/"
		w.Header().Set("Cache-Control", "no-store")
		if check && accepted {
			writeOnline(w, r, home)
			return
		}
		http.Redirect(w, r, home, http.StatusFound)
	})
}

// viaHotspot reports whether the connection arrived at the hotspot address.
func viaHotspot(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	return ok && system.IsHotspotAddress(addr.IP)
}

func isCaptivePortalPath(path string) bool {
	for _, p := range captivePortalPaths {
		if path == p {
			return true
		}
	}
	return false
}

// isConnectivityCheck reports whether r is a system's internet check: one of
// the known paths, or anything on captive.apple.com (Apple also checks other
// paths there).
func isConnectivityCheck(r *http.Request) bool {
	return isCaptivePortalPath(r.URL.Path) || hostName(r.Host) == "captive.apple.com"
}

// appleSuccessHTML is the page Apple's check expects on a network with
// internet access.
const appleSuccessHTML = "<HTML><HEAD><TITLE>Success</TITLE></HEAD><BODY>Success</BODY></HTML>"

// writeOnline answers a connectivity check the way the system expects it on
// a network with internet access. /redirect is no check but the page Windows
// opens in the browser; it goes to home.
func writeOnline(w http.ResponseWriter, r *http.Request, home string) {
	text := func(contentType, body string) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write([]byte(body))
	}
	switch r.URL.Path {
	case "/generate_204", "/gen_204": // Android, ChromeOS
		w.WriteHeader(http.StatusNoContent)
	case "/ncsi.txt": // Windows (older)
		text("text/plain; charset=utf-8", "Microsoft NCSI")
	case "/connecttest.txt": // Windows
		text("text/plain; charset=utf-8", "Microsoft Connect Test")
	case "/success.txt": // Firefox
		text("text/plain; charset=utf-8", "success\n")
	case "/redirect":
		http.Redirect(w, r, home, http.StatusFound)
	default: // Apple: /hotspot-detect.html, /library/test/success.html, captive.apple.com
		text("text/html; charset=utf-8", appleSuccessHTML)
	}
}

// isForeignHost reports whether the Host header names another site, which
// reaches the device only through the hotspot's DNS drop-in. The device's own
// names (anything .local, a single label) and IP addresses are not foreign.
func isForeignHost(hostport string) bool {
	host := hostName(hostport)
	if host == "" || net.ParseIP(host) != nil {
		return false
	}
	return strings.Contains(host, ".") && !strings.HasSuffix(host, ".local")
}

// hostName returns the lower-case host of a Host header, without port,
// brackets and trailing dot.
func hostName(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
}

// --- Unlocking the normal browser from the captive portal (F-02) ------------

// portalAcceptTTL is how long a phone counts as done with the portal after
// its last request through the hotspot. About one DHCP lease of the hotspot,
// so an address that goes to another phone later has expired by then.
const portalAcceptTTL = time.Hour

// portalMaxClients bounds the table; the hotspot's /24 has 253 clients.
const portalMaxClients = 1024

// portalClients holds the hotspot clients (by IP) whose user tapped
// "Unlock the normal browser".
// Memory only: a restart shows the portal again.
type portalClients struct {
	mu    sync.Mutex
	until map[string]time.Time
	now   func() time.Time
}

func newPortalClients() *portalClients {
	return &portalClients{until: map[string]time.Time{}, now: time.Now}
}

// accept marks ip as done with the portal. False when the table is full.
func (p *portalClients) accept(ip string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for k, until := range p.until {
		if !now.Before(until) {
			delete(p.until, k)
		}
	}
	if _, ok := p.until[ip]; !ok && len(p.until) >= portalMaxClients {
		return false
	}
	p.until[ip] = now.Add(portalAcceptTTL)
	return true
}

// seen reports whether ip is done with the portal and extends it if so.
func (p *portalClients) seen(ip string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	until, ok := p.until[ip]
	if !ok {
		return false
	}
	now := p.now()
	if !now.Before(until) {
		delete(p.until, ip)
		return false
	}
	p.until[ip] = now.Add(portalAcceptTTL)
	return true
}

// portalStatus drives the hotspot notice of both shells.
type portalStatus struct {
	Hotspot  bool   `json:"hotspot"`  // this browser is connected through the hotspot
	Accepted bool   `json:"accepted"` // and its user already unlocked the normal browser
	Address  string `json:"address"`  // the app's address in the hotspot
}

// handlePortal reports whether this browser came through the hotspot and is
// done with the portal. Open: any hotspot client may ask.
func (s *Server) handlePortal(w http.ResponseWriter, r *http.Request) {
	hotspot := viaHotspot(r)
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, http.StatusOK, portalStatus{
		Hotspot:  hotspot,
		Accepted: hotspot && s.portal.seen(clientIP(r)),
		Address:  s.origin(system.HotspotAddress),
	})
}

// handlePortalAccept is "Unlock the normal browser" in the portal window: from
// now on the connectivity checks of this client report "online". Open like the
// portal itself; it changes nothing but this client's answers.
func (s *Server) handlePortalAccept(w http.ResponseWriter, r *http.Request) {
	if !viaHotspot(r) {
		s.writeError(w, http.StatusConflict, "not connected through the hotspot")
		return
	}
	if !s.portal.accept(clientIP(r)) {
		s.writeError(w, http.StatusServiceUnavailable, "too many hotspot clients")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.writeJSON(w, http.StatusOK, portalStatus{Hotspot: true, Accepted: true, Address: s.origin(system.HotspotAddress)})
}
