//go:build !linux && !darwin && !windows

package birdnet

import "errors"

// statDisk is unsupported here; the janitor then applies only the count and
// age caps.
func statDisk(string) (free, total uint64, err error) {
	return 0, 0, errors.New("disk usage not supported on this platform")
}
