package system

import (
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWiFiJoinURI(t *testing.T) {
	cases := []struct{ ssid, password, want string }{
		{"Smartfinch-a1b2", "geheim123", "WIFI:T:WPA;S:Smartfinch-a1b2;P:geheim123;;"},
		{"Smartfinch-a1b2", "", "WIFI:T:nopass;S:Smartfinch-a1b2;;"},
		// Separators inside values must not end the field.
		{`Garten;4:b`, `a\b,c"d;e:f`, `WIFI:T:WPA;S:Garten\;4\:b;P:a\\b\,c\"d\;e\:f;;`},
		{"Vögel", "pass wort ", "WIFI:T:WPA;S:Vögel;P:pass wort ;;"},
	}
	for _, c := range cases {
		if got := WiFiJoinURI(c.ssid, c.password); got != c.want {
			t.Errorf("WiFiJoinURI(%q, %q) = %q, want %q", c.ssid, c.password, got, c.want)
		}
	}
}

func TestIsHotspotAddress(t *testing.T) {
	if !IsHotspotAddress(net.ParseIP("10.42.0.1")) {
		t.Fatal("10.42.0.1 is the hotspot address")
	}
	if !IsHotspotAddress(net.ParseIP("::ffff:10.42.0.1")) {
		t.Fatal("IPv4-mapped hotspot address not recognized")
	}
	for _, ip := range []string{"10.42.0.2", "192.168.2.117", "127.0.0.1"} {
		if IsHotspotAddress(net.ParseIP(ip)) {
			t.Fatalf("%s is not the hotspot address", ip)
		}
	}
	if IsHotspotAddress(nil) {
		t.Fatal("nil is not the hotspot address")
	}
}

func TestSafeModeHotspotPasswordIsSimulated(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Now(), "safe")
	defer a.Close()
	password, simulated, err := a.HotspotPassword(context.Background())
	if err != nil || !simulated || password == "" {
		t.Fatalf("got %q, simulated=%v, err=%v", password, simulated, err)
	}
}

// The captive portal DNS drop-in and the hotspot profile must name the same
// address; otherwise phones in the hotspot resolve every name to nowhere.
func TestCaptiveDNSDropInPointsAtHotspotAddress(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "deploy", "networkmanager", "smartfinch-captive.conf"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	if want := "address=/#/" + HotspotAddress; len(lines) != 1 || lines[0] != want {
		t.Fatalf("drop-in settings %q, want only %q", lines, want)
	}
	if profile := renderHotspotNMConnection("hotspot", "u", "wlan0", "s", "", 0); !strings.Contains(profile, "address1="+HotspotAddress+"/") {
		t.Fatalf("hotspot profile does not pin %s:\n%s", HotspotAddress, profile)
	}
}

// Links without ":8080" and the captive portal need port 80 on the Pi, and the
// DNS-SD record announces that port.
func TestServiceListensOnPort80(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "deploy", "systemd", "smartfinch.service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "Environment=SMARTFINCH_ADDR=:80,") {
		t.Fatal("smartfinch.service does not listen on port 80")
	}
	avahi, err := os.ReadFile(filepath.Join("..", "..", "deploy", "avahi", "smartfinch-http.service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(avahi), "<port>80</port>") || !strings.Contains(string(avahi), "<type>_http._tcp</type>") {
		t.Fatalf("avahi service file does not announce HTTP on port 80:\n%s", avahi)
	}
}
