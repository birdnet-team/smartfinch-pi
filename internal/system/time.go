package system

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// System time control (F-37, partial scope for the V1 core).
//
// The Pi Zero 2 W has no RTC: after a power cycle without internet the clock
// is wrong, which breaks detection timestamps and the weather-by-date join
// (F-48). The client device (phone/laptop) always knows the time, so the UI
// offers "set time from this device". NTP stays the preferred source — when
// the clock is already NTP-synchronized, manual setting is refused.

// ErrNTPActive is returned by SetSystemTime when the clock is already
// synchronized automatically; manual overrides would fight the daemon.
var ErrNTPActive = errors.New("system time is synchronized automatically (NTP)")

// TimeStatus is the read model for the time endpoints.
type TimeStatus struct {
	EpochMs   int64  `json:"epochMs"`
	Timezone  string `json:"timezone"`
	NTPSynced bool   `json:"ntpSynced"`
}

// TimeStatus reports the current system time, timezone, and whether NTP has
// synchronized the clock.
func (a *Adapter) TimeStatus(ctx context.Context) TimeStatus {
	now := time.Now()
	if a.mode != "real" {
		a.timeMu.Lock()
		offset := a.safeTimeOffset
		a.timeMu.Unlock()
		zone, _ := now.Zone()
		return TimeStatus{
			EpochMs:   now.Add(offset).UnixMilli(),
			Timezone:  zone,
			NTPSynced: false,
		}
	}
	return TimeStatus{
		EpochMs:   now.UnixMilli(),
		Timezone:  timedatectlValue(ctx, "Timezone"),
		NTPSynced: timedatectlValue(ctx, "NTPSynchronized") == "yes",
	}
}

// SetSystemTime sets the OS clock to target. Real mode shells out to date(1)
// (the service runs as root); fake-hwclock is saved best-effort so the new
// time survives the next reboot immediately. Safe mode records a simulated
// offset instead of touching the host clock.
func (a *Adapter) SetSystemTime(ctx context.Context, target time.Time) error {
	if a.mode != "real" {
		a.timeMu.Lock()
		a.safeTimeOffset = time.Until(target)
		a.timeMu.Unlock()
		a.logger.Printf("safe mode: system time set simulated (target %s)", target.UTC().Format(time.RFC3339))
		return nil
	}

	if timedatectlValue(ctx, "NTPSynchronized") == "yes" {
		return ErrNTPActive
	}

	// Disable NTP briefly so timesyncd does not reject/undo the manual set;
	// best effort — on systems without timedatectl date -s still works.
	_ = exec.CommandContext(ctx, "timedatectl", "set-ntp", "false").Run()

	stamp := fmt.Sprintf("@%d.%03d", target.Unix(), target.UnixMilli()%1000)
	if out, err := exec.CommandContext(ctx, "date", "-u", "-s", stamp).CombinedOutput(); err != nil {
		// Re-enable NTP even when setting failed.
		_ = exec.CommandContext(ctx, "timedatectl", "set-ntp", "true").Run()
		return fmt.Errorf("set system time: %w: %s", err, strings.TrimSpace(string(out)))
	}

	// Persist for the next boot (no RTC) and hand the clock back to NTP for
	// whenever internet becomes available; both best effort.
	if out, err := exec.CommandContext(ctx, "fake-hwclock", "save").CombinedOutput(); err != nil {
		a.logger.Printf("fake-hwclock save failed (non-fatal): %v: %s", err, strings.TrimSpace(string(out)))
	}
	_ = exec.CommandContext(ctx, "timedatectl", "set-ntp", "true").Run()

	a.logger.Printf("system time set to %s", target.UTC().Format(time.RFC3339))
	return nil
}

// timedatectlValue reads a single timedatectl property; empty on any error.
func timedatectlValue(ctx context.Context, property string) string {
	out, err := exec.CommandContext(ctx, "timedatectl", "show", "--property="+property, "--value").CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
