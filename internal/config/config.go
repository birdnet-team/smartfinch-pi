package config

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// CurrentVersion is the persisted config schema version. Bump it together
	// with a new entry in the migrations list (migrations.go) whenever the
	// schema changes in a way that needs a transform (rename, split, new
	// required field). Purely additive fields with defaults do not require a
	// bump, but bumping keeps the history explicit.
	CurrentVersion = 13
	hashIterations = 60000
	// Bounds for the iteration count read back from a stored hash. The upper
	// bound keeps a tampered config from stalling every login.
	minHashIterations = 10000
	maxHashIterations = 1000000
)

// Runtime defaults: the ONE set used for new devices (DefaultConfig), for
// missing values in older configs (ApplyDefaults) and for the BirdNET worker
// fallback (birdnet.DefaultRuntimeConfig). Chosen per architecture.md §8 for
// the Pi Zero 2 W: a pause > 0 and confidence ~0.7 keep CPU/RAM in budget
// (pause 0 with low confidence drove the device into swap thrashing);
// 15 s / 5 s still listens 75 % of the time.
const (
	DefaultRecordSeconds       = 15
	DefaultPauseSeconds        = 5
	DefaultConfidenceThreshold = 0.7
	DefaultOverlapSeconds      = 0.0
	// DefaultAudioRetentionDays: no age cap. The free-space reserve on the
	// SD card bounds the recordings; a fixed 14 days deleted recordings on
	// large cards that had room for months.
	DefaultAudioRetentionDays = 0
	// DefaultAudioMaxClips: no fixed clip count. The free-space reserve on
	// the SD card bounds the recordings instead; a fixed 500 (~144 MB)
	// evicted rare species within hours on a busy night.
	DefaultAudioMaxClips        = 0
	DefaultAudioMinFreePercent  = 10
	DefaultAudioCleanupStrategy = "oldest"
	// DefaultRepeatCooldownSeconds: off, every analysis window is stored.
	// A long call or a continuous sound then produces one detection per 3-s
	// window (~900 per hour); the operator can set e.g. 60 s under Advanced →
	// Analysis to keep at most one per species and minute.
	DefaultRepeatCooldownSeconds = 0
	// DefaultRangeFilterThreshold is BirdNET-Analyzer's default for the
	// range model ("species occurrence frequency threshold"): species below
	// 3 % occurrence probability at the place and week are not expected.
	DefaultRangeFilterThreshold = 0.03
	// Range filter threshold bounds (occurrence probability).
	MinRangeFilterThreshold = 0.01
	MaxRangeFilterThreshold = 0.99
)

// Hotspot SSIDs. The SSID is written into the NetworkManager profile only when
// the hotspot is applied (with its password, which the config does not keep).
const (
	DefaultHotspotSSID = "Smartfinch-Pi-Hotspot"
	// LegacyHotspotSSID is the default up to schema v9 (product name
	// "SmartFinch Pi").
	LegacyHotspotSSID = "SmartFinch-Pi-Hotspot"
)

// DefaultHostname is the device name before the wizard sets one. The SD image
// ships with it as OS hostname (deploy/image/build-image.sh), so a new device
// answers as http://smartfinch-pi.local:8080 from its first boot on.
const DefaultHostname = "smartfinch-pi"

var hostnamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type Config struct {
	Version        int           `json:"version"`
	SetupCompleted bool          `json:"setup_completed"`
	Device         DeviceConfig  `json:"device"`
	Network        NetworkConfig `json:"network"`
	Runtime        RuntimeConfig `json:"runtime"`
	// Preset is the active project configuration (F-45): visibility and
	// feature flags for the station's UI. Introduced with schema version 3.
	Preset    PresetConfig `json:"preset"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

type DeviceConfig struct {
	Hostname string `json:"hostname"`
	// WebName is a second .local name of the device (F-55), announced next
	// to the hostname and used in links and QR codes; "" = the hostname.
	// Same rules as the hostname (NormalizeHostname, ValidateHostname).
	WebName                 string `json:"web_name,omitempty"`
	WebPasswordHash         string `json:"web_password_hash,omitempty"`
	AccessPointPasswordHash string `json:"access_point_password_hash,omitempty"`
	SettingsPasswordEnabled bool   `json:"settings_password_enabled"`
	// ProtectionLevel decides what visitors may use without signing in
	// while the settings password is on (F-72): view_only, standard
	// (default), research, custom. CustomOpenAreas lists the open areas of
	// "custom"; the other levels ignore it.
	ProtectionLevel string   `json:"protection_level,omitempty"`
	CustomOpenAreas []string `json:"custom_open_areas,omitempty"`
	// UILanguage is the device-wide UI language ("de" or "en", F-30).
	// Introduced with schema version 2.
	UILanguage string `json:"ui_language"`
	// SpeciesLanguage is the language of species names ("de", "en"; "" =
	// same as UI language, F-31). Names come from the BirdNET label files
	// by scientific name, so switching also renames stored detections.
	SpeciesLanguage string `json:"species_language"`
	// FormatRegion selects units and formats ("de", "us"; "" = derived from
	// the UI language, F-49). Temperatures stay stored in °C.
	FormatRegion string `json:"format_region"`
}

type NetworkConfig struct {
	SSID               string        `json:"ssid"`
	Hidden             bool          `json:"hidden"`
	Priority           int           `json:"priority"`
	PasswordConfigured bool          `json:"password_configured"`
	LastTestStatus     string        `json:"last_test_status"`
	LastTestMessage    string        `json:"last_test_message"`
	LastTestAt         time.Time     `json:"last_test_at,omitempty"`
	LastIPAddress      string        `json:"last_ip_address,omitempty"`
	Hotspot            HotspotConfig `json:"hotspot"`
	Profiles           []WiFiProfile `json:"profiles"`
}

type HotspotConfig struct {
	Priority           int       `json:"priority"`
	SSID               string    `json:"ssid"`
	PasswordConfigured bool      `json:"password_configured"`
	LastApplyStatus    string    `json:"last_apply_status"`
	LastApplyMessage   string    `json:"last_apply_message"`
	LastApplyAt        time.Time `json:"last_apply_at,omitempty"`
}

type WiFiProfile struct {
	Name               string    `json:"name,omitempty"`
	File               string    `json:"file,omitempty"`
	SSID               string    `json:"ssid"`
	Hidden             bool      `json:"hidden"`
	Priority           int       `json:"priority"`
	PasswordConfigured bool      `json:"password_configured"`
	LastTestStatus     string    `json:"last_test_status"`
	LastTestMessage    string    `json:"last_test_message"`
	LastTestAt         time.Time `json:"last_test_at,omitempty"`
	LastIPAddress      string    `json:"last_ip_address,omitempty"`
}

type RuntimeConfig struct {
	AnalysisEnabled     bool    `json:"analysis_enabled"`
	RecordSeconds       int     `json:"record_seconds"`
	PauseSeconds        int     `json:"pause_seconds"`
	ConfidenceThreshold float64 `json:"confidence_threshold"`
	// Storage / retention settings for detection audio clips. When a cap is
	// reached new recordings are always kept and old clips are evicted; the
	// strategy decides which clips go first ("oldest" or "lowest_confidence").
	// Days and count are optional (0 = no cap); the free-space reserve
	// (percent of the SD card, at least 1 GB) always applies.
	RetainAudio          bool   `json:"retain_audio"`
	AudioRetentionDays   int    `json:"audio_retention_days"`
	AudioMaxClips        int    `json:"audio_max_clips"`
	AudioMinFreePercent  int    `json:"audio_min_free_percent"`
	AudioCleanupStrategy string `json:"audio_cleanup_strategy"`
	// OverlapSeconds is the BirdNET analysis-window overlap (0.0-2.5). The
	// window is a fixed 3.0s; the step between windows is 3.0 - overlap.
	OverlapSeconds float64 `json:"overlap_seconds"`
	// Location is a free-text site label shown with detections. The
	// microphone source id is reported separately.
	Location string `json:"location"`
	// Latitude/Longitude place the station (F-32), rounded to two decimals
	// (~1 km): enough for the BirdNET range model and sun times, and no
	// exact address on the device. Both nil = not set.
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	// RangeFilterEnabled drops birds the BirdNET range model does not
	// expect at the coordinates in the current week. Without coordinates
	// it has no effect.
	RangeFilterEnabled bool `json:"range_filter_enabled"`
	// RangeFilterThreshold is the minimum occurrence probability (0.01–0.99)
	// for a species to count as expected; lower values allow rarer species.
	RangeFilterThreshold float64 `json:"range_filter_threshold"`
	// RangeFilterHideStored also hides detections stored before (judged by
	// the week they were heard) — hidden, not deleted. Off by default: the
	// filter normally only affects new detections.
	RangeFilterHideStored bool `json:"range_filter_hide_stored"`
	// Non-bird animal groups BirdNET can also detect. Off by default: the
	// station is about birds, and most of these classes are North American
	// species (false positives in Europe). Human sounds and technical noises
	// are never stored, independent of these switches.
	IncludeMammals    bool `json:"include_mammals"`
	IncludeInsects    bool `json:"include_insects"`
	IncludeAmphibians bool `json:"include_amphibians"`
	// RepeatCooldownSeconds keeps at most one detection per species within
	// this many seconds (the most confident window of a capture wins);
	// 0 stores every analysis window.
	RepeatCooldownSeconds int `json:"repeat_cooldown_seconds"`
	// WeatherEnabled switches the weather feature (F-47/F-48) as a whole:
	// entering the day's weather, the weather filter of the overviews and
	// showing stored weather. Off hides it everywhere; entries stay stored.
	WeatherEnabled bool `json:"weather_enabled"`
	// SpeciesLists (F-26) narrows which species are stored: blocked species
	// never, in mode "allowlist" only listed ones. Edited only via
	// /api/species-lists, never via /api/settings/runtime.
	SpeciesLists SpeciesLists `json:"species_lists"`
}

func DefaultConfig(now time.Time) Config {
	return Config{
		Version: CurrentVersion,
		Device: DeviceConfig{
			Hostname:   DefaultHostname,
			UILanguage: DefaultUILanguage,
		},
		Network: NetworkConfig{
			Priority: 5,
			Hotspot: HotspotConfig{
				Priority: 0,
				SSID:     DefaultHotspotSSID,
			},
		},
		Runtime: RuntimeConfig{
			// Off until the setup wizard's last step switches it on.
			AnalysisEnabled:       false,
			RecordSeconds:         DefaultRecordSeconds,
			PauseSeconds:          DefaultPauseSeconds,
			ConfidenceThreshold:   DefaultConfidenceThreshold,
			RetainAudio:           true,
			AudioRetentionDays:    DefaultAudioRetentionDays,
			AudioMaxClips:         DefaultAudioMaxClips,
			AudioMinFreePercent:   DefaultAudioMinFreePercent,
			AudioCleanupStrategy:  DefaultAudioCleanupStrategy,
			OverlapSeconds:        DefaultOverlapSeconds,
			RepeatCooldownSeconds: DefaultRepeatCooldownSeconds,
			RangeFilterEnabled:    true,
			RangeFilterThreshold:  DefaultRangeFilterThreshold,
			WeatherEnabled:        true,
			SpeciesLists:          SpeciesLists{Mode: SpeciesModeAll, Allow: []SpeciesListEntry{}, Block: []SpeciesListEntry{}},
		},
		Preset:    DefaultPreset(),
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func (c *Config) ApplyDefaults(now time.Time) {
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = now
	}
	if strings.TrimSpace(c.Device.Hostname) == "" {
		c.Device.Hostname = DefaultHostname
	}
	if ValidateHostname(c.Device.WebName) != nil {
		c.Device.WebName = ""
	}
	c.Device.UILanguage = NormalizeUILanguage(c.Device.UILanguage)
	c.Device.SpeciesLanguage = NormalizeSpeciesLanguage(c.Device.SpeciesLanguage)
	c.Device.FormatRegion = NormalizeFormatRegion(c.Device.FormatRegion)
	c.Device.ProtectionLevel = NormalizeProtectionLevel(c.Device.ProtectionLevel)
	c.Device.CustomOpenAreas = NormalizeAreas(c.Device.CustomOpenAreas)
	if c.Network.Priority == 0 {
		c.Network.Priority = 5
	}
	if strings.TrimSpace(c.Network.Hotspot.SSID) == "" {
		c.Network.Hotspot.SSID = DefaultHotspotSSID
	}
	if c.Network.Hotspot.Priority < 0 {
		c.Network.Hotspot.Priority = 0
	}
	if c.Network.Hotspot.Priority > 10 {
		c.Network.Hotspot.Priority = 10
	}
	if len(c.Network.Profiles) == 0 && strings.TrimSpace(c.Network.SSID) != "" {
		c.Network.Profiles = []WiFiProfile{{
			SSID:               strings.TrimSpace(c.Network.SSID),
			Hidden:             c.Network.Hidden,
			Priority:           c.Network.Priority,
			PasswordConfigured: c.Network.PasswordConfigured,
			LastTestStatus:     c.Network.LastTestStatus,
			LastTestMessage:    c.Network.LastTestMessage,
			LastTestAt:         c.Network.LastTestAt,
			LastIPAddress:      c.Network.LastIPAddress,
		}}
	}
	for i := range c.Network.Profiles {
		c.Network.Profiles[i].Name = strings.TrimSpace(c.Network.Profiles[i].Name)
		c.Network.Profiles[i].File = strings.TrimSpace(c.Network.Profiles[i].File)
		c.Network.Profiles[i].SSID = strings.TrimSpace(c.Network.Profiles[i].SSID)
		if c.Network.Profiles[i].Priority == 0 {
			c.Network.Profiles[i].Priority = 1
		}
	}
	if len(c.Network.Profiles) > 0 {
		preferred := c.Network.Profiles[0]
		for _, profile := range c.Network.Profiles[1:] {
			if profile.Priority > preferred.Priority {
				preferred = profile
			}
		}
		c.Network.SSID = preferred.SSID
		c.Network.Hidden = preferred.Hidden
		c.Network.Priority = preferred.Priority
		c.Network.PasswordConfigured = preferred.PasswordConfigured
		c.Network.LastTestStatus = preferred.LastTestStatus
		c.Network.LastTestMessage = preferred.LastTestMessage
		c.Network.LastTestAt = preferred.LastTestAt
		c.Network.LastIPAddress = preferred.LastIPAddress
	}
	if c.Runtime.RecordSeconds == 0 {
		c.Runtime.RecordSeconds = DefaultRecordSeconds
	}
	// PauseSeconds may be explicitly set to 0 for continuous analysis.
	if c.Runtime.PauseSeconds < 0 {
		c.Runtime.PauseSeconds = DefaultPauseSeconds
	}
	if c.Runtime.ConfidenceThreshold == 0 {
		c.Runtime.ConfidenceThreshold = DefaultConfidenceThreshold
	}
	// 0 days / 0 clips are explicit choices ("no cap"); configs from before
	// v6 that lack the fields are filled in by the v6 migration.
	if c.Runtime.AudioRetentionDays < 0 {
		c.Runtime.AudioRetentionDays = DefaultAudioRetentionDays
	}
	if c.Runtime.AudioMaxClips < 0 {
		c.Runtime.AudioMaxClips = DefaultAudioMaxClips
	}
	if c.Runtime.AudioMinFreePercent <= 0 {
		c.Runtime.AudioMinFreePercent = DefaultAudioMinFreePercent
	} else if c.Runtime.AudioMinFreePercent > 50 {
		c.Runtime.AudioMinFreePercent = 50
	}
	if c.Runtime.AudioCleanupStrategy != "lowest_confidence" {
		c.Runtime.AudioCleanupStrategy = DefaultAudioCleanupStrategy
	}
	if c.Runtime.RepeatCooldownSeconds < 0 {
		c.Runtime.RepeatCooldownSeconds = DefaultRepeatCooldownSeconds
	}
	if c.Runtime.OverlapSeconds < 0 {
		c.Runtime.OverlapSeconds = 0
	} else if c.Runtime.OverlapSeconds > 2.5 {
		c.Runtime.OverlapSeconds = 2.5
	}
	if c.Runtime.RangeFilterThreshold <= 0 {
		c.Runtime.RangeFilterThreshold = DefaultRangeFilterThreshold
	} else {
		c.Runtime.RangeFilterThreshold = math.Min(MaxRangeFilterThreshold,
			math.Max(MinRangeFilterThreshold, c.Runtime.RangeFilterThreshold))
	}
	// Coordinates come as a valid pair or not at all.
	if lat, lon, ok := c.Runtime.Coordinates(); ok && ValidateCoordinates(lat, lon) == nil {
		c.Runtime.SetCoordinates(lat, lon)
	} else {
		c.Runtime.ClearCoordinates()
	}
	NormalizeSpeciesLists(&c.Runtime.SpeciesLists, now)
	NormalizePreset(&c.Preset)
}

// Coordinates returns the station's latitude and longitude; ok is false
// when they are not set.
func (r RuntimeConfig) Coordinates() (lat, lon float64, ok bool) {
	if r.Latitude == nil || r.Longitude == nil {
		return 0, 0, false
	}
	return *r.Latitude, *r.Longitude, true
}

// SetCoordinates stores the pair rounded to two decimals (~1 km). It always
// assigns fresh pointers, so copies of a config never share them.
func (r *RuntimeConfig) SetCoordinates(lat, lon float64) {
	lat, lon = RoundCoordinate(lat), RoundCoordinate(lon)
	r.Latitude, r.Longitude = &lat, &lon
}

// ClearCoordinates removes the station's coordinates.
func (r *RuntimeConfig) ClearCoordinates() {
	r.Latitude, r.Longitude = nil, nil
}

// RoundCoordinate rounds a latitude or longitude to two decimals.
func RoundCoordinate(v float64) float64 {
	return math.Round(v*100) / 100
}

// ValidateCoordinates checks a latitude/longitude pair. 0/0 is rejected: it
// is the value of an unset form, not a place a station stands.
func ValidateCoordinates(lat, lon float64) error {
	if math.IsNaN(lat) || math.IsNaN(lon) || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return errors.New("latitude must be between -90 and 90, longitude between -180 and 180")
	}
	if RoundCoordinate(lat) == 0 && RoundCoordinate(lon) == 0 {
		return errors.New("0/0 is not a valid station location")
	}
	return nil
}

// hostnameTransliteration spells out German umlauts and ß instead of dropping
// them, so "Vogelstation Süd" becomes "vogelstation-sued", not
// "vogelstation-sd". The UI previews mirror this (settings-network.js and the
// setup wizard's normalizeLocalName).
var hostnameTransliteration = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

func NormalizeHostname(raw string) string {
	s := hostnameTransliteration.Replace(strings.ToLower(strings.TrimSpace(raw)))
	var b strings.Builder
	lastDash := false

	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
			lastDash = false
		case r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 63 {
			break
		}
	}

	out := b.String()
	if len(out) > 63 { // a transliteration may have overshot by one
		out = out[:63]
	}
	return strings.Trim(out, "-")
}

func ValidateHostname(hostname string) error {
	if !hostnamePattern.MatchString(hostname) {
		return fmt.Errorf("hostname must use only a-z, 0-9 and '-' and be 1 to 63 characters")
	}
	return nil
}

func ValidateSecret(secret string, optional bool) error {
	if secret == "" && optional {
		return nil
	}
	if len(secret) < 8 {
		return errors.New("password must contain at least 8 characters")
	}
	return nil
}

func ValidateWiFiSSID(ssid string) error {
	ssid = strings.TrimSpace(ssid)
	if ssid == "" {
		return errors.New("WLAN name is required")
	}
	if len([]byte(ssid)) > 32 {
		return errors.New("WLAN name must be at most 32 bytes")
	}
	return nil
}

func UpsertWiFiProfile(cfg *Config, profile WiFiProfile) error {
	profile.SSID = strings.TrimSpace(profile.SSID)
	if err := ValidateWiFiSSID(profile.SSID); err != nil {
		return err
	}
	if profile.Priority < 1 || profile.Priority > 10 {
		return errors.New("priority must be between 1 and 10")
	}
	if strings.EqualFold(profile.SSID, cfg.Network.Hotspot.SSID) {
		return errors.New("WLAN profile must not use the hotspot SSID")
	}
	for i, existing := range cfg.Network.Profiles {
		if strings.EqualFold(existing.SSID, profile.SSID) {
			cfg.Network.Profiles[i] = profile
			return ValidateWiFiPriorities(cfg.Network.Profiles)
		}
	}
	cfg.Network.Profiles = append(cfg.Network.Profiles, profile)
	return ValidateWiFiPriorities(cfg.Network.Profiles)
}

func ValidateWiFiPriorities(profiles []WiFiProfile) error {
	seen := map[int]string{}
	for _, profile := range profiles {
		if strings.TrimSpace(profile.SSID) == "" {
			continue
		}
		if profile.Priority < 1 || profile.Priority > 10 {
			return errors.New("priority must be between 1 and 10")
		}
		if ssid, exists := seen[profile.Priority]; exists {
			return fmt.Errorf("priority %d is already used by %s", profile.Priority, ssid)
		}
		seen[profile.Priority] = profile.SSID
	}
	return nil
}

func HashSecret(secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash, err := pbkdf2.Key(sha256.New, secret, salt, hashIterations, sha256.Size)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"sf1$%d$%s$%s",
		hashIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func VerifySecret(secret, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "sf1" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < minHashIterations || iterations > maxHashIterations {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) != sha256.Size {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, secret, salt, iterations, sha256.Size)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
