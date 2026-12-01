package birdnet

import (
	"os"
	"path/filepath"
)

// Free-space reserve on the SD card. The janitor evicts clips once less than
// the reserve is free: SQLite, the journal and system updates fail on a full
// card, and a failed SQLite write loses detections.
const (
	// diskReserveFloor applies whatever percentage is configured.
	diskReserveFloor = 1 << 30
	// diskHeadroom is freed beyond the reserve once it is undershot, so the
	// janitor does not have to run again for every new clip.
	diskHeadroom = 64 << 20
)

// reserveBytes is the free space to keep on a file system of total bytes:
// percent of it, at least diskReserveFloor, at most half the card.
func reserveBytes(total uint64, percent int) uint64 {
	if percent < 0 {
		percent = 0
	}
	r := total / 100 * uint64(percent)
	if r < diskReserveFloor {
		r = diskReserveFloor
	}
	if r > total/2 {
		r = total / 2
	}
	return r
}

// existingDir returns path or its nearest existing parent, so the file system
// can be queried before the clip directory has been created.
func existingDir(path string) string {
	for {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return path
		}
		path = parent
	}
}
