package system

import (
	"os"
	"strings"
)

// Device identity for the defaults of a new device (config.SeedNewDevice,
// F-71/F-73): the OS hostname, which the Raspberry Pi Imager may have set,
// and the board serial, which tells devices apart. Safe mode simulates the
// serial and reports no hostname, since the development machine's name is no
// device name.

// serialNumberPath holds the board serial on every Raspberry Pi (16 hex
// digits, NUL-terminated); unlike the MAC address, NetworkManager does not
// randomize it.
const serialNumberPath = "/sys/firmware/devicetree/base/serial-number"

// simulatedSerial stands in for the board serial in safe mode.
const simulatedSerial = "0000000000000000"

// DeviceIdentity returns the OS hostname and the board serial ("" if
// unknown).
func (a *Adapter) DeviceIdentity() (hostname, serial string) {
	if a.mode != "real" {
		return "", simulatedSerial
	}
	name, err := os.Hostname()
	if err != nil {
		name = ""
	}
	return name, readSerial(serialNumberPath)
}

// readSerial returns the serial stored in the device tree file at path, or ""
// if it cannot be read.
func readSerial(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.Trim(string(data), "\x00 \t\r\n")
}
