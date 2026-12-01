package system

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Reboot and shutdown from the UI (F-40).
//
// Field maintenance without a terminal: the operator restarts a hanging station
// or powers it down cleanly before unplugging (protects the SD card). Real
// mode hands the action to systemd, which stops this service with SIGTERM
// first, so the regular graceful shutdown (HTTP, capture, DB writer) runs.
// The action starts after a short delay so the HTTP response still reaches
// the browser. Safe mode only logs; nothing happens to the host.

// PowerAction is a device power operation.
type PowerAction string

const (
	PowerReboot   PowerAction = "reboot"
	PowerShutdown PowerAction = "shutdown"
)

// ErrPowerActionPending is returned while a reboot or shutdown is already
// under way; a second request must not queue another one.
var ErrPowerActionPending = errors.New("a reboot or shutdown is already in progress")

// powerActionDelay leaves time to deliver the response before systemd stops
// the service.
const powerActionDelay = 2 * time.Second

// SchedulePower starts action after powerActionDelay and reports whether it
// was only simulated (safe mode). Once a real action is scheduled, further
// calls fail with ErrPowerActionPending.
func (a *Adapter) SchedulePower(action PowerAction) (simulated bool, err error) {
	verb, ok := systemctlPowerVerb(action)
	if !ok {
		return false, fmt.Errorf("unknown power action %q", action)
	}
	if a.mode != "real" {
		a.logger.Printf("safe mode: %s simulated", action)
		return true, nil
	}

	a.powerMu.Lock()
	defer a.powerMu.Unlock()
	if a.powerPending != "" {
		return false, ErrPowerActionPending
	}
	a.powerPending = action
	a.logger.Printf("%s requested; starting in %s", action, powerActionDelay)

	time.AfterFunc(powerActionDelay, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "systemctl", verb).CombinedOutput(); err != nil {
			a.logger.Printf("%s failed: %v: %s", action, err, strings.TrimSpace(string(out)))
			// Allow a retry from the UI.
			a.powerMu.Lock()
			a.powerPending = ""
			a.powerMu.Unlock()
		}
	})
	return false, nil
}

// systemctlPowerVerb maps an action to its systemctl command.
func systemctlPowerVerb(action PowerAction) (string, bool) {
	switch action {
	case PowerReboot:
		return "reboot", true
	case PowerShutdown:
		return "poweroff", true
	}
	return "", false
}
