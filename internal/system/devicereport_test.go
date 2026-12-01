package system

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseMemInfo(t *testing.T) {
	m := parseMemInfo(strings.NewReader("MemTotal:         426144 kB\nMemFree:  1000 kB\nMemAvailable:     201000 kB\nSwapTotal:        204796 kB\nSwapFree:         102398 kB\n"))
	if m.totalKB != 426144 || m.availableKB != 201000 || m.swapTotalKB != 204796 || m.swapFreeKB != 102398 {
		t.Fatalf("got %+v", m)
	}
}

func TestParseLoadAvg(t *testing.T) {
	if got := parseLoadAvg("0.52 0.58 1.59 1/123 4567"); !reflect.DeepEqual(got, []float64{0.52, 0.58, 1.59}) {
		t.Fatalf("got %v", got)
	}
	if got := parseLoadAvg(""); got != nil {
		t.Fatalf("empty: %v", got)
	}
}

func TestThrottleFlags(t *testing.T) {
	got := throttleFlags(0x50005)
	want := []string{"undervoltage_now", "throttled_now", "undervoltage_seen", "throttled_seen"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if throttleFlags(0) != nil {
		t.Fatal("no flags expected for 0")
	}
}

func TestParseSystemctlShow(t *testing.T) {
	out := "Id=smartfinch.service\nActiveState=active\nActiveEnterTimestamp=@1764230400\nNRestarts=0\nMainPID=812\n\n" +
		"Id=birdnet-server.service\nActiveState=activating\nActiveEnterTimestamp=\nNRestarts=3\nMainPID=0\n"
	services, pids := parseSystemctlShow(out)
	if len(services) != 2 || !reflect.DeepEqual(pids, []int{812, 0}) {
		t.Fatalf("services %+v pids %v", services, pids)
	}
	if s := services[0]; s.Name != "smartfinch" || s.Active != "active" || s.Restarts != 0 || !s.Since.Equal(time.Unix(1764230400, 0)) {
		t.Fatalf("first: %+v", s)
	}
	if s := services[1]; s.Name != "birdnet-server" || s.Restarts != 3 || !s.Since.IsZero() {
		t.Fatalf("second: %+v", s)
	}
}

func TestParseIWInfoMode(t *testing.T) {
	client := "Interface wlan0\n\tifindex 3\n\taddr dc:a6:32:00:00:01\n\tssid Heimnetz\n\ttype managed\n\tchannel 6 (2437 MHz)\n"
	if got := parseIWInfoMode(client); got != "client" {
		t.Fatalf("client: %q", got)
	}
	if got := parseIWInfoMode("Interface wlan0\n\ttype managed\n"); got != "" {
		t.Fatalf("not connected: %q", got)
	}
	if got := parseIWInfoMode("Interface wlan0\n\tssid Smartfinch\n\ttype AP\n"); got != "hotspot" {
		t.Fatalf("hotspot: %q", got)
	}
}

// The link report keeps frequency, signal and bitrate, never SSID or BSSID.
func TestParseIWLinkSkipsNames(t *testing.T) {
	out := "Connected to aa:bb:cc:dd:ee:ff (on wlan0)\n\tSSID: Heimnetz\n\tfreq: 2437.0\n\tRX: 1234 bytes (10 packets)\n\tsignal: -61 dBm\n\trx bitrate: 65.0 MBit/s\n\ttx bitrate: 72.2 MBit/s MCS 7 short GI\n"
	l := parseIWLink(out)
	if l.freqMHz != 2437 || l.bitrateMbps != 72.2 || l.signalDBm == nil || *l.signalDBm != -61 {
		t.Fatalf("got %+v", l)
	}
	if parseIWLink("Not connected.\n").signalDBm != nil {
		t.Fatal("not connected must have no signal")
	}
}

func TestParseIWPowerSave(t *testing.T) {
	if got := parseIWPowerSave("Power save: on\n"); got != "on" {
		t.Fatalf("got %q", got)
	}
	if got := parseIWPowerSave(""); got != "" {
		t.Fatalf("empty: %q", got)
	}
}

// Safe mode reports only what the process knows itself and nothing that
// names the device or its network.
func TestDeviceReportSafeMode(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Now(), "safe")
	r := a.DeviceReport(context.Background())
	if r.Arch == "" || r.CPUs < 1 || r.Model != "" || len(r.Services) != 0 {
		t.Fatalf("got %+v", r)
	}
	data, _ := json.Marshal(r)
	for _, field := range []string{"hostname", "ssid", "ipAddress", "mac"} {
		if strings.Contains(strings.ToLower(string(data)), strings.ToLower(field)) {
			t.Fatalf("report has %s: %s", field, data)
		}
	}
}
