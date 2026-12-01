package config

import "strings"

// Species names and formats (F-31, F-49). Both settings are device-wide like
// the UI language and default to "" (follow the UI language), so devices
// configured before these fields existed need no migration: a German UI
// keeps German names and metric formats, an English UI gets English names,
// °F and US dates.

// SupportedSpeciesLanguages lists the languages species names can be shown
// in; "" (not listed) means "same as the UI language".
var SupportedSpeciesLanguages = []string{"de", "en"}

// Format regions: the unit and format profile of the UI (F-49).
const (
	// FormatRegionDE: °C, 31.12.2026, 14:05, decimal comma, weeks start on
	// Monday (ISO calendar weeks).
	FormatRegionDE = "de"
	// FormatRegionUS: °F, 12/31/2026, 2:05 PM, decimal point, weeks start on
	// Sunday.
	FormatRegionUS = "us"
)

// SupportedFormatRegions lists the explicit format regions; "" means
// "derived from the UI language".
var SupportedFormatRegions = []string{FormatRegionDE, FormatRegionUS}

// NormalizeSpeciesLanguage lowercases a species-name language; unknown
// values become "" (follow the UI language).
func NormalizeSpeciesLanguage(lang string) string {
	return pick(lang, SupportedSpeciesLanguages)
}

// NormalizeFormatRegion lowercases a format region; unknown values become
// "" (derived from the UI language).
func NormalizeFormatRegion(region string) string {
	return pick(region, SupportedFormatRegions)
}

// EffectiveSpeciesLanguage is the language species names are shown in.
func (d DeviceConfig) EffectiveSpeciesLanguage() string {
	if lang := NormalizeSpeciesLanguage(d.SpeciesLanguage); lang != "" {
		return lang
	}
	return NormalizeUILanguage(d.UILanguage)
}

// EffectiveFormatRegion is the format region in use: the explicit setting,
// or the region of the UI language (English is US English, F-30).
func (d DeviceConfig) EffectiveFormatRegion() string {
	if region := NormalizeFormatRegion(d.FormatRegion); region != "" {
		return region
	}
	if NormalizeUILanguage(d.UILanguage) == "en" {
		return FormatRegionUS
	}
	return FormatRegionDE
}

func pick(value string, allowed []string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, a := range allowed {
		if value == a {
			return value
		}
	}
	return ""
}
