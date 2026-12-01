package system

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Flags of the Pi firmware's get_throttled value: the low bits say what
// holds now, the high bits what happened since boot.
const (
	throttleUndervoltNow  = 1 << 0
	throttleUndervoltSeen = 1 << 16
	throttleCappedSeen    = 1 << 17
	throttledSeen         = 1 << 18
	throttleSoftTempSeen  = 1 << 19
)

const (
	// deviceCheckInterval: one cheap check a minute (two small sysfs reads).
	deviceCheckInterval = time.Minute
	// tempHighC raises a notice; below tempOkC it may be raised again.
	tempHighC = 80.0
	tempOkC   = 75.0
	// clockCheckAfter: by then a device with internet has synchronized.
	clockCheckAfter = 15 * time.Minute
	// clockJumpMin is the smallest clock step worth a notice.
	clockJumpMin = 2 * time.Minute
)

// deviceProbe reads the device state; tests replace it.
type deviceProbe struct {
	throttled   func() (uint32, bool)
	temperature func() *float64
	ntpSynced   func() bool
	bootID      string
}

// deviceMonitor turns device state into notices (F-83): under-voltage and
// throttling once per boot, temperature above 80 °C, a clock that is still
// not synchronized 15 minutes after the start, and clock steps.
type deviceMonitor struct {
	log   *NoticeLog
	probe deviceProbe

	hot          bool
	clockChecked bool
	lastWall     time.Time
	lastMono     time.Duration
}

// check runs one round. wall is the wall clock, mono the monotonic time
// since the monitor started; comparing both between rounds reveals clock
// steps.
func (m *deviceMonitor) check(wall time.Time, mono time.Duration) {
	boot := map[string]string{"boot": m.probe.bootID}
	if m.probe.throttled != nil {
		if flags, ok := m.probe.throttled(); ok {
			if flags&throttleUndervoltSeen != 0 {
				m.log.AddOnce(Notice{Level: NoticeError, Code: "undervoltage", Params: boot})
			}
			if flags&(throttleCappedSeen|throttledSeen|throttleSoftTempSeen) != 0 {
				m.log.AddOnce(Notice{Level: NoticeWarning, Code: "throttled", Params: boot})
			}
		}
	}

	if m.probe.temperature != nil {
		if t := m.probe.temperature(); t != nil {
			switch {
			case *t >= tempHighC && !m.hot:
				m.hot = true
				m.log.Report(NoticeWarning, "temperature_high", map[string]string{"celsius": strconv.Itoa(int(*t + 0.5))}, time.Hour)
			case *t < tempOkC:
				m.hot = false
			}
		}
	}

	if !m.clockChecked && mono >= clockCheckAfter && m.probe.ntpSynced != nil {
		m.clockChecked = true
		if !m.probe.ntpSynced() {
			m.log.AddOnce(Notice{Level: NoticeWarning, Code: "clock_unsynced", Params: boot})
		}
	}

	if !m.lastWall.IsZero() {
		step := wall.Sub(m.lastWall) - (mono - m.lastMono)
		if step >= clockJumpMin || step <= -clockJumpMin {
			minutes := int(step.Round(time.Minute) / time.Minute)
			m.log.Report(NoticeInfo, "clock_jump", map[string]string{"minutes": fmt.Sprintf("%+d", minutes)}, 10*time.Minute)
		}
	}
	m.lastWall, m.lastMono = wall, mono
}

// StartDeviceMonitor checks the device once a minute and reports to l.
// Real mode only: safe mode has no Pi to watch.
func (a *Adapter) StartDeviceMonitor(l *NoticeLog) {
	if a.mode != "real" || l == nil {
		return
	}
	m := &deviceMonitor{log: l, probe: deviceProbe{
		throttled:   a.throttled,
		temperature: readTemperatureC,
		ntpSynced: func() bool {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return a.TimeStatus(ctx).NTPSynced
		},
		bootID: BootID(),
	}}
	ctx, cancel := context.WithCancel(context.Background())
	a.stopDeviceMonitor = cancel
	go func() {
		start := time.Now()
		ticker := time.NewTicker(deviceCheckInterval)
		defer ticker.Stop()
		for {
			m.check(time.Now().Round(0), time.Since(start))
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// BootID is a short form of the kernel's boot ID: it changes with every
// boot, so notices can tell "this boot" from "an earlier one". Empty where
// the kernel has none (Windows, macOS).
func BootID() string {
	data, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	id := strings.ReplaceAll(strings.TrimSpace(string(data)), "-", "")
	if len(id) > 8 {
		id = id[:8]
	}
	return id
}

// throttleSource remembers where get_throttled was found: the firmware's
// sysfs file (no process start), else vcgencmd, else nothing.
type throttleSource struct {
	once sync.Once
	path string
	cmd  string
}

// throttled reads the firmware's throttle flags; false if the device has
// none (not a Pi, or safe mode).
func (a *Adapter) throttled() (uint32, bool) {
	if a.mode != "real" {
		return 0, false
	}
	src := &a.throttleSrc
	src.once.Do(func() {
		matches, _ := filepath.Glob("/sys/devices/platform/*/*firmware/get_throttled")
		if len(matches) > 0 {
			src.path = matches[0]
			return
		}
		if p, err := exec.LookPath("vcgencmd"); err == nil {
			src.cmd = p
		}
	})
	var raw string
	switch {
	case src.path != "":
		data, err := os.ReadFile(src.path)
		if err != nil {
			return 0, false
		}
		raw = string(data)
	case src.cmd != "":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, src.cmd, "get_throttled").Output()
		if err != nil {
			return 0, false
		}
		raw = string(out)
	default:
		return 0, false
	}
	flags, err := parseThrottled(raw)
	return flags, err == nil
}

// parseThrottled reads "throttled=0x50005" (vcgencmd) or "50005" (sysfs).
func parseThrottled(s string) (uint32, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "throttled=")
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	v, err := strconv.ParseUint(s, 16, 32)
	return uint32(v), err
}
