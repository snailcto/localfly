package i18n

import "golang.org/x/sys/windows"

func systemLanguage() string {
	preferred, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return "en"
	}
	return Match(preferred...)
}
