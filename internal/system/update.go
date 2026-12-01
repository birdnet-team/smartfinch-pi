package system

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Software update from the UI (F-39).
//
// The service may not write /opt (ProtectSystem=strict). It downloads and
// checks the new binary itself, then starts the update unit, which runs the
// installed binary as "smartfinch apply-update" with write access to /opt:
// swap, restart of this service, health check, rollback (internal/update).

// UpdateUnit performs the swap.
const UpdateUnit = "smartfinch-update.service"

// AppUnit is the service the update unit restarts.
const AppUnit = "smartfinch.service"

// StartUpdate starts the update unit and reports whether that was only
// simulated (safe mode). It does not wait: the unit restarts this service,
// so waiting would wait for our own stop.
func (a *Adapter) StartUpdate() (simulated bool, err error) {
	if a.mode != "real" {
		a.logger.Printf("safe mode: update install simulated")
		return true, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "systemctl", "start", "--no-block", UpdateUnit).CombinedOutput(); err != nil {
		return false, fmt.Errorf("systemctl start %s: %v: %s", UpdateUnit, err, strings.TrimSpace(string(out)))
	}
	return false, nil
}

// RestartService restarts unit and waits for the start job; used by the
// update unit, which runs outside this service. reset-failed first: a
// crash-looping version may have left the unit in its start limit, which
// would refuse the restart into the previous version.
func RestartService(ctx context.Context, unit string) error {
	_ = exec.CommandContext(ctx, "systemctl", "reset-failed", unit).Run()
	if out, err := exec.CommandContext(ctx, "systemctl", "restart", unit).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl restart %s: %v: %s", unit, err, strings.TrimSpace(string(out)))
	}
	return nil
}
