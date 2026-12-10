package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedWiFiProfilesFromFilesReadsNMConnections(t *testing.T) {
	dir := t.TempDir()
	writeNMConnection(t, dir, "preconfigured.nmconnection", `
[connection]
id=preconfigured
type=wifi
autoconnect-priority=1

[802-11-wireless]
ssid=Garden-Net
hidden=false

[802-11-wireless-security]
key-mgmt=wpa-psk
psk=secret-password
`)
	writeNMConnection(t, dir, "workshop.nmconnection", `
[connection]
id=workshop
type=wifi
autoconnect-priority=10

[wifi]
ssid=Workshop
`)
	writeNMConnection(t, dir, "wired.nmconnection", `
[connection]
id=wired
type=ethernet
`)

	profiles, err := savedWiFiProfilesFromFiles(dir)
	if err != nil {
		t.Fatalf("read profiles: %v", err)
	}
	if len(profiles) != 2 {
		t.Fatalf("unexpected profile count: %d", len(profiles))
	}
	if profiles[0].Name != "workshop" || profiles[0].File != "workshop.nmconnection" || profiles[0].SSID != "Workshop" || profiles[0].Priority != 10 {
		t.Fatalf("unexpected first profile: %+v", profiles[0])
	}
	if profiles[0].PasswordConfigured {
		t.Fatalf("open profile should not have password configured: %+v", profiles[0])
	}
	if profiles[1].Name != "preconfigured" || profiles[1].File != "preconfigured.nmconnection" || profiles[1].SSID != "Garden-Net" || profiles[1].Priority != 1 {
		t.Fatalf("unexpected second profile: %+v", profiles[1])
	}
	if !profiles[1].PasswordConfigured {
		t.Fatalf("secured profile should have password configured: %+v", profiles[1])
	}
}

func TestRenderHotspotNMConnectionOmitsSecurityWithoutPassword(t *testing.T) {
	content := renderHotspotNMConnection("hotspot", "00000000-0000-4000-8000-000000000000", "wlan0", "Smartfinch-Pi-Hotspot", "", 0)

	// key-mgmt=none would be static WEP and need a wep-key0 secret.
	if strings.Contains(content, "802-11-wireless-security") || strings.Contains(content, "key-mgmt") {
		t.Fatalf("open hotspot must not have a security section: %s", content)
	}
	mustContain(t, content, "band=bg\n\n[ipv4]\naddress1=10.42.0.1/24\nmethod=shared\n")
	mustContain(t, content, "[ipv6]\nmethod=disabled\n")
	profile, ok := parseNMConnectionProfile("hotspot.nmconnection", []byte(content))
	if !ok || profile.PasswordConfigured {
		t.Fatalf("open hotspot read back as %+v (ok=%v)", profile, ok)
	}
}

func TestRenderHotspotNMConnectionUsesWPAWithPassword(t *testing.T) {
	content := renderHotspotNMConnection("hotspot", "00000000-0000-4000-8000-000000000000", "wlan0", "Smartfinch-Pi-Hotspot", "12345678", 7)

	mustContain(t, content, "key-mgmt=wpa-psk\n")
	mustContain(t, content, "psk=12345678\n")
	mustContain(t, content, "autoconnect-priority=7\n")
}

// Regression: with autoconnect on, NetworkManager started the access point
// before its first scan had seen the saved WLAN, at every boot.
func TestRenderHotspotNMConnectionLeavesStartToApp(t *testing.T) {
	for _, password := range []string{"", "12345678"} {
		content := renderHotspotNMConnection("hotspot", "00000000-0000-4000-8000-000000000000", "wlan0", "Smartfinch-Pi-Hotspot", password, 0)
		mustContain(t, content, "autoconnect=false\n")
		if strings.Contains(content, "autoconnect=true") {
			t.Fatalf("hotspot profile autoconnects (password %q): %s", password, content)
		}
	}
}

func TestHotspotProfileDetection(t *testing.T) {
	if !isHotspotProfile(SavedWiFiProfile{Name: "hotspot", File: "hotspot.nmconnection", SSID: "Smartfinch-Pi-Hotspot"}, "Smartfinch-Pi-Hotspot") {
		t.Fatal("expected hotspot profile to be detected")
	}
	if isHotspotProfile(SavedWiFiProfile{Name: "preconfigured", File: "preconfigured.nmconnection", SSID: "Garden-Net"}, "Smartfinch-Pi-Hotspot") {
		t.Fatal("normal profile was detected as hotspot")
	}
}

// Regression: "-f wifi-sec.key-mgmt" made nmcli exit with "invalid field", so
// every profile read through nmcli failed and the netplan profile that Raspberry
// Pi Imager creates via cloud-init (in /run, not /etc) was missing from the
// saved WLANs and from the hotspot supervisor: the Pi stayed in the hotspot.
func TestSavedWiFiProfileFieldsUseCanonicalSettingNames(t *testing.T) {
	canonical := map[string]bool{"connection": true, "802-11-wireless": true, "802-11-wireless-security": true}
	for _, field := range savedWiFiProfileFields {
		setting, _, ok := strings.Cut(field, ".")
		if !ok || !canonical[setting] {
			t.Errorf("field %q: nmcli -f accepts only canonical setting names", field)
		}
	}
}

func TestSavedWiFiProfileFromFieldsReadsNetplanProfile(t *testing.T) {
	profile := savedWiFiProfileFromFields("netplan-wlan0-Garden-Net", parseNMCLIFields(
		"connection.autoconnect-priority:0\n"+
			"connection.filename:/run/NetworkManager/system-connections/netplan-wlan0-Garden-Net.nmconnection\n"+
			"802-11-wireless.ssid:Garden-Net\n"+
			"802-11-wireless.hidden:no\n"+
			"802-11-wireless-security.key-mgmt:wpa-psk\n"))
	if profile.SSID != "Garden-Net" || profile.File != "netplan-wlan0-Garden-Net.nmconnection" {
		t.Fatalf("profile = %+v", profile)
	}
	if profile.Priority != 1 || profile.Hidden || !profile.PasswordConfigured {
		t.Fatalf("profile = %+v, want priority 1, visible, with password", profile)
	}
	if isHotspotProfile(profile, "Smartfinch-08f9") {
		t.Fatal("netplan WLAN profile was detected as hotspot")
	}
}

func TestSavedWiFiProfileFromFieldsOpenNetwork(t *testing.T) {
	for _, keyMgmt := range []string{"", "--"} {
		profile := savedWiFiProfileFromFields("Cafe", map[string]string{
			"802-11-wireless.ssid":              "Cafe",
			"802-11-wireless-security.key-mgmt": keyMgmt,
		})
		if profile.PasswordConfigured {
			t.Fatalf("key-mgmt %q: open network reported with password", keyMgmt)
		}
	}
}

// Regression: the Imager profile "preconfigured" was not found by a name equal
// to the SSID, so a second profile with the new password was added and
// NetworkManager kept connecting with the old one.
func TestWiFiProfileCommandsUpdatesImagerProfile(t *testing.T) {
	connections := []nmWiFiConnection{
		{UUID: "uuid-pre", Name: "preconfigured", SSID: "MagentaWLAN", Mode: "infrastructure"},
		{UUID: "uuid-hot", Name: "hotspot", SSID: "Smartfinch-AB12", Mode: "ap"},
	}
	commands := wifiProfileCommands(connections, WiFiCredentials{SSID: "MagentaWLAN", Password: "new-password", Priority: 10}, "wlan0")

	if len(commands) != 1 {
		t.Fatalf("expected one command, got %q", commands)
	}
	args := commands[0]
	if strings.Join(args[:4], " ") != "connection modify uuid uuid-pre" {
		t.Fatalf("expected the Imager profile to be modified, got %q", args)
	}
	mustArg(t, args, "wifi-sec.psk", "new-password")
	mustArg(t, args, "wifi-sec.key-mgmt", "wpa-psk")
	mustArg(t, args, "connection.autoconnect-priority", "10")
	mustArg(t, args, "802-11-wireless.ssid", "MagentaWLAN")
}

// A duplicate left behind by the old lookup must not keep a stale password.
func TestWiFiProfileCommandsUpdatesEveryProfileOfTheNetwork(t *testing.T) {
	connections := []nmWiFiConnection{
		{UUID: "uuid-pre", Name: "preconfigured", SSID: "MagentaWLAN"},
		{UUID: "uuid-dup", Name: "MagentaWLAN", SSID: "MagentaWLAN"},
		{UUID: "uuid-other", Name: "Garden-Net", SSID: "Garden-Net"},
	}
	commands := wifiProfileCommands(connections, WiFiCredentials{SSID: "MagentaWLAN", Password: "new-password", Priority: 9}, "wlan0")

	if len(commands) != 2 {
		t.Fatalf("expected two commands, got %q", commands)
	}
	for i, uuid := range []string{"uuid-pre", "uuid-dup"} {
		if strings.Join(commands[i][:4], " ") != "connection modify uuid "+uuid {
			t.Fatalf("command %d: expected modify of %s, got %q", i, uuid, commands[i])
		}
		mustArg(t, commands[i], "wifi-sec.psk", "new-password")
	}
}

func TestWiFiProfileCommandsAddsUnknownNetwork(t *testing.T) {
	connections := []nmWiFiConnection{{UUID: "uuid-other", Name: "Garden-Net", SSID: "Garden-Net"}}
	commands := wifiProfileCommands(connections, WiFiCredentials{SSID: "Home", Password: "home-pass", Hidden: true, Priority: 8}, "wlan0")

	if len(commands) != 1 {
		t.Fatalf("expected one command, got %q", commands)
	}
	args := commands[0]
	if strings.Join(args[:6], " ") != "connection add type wifi ifname wlan0" {
		t.Fatalf("expected a new profile, got %q", args)
	}
	mustArg(t, args, "con-name", "Home")
	mustArg(t, args, "ssid", "Home")
	mustArg(t, args, "802-11-wireless.hidden", "yes")
	mustArg(t, args, "wifi-sec.psk", "home-pass")
}

func TestWiFiProfileCommandsNeverModifiesHotspot(t *testing.T) {
	connections := []nmWiFiConnection{
		{UUID: "uuid-ap", Name: "Smartfinch", SSID: "Smartfinch", Mode: "ap"},
		{UUID: "uuid-hot", Name: "hotspot", SSID: "Smartfinch"},
	}
	commands := wifiProfileCommands(connections, WiFiCredentials{SSID: "Smartfinch", Password: "client-pass", Priority: 5}, "wlan0")

	if len(commands) != 1 || commands[0][1] != "add" {
		t.Fatalf("expected a new client profile instead of changing the hotspot, got %q", commands)
	}
}

func TestWiFiProfileCommandsKeepsPasswordWhenEmpty(t *testing.T) {
	connections := []nmWiFiConnection{{UUID: "uuid-pre", Name: "preconfigured", SSID: "MagentaWLAN"}}
	commands := wifiProfileCommands(connections, WiFiCredentials{SSID: "MagentaWLAN", Priority: 10}, "wlan0")

	for _, arg := range commands[0] {
		if strings.HasPrefix(arg, "wifi-sec.") {
			t.Fatalf("empty password must keep the saved one, got %q", commands[0])
		}
	}
}

func TestWiFiPriorityCommandsSetEveryProfileOfTheOrder(t *testing.T) {
	connections := []nmWiFiConnection{
		{UUID: "uuid-pre", Name: "preconfigured", SSID: "MagentaWLAN", Mode: "infrastructure"},
		{UUID: "uuid-dup", Name: "MagentaWLAN", SSID: "MagentaWLAN"},
		{UUID: "uuid-home", Name: "Home", SSID: "Home"},
		{UUID: "uuid-hot", Name: "hotspot", SSID: "Smartfinch-AB12", Mode: "ap"},
		{UUID: "uuid-cafe", Name: "Cafe", SSID: "Cafe"},
	}
	commands := wifiPriorityCommands(connections, []WiFiPriority{
		{SSID: "Home", Priority: 10},
		{SSID: "MagentaWLAN", Priority: 9},
		{SSID: "Config-Only", Priority: 8},
	})

	want := []string{
		"connection modify uuid uuid-home connection.autoconnect-priority 10",
		"connection modify uuid uuid-pre connection.autoconnect-priority 9",
		"connection modify uuid uuid-dup connection.autoconnect-priority 9",
	}
	if len(commands) != len(want) {
		t.Fatalf("expected %d commands, got %q", len(want), commands)
	}
	for i := range want {
		if got := strings.Join(commands[i], " "); got != want[i] {
			t.Fatalf("command %d: expected %q, got %q", i, want[i], got)
		}
	}
}

func TestParseNMWiFiConnectionList(t *testing.T) {
	out := "preconfigured:0b7b-uuid:802-11-wireless\n" +
		"Wired connection 1:9e1a-uuid:802-3-ethernet\n" +
		`Cafe\: Ecke:4c2d-uuid:802-11-wireless` + "\n" +
		"hotspot:77aa-uuid:wifi\n"

	connections := parseNMWiFiConnectionList(out)
	want := []nmWiFiConnection{
		{UUID: "0b7b-uuid", Name: "preconfigured"},
		{UUID: "4c2d-uuid", Name: "Cafe: Ecke"},
		{UUID: "77aa-uuid", Name: "hotspot"},
	}
	if len(connections) != len(want) {
		t.Fatalf("expected %d connections, got %+v", len(want), connections)
	}
	for i := range want {
		if connections[i] != want[i] {
			t.Fatalf("connection %d: expected %+v, got %+v", i, want[i], connections[i])
		}
	}
}

// mustArg checks that key is followed by value in an nmcli argument list.
func mustArg(t *testing.T, args []string, key, value string) {
	t.Helper()
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key {
			if args[i+1] != value {
				t.Fatalf("expected %s %q, got %q in %q", key, value, args[i+1], args)
			}
			return
		}
	}
	t.Fatalf("expected %s %q in %q", key, value, args)
}

func mustContain(t *testing.T, value, needle string) {
	t.Helper()
	if !strings.Contains(value, needle) {
		t.Fatalf("expected %q to contain %q", value, needle)
	}
}

func writeNMConnection(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
