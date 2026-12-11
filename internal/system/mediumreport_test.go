package system

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree creates files below root; keys are slash-separated paths.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// ssrHex builds an SD status register with the given bytes set.
func ssrHex(bytes map[int]byte) string {
	b := make([]byte, 64)
	for i, v := range bytes {
		b[i] = v
	}
	return hex.EncodeToString(b)
}

const testMountinfo = "22 1 179:2 / / rw,noatime shared:1 - ext4 /dev/mmcblk0p2 rw\n" +
	"23 22 0:21 / /proc rw,nosuid shared:12 - proc proc rw\n" +
	"30 22 179:1 / /boot/firmware rw,relatime shared:13 - vfat /dev/mmcblk0p1 rw\n"

func TestRootDevice(t *testing.T) {
	if got := rootDevice(testMountinfo); got != "179:2" {
		t.Fatalf("got %q", got)
	}
	// A later mount at "/" hides the earlier one.
	if got := rootDevice(testMountinfo + "40 1 0:35 / / rw - overlay overlay rw\n"); got != "0:35" {
		t.Fatalf("overmount: %q", got)
	}
	if got := rootDevice(""); got != "" {
		t.Fatalf("empty: %q", got)
	}
}

func TestParseSSR(t *testing.T) {
	// Neighbouring bits are set on purpose: only the fields may count.
	ssr := ssrHex(map[int]byte{8: 0x04, 14: 0x39, 15: 30, 21: 0x52})
	c, u, v, a := parseSSR(ssr)
	if c != 10 || u != 3 || v != 30 || a != 2 {
		t.Fatalf("got C%d U%d V%d A%d", c, u, v, a)
	}
	// Values the specification does not define count as not reported.
	c, u, v, a = parseSSR(ssrHex(map[int]byte{8: 0x07, 14: 0x20, 15: 7, 21: 0x05}))
	if c != 0 || u != 0 || v != 0 || a != 0 {
		t.Fatalf("undefined values: C%d U%d V%d A%d", c, u, v, a)
	}
	for _, bad := range []string{"", "zz", ssr[:126]} {
		if c, u, v, a := parseSSR(bad); c+u+v+a != 0 {
			t.Fatalf("%q: C%d U%d V%d A%d", bad, c, u, v, a)
		}
	}
}

// The report names the card model, never the serial number or CID, which
// identify one single card.
func TestMediumReportSDCard(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"proc/self/mountinfo":             testMountinfo,
		"sys/block/loop0/dev":             "7:0\n",
		"sys/block/mmcblk0/dev":           "179:0\n",
		"sys/block/mmcblk0/size":          "124735488\n",
		"sys/block/mmcblk0/mmcblk0p1/dev": "179:1\n",
		"sys/block/mmcblk0/mmcblk0p2/dev": "179:2\n",
		"sys/block/mmcblk0/device/type":   "SD\n",
		"sys/block/mmcblk0/device/manfid": "0x000003\n",
		"sys/block/mmcblk0/device/oemid":  "0x5344\n",
		"sys/block/mmcblk0/device/name":   "SR64G\n",
		"sys/block/mmcblk0/device/date":   "03/2023\n",
		"sys/block/mmcblk0/device/serial": "0x9a3f12c4\n",
		"sys/block/mmcblk0/device/cid":    "0353445352363447809a3f12c4017300\n",
		"sys/block/mmcblk0/device/ssr":    ssrHex(map[int]byte{8: 0x04, 14: 0x10, 15: 10, 21: 0x01}) + "\n",
		"sys/block/mmcblk0/device/fwrev":  "0x0\n",
		"sys/block/mmcblk0/device/hwrev":  "0x8\n",
		"sys/block/mmcblk0/device/scr":    "0235800000000000\n",
	})
	r := mediumReport(filepath.Join(root, "proc"), filepath.Join(root, "sys"))
	want := MediumReport{Kind: "sd", ManufacturerID: "0x000003", OEMID: "0x5344", Name: "SR64G", Date: "03/2023",
		SizeBytes: 124735488 * 512, SpeedClass: 10, UHSSpeedGrade: 1, VideoSpeedClass: 10, AppPerfClass: 1}
	if r == nil || *r != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	data, _ := json.Marshal(r)
	for _, s := range []string{"9a3f12c4", "serial", "cid"} {
		if strings.Contains(strings.ToLower(string(data)), s) {
			t.Fatalf("report has %s: %s", s, data)
		}
	}
}

func TestMediumReportUSBDrive(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"proc/self/mountinfo":         "25 1 8:2 / / rw,noatime - ext4 /dev/sda2 rw\n",
		"sys/block/sda/dev":           "8:0\n",
		"sys/block/sda/size":          "250069680\n",
		"sys/block/sda/sda2/dev":      "8:2\n",
		"sys/block/sda/device/vendor": "Samsung \n",
		"sys/block/sda/device/model":  "Flash Drive FIT \n",
	})
	r := mediumReport(filepath.Join(root, "proc"), filepath.Join(root, "sys"))
	want := MediumReport{Kind: "usb", Vendor: "Samsung", Name: "Flash Drive FIT", SizeBytes: 250069680 * 512}
	if r == nil || *r != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
}

// A root file system without a disk (overlay, NFS) or an unreadable
// mountinfo gives no medium instead of a wrong one.
func TestMediumReportWithoutDisk(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"proc/self/mountinfo":   "40 1 0:35 / / rw - overlay overlay rw\n",
		"sys/block/mmcblk0/dev": "179:0\n",
	})
	if r := mediumReport(filepath.Join(root, "proc"), filepath.Join(root, "sys")); r != nil {
		t.Fatalf("overlay: %+v", r)
	}
	if r := mediumReport(filepath.Join(root, "missing"), filepath.Join(root, "sys")); r != nil {
		t.Fatalf("no mountinfo: %+v", r)
	}
}
