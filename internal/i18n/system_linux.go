package i18n

import (
	"os"
	"strings"
)

func systemLanguage() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			if value == "C" || value == "POSIX" || strings.HasPrefix(value, "C.") {
				return "en"
			}
			if preferred := os.Getenv("LANGUAGE"); preferred != "" {
				return Match(strings.Split(preferred, ":")...)
			}
			return Match(value)
		}
	}
	return Match(strings.Split(os.Getenv("LANGUAGE"), ":")...)
}
