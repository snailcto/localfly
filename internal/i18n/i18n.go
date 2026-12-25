// Package i18n shares UI catalogs between the browser, desktop host and errors.
package i18n

import (
	"embed"
	"encoding/json"
	"strings"
	"sync"
)

//go:embed locales/*.json
var catalogs embed.FS

var system = sync.OnceValue(systemLanguage)
var languages = []string{"zh-CN", "zh-TW", "en"}
var messages = sync.OnceValue(func() map[string]map[string]string {
	result := map[string]map[string]string{}
	for _, language := range languages {
		data, err := catalogs.ReadFile("locales/" + language + ".json")
		if err != nil {
			panic(err)
		}
		var values map[string]string
		if err = json.Unmarshal(data, &values); err != nil {
			panic(err)
		}
		result[language] = values
	}
	return result
})

func Valid(language string) bool {
	return language == "system" || language == "zh-CN" || language == "zh-TW" || language == "en"
}

// Match follows the ordered OS language preferences; unsupported languages fall
// back to English. Explicit scripts take precedence over a Chinese region.
func Match(preferred ...string) string {
	for _, value := range preferred {
		value = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
		value = strings.SplitN(strings.SplitN(value, ".", 2)[0], "@", 2)[0]
		if value == "zh" || strings.HasPrefix(value, "zh-") {
			if strings.Contains(value, "hans") {
				return "zh-CN"
			}
			if strings.Contains(value, "hant") || strings.HasSuffix(value, "-tw") || strings.HasSuffix(value, "-hk") || strings.HasSuffix(value, "-mo") {
				return "zh-TW"
			}
			return "zh-CN"
		}
		if value == "en" || strings.HasPrefix(value, "en-") {
			return "en"
		}
	}
	return "en"
}

func SystemLanguage() string { return system() }
func Resolve(setting, systemLanguage string) string {
	if setting == "system" || setting == "" {
		return Match(systemLanguage)
	}
	return Match(setting)
}

// Catalog returns a copy so callers cannot mutate global shared translations.
func Catalog(language string) map[string]string {
	source := messages()[Match(language)]
	copy := make(map[string]string, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}

func Text(language, source string) string {
	if value, ok := messages()[Match(language)][source]; ok {
		return value
	}
	return source
}
