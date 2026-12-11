package system

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MediumReport describes the medium the system runs from (SD card, eMMC, USB
// drive or NVMe SSD) by its model data, so feedback can be related to the
// cards people use. Serial number and CID are never read: they identify one
// single card, and testers pass the report on.
type MediumReport struct {
	// Kind is "sd", "mmc" (eMMC), "usb" or "nvme"; "" if unknown.
	Kind string `json:"kind,omitempty"`
	// ManufacturerID and OEMID are the IDs an SD card or eMMC reports
	// ("0x000003", "0x5344"). Their owners are not published officially,
	// so the report keeps the IDs instead of guessing a brand.
	ManufacturerID string `json:"manufacturerId,omitempty"`
	OEMID          string `json:"oemId,omitempty"`
	// Vendor is the vendor string of a USB drive.
	Vendor string `json:"vendor,omitempty"`
	// Name is the product name of an SD card or eMMC ("SR64G") or the
	// model string of a USB drive or NVMe SSD.
	Name string `json:"name,omitempty"`
	// Date is the month of manufacture of an SD card or eMMC ("03/2023").
	Date      string `json:"date,omitempty"`
	SizeBytes int64  `json:"sizeBytes,omitempty"`
	// Speed classes from the SD status register, SD cards only and only on
	// kernels that export it: speed class 2/4/6/10, UHS speed grade 1/3,
	// video speed class 6–90, application performance class 1/2. 0 = not
	// reported.
	SpeedClass      int `json:"speedClass,omitempty"`
	UHSSpeedGrade   int `json:"uhsSpeedGrade,omitempty"`
	VideoSpeedClass int `json:"videoSpeedClass,omitempty"`
	AppPerfClass    int `json:"appPerfClass,omitempty"`
}

// mediumReport finds the disk of the root file system through mountinfo and
// reads its model data from sysfs. procRoot and sysRoot are "/proc" and
// "/sys"; tests pass directories of their own. nil: no disk found (e.g. a
// root file system on overlay or NFS).
func mediumReport(procRoot, sysRoot string) *MediumReport {
	data, err := os.ReadFile(filepath.Join(procRoot, "self", "mountinfo"))
	if err != nil {
		return nil
	}
	dev := rootDevice(string(data))
	if dev == "" {
		return nil
	}
	blockDir := filepath.Join(sysRoot, "block")
	disk := diskOf(blockDir, dev)
	if disk == "" {
		return nil
	}
	dir := filepath.Join(blockDir, disk)
	device := func(name string) string { return readTrimmed(filepath.Join(dir, "device", name)) }
	r := &MediumReport{}
	// sysfs counts the size in 512-byte sectors, whatever the sector size
	// of the device.
	if sectors, err := strconv.ParseInt(readTrimmed(filepath.Join(dir, "size")), 10, 64); err == nil {
		r.SizeBytes = sectors * 512
	}
	switch typ := device("type"); {
	case typ == "SD" || typ == "MMC":
		r.Kind = strings.ToLower(typ)
		r.ManufacturerID, r.OEMID = device("manfid"), device("oemid")
		r.Name, r.Date = device("name"), device("date")
		if typ == "SD" {
			r.SpeedClass, r.UHSSpeedGrade, r.VideoSpeedClass, r.AppPerfClass = parseSSR(device("ssr"))
		}
	case strings.HasPrefix(disk, "nvme"):
		r.Kind = "nvme"
		r.Name = device("model")
	case strings.HasPrefix(disk, "sd"):
		// On a Raspberry Pi, SCSI disks are USB drives.
		r.Kind = "usb"
		r.Vendor, r.Name = device("vendor"), device("model")
	}
	return r
}

// rootDevice returns the device number ("179:2") of the file system mounted
// at "/" from /proc/self/mountinfo, e.g.
// "22 1 179:2 / / rw,noatime shared:1 - ext4 /dev/mmcblk0p2 rw". The last
// mount at "/" wins, as it hides the earlier ones.
func rootDevice(mountinfo string) string {
	dev := ""
	for _, line := range strings.Split(mountinfo, "\n") {
		if f := strings.Fields(line); len(f) >= 5 && f[4] == "/" {
			dev = f[2]
		}
	}
	return dev
}

// diskOf returns the disk under blockDir (/sys/block, whole disks only) that
// has the device number dev itself or through one of its partitions, which
// sysfs lists as subdirectories ("mmcblk0/mmcblk0p2/dev").
func diskOf(blockDir, dev string) string {
	disks, err := os.ReadDir(blockDir)
	if err != nil {
		return ""
	}
	for _, d := range disks {
		dir := filepath.Join(blockDir, d.Name())
		if readTrimmed(filepath.Join(dir, "dev")) == dev {
			return d.Name()
		}
		parts, _ := os.ReadDir(dir)
		for _, p := range parts {
			if strings.HasPrefix(p.Name(), d.Name()) && readTrimmed(filepath.Join(dir, p.Name(), "dev")) == dev {
				return d.Name()
			}
		}
	}
	return ""
}

// parseSSR reads the speed classes from the SD status register as sysfs
// prints it: 512 bits as 128 hex digits, bit 511 first. Bit positions follow
// the SD Physical Layer Specification. Values outside the defined ones count
// as not reported, so a misread register cannot claim a class.
func parseSSR(s string) (speedClass, uhsSpeedGrade, videoSpeedClass, appPerfClass int) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 64 {
		return 0, 0, 0, 0
	}
	// Byte k holds bits 511-8k down to 504-8k.
	switch b[8] { // SPEED_CLASS, bits 447:440
	case 1:
		speedClass = 2
	case 2:
		speedClass = 4
	case 3:
		speedClass = 6
	case 4:
		speedClass = 10
	}
	if g := int(b[14] >> 4); g == 1 || g == 3 { // UHS_SPEED_GRADE, bits 399:396
		uhsSpeedGrade = g
	}
	switch v := int(b[15]); v { // VIDEO_SPEED_CLASS, bits 391:384
	case 6, 10, 30, 60, 90:
		videoSpeedClass = v
	}
	if a := int(b[21] & 0x0f); a == 1 || a == 2 { // APP_PERF_CLASS, bits 339:336
		appPerfClass = a
	}
	return speedClass, uhsSpeedGrade, videoSpeedClass, appPerfClass
}
