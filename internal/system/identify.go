package system

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Identify the device (F-74).
//
// Several boxes stand on one table during setup; the green activity LED
// blinks fast for a while, so the operator sees which one the open page talks
// to. Real mode drives the LED through sysfs: trigger "none", brightness
// toggled by a goroutine, afterwards the original trigger (mmc0, or actpwr on
// the Zero 2 W) and brightness come back. A second request while it blinks
// extends the time instead of starting a second blinker. Safe mode only logs.

// IdentifyDuration is how long the LED blinks per request.
const IdentifyDuration = 30 * time.Second

const (
	ledsDir               = "/sys/class/leds"
	identifyBlinkInterval = 250 * time.Millisecond
)

// activityLEDNames: "ACT" since the Raspberry Pi OS Bookworm kernels, "led0"
// before.
var activityLEDNames = []string{"ACT", "led0"}

// ErrNoActivityLED is returned when the board has no activity LED in sysfs.
var ErrNoActivityLED = errors.New("no activity LED found")

// Identify lets the activity LED blink for IdentifyDuration and reports
// whether that was only simulated (safe mode).
func (a *Adapter) Identify() (simulated bool, err error) {
	if a.mode != "real" {
		a.logger.Printf("safe mode: identify (LED blinking) simulated")
		return true, nil
	}
	started, err := a.identifier.start(time.Now(), IdentifyDuration)
	if err != nil {
		return false, err
	}
	if started {
		a.logger.Printf("identify: activity LED blinks for %s", IdentifyDuration)
		go a.identifier.run(identifyBlinkInterval)
	}
	return false, nil
}

// identifier owns the activity LED while it blinks.
type identifier struct {
	mu      sync.Mutex
	ledsDir string // "" means ledsDir
	until   time.Time
	led     *activityLED // non-nil while blinking
	on      bool
}

// start sets the end of the blinking to now+d and reports whether a new
// blinker must run (false: one is running and was only extended).
func (i *identifier) start(now time.Time, d time.Duration) (bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.until = now.Add(d)
	if i.led != nil {
		return false, nil
	}
	dir := i.ledsDir
	if dir == "" {
		dir = ledsDir
	}
	led, err := findActivityLED(dir)
	if err != nil {
		return false, err
	}
	if err := led.write("trigger", "none"); err != nil {
		return false, err
	}
	i.led = led
	i.on = false
	return true, nil
}

// run toggles the LED every interval until step reports the end.
func (i *identifier) run(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for now := range ticker.C {
		if !i.step(now) {
			return
		}
	}
}

// step toggles the LED, or restores it and returns false once the time is
// up. Restoring under the lock lets a new request start from the original
// trigger.
func (i *identifier) step(now time.Time) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.led == nil {
		return false
	}
	if !now.Before(i.until) {
		i.restoreLocked()
		return false
	}
	i.on = !i.on
	value := "0"
	if i.on {
		value = i.led.maxBrightness
	}
	_ = i.led.write("brightness", value)
	return true
}

// stop ends the blinking right away (adapter close).
func (i *identifier) stop() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.led != nil {
		i.restoreLocked()
	}
}

func (i *identifier) restoreLocked() {
	_ = i.led.write("trigger", i.led.trigger)
	if i.led.trigger == "none" {
		_ = i.led.write("brightness", i.led.brightness)
	}
	i.led = nil
}

// activityLED is one LED under /sys/class/leds with the state to restore.
type activityLED struct {
	dir           string
	trigger       string
	brightness    string
	maxBrightness string
}

func findActivityLED(dir string) (*activityLED, error) {
	for _, name := range activityLEDNames {
		led := &activityLED{dir: filepath.Join(dir, name)}
		triggers, err := led.read("trigger")
		if err != nil {
			continue
		}
		led.trigger = activeTrigger(triggers)
		led.brightness, _ = led.read("brightness")
		if led.brightness == "" {
			led.brightness = "0"
		}
		led.maxBrightness, _ = led.read("max_brightness")
		if led.maxBrightness == "" || led.maxBrightness == "0" {
			led.maxBrightness = "1"
		}
		return led, nil
	}
	return nil, ErrNoActivityLED
}

// activeTrigger returns the bracketed entry of a sysfs trigger list
// ("none [mmc0] timer" → "mmc0"), or "none" if there is none.
func activeTrigger(list string) string {
	for _, field := range strings.Fields(list) {
		if strings.HasPrefix(field, "[") && strings.HasSuffix(field, "]") {
			return strings.Trim(field, "[]")
		}
	}
	return "none"
}

func (l *activityLED) read(name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(l.dir, name))
	return strings.TrimSpace(string(data)), err
}

func (l *activityLED) write(name, value string) error {
	return os.WriteFile(filepath.Join(l.dir, name), []byte(value), 0o644)
}
