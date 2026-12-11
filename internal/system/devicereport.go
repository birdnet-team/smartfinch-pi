package system

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DeviceReport is the technical part of the tester report (F-83, F-84):
// what a developer needs to place a tester's feedback. On purpose without
// device name, addresses, Wi-Fi names (SSID/BSSID), coordinates and serial
// numbers (of the Pi and of the SD card): testers send the report on through
// mail or chat.
type DeviceReport struct {
	Model               string    `json:"model,omitempty"`
	OS                  string    `json:"os,omitempty"`
	Kernel              string    `json:"kernel,omitempty"`
	Arch                string    `json:"arch"`
	CPUs                int       `json:"cpus"`
	MemTotalMB          int       `json:"memTotalMb,omitempty"`
	MemAvailableMB      int       `json:"memAvailableMb,omitempty"`
	SwapTotalMB         int       `json:"swapTotalMb,omitempty"`
	SwapUsedMB          int       `json:"swapUsedMb,omitempty"`
	LoadAvg             []float64 `json:"loadAvg,omitempty"`
	AppRSSMB            int       `json:"appRssMb,omitempty"`
	SystemUptimeSeconds int64     `json:"systemUptimeSeconds,omitempty"`
	AppUptimeSeconds    int64     `json:"appUptimeSeconds"`
	TemperatureC        *float64  `json:"temperatureC,omitempty"`
	// Throttled is the firmware's get_throttled value as hex ("0x50005");
	// ThrottleFlags names its set bits (throttleFlagNames).
	Throttled       string   `json:"throttled,omitempty"`
	ThrottleFlags   []string `json:"throttleFlags,omitempty"`
	UndervoltageNow bool     `json:"undervoltageNow"`
	NTPSynced       bool     `json:"ntpSynced"`
	Timezone        string   `json:"timezone,omitempty"`
	// Services are the app and the BirdNET sidecar as systemd sees them.
	Services []ServiceReport `json:"services,omitempty"`
	Network  NetworkReport   `json:"network"`
	// Medium is the SD card or drive the system runs from (mediumreport.go).
	Medium *MediumReport `json:"medium,omitempty"`
}

// ServiceReport is one systemd unit of the report. Restarts reveal crashes
// of the sidecar, which the run marker of the app does not see.
type ServiceReport struct {
	Name     string    `json:"name"`
	Active   string    `json:"active"`
	Since    time.Time `json:"since,omitempty"`
	Restarts int       `json:"restarts"`
	RSSMB    int       `json:"rssMb,omitempty"`
}

// NetworkReport describes the link without names or addresses: no SSID,
// no BSSID, no IP or MAC address.
type NetworkReport struct {
	// WiFiMode is "client", "hotspot" or "" (Wi-Fi not in use).
	WiFiMode     string  `json:"wifiMode,omitempty"`
	Ethernet     bool    `json:"ethernet"`
	SignalDBm    *int    `json:"signalDbm,omitempty"`
	FrequencyMHz int     `json:"frequencyMhz,omitempty"`
	BitrateMbps  float64 `json:"bitrateMbps,omitempty"`
	PowerSave    string  `json:"powerSave,omitempty"`
	Driver       string  `json:"driver,omitempty"`
}

// reportServices are the units the report asks systemd about.
var reportServices = []string{"smartfinch.service", "birdnet-server.service"}

// throttleFlagNames names the get_throttled bits (Raspberry Pi firmware):
// the low bits hold now, the high bits happened since boot.
var throttleFlagNames = []struct {
	bit  uint32
	name string
}{
	{1 << 0, "undervoltage_now"},
	{1 << 1, "capped_now"},
	{1 << 2, "throttled_now"},
	{1 << 3, "soft_temp_now"},
	{1 << 16, "undervoltage_seen"},
	{1 << 17, "capped_seen"},
	{1 << 18, "throttled_seen"},
	{1 << 19, "soft_temp_seen"},
}

// DeviceReport collects the report. The files are small and read on
// demand; the few commands (systemctl, iw) run only when someone asks for a
// report.
func (a *Adapter) DeviceReport(ctx context.Context) DeviceReport {
	ts := a.TimeStatus(ctx)
	r := DeviceReport{
		Arch:             runtime.GOOS + "/" + runtime.GOARCH,
		CPUs:             runtime.NumCPU(),
		AppUptimeSeconds: int64(time.Since(a.started).Seconds()),
		NTPSynced:        ts.NTPSynced,
		Timezone:         ts.Timezone,
	}
	if a.mode != "real" {
		return r
	}
	r.Model = readTrimmed("/proc/device-tree/model")
	r.OS = osPrettyName("/etc/os-release")
	r.Kernel = readTrimmed("/proc/sys/kernel/osrelease")
	if f, err := os.Open("/proc/meminfo"); err == nil {
		m := parseMemInfo(f)
		f.Close()
		r.MemTotalMB, r.MemAvailableMB = m.totalKB/1024, m.availableKB/1024
		r.SwapTotalMB, r.SwapUsedMB = m.swapTotalKB/1024, (m.swapTotalKB-m.swapFreeKB)/1024
	}
	r.LoadAvg = parseLoadAvg(readTrimmed("/proc/loadavg"))
	r.AppRSSMB = rssMB("/proc/self/status")
	if f := strings.Fields(readTrimmed("/proc/uptime")); len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil {
			r.SystemUptimeSeconds = int64(v)
		}
	}
	r.TemperatureC = readTemperatureC()
	if flags, ok := a.throttled(); ok {
		r.Throttled = fmt.Sprintf("0x%x", flags)
		r.ThrottleFlags = throttleFlags(flags)
		r.UndervoltageNow = flags&throttleUndervoltNow != 0
	}
	r.Services = serviceReports(ctx)
	r.Network = networkReport(ctx, wifiInterface())
	r.Medium = mediumReport("/proc", "/sys")
	return r
}

// throttleFlags names the set bits of a get_throttled value.
func throttleFlags(flags uint32) []string {
	var out []string
	for _, f := range throttleFlagNames {
		if flags&f.bit != 0 {
			out = append(out, f.name)
		}
	}
	return out
}

// readTrimmed returns the file without surrounding space and NUL bytes (the
// device tree ends its strings with one).
func readTrimmed(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.Trim(string(data), " \t\r\n\x00")
}

func osPrettyName(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

// memInfo holds the /proc/meminfo lines the report uses, in kB.
type memInfo struct {
	totalKB, availableKB, swapTotalKB, swapFreeKB int
}

func parseMemInfo(r io.Reader) memInfo {
	var m memInfo
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		kb, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			m.totalKB = kb
		case "MemAvailable:":
			m.availableKB = kb
		case "SwapTotal:":
			m.swapTotalKB = kb
		case "SwapFree:":
			m.swapFreeKB = kb
		}
	}
	return m
}

// parseLoadAvg reads the 1, 5 and 15 minute load from /proc/loadavg
// ("0.52 0.58 0.59 1/123 4567").
func parseLoadAvg(s string) []float64 {
	fields := strings.Fields(s)
	if len(fields) < 3 {
		return nil
	}
	out := make([]float64, 0, 3)
	for _, f := range fields[:3] {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil
		}
		out = append(out, v)
	}
	return out
}

// rssMB reads VmRSS from a /proc/<pid>/status file.
func rssMB(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "VmRSS:" {
			kb, _ := strconv.Atoi(fields[1])
			return kb / 1024
		}
	}
	return 0
}

// serviceReports asks systemd about the app and the sidecar in one call.
func serviceReports(ctx context.Context) []ServiceReport {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	args := append([]string{"show", "--timestamp=unix",
		"-p", "Id", "-p", "ActiveState", "-p", "ActiveEnterTimestamp", "-p", "NRestarts", "-p", "MainPID"},
		reportServices...)
	out, err := exec.CommandContext(ctx, "systemctl", args...).Output()
	if err != nil {
		return nil
	}
	services, pids := parseSystemctlShow(string(out))
	for i := range services {
		if pids[i] > 0 {
			services[i].RSSMB = rssMB("/proc/" + strconv.Itoa(pids[i]) + "/status")
		}
	}
	return services
}

// parseSystemctlShow reads "systemctl show --timestamp=unix" output for
// several units (blocks separated by blank lines) and returns the services
// and their main PIDs (0 = not running).
func parseSystemctlShow(out string) ([]ServiceReport, []int) {
	var services []ServiceReport
	var pids []int
	for _, block := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n\n") {
		values := map[string]string{}
		for _, line := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				values[k] = strings.TrimSpace(v)
			}
		}
		if values["Id"] == "" {
			continue
		}
		s := ServiceReport{Name: strings.TrimSuffix(values["Id"], ".service"), Active: values["ActiveState"]}
		s.Restarts, _ = strconv.Atoi(values["NRestarts"])
		if sec, err := strconv.ParseInt(strings.TrimPrefix(values["ActiveEnterTimestamp"], "@"), 10, 64); err == nil && sec > 0 {
			s.Since = time.Unix(sec, 0).UTC()
		}
		pid, _ := strconv.Atoi(values["MainPID"])
		services = append(services, s)
		pids = append(pids, pid)
	}
	return services, pids
}

// networkReport describes how the device is connected. It reads sysfs and
// asks iw for mode, frequency, bitrate and power saving; the SSID and BSSID
// that iw also prints are never kept.
func networkReport(ctx context.Context, iface string) NetworkReport {
	var n NetworkReport
	n.Ethernet = readTrimmed("/sys/class/net/eth0/carrier") == "1"
	if target, err := os.Readlink("/sys/class/net/" + iface + "/device/driver"); err == nil {
		n.Driver = filepath.Base(target)
	}
	n.WiFiMode = parseIWInfoMode(iwOutput(ctx, "dev", iface, "info"))
	if n.WiFiMode == "client" {
		link := parseIWLink(iwOutput(ctx, "dev", iface, "link"))
		n.FrequencyMHz, n.BitrateMbps, n.SignalDBm = link.freqMHz, link.bitrateMbps, link.signalDBm
	}
	n.PowerSave = parseIWPowerSave(iwOutput(ctx, "dev", iface, "get", "power_save"))
	return n
}

func iwOutput(ctx context.Context, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "iw", args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// parseIWInfoMode maps "type managed" / "type AP" from "iw dev <if> info"
// to "client" / "hotspot". A managed interface without "ssid" line is not
// connected and counts as unused.
func parseIWInfoMode(out string) string {
	connected := false
	mode := ""
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "ssid":
			connected = true
		case "type":
			switch fields[1] {
			case "managed":
				mode = "client"
			case "AP":
				mode = "hotspot"
			}
		}
	}
	if mode == "client" && !connected {
		return ""
	}
	return mode
}

// iwLink holds what the report keeps of "iw dev <if> link".
type iwLink struct {
	freqMHz     int
	bitrateMbps float64
	signalDBm   *int
}

// parseIWLink reads frequency, signal and transmit bitrate. The lines with
// BSSID ("Connected to …") and SSID are skipped on purpose.
func parseIWLink(out string) iwLink {
	var l iwLink
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		switch key {
		case "freq":
			if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
				l.freqMHz = int(v)
			}
		case "signal":
			if v, err := strconv.Atoi(fields[0]); err == nil {
				l.signalDBm = &v
			}
		case "tx bitrate":
			if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
				l.bitrateMbps = v
			}
		}
	}
	return l
}

// parseIWPowerSave reads "Power save: on" as "on".
func parseIWPowerSave(out string) string {
	_, v, ok := strings.Cut(strings.TrimSpace(out), "Power save:")
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}
