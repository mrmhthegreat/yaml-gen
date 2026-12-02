package i18n

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v3"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

// go-i18n based helpers (the gofiber contrib fiberi18n package targets
// Fiber v2 — its *fiber.Ctx signatures do not compile against Fiber v3,
// so the bundle + localizers are wired here directly).

var (
	bundleOnce  sync.Once
	bundle      *i18n.Bundle
	localizerMu sync.RWMutex
	localizers  = map[string]*i18n.Localizer{}
)

// Init loads the translation catalogues once (JSON files named <code>.json
// under rootPath, e.g. ./locales/en.json). Missing files fall back to the
// default language bundle, so a fresh project without catalogue files still
// runs. Call from your middleware setup at startup.
func Init(rootPath string) {
	bundleOnce.Do(func() {
		bundle = i18n.NewBundle(language.Make("en"))
		bundle.RegisterUnmarshalFunc("json", json.Unmarshal)
		loadCatalogue(rootPath, "en")
		loadCatalogue(rootPath, "ar")
	})
}

// loadCatalogue loads <rootPath>/<code>.json into the bundle when present.
func loadCatalogue(rootPath, code string) {
	path := filepath.Join(rootPath, code+".json")
	if _, err := os.Stat(path); err != nil {
		return // no catalogue for this language — fallback is fine
	}
	if _, err := bundle.LoadMessageFile(path); err != nil {
		log.Printf("[i18n] could not load %s: %v", path, err)
	}
}

// DetectLanguage picks the active language from the request Cookie, the
// Accept-Language header, or the configured default (in that order).
func DetectLanguage(c fiber.Ctx) string {
	lang := c.Cookies("lang") // Web case

	if lang == "" {
		lang = c.Get("Accept-Language") // API case
	}
	if lang == "" {
		lang = "en"
	}

	// Use only the first part (e.g., "en-US" → "en")
	return strings.Split(lang, "-")[0]
}

// localizerFor returns (lazily creating) the localizer for a language code.
func localizerFor(lang string) *i18n.Localizer {
	localizerMu.RLock()
	l := localizers[lang]
	localizerMu.RUnlock()
	if l != nil {
		return l
	}
	localizerMu.Lock()
	defer localizerMu.Unlock()
	if l = localizers[lang]; l != nil {
		return l
	}
	l = i18n.NewLocalizer(bundle, lang, "en")
	localizers[lang] = l
	return l
}

// Translate retrieves a localized message for the request's language.
func Translate(messageID string, c fiber.Ctx, data map[string]interface{}) string {
	return localizerFor(DetectLanguage(c)).MustLocalize(&i18n.LocalizeConfig{
		MessageID:    messageID,
		TemplateData: data,
	})
}

// TranslateS translates a simple string.
func TranslateS(c fiber.Ctx, messageID string) string {
	return localizerFor(DetectLanguage(c)).MustLocalize(&i18n.LocalizeConfig{
		MessageID: messageID,
	})
}

// TranslateMap translates multiple keys into a map.
func TranslateMap(c fiber.Ctx, keys []string) map[string]string {
	translations := make(map[string]string)
	loc := localizerFor(DetectLanguage(c))
	for _, key := range keys {
		translations[key] = loc.MustLocalize(&i18n.LocalizeConfig{
			MessageID: key,
		})
	}
	return translations
}

// MergeMaps merges multiple maps into one.
func MergeMaps(maps ...map[string]string) map[string]string {
	result := make(map[string]string)
	for _, m := range maps {
		for k, v := range m {
			result[k] = v
		}
	}
	return result
}
