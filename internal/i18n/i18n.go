package i18n

import (
	"embed"
	"encoding/json"
	"log"
	"sync"
)

//go:embed locales/*.json
var localesFS embed.FS

// Translator provides localized strings with fallback to English.
type Translator struct {
	languages map[string]map[string]string
	mu        sync.RWMutex
	logger    *log.Logger
}

// New creates a new translator, loading embedded JSON translation files.
func New(logger *log.Logger) *Translator {
	if logger == nil {
		logger = log.New(nil, "", 0) // no-op logger
	}

	t := &Translator{
		languages: make(map[string]map[string]string),
		logger:    logger,
	}

	// Load embedded locale files
	entries, err := localesFS.ReadDir("locales")
	if err != nil {
		logger.Printf("failed to read locales directory: %v", err)
		return t
	}

	for _, entry := range entries {
		if entry.IsDir() || !isJSONFile(entry.Name()) {
			continue
		}

		lang := langFromFilename(entry.Name())
		data, err := localesFS.ReadFile("locales/" + entry.Name())
		if err != nil {
			logger.Printf("failed to read locale file %s: %v", entry.Name(), err)
			continue
		}

		var strings map[string]string
		if err := json.Unmarshal(data, &strings); err != nil {
			logger.Printf("failed to parse locale file %s: %v", entry.Name(), err)
			continue
		}

		t.languages[lang] = strings
	}

	return t
}

// Translate returns a localized string for the given key and language.
// Falls back to English, then returns the key itself if not found.
func (t *Translator) Translate(lang, key string) string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	// Try the requested language first
	if strings, ok := t.languages[lang]; ok {
		if value, ok := strings[key]; ok {
			return value
		}
	}

	// Fall back to English
	if strings, ok := t.languages["en"]; ok {
		if value, ok := strings[key]; ok {
			return value
		}
	}

	// Return the key itself as last resort
	return key
}

// GetLanguages returns all available language codes.
func (t *Translator) GetLanguages() []string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	langs := make([]string, 0, len(t.languages))
	for lang := range t.languages {
		langs = append(langs, lang)
	}
	return langs
}

// GetAll returns all translations for a language, with English fallback.
func (t *Translator) GetAll(lang string) map[string]string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	// Start with English as base
	all := make(map[string]string)
	if strings, ok := t.languages["en"]; ok {
		for k, v := range strings {
			all[k] = v
		}
	}

	// Override with requested language
	if strings, ok := t.languages[lang]; ok {
		for k, v := range strings {
			all[k] = v
		}
	}

	return all
}

func isJSONFile(name string) bool {
	if len(name) < 5 {
		return false
	}
	return name[len(name)-5:] == ".json"
}

func langFromFilename(name string) string {
	// e.g., "en.json" -> "en"
	if len(name) >= 5 && name[len(name)-5:] == ".json" {
		return name[:len(name)-5]
	}
	return "en"
}
