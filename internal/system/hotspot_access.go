package system

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
)

// Reaching the device through its hotspot (F-02, F-55).
//
// The hotspot profile pins the access point's address, so the captive portal
// drop-in for NetworkManager's dnsmasq (deploy/networkmanager/), the redirect
// of the web server and the URL shown in the app all name the same address.
// 10.42.0.1/24 is what NetworkManager picks for a shared connection anyway.

// HotspotAddress is the device's IPv4 address in its own hotspot network.
const HotspotAddress = "10.42.0.1"

// hotspotPrefixLength is the netmask of the hotspot network (/24).
const hotspotPrefixLength = 24

// safeModeHotspotPassword stands in for the hotspot password in safe mode,
// where no NetworkManager profile exists.
const safeModeHotspotPassword = "smartfinch-test"

// ErrNoHotspotPassword means the hotspot profile has no password although the
// config says it is protected (profile missing or changed outside the app).
var ErrNoHotspotPassword = errors.New("hotspot profile has no password")

// IsHotspotAddress reports whether ip is the device's own hotspot address,
// i.e. whether a connection arrived through the hotspot.
func IsHotspotAddress(ip net.IP) bool {
	return ip != nil && ip.Equal(net.ParseIP(HotspotAddress))
}

// HotspotPassword reads the hotspot password from the NetworkManager profile;
// the config only records that one is set. It returns simulated = true and a
// placeholder in safe mode. The password must never be logged.
func (a *Adapter) HotspotPassword(ctx context.Context) (password string, simulated bool, err error) {
	if a.mode != "real" {
		return safeModeHotspotPassword, true, nil
	}
	out, err := exec.CommandContext(ctx,
		"nmcli", "--escape", "no", "--show-secrets",
		"-g", "802-11-wireless-security.psk",
		"connection", "show", hotspotConnectionName,
	).Output()
	if err != nil {
		// The output could contain the secret; report the exit status only.
		return "", false, fmt.Errorf("read hotspot password: %w", err)
	}
	// Only the line break nmcli appends: a passphrase may end in a space.
	password = strings.TrimRight(string(out), "\r\n")
	if password == "" {
		return "", false, ErrNoHotspotPassword
	}
	return password, false, nil
}

// WiFiJoinURI returns the payload of a Wi-Fi QR code ("WIFI:T:WPA;S:…;P:…;;")
// that the camera apps of iOS and Android turn into "join this network". An
// empty password yields an open network (T:nopass). Backslash, semicolon,
// comma, colon and double quote are escaped with a backslash.
func WiFiJoinURI(ssid, password string) string {
	if password == "" {
		return "WIFI:T:nopass;S:" + escapeWiFiQR(ssid) + ";;"
	}
	return "WIFI:T:WPA;S:" + escapeWiFiQR(ssid) + ";P:" + escapeWiFiQR(password) + ";;"
}

var wifiQREscaper = strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)

func escapeWiFiQR(value string) string {
	return wifiQREscaper.Replace(value)
}
