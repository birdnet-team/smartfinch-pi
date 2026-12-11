package config

import "strings"

// Config schema migrations.
//
// Pattern mirrors the SQLite `sqliteMigrations` list in internal/birdnet:
// idempotent, versioned steps that are applied exactly once per version jump
// and never modified after release. A persisted config written by an older
// binary is upgraded step by step on load (Store.loadLocked), BEFORE
// ApplyDefaults runs, so transforms see the raw legacy values.
//
// Rules:
//   - Every entry upgrades TO the version in `toVersion`; the list must stay
//     sorted ascending and gapless up to CurrentVersion.
//   - Steps must be idempotent (safe to re-run on already-migrated values).
//   - Never change or remove a released step; fix mistakes with a new step.
//   - Configs from a NEWER schema (downgrade scenario) are left untouched;
//     unknown JSON fields are dropped on the next save. This is a documented
//     limitation — downgrades are not supported.

// DefaultUILanguage is the fallback UI language (F-30).
const DefaultUILanguage = "de"

// SupportedUILanguages lists the UI languages shipped with the binary. Kept
// here (not in i18n) so config validation has no import cycle.
var SupportedUILanguages = []string{"de", "en"}

type migration struct {
	toVersion int
	apply     func(*Config)
}

var migrations = []migration{
	{
		// v1 → v2: introduce the device-wide UI language (F-30). Legacy
		// configs predate the field; the previous UI was German-first, so
		// existing devices keep German until changed in the settings.
		toVersion: 2,
		apply: func(c *Config) {
			if strings.TrimSpace(c.Device.UILanguage) == "" {
				c.Device.UILanguage = DefaultUILanguage
			}
		},
	},
	{
		// v2 → v3: introduce presets (F-45). Existing devices behave exactly
		// as before: the default preset shows everything.
		toVersion: 3,
		apply: func(c *Config) {
			if strings.TrimSpace(c.Preset.Name) == "" {
				c.Preset = DefaultPreset()
			}
		},
	},
	{
		// v3 → v4: unified runtime defaults. Up to v3, DefaultConfig wrote
		// 30 s record / 0 s pause / confidence 0.2 — exactly the combination
		// architecture.md §8 warns drives a Pi Zero 2 W into swap thrashing.
		// Devices still carrying that untouched triple get the new defaults;
		// any value the operator changed is left alone.
		toVersion: 4,
		apply: func(c *Config) {
			r := &c.Runtime
			if r.RecordSeconds == 30 && r.PauseSeconds == 0 && r.ConfidenceThreshold == 0.2 {
				r.RecordSeconds = DefaultRecordSeconds
				r.PauseSeconds = DefaultPauseSeconds
				r.ConfidenceThreshold = DefaultConfidenceThreshold
			}
		},
	},
	{
		// v4 → v5: repeat cooldown and animal-group switches. Older configs
		// lack repeat_cooldown_seconds; its zero value would mean "store
		// every window", so existing devices get the then default of 60 s
		// (a literal: the default changed in v8). The group switches default
		// to off through their zero value (birds only).
		toVersion: 5,
		apply: func(c *Config) {
			if c.Runtime.RepeatCooldownSeconds == 0 {
				c.Runtime.RepeatCooldownSeconds = 60
			}
		},
	},
	{
		// v5 → v6: clip limit by free space on the SD card. Up to v5 the
		// clips were capped at 500 (~144 MB), and ApplyDefaults replaced a
		// 0 for count or age with the default, so 0 never meant "no cap".
		// Devices on the old default count (or 0, which acted as 500)
		// switch to the free-space reserve; a count the operator chose stays.
		// An age of 0 acted as 14 days and keeps doing so.
		toVersion: 6,
		apply: func(c *Config) {
			r := &c.Runtime
			if r.AudioMaxClips == 500 {
				r.AudioMaxClips = 0
			}
			if r.AudioRetentionDays == 0 {
				r.AudioRetentionDays = 14 // a literal: the default changed in v13
			}
			if r.AudioMinFreePercent == 0 {
				r.AudioMinFreePercent = DefaultAudioMinFreePercent
			}
		},
	},
	{
		// v6 → v7: station coordinates and the BirdNET range filter (F-32).
		// The free-text `location` stays the site name. The filter is on by
		// default but has no effect until coordinates are entered, so
		// existing devices behave as before.
		toVersion: 7,
		apply: func(c *Config) {
			c.Runtime.RangeFilterEnabled = true
			if c.Runtime.RangeFilterThreshold == 0 {
				c.Runtime.RangeFilterThreshold = DefaultRangeFilterThreshold
			}
		},
	},
	{
		// v7 → v8: the repeat cooldown is off by default. Devices still on
		// the old default of 60 s store every window again; any other value
		// the operator chose stays.
		toVersion: 8,
		apply: func(c *Config) {
			if c.Runtime.RepeatCooldownSeconds == 60 {
				c.Runtime.RepeatCooldownSeconds = DefaultRepeatCooldownSeconds
			}
		},
	},
	{
		// v8 → v9: the weather feature (F-47/F-48) gets a switch. Existing
		// devices keep it on, as before.
		toVersion: 9,
		apply: func(c *Config) {
			c.Runtime.WeatherEnabled = true
		},
	},
	{
		// v9 → v10: product renamed to "Smartfinch Pi", the default hotspot
		// SSID follows. Only devices whose hotspot was never applied switch:
		// once applied, NetworkManager broadcasts the old SSID and the
		// password needed to rewrite the profile is not in the config.
		toVersion: 10,
		apply: func(c *Config) {
			h := &c.Network.Hotspot
			if h.SSID == LegacyHotspotSSID && h.LastApplyStatus == "" {
				h.SSID = DefaultHotspotSSID
			}
		},
	},
	{
		// v10 → v11: smartfinch.service no longer sets SMARTFINCH_AUDIO_RETAIN=1,
		// which forced retention on whatever the config said (configs older
		// than the field read as false). Persist the effective value so
		// devices keep their recordings; from now on the settings switch
		// decides.
		toVersion: 11,
		apply: func(c *Config) {
			c.Runtime.RetainAudio = true
		},
	},
	{
		// v11 → v12: the species page (F-66) takes over the species list of
		// the statistics. NormalizePreset only filters pages, so a stored
		// preset would hide the new page everywhere; presets that show the
		// statistics get it, the projector preset (home only) does not.
		toVersion: 12,
		apply: func(c *Config) {
			p := &c.Preset
			if containsString(p.VisiblePages, "statistics") && !containsString(p.VisiblePages, "species") {
				p.VisiblePages = append(p.VisiblePages, "species")
			}
		},
	},
	{
		// v12 → v13: recordings have no age cap by default; the free-space
		// reserve bounds them. Devices still on the old default of 14 days
		// drop the cap; any other age the operator chose stays.
		toVersion: 13,
		apply: func(c *Config) {
			if c.Runtime.AudioRetentionDays == 14 {
				c.Runtime.AudioRetentionDays = DefaultAudioRetentionDays
			}
		},
	},
}

// Migrate upgrades the config to CurrentVersion in place and reports whether
// anything changed. Configs at or above CurrentVersion are left untouched.
func (c *Config) Migrate() bool {
	if c.Version <= 0 {
		// Pre-versioned or freshly unmarshalled legacy file: treat as v1,
		// the first released schema.
		c.Version = 1
	}
	if c.Version >= CurrentVersion {
		return false
	}
	for _, m := range migrations {
		if c.Version < m.toVersion {
			m.apply(c)
			c.Version = m.toVersion
		}
	}
	return true
}

// NormalizeUILanguage lowercases and validates a UI language code, falling
// back to DefaultUILanguage for unknown values.
func NormalizeUILanguage(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	for _, supported := range SupportedUILanguages {
		if lang == supported {
			return lang
		}
	}
	return DefaultUILanguage
}
