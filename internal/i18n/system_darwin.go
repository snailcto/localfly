package i18n

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

func systemLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if data, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
		parts := strings.FieldsFunc(string(data), func(r rune) bool {
			return r == '(' || r == ')' || r == ',' || r == '"' || r == ' ' || r == '\n' || r == '\t'
		})
		if len(parts) > 0 {
			return Match(parts...)
		}
	}
	return Match(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
}
