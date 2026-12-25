package i18n

import "testing"

func TestSystemLanguageEnvironment(t *testing.T) {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		t.Setenv(key, "")
	}
	t.Setenv("LANG", "zh_TW.UTF-8")
	if systemLanguage() != "zh-TW" {
		t.Fatal("LANG ignored")
	}
	t.Setenv("LC_MESSAGES", "en_US.UTF-8")
	if systemLanguage() != "en" {
		t.Fatal("LC_MESSAGES precedence")
	}
	t.Setenv("LC_ALL", "C")
	t.Setenv("LANGUAGE", "zh-CN")
	if systemLanguage() != "en" {
		t.Fatal("C locale must disable LANGUAGE override")
	}
}
