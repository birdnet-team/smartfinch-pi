package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreDefaultsAndPersistence(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config.json"))

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	if cfg.Device.Hostname != "smartfinch-pi" {
		t.Fatalf("unexpected default hostname: %q", cfg.Device.Hostname)
	}

	_, err = store.Save(func(cfg *Config) error {
		cfg.Device.Hostname = "garden-finch"
		cfg.SetupCompleted = true
		return nil
	})
	if err != nil {
		t.Fatalf("save config: %v", err)
	}

	cfg, err = store.Load()
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if !cfg.SetupCompleted || cfg.Device.Hostname != "garden-finch" {
		t.Fatalf("config did not persist: %+v", cfg)
	}
}

func TestStorePreservesZeroPauseSeconds(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config.json"))

	_, err := store.Save(func(cfg *Config) error {
		cfg.Runtime.AnalysisEnabled = true
		cfg.Runtime.RecordSeconds = 5
		cfg.Runtime.PauseSeconds = 0
		cfg.Runtime.ConfidenceThreshold = 0.5
		return nil
	})
	if err != nil {
		t.Fatalf("save config: %v", err)
	}

	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if cfg.Runtime.PauseSeconds != 0 {
		t.Fatalf("expected PauseSeconds to stay 0, got %d", cfg.Runtime.PauseSeconds)
	}
}

func TestPasswordHashVerification(t *testing.T) {
	hash, err := HashSecret("12345678")
	if err != nil {
		t.Fatalf("hash secret: %v", err)
	}
	if hash == "12345678" {
		t.Fatal("secret was stored in plain text")
	}
	if !VerifySecret("12345678", hash) {
		t.Fatal("expected password verification to pass")
	}
	if VerifySecret("wrong-password", hash) {
		t.Fatal("expected wrong password verification to fail")
	}
}

// Hashes written by earlier builds must keep verifying. The expected value is
// standard PBKDF2-HMAC-SHA256 (salt 0x00..0x0f, 60000 iterations, 32 bytes).
func TestVerifySecretAcceptsStoredHash(t *testing.T) {
	const stored = "sf1$60000$AAECAwQFBgcICQoLDA0ODw$bCJW/SBdeT8sNMs5YPlyw/SHvUkRMxLDLUDWsVgnfHc"
	if !VerifySecret("12345678", stored) {
		t.Fatal("expected stored hash to verify")
	}
	if VerifySecret("12345679", stored) {
		t.Fatal("expected wrong password to fail")
	}
}

// A tampered config must not make every login spend minutes hashing.
func TestVerifySecretRejectsExcessiveIterations(t *testing.T) {
	const stored = "sf1$999999999$AAECAwQFBgcICQoLDA0ODw$bCJW/SBdeT8sNMs5YPlyw/SHvUkRMxLDLUDWsVgnfHc"
	if VerifySecret("12345678", stored) {
		t.Fatal("expected excessive iteration count to be rejected")
	}
}

func TestLoadRecoversFromEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatalf("empty config file must load defaults, got error: %v", err)
	}
	if cfg.Device.Hostname == "" {
		t.Fatal("expected default config")
	}
}

func TestLoadRecoversFromCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewStore(path).Load()
	if err != nil {
		t.Fatalf("corrupt config file must load defaults, got error: %v", err)
	}
	if cfg.Device.Hostname == "" {
		t.Fatal("expected default config")
	}
	if _, err := os.Stat(path + ".corrupt"); err != nil {
		t.Fatalf("corrupt file should be preserved as .corrupt: %v", err)
	}
}

func timeNowUTC() time.Time { return time.Now().UTC() }

func TestOverlapClampedInDefaults(t *testing.T) {
	now := timeNowUTC()
	c := Config{Runtime: RuntimeConfig{OverlapSeconds: 9.9}}
	c.ApplyDefaults(now)
	if c.Runtime.OverlapSeconds != 2.5 {
		t.Fatalf("overlap should clamp to 2.5, got %v", c.Runtime.OverlapSeconds)
	}
	c2 := Config{Runtime: RuntimeConfig{OverlapSeconds: -1}}
	c2.ApplyDefaults(now)
	if c2.Runtime.OverlapSeconds != 0 {
		t.Fatalf("negative overlap should clamp to 0, got %v", c2.Runtime.OverlapSeconds)
	}
}

// Regression: three different default sets existed (DefaultConfig 30/0/0.2,
// ApplyDefaults 15/15/0.75, BirdNET worker 3/4/0.8). A fresh config and a
// config with missing runtime values must both land on the one set.
func TestRuntimeDefaultsAreUnified(t *testing.T) {
	now := timeNowUTC()
	fresh := DefaultConfig(now).Runtime
	// A config without runtime values goes through the migrations first,
	// as in Store.Load (0 days/clips are explicit "no cap" choices since v6).
	var filled Config
	filled.Migrate()
	filled.ApplyDefaults(now)

	for name, r := range map[string]RuntimeConfig{"DefaultConfig": fresh, "ApplyDefaults": filled.Runtime} {
		if r.RecordSeconds != DefaultRecordSeconds || r.ConfidenceThreshold != DefaultConfidenceThreshold ||
			r.AudioRetentionDays != DefaultAudioRetentionDays || r.AudioMaxClips != DefaultAudioMaxClips ||
			r.AudioMinFreePercent != DefaultAudioMinFreePercent ||
			r.AudioCleanupStrategy != DefaultAudioCleanupStrategy || r.OverlapSeconds != DefaultOverlapSeconds {
			t.Fatalf("%s runtime deviates from the unified defaults: %+v", name, r)
		}
	}
	// A zero pause is a valid explicit choice (continuous analysis), so only
	// the fresh config can be checked for the default pause.
	if fresh.PauseSeconds != DefaultPauseSeconds {
		t.Fatalf("DefaultConfig pause = %d, want %d", fresh.PauseSeconds, DefaultPauseSeconds)
	}
	if fresh.AnalysisEnabled {
		t.Fatal("analysis must stay off until the setup wizard enables it")
	}
	if DefaultPauseSeconds <= 0 {
		t.Fatal("default pause must be > 0 (architecture.md §8)")
	}
}

// Device names are often typed in German: umlauts and ß are spelled
// out instead of dropped ("Süd" used to become "sd"). The same cases are
// mirrored by the UI previews (settings-network.js, wizard normalizeLocalName).
func TestNormalizeHostnameTransliteratesUmlauts(t *testing.T) {
	cases := map[string]string{
		"Vogelstation Süd":            "vogelstation-sued",
		"Straße 12":                   "strasse-12",
		"  Ä--b__c  ":                 "ae-b-c",
		"Café!":                       "caf",
		strings.Repeat("x", 70) + "ü": strings.Repeat("x", 63),
		strings.Repeat("x", 62) + "ü": strings.Repeat("x", 62) + "u",
	}
	for in, want := range cases {
		if got := NormalizeHostname(in); got != want {
			t.Errorf("NormalizeHostname(%q) = %q, want %q", in, got, want)
		}
		if err := ValidateHostname(NormalizeHostname(in)); err != nil {
			t.Errorf("normalized %q is not a valid hostname: %v", in, err)
		}
	}
}

// Coordinates (F-32) persist rounded to ~1 km; half a pair, out-of-range
// values and 0/0 are dropped instead of feeding the range model garbage.
func TestCoordinatesAreRoundedAndValidated(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config.json"))
	cfg, err := store.Save(func(c *Config) error {
		c.Runtime.SetCoordinates(52.516275, 13.377704)
		c.Runtime.RangeFilterThreshold = 5 // clamped
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	lat, lon, ok := cfg.Runtime.Coordinates()
	if !ok || lat != 52.52 || lon != 13.38 {
		t.Fatalf("coordinates = %v/%v (ok %v), want 52.52/13.38", lat, lon, ok)
	}
	if cfg.Runtime.RangeFilterThreshold != MaxRangeFilterThreshold {
		t.Fatalf("threshold = %v, want clamped to %v", cfg.Runtime.RangeFilterThreshold, MaxRangeFilterThreshold)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if lat, lon, ok := reloaded.Runtime.Coordinates(); !ok || lat != 52.52 || lon != 13.38 {
		t.Fatalf("reloaded coordinates = %v/%v (ok %v)", lat, lon, ok)
	}

	for name, mutate := range map[string]func(*RuntimeConfig){
		"half pair":    func(r *RuntimeConfig) { lat := 52.5; r.Latitude, r.Longitude = &lat, nil },
		"out of range": func(r *RuntimeConfig) { r.SetCoordinates(95, 13) },
		"null island":  func(r *RuntimeConfig) { r.SetCoordinates(0.001, -0.002) },
	} {
		cfg, err := store.Save(func(c *Config) error { mutate(&c.Runtime); return nil })
		if err != nil {
			t.Fatal(err)
		}
		if _, _, ok := cfg.Runtime.Coordinates(); ok {
			t.Fatalf("%s: invalid coordinates were kept: %+v", name, cfg.Runtime)
		}
	}
}
