package system

import (
	"errors"
	"io"
	"log"
	"testing"
	"time"
)

// F-40: safe mode never touches the host; it only reports a simulation and
// keeps accepting requests.
func TestSchedulePowerSafeModeIsSimulated(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	for _, action := range []PowerAction{PowerReboot, PowerShutdown, PowerReboot} {
		simulated, err := a.SchedulePower(action)
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		if !simulated {
			t.Fatalf("%s: safe mode must report simulated=true", action)
		}
	}
	if a.powerPending != "" {
		t.Fatalf("safe mode must not mark a power action as pending, got %q", a.powerPending)
	}
}

func TestSchedulePowerRejectsUnknownAction(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Unix(0, 0), "safe")
	if _, err := a.SchedulePower("hibernate"); err == nil {
		t.Fatal("expected an error for an unknown action")
	}
}

// A second request while a real reboot/shutdown is pending must not queue
// another systemctl call. The adapter is built by hand in real mode with a
// pending action, so the guard returns before anything is executed.
func TestSchedulePowerRefusesWhilePending(t *testing.T) {
	a := &Adapter{mode: "real", logger: log.New(io.Discard, "", 0), powerPending: PowerReboot}
	if _, err := a.SchedulePower(PowerShutdown); !errors.Is(err, ErrPowerActionPending) {
		t.Fatalf("got %v, want ErrPowerActionPending", err)
	}
}

func TestSystemctlPowerVerb(t *testing.T) {
	for action, want := range map[PowerAction]string{PowerReboot: "reboot", PowerShutdown: "poweroff"} {
		if got, ok := systemctlPowerVerb(action); !ok || got != want {
			t.Fatalf("%s: got %q/%v, want %q", action, got, ok, want)
		}
	}
}
