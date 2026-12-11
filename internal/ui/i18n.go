package ui

// Interface translations. The catalogs locales/<code>.json map semantic
// identifiers ("action.upload") to texts; formatting verbs (%s, %d) are
// filled in by the caller with fmt. The catalogs are built into the
// program, and a file locales/<code>.json next to the program or next to
// the settings file replaces the built-in one, so a translation can be
// corrected without rebuilding.
//
// The language is chosen once per run (first start, or in the settings
// followed by a restart): statuses compared as text stay consistent.

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
)

//go:embed locales/*.json
var builtinLocales embed.FS

// prefLanguage holds the chosen language code; empty until the user picks.
const prefLanguage = "ui.language"

type language struct {
	Code   string
	Native string
}

// languages are the available interface languages, in the order shown.
var languages = []language{
	{"ru", "Русский"},
	{"en", "English"},
	{"ky", "Кыргызча"},
}

var (
	i18nMu   sync.RWMutex
	catalog  map[string]string // current language
	fallback map[string]string // English, for keys missing in catalog
	langCode = "ru"
)

func init() {
	catalog = loadCatalog("ru")
	fallback = loadCatalog("en")
}

// T returns the text for key in the current language, the English text if
// the translation lacks it, or the key itself.
func T(key string) string {
	i18nMu.RLock()
	defer i18nMu.RUnlock()
	if s, ok := catalog[key]; ok && s != "" {
		return s
	}
	if s, ok := fallback[key]; ok && s != "" {
		return s
	}
	return key
}

// currentLanguage is the code of the language in use.
func currentLanguage() string {
	i18nMu.RLock()
	defer i18nMu.RUnlock()
	return langCode
}

// setLanguage switches the catalogs; unknown codes are ignored.
func setLanguage(code string) {
	if !knownLanguage(code) {
		return
	}
	c := loadCatalog(code)
	i18nMu.Lock()
	catalog, langCode = c, code
	i18nMu.Unlock()
}

func knownLanguage(code string) bool {
	for _, l := range languages {
		if l.Code == code {
			return true
		}
	}
	return false
}

// systemLanguage is the system's language if it is one of ours, else "".
func systemLanguage() string {
	code := strings.ToLower(string(lang.SystemLocale()))
	if i := strings.IndexAny(code, "-_"); i > 0 {
		code = code[:i]
	}
	if knownLanguage(code) {
		return code
	}
	return ""
}

// localeOverrideDirs are where locales/<code>.json may replace a built-in
// catalog: next to the program and next to the settings file.
func localeOverrideDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "locales"))
	}
	if p := defaultSettingsPath(); p != "" {
		dirs = append(dirs, filepath.Join(filepath.Dir(p), "locales"))
	}
	return dirs
}

// loadCatalog reads the catalog for code: an override file if there is a
// valid one, else the built-in catalog.
func loadCatalog(code string) map[string]string {
	for _, dir := range localeOverrideDirs() {
		if data, err := os.ReadFile(filepath.Join(dir, code+".json")); err == nil {
			if m, err := parseCatalog(data); err == nil {
				return m
			}
		}
	}
	data, err := builtinLocales.ReadFile("locales/" + code + ".json")
	if err != nil {
		return map[string]string{}
	}
	m, _ := parseCatalog(data)
	return m
}

// parseCatalog decodes a catalog; keys starting with "_" are comments.
func parseCatalog(data []byte) (map[string]string, error) {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	for k := range raw {
		if strings.HasPrefix(k, "_") {
			delete(raw, k)
		}
	}
	return raw, nil
}

// fyneKeyPrefix marks the texts of Fyne's own widgets (dialog buttons and
// so on) in the catalogs: "fyne.Cancel" is Fyne's "Cancel".
const fyneKeyPrefix = "fyne."

// applyFyneLanguage makes Fyne's own widgets use the chosen language. Fyne
// picks its texts by the system locale, so the chosen texts are registered
// for that locale (and its base language).
func applyFyneLanguage() {
	i18nMu.RLock()
	texts := make(map[string]string)
	for _, m := range []map[string]string{fallback, catalog} {
		for k, v := range m {
			if strings.HasPrefix(k, fyneKeyPrefix) && v != "" {
				texts[strings.TrimPrefix(k, fyneKeyPrefix)] = v
			}
		}
	}
	i18nMu.RUnlock()
	data, err := json.Marshal(texts)
	if err != nil {
		return
	}
	sys := lang.SystemLocale()
	locales := []fyne.Locale{sys}
	if base := sys.LanguageString(); base != "" && base != string(sys) {
		locales = append(locales, fyne.Locale(base))
	}
	for _, l := range locales {
		_ = lang.AddTranslationsForLocale(data, l)
	}
}
