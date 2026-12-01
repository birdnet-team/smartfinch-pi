package system

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Reset file for a forgotten settings password (F-72).
//
// Whoever can take out the SD card puts an empty file "smartfinch-reset" on
// its boot partition (readable on any PC). At the next start,
// smartfinch-reset.service runs "smartfinch reset-protection" as root before
// the app: it removes the file and then switches the protection off. The app
// service itself may not write /boot (ProtectSystem=strict). Access to the
// card gives full access anyway (privacy.md P-6), so the file adds no risk.

// BootDirs are the boot partition's mount points: /boot/firmware since
// Raspberry Pi OS Bookworm, /boot before.
var BootDirs = []string{"/boot/firmware", "/boot"}

// resetFileNames: Windows hides known extensions, so a file created there as
// "smartfinch-reset" is often really "smartfinch-reset.txt".
var resetFileNames = []string{"smartfinch-reset", "smartfinch-reset.txt"}

// ConsumeResetFiles removes every reset file in dirs and returns the paths it
// found. The caller switches the protection off only when err is nil: a file
// that cannot be removed would reset a new password at every start.
func ConsumeResetFiles(dirs []string) ([]string, error) {
	var found []string
	var errs []error
	for _, dir := range dirs {
		for _, name := range resetFileNames {
			path := filepath.Join(dir, name)
			info, err := os.Lstat(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if !info.Mode().IsRegular() {
				continue
			}
			found = append(found, path)
			if err := os.Remove(path); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return found, errors.Join(errs...)
}
