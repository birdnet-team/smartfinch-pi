package config

import (
	"slices"
	"strings"
)

// Protection levels and areas (F-72).
//
// With a settings password set, the protection level decides which areas
// anyone may use without signing in. Everything outside those areas is
// neither readable nor changeable without a session; the web server enforces
// that per route. Display pages and the colour scheme (browser only) are
// always free and need no area.

// Areas that a protection level can open to visitors without a session.
const (
	// AreaWeather: enter and delete the weather of a day (F-47).
	AreaWeather = "weather"
	// AreaDeviceCheck: detailed system status and the microphone test.
	AreaDeviceCheck = "device_check"
	// AreaAnalysis: start/pause the analysis, animal groups, confidence,
	// recording/pause, overlap, repeat cooldown, range filter.
	AreaAnalysis = "analysis"
	// AreaDetectionDelete: delete detections and their recordings.
	AreaDetectionDelete = "detection_delete"
)

// Protection levels (working names, features.md F-72).
const (
	// LevelViewOnly opens no area: visitors can only look (and pick the
	// colour scheme of their own browser).
	LevelViewOnly = "view_only"
	// LevelStandard opens weather entry and the device check; the default
	// when protection is switched on.
	LevelStandard = "standard"
	// LevelResearch opens all four areas.
	LevelResearch = "research"
	// LevelCustom opens the areas listed in Device.OpenAreas.
	LevelCustom = "custom"
)

// ProtectionAreas lists every area in display order.
var ProtectionAreas = []string{AreaWeather, AreaDeviceCheck, AreaAnalysis, AreaDetectionDelete}

// ProtectionLevels lists every level from strictest to most open.
var ProtectionLevels = []string{LevelViewOnly, LevelStandard, LevelResearch, LevelCustom}

var levelAreas = map[string][]string{
	LevelViewOnly: {},
	LevelStandard: {AreaWeather, AreaDeviceCheck},
	LevelResearch: {AreaWeather, AreaDeviceCheck, AreaAnalysis, AreaDetectionDelete},
}

// NormalizeProtectionLevel returns a known level; anything else, including
// "" from configs older than F-72, becomes LevelStandard.
func NormalizeProtectionLevel(level string) string {
	level = strings.TrimSpace(level)
	if slices.Contains(ProtectionLevels, level) {
		return level
	}
	return LevelStandard
}

// IsProtectionLevel reports whether level names a known level.
func IsProtectionLevel(level string) bool {
	return slices.Contains(ProtectionLevels, strings.TrimSpace(level))
}

// NormalizeAreas drops unknown and duplicate areas and returns them in
// display order; never nil.
func NormalizeAreas(areas []string) []string {
	out := []string{}
	for _, area := range ProtectionAreas {
		if slices.Contains(areas, area) {
			out = append(out, area)
		}
	}
	return out
}

// OpenAreas returns the areas the device's protection level opens to
// visitors without a session, in display order. It says nothing about
// whether protection is on; callers check that first.
func (d DeviceConfig) OpenAreas() []string {
	level := NormalizeProtectionLevel(d.ProtectionLevel)
	if level == LevelCustom {
		return NormalizeAreas(d.CustomOpenAreas)
	}
	return slices.Clone(levelAreas[level])
}

// ProtectionEnabled reports whether a settings password protects the device.
// It does not depend on SetupCompleted: "Restart initial setup"
// must not switch a set protection off (F-72).
func (d DeviceConfig) ProtectionEnabled() bool {
	return d.SettingsPasswordEnabled && d.WebPasswordHash != ""
}

// DisableProtection switches the settings protection off and forgets the
// password hash, as the reset file on the boot partition asks for (F-72).
// Level and custom areas stay, so switching protection back on restores
// them.
func (d *DeviceConfig) DisableProtection() {
	d.SettingsPasswordEnabled = false
	d.WebPasswordHash = ""
}
