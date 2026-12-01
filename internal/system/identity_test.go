package system

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadSerialTrimsDeviceTreeNUL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "serial-number")
	if err := os.WriteFile(path, []byte("10000000a1b2c3d4\x00"), 0o444); err != nil {
		t.Fatal(err)
	}
	if got := readSerial(path); got != "10000000a1b2c3d4" {
		t.Fatalf("readSerial = %q", got)
	}
	if got := readSerial(filepath.Join(t.TempDir(), "missing")); got != "" {
		t.Fatalf("missing file: readSerial = %q, want empty", got)
	}
}

func TestDeviceIdentitySafeModeSimulatesSerial(t *testing.T) {
	a := NewAdapterWithMode(log.New(io.Discard, "", 0), time.Now(), "safe")
	defer a.Close()
	hostname, serial := a.DeviceIdentity()
	if hostname != "" {
		t.Fatalf("safe mode must not report the machine's hostname, got %q", hostname)
	}
	if serial != simulatedSerial {
		t.Fatalf("serial = %q, want %q", serial, simulatedSerial)
	}
}
