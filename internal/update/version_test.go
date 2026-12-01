package update

import "testing"

func TestNewerOrdersReleases(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v1.0.0", "v0.9.9", true},
		{"v0.10.0", "v0.9.0", true}, // numeric, not lexical
		{"v0.1.1", "v0.1.0", true},
		// A release outranks its pre-releases (rc devices move to stable).
		{"v0.1.0", "v0.1.0-rc3", true},
		{"v0.1.0-rc3", "v0.1.0", false},
		{"v0.1.0-rc.10", "v0.1.0-rc.9", true},
		// Development builds: any release is offered.
		{"v0.1.0", "dev", true},
		{"v0.1.0", "562bbaa-dirty", true},
		{"v0.1.0", "v0.1.0-3-g562bbaa", true},
		{"v0.1.0", "v0.1.0-dirty", true},
		// Unparseable candidates never count as newer.
		{"latest", "v0.1.0", false},
		{"0.2.0", "v0.1.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.candidate, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.candidate, c.current, got, c.want)
		}
	}
}

func TestIsRelease(t *testing.T) {
	for v, want := range map[string]bool{
		"v0.1.0":                true,
		"v0.1.0-rc1":            true,
		"dev":                   false,
		"562bbaa":               false,
		"562bbaa-dirty":         false,
		"v0.1.0-3-g562bbaa":     false,
		"v0.1.0-rc3-5-g562bbaa": false,
		"v0.1.0-dirty":          false,
		"v01.0.0":               false,
	} {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestAssetNameMatchesReleaseFiles(t *testing.T) {
	// Names from deploy/release/package.sh.
	if got := AssetName("linux", "arm64"); got != "smartfinch-linux-arm64" {
		t.Fatalf("arm64: %s", got)
	}
	if got := AssetName("linux", "arm"); got != "smartfinch-linux-armv7" {
		t.Fatalf("arm: %s", got)
	}
}
