package system

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeLED creates <dir>/<name> with the sysfs files of an LED.
func fakeLED(t *testing.T, dir, name, trigger, brightness string) string {
	t.Helper()
	led := filepath.Join(dir, name)
	if err := os.MkdirAll(led, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, value := range map[string]string{"trigger": trigger, "brightness": brightness, "max_brightness": "255"} {
		if err := os.WriteFile(filepath.Join(led, file), []byte(value+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return led
}

func readLED(t *testing.T, led, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(led, file))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

func TestIdentifierBlinksExtendsAndRestores(t *testing.T) {
	dir := t.TempDir()
	led := fakeLED(t, dir, "ACT", "none rfkill-any [actpwr] mmc0 timer", "255")
	id := &identifier{ledsDir: dir}
	t0 := time.Now()

	started, err := id.start(t0, 30*time.Second)
	if err != nil || !started {
		t.Fatalf("start: started=%v err=%v", started, err)
	}
	if got := readLED(t, led, "trigger"); got != "none" {
		t.Fatalf("trigger while blinking = %q, want none", got)
	}
	if !id.step(t0.Add(250*time.Millisecond)) || readLED(t, led, "brightness") != "255" {
		t.Fatalf("first step: brightness %q, want 255 (max_brightness)", readLED(t, led, "brightness"))
	}
	if !id.step(t0.Add(500*time.Millisecond)) || readLED(t, led, "brightness") != "0" {
		t.Fatalf("second step: brightness %q, want 0", readLED(t, led, "brightness"))
	}

	// A second request extends the time instead of starting a second blinker.
	started, err = id.start(t0.Add(10*time.Second), 30*time.Second)
	if err != nil || started {
		t.Fatalf("second start: started=%v err=%v, want extended", started, err)
	}
	if !id.step(t0.Add(35 * time.Second)) {
		t.Fatal("stopped before the extended end")
	}
	if id.step(t0.Add(40 * time.Second)) {
		t.Fatal("still blinking after the extended end")
	}
	if got := readLED(t, led, "trigger"); got != "actpwr" {
		t.Fatalf("restored trigger = %q, want actpwr", got)
	}
	if id.step(t0.Add(41 * time.Second)) {
		t.Fatal("step after the end must report false")
	}

	// After the end a new request starts again. sysfs lists all triggers on
	// read; the plain file only holds what was written.
	fakeLED(t, dir, "ACT", "none rfkill-any [actpwr] mmc0 timer", "255")
	if started, err := id.start(t0.Add(60*time.Second), 30*time.Second); err != nil || !started {
		t.Fatalf("restart: started=%v err=%v", started, err)
	}
	id.stop()
	if got := readLED(t, led, "trigger"); got != "actpwr" {
		t.Fatalf("trigger after stop = %q, want actpwr", got)
	}
}

func TestIdentifierRestoresBrightnessWithoutTrigger(t *testing.T) {
	dir := t.TempDir()
	led := fakeLED(t, dir, "led0", "[none] mmc0", "0") // older kernels: led0
	id := &identifier{ledsDir: dir}
	t0 := time.Now()
	if _, err := id.start(t0, time.Second); err != nil {
		t.Fatal(err)
	}
	id.step(t0.Add(250 * time.Millisecond)) // LED on
	id.step(t0.Add(time.Second))
	if got := readLED(t, led, "brightness"); got != "0" {
		t.Fatalf("restored brightness = %q, want 0", got)
	}
	if got := readLED(t, led, "trigger"); got != "none" {
		t.Fatalf("restored trigger = %q, want none", got)
	}
}

func TestIdentifierRunEndsAndRestores(t *testing.T) {
	dir := t.TempDir()
	led := fakeLED(t, dir, "ACT", "none [mmc0]", "0")
	id := &identifier{ledsDir: dir}
	if _, err := id.start(time.Now(), 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		id.run(5 * time.Millisecond)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("run did not end")
	}
	if got := readLED(t, led, "trigger"); got != "mmc0" {
		t.Fatalf("restored trigger = %q, want mmc0", got)
	}
}

func TestIdentifierWithoutLED(t *testing.T) {
	id := &identifier{ledsDir: t.TempDir()}
	if _, err := id.start(time.Now(), time.Second); !errors.Is(err, ErrNoActivityLED) {
		t.Fatalf("err = %v, want ErrNoActivityLED", err)
	}
}

func TestActiveTrigger(t *testing.T) {
	for in, want := range map[string]string{
		"none [mmc0] timer heartbeat": "mmc0",
		"[none] mmc0":                 "none",
		"none mmc0":                   "none",
		"":                            "none",
	} {
		if got := activeTrigger(in); got != want {
			t.Errorf("activeTrigger(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIdentifySafeModeIsSimulated(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Now(), "safe")
	defer a.Close()
	simulated, err := a.Identify()
	if err != nil || !simulated {
		t.Fatalf("Identify: simulated=%v err=%v, want simulated", simulated, err)
	}
}
