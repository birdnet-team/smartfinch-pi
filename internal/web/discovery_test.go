package web

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
	"github.com/birdnet-team/smartfinch-pi/internal/system"
)

func newDiscoveryServer(t *testing.T, setupCompleted bool) (*Server, *config.Store) {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.SetupCompleted = setupCompleted
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	adapter := system.NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	t.Cleanup(adapter.Close)
	return NewServer(store, adapter, log.New(io.Discard, "", 0)), store
}

// serveVia sends a request as if it had arrived on localIP (the hotspot
// address or a WLAN address) with the given Host header.
func serveVia(handler http.Handler, localIP, method, host, path string) *httptest.ResponseRecorder {
	return serveFrom(handler, "10.42.0.23", localIP, method, host, path)
}

// serveFrom is serveVia from the client address clientIP.
func serveFrom(handler http.Handler, clientIP, localIP, method, host, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+host+path, nil)
	req.Host = host
	req.RemoteAddr = net.JoinHostPort(clientIP, "50000")
	ctx := context.WithValue(req.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(localIP), Port: 80})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

// In the hotspot the DNS drop-in sends every name to the device: the checks
// of iOS, Android and Windows must open the app, before and after the setup.
func TestCaptivePortalRedirectsChecksInHotspot(t *testing.T) {
	for _, setupCompleted := range []bool{false, true} {
		server, _ := newDiscoveryServer(t, setupCompleted)
		server.SetURLPort(80)
		handler := server.Handler()
		for _, c := range []struct{ host, path string }{
			{"captive.apple.com", "/hotspot-detect.html"},
			{"connectivitycheck.gstatic.com", "/generate_204"},
			{"www.msftconnecttest.com", "/connecttest.txt"},
			{"detectportal.firefox.com", "/canonical.html"}, // not in the path list: foreign host
			{system.HotspotAddress, "/generate_204"},        // own address, portal path
		} {
			rec := serveVia(handler, system.HotspotAddress, http.MethodGet, c.host, c.path)
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != "http://10.42.0.1/" {
				t.Errorf("setup=%v %s%s: %d → %q, want 302 → http://10.42.0.1/", setupCompleted, c.host, c.path, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
}

func TestCaptivePortalLeavesOwnAddressesAlone(t *testing.T) {
	server, _ := newDiscoveryServer(t, true)
	handler := server.Handler()
	for _, host := range []string{system.HotspotAddress, "10.42.0.1:8080", "smartfinch-pi.local", "amsel.local", "smartfinch-pi"} {
		rec := serveVia(handler, system.HotspotAddress, http.MethodGet, host, "/api/state")
		if rec.Code != http.StatusOK {
			t.Errorf("%s/api/state in the hotspot: status %d, want 200", host, rec.Code)
		}
	}
}

// In a WLAN nothing changes: after the setup the checks report "online", so
// a phone does not show a login window for the local network.
func TestCaptivePortalOutsideHotspotIsUnchanged(t *testing.T) {
	server, _ := newDiscoveryServer(t, true)
	handler := server.Handler()
	if rec := serveVia(handler, "192.168.2.117", http.MethodGet, "192.168.2.117", "/generate_204"); rec.Code != http.StatusNoContent {
		t.Fatalf("generate_204 in the WLAN: status %d, want 204", rec.Code)
	}
	if rec := serveVia(handler, "192.168.2.117", http.MethodGet, "smartfinch.example.org", "/api/state"); rec.Code != http.StatusOK {
		t.Fatalf("other host name in the WLAN: status %d, want 200", rec.Code)
	}
	if rec := serveVia(handler, "192.168.2.117", http.MethodGet, "192.168.2.117", "/hotspot-detect.html"); rec.Code != http.StatusOK || rec.Body.String() != appleSuccessHTML {
		t.Fatalf("hotspot-detect.html in the WLAN: %d %q, want Apple's success page", rec.Code, rec.Body.String())
	}
}

// "Unlock the normal browser" in the portal window: from then on this
// phone's checks report "online", so the system closes the window and lets
// the browser use the hotspot. Other phones still get the portal; other
// sites still the app.
func TestPortalAcceptAnswersChecksOnline(t *testing.T) {
	for _, setupCompleted := range []bool{false, true} {
		server, _ := newDiscoveryServer(t, setupCompleted)
		server.SetURLPort(80)
		handler := server.Handler()
		const phone, other = "10.42.0.50", "10.42.0.51"

		if rec := serveFrom(handler, phone, system.HotspotAddress, http.MethodGet, "captive.apple.com", "/hotspot-detect.html"); rec.Code != http.StatusFound {
			t.Fatalf("setup=%v before Done: status %d, want 302", setupCompleted, rec.Code)
		}
		rec := serveFrom(handler, phone, system.HotspotAddress, http.MethodPost, system.HotspotAddress, "/api/portal/accept")
		var st portalStatus
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &st) != nil || !st.Hotspot || !st.Accepted || st.Address != "http://10.42.0.1" {
			t.Fatalf("setup=%v accept: %d %s", setupCompleted, rec.Code, rec.Body.String())
		}

		for _, c := range []struct {
			host, path string
			code       int
			body       string
		}{
			{"captive.apple.com", "/hotspot-detect.html", http.StatusOK, appleSuccessHTML},
			{"captive.apple.com", "/a1b2/c3d4.html", http.StatusOK, appleSuccessHTML},
			{"www.apple.com", "/library/test/success.html", http.StatusOK, appleSuccessHTML},
			{"connectivitycheck.gstatic.com", "/generate_204", http.StatusNoContent, ""},
			{"www.google.com", "/gen_204", http.StatusNoContent, ""},
			{"www.msftconnecttest.com", "/connecttest.txt", http.StatusOK, "Microsoft Connect Test"},
			{"www.msftncsi.com", "/ncsi.txt", http.StatusOK, "Microsoft NCSI"},
			{"detectportal.firefox.com", "/success.txt", http.StatusOK, "success\n"},
		} {
			rec := serveFrom(handler, phone, system.HotspotAddress, http.MethodGet, c.host, c.path)
			if rec.Code != c.code || rec.Body.String() != c.body {
				t.Errorf("setup=%v after Done %s%s: %d %q, want %d %q", setupCompleted, c.host, c.path, rec.Code, rec.Body.String(), c.code, c.body)
			}
		}
		// The browser page Windows opens and other sites still lead to the app.
		for _, c := range []struct{ host, path string }{{"www.msftconnecttest.com", "/redirect"}, {"www.example.com", "/"}} {
			rec := serveFrom(handler, phone, system.HotspotAddress, http.MethodGet, c.host, c.path)
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != "http://10.42.0.1/" {
				t.Errorf("setup=%v after Done %s%s: %d → %q, want 302 → http://10.42.0.1/", setupCompleted, c.host, c.path, rec.Code, rec.Header().Get("Location"))
			}
		}
		if rec := serveFrom(handler, other, system.HotspotAddress, http.MethodGet, "captive.apple.com", "/hotspot-detect.html"); rec.Code != http.StatusFound {
			t.Errorf("setup=%v other phone: status %d, want 302 (portal)", setupCompleted, rec.Code)
		}
	}
}

func TestPortalStatusPerClient(t *testing.T) {
	server, _ := newDiscoveryServer(t, true)
	handler := server.Handler()
	status := func(clientIP, localIP string) portalStatus {
		t.Helper()
		rec := serveFrom(handler, clientIP, localIP, http.MethodGet, localIP, "/api/portal")
		var st portalStatus
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &st) != nil {
			t.Fatalf("portal status: %d %s", rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("Cache-Control %q, want no-store", cc)
		}
		return st
	}
	if st := status("10.42.0.50", system.HotspotAddress); !st.Hotspot || st.Accepted {
		t.Fatalf("hotspot client before Done: %+v", st)
	}
	serveFrom(handler, "10.42.0.50", system.HotspotAddress, http.MethodPost, system.HotspotAddress, "/api/portal/accept")
	if st := status("10.42.0.50", system.HotspotAddress); !st.Hotspot || !st.Accepted {
		t.Fatalf("hotspot client after Done: %+v", st)
	}
	if st := status("10.42.0.51", system.HotspotAddress); st.Accepted {
		t.Fatalf("other hotspot client: %+v", st)
	}
	if st := status("192.168.2.40", "192.168.2.117"); st.Hotspot || st.Accepted {
		t.Fatalf("WLAN client: %+v", st)
	}
	if rec := serveFrom(handler, "192.168.2.40", "192.168.2.117", http.MethodPost, "192.168.2.117", "/api/portal/accept"); rec.Code != http.StatusConflict {
		t.Fatalf("Done from the WLAN: status %d, want 409", rec.Code)
	}
}

// A confirmed phone stays confirmed while it keeps using the hotspot; one
// that left counts as new after an hour (its address may go to another phone).
func TestPortalClientsExpireAfterInactivity(t *testing.T) {
	clock := time.Unix(1_000_000, 0)
	p := newPortalClients()
	p.now = func() time.Time { return clock }
	if p.seen("a") {
		t.Fatal("unknown client counts as confirmed")
	}
	p.accept("a")
	for i := 0; i < 3; i++ { // three hours of use, a request every 59 minutes
		clock = clock.Add(59 * time.Minute)
		if !p.seen("a") {
			t.Fatalf("client in use expired after %d checks", i+1)
		}
	}
	clock = clock.Add(portalAcceptTTL)
	if p.seen("a") {
		t.Fatal("client still confirmed an hour after its last request")
	}
	if _, ok := p.until["a"]; ok {
		t.Fatal("expired client not removed")
	}
}

func TestPortalClientsAreBounded(t *testing.T) {
	clock := time.Unix(1_000_000, 0)
	p := newPortalClients()
	p.now = func() time.Time { return clock }
	for i := 0; i < portalMaxClients; i++ {
		if !p.accept(net.IPv4(10, byte(i>>16), byte(i>>8), byte(i)).String()) {
			t.Fatalf("accept %d refused", i)
		}
	}
	if p.accept("10.99.0.1") {
		t.Fatal("full table accepted a new client")
	}
	if !p.accept("10.0.0.0") {
		t.Fatal("full table refused a known client")
	}
	clock = clock.Add(portalAcceptTTL)
	if !p.accept("10.99.0.1") {
		t.Fatal("expired entries were not pruned")
	}
}

func TestIsForeignHost(t *testing.T) {
	for host, want := range map[string]bool{
		"captive.apple.com":              true,
		"www.google.com:80":              true,
		"connectivitycheck.gstatic.com.": true,
		"10.42.0.1":                      false,
		"10.42.0.1:8080":                 false,
		"[::1]:80":                       false,
		"smartfinch-pi.local":            false,
		"AMSEL.LOCAL:80":                 false,
		"smartfinch-pi":                  false,
		"":                               false,
	} {
		if got := isForeignHost(host); got != want {
			t.Errorf("isForeignHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestStateAddressesFollowURLPortAndWebName(t *testing.T) {
	server, _ := newDiscoveryServer(t, true)
	server.SetURLPort(80)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	device := getState(t, ts.URL).Config.Device
	host := device.CurrentHostname
	if device.LocalURL != "http://"+host+".local" || device.HostnameURL != device.LocalURL {
		t.Fatalf("without web name: localUrl %q, hostnameUrl %q", device.LocalURL, device.HostnameURL)
	}
	if device.HotspotURL != "http://10.42.0.1" || device.HTTPPort != 80 {
		t.Fatalf("hotspotUrl %q, httpPort %d", device.HotspotURL, device.HTTPPort)
	}

	postJSON(t, ts.URL+"/api/setup/web-name", map[string]any{"webName": "Amsel Süd"}, http.StatusOK)
	state := getState(t, ts.URL)
	if state.Config.Device.WebName != "amsel-sued" {
		t.Fatalf("web name stored as %q", state.Config.Device.WebName)
	}
	if state.Config.Device.LocalURL != "http://amsel-sued.local" {
		t.Fatalf("localUrl %q does not use the web name", state.Config.Device.LocalURL)
	}
	if state.Config.Device.HostnameURL != "http://"+host+".local" {
		t.Fatalf("hostnameUrl %q", state.Config.Device.HostnameURL)
	}
	if st := state.Status.WebName; st.State != system.WebNamePublished || st.Name != "amsel-sued" || !st.Simulated {
		t.Fatalf("web name status %+v", st)
	}
}

// The address QR code names the IP address, because many phones cannot
// resolve .local names; without an address there is no IP URL.
func TestDeviceIPURLFollowsPrimaryIPAndPort(t *testing.T) {
	server, store := newDiscoveryServer(t, true)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	status := system.Status{Hostname: "amsel", PrimaryIP: "192.168.1.57"}
	if got := server.devicePublic(cfg, status).IPURL; got != "http://192.168.1.57:8080" {
		t.Fatalf("ipUrl without port 80: %q", got)
	}
	server.SetURLPort(80)
	if got := server.devicePublic(cfg, status).IPURL; got != "http://192.168.1.57" {
		t.Fatalf("ipUrl on port 80: %q", got)
	}
	status.PrimaryIP = ""
	if got := server.devicePublic(cfg, status).IPURL; got != "" {
		t.Fatalf("ipUrl without an address: %q", got)
	}
}

// The router name becomes an address only once the adapter confirmed it.
func TestDeviceRouterURLFollowsRouterNameAndPort(t *testing.T) {
	server, store := newDiscoveryServer(t, true)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	status := system.Status{Hostname: "amsel", PrimaryIP: "192.168.178.57", RouterName: "amsel.fritz.box"}
	if got := server.devicePublic(cfg, status).RouterURL; got != "http://amsel.fritz.box:8080" {
		t.Fatalf("routerUrl without port 80: %q", got)
	}
	server.SetURLPort(80)
	if got := server.devicePublic(cfg, status).RouterURL; got != "http://amsel.fritz.box" {
		t.Fatalf("routerUrl on port 80: %q", got)
	}
	status.RouterName = ""
	if got := server.devicePublic(cfg, status).RouterURL; got != "" {
		t.Fatalf("routerUrl without a router name: %q", got)
	}
}

func TestSetupWebNameClearsAndValidates(t *testing.T) {
	server, store := newDiscoveryServer(t, true)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()

	postJSON(t, ts.URL+"/api/setup/web-name", map[string]any{"webName": "amsel"}, http.StatusOK)
	// The device name itself needs no second record.
	postJSON(t, ts.URL+"/api/setup/web-name", map[string]any{"webName": config.DefaultHostname}, http.StatusOK)
	if cfg, _ := store.Load(); cfg.Device.WebName != "" {
		t.Fatalf("web name equal to the hostname stored as %q", cfg.Device.WebName)
	}
	postJSON(t, ts.URL+"/api/setup/web-name", map[string]any{"webName": "amsel"}, http.StatusOK)
	postJSON(t, ts.URL+"/api/setup/web-name", map[string]any{"webName": ""}, http.StatusOK)
	if cfg, _ := store.Load(); cfg.Device.WebName != "" {
		t.Fatalf("empty web name stored as %q", cfg.Device.WebName)
	}
	postJSON(t, ts.URL+"/api/setup/web-name", map[string]any{"webName": "!!!"}, http.StatusBadRequest)
}

type hotspotCredentials struct {
	SSID      string `json:"ssid"`
	Password  string `json:"password"`
	Open      bool   `json:"open"`
	WiFi      string `json:"wifi"`
	Simulated bool   `json:"simulated"`
}

func getHotspotCredentials(t *testing.T, url string) hotspotCredentials {
	t.Helper()
	resp, err := http.Get(url + "/api/setup/hotspot/credentials")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("credentials: status %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control %q, want no-store", cc)
	}
	var creds hotspotCredentials
	if err := json.NewDecoder(resp.Body).Decode(&creds); err != nil {
		t.Fatal(err)
	}
	return creds
}

func TestHotspotCredentialsForWiFiQR(t *testing.T) {
	server, store := newDiscoveryServer(t, true)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	ssid := getState(t, ts.URL).Config.Network.Hotspot.SSID

	open := getHotspotCredentials(t, ts.URL)
	if !open.Open || open.Simulated || open.Password != "" || open.WiFi != "WIFI:T:nopass;S:"+ssid+";;" {
		t.Fatalf("open hotspot: %+v", open)
	}

	if _, err := store.Save(func(cfg *config.Config) error {
		cfg.Network.Hotspot.PasswordConfigured = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Safe mode has no NetworkManager profile: a marked placeholder.
	protected := getHotspotCredentials(t, ts.URL)
	if protected.Open || !protected.Simulated || protected.Password == "" {
		t.Fatalf("protected hotspot: %+v", protected)
	}
	if want := system.WiFiJoinURI(ssid, protected.Password); protected.WiFi != want {
		t.Fatalf("wifi %q, want %q", protected.WiFi, want)
	}
}
