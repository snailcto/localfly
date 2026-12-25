package i18n

import (
	"reflect"
	"regexp"
	"testing"
)

func TestLanguageMatching(t *testing.T) {
	for _, test := range []struct {
		values []string
		want   string
	}{
		{[]string{"zh_CN.UTF-8"}, "zh-CN"}, {[]string{"zh-Hant-HK"}, "zh-TW"},
		{[]string{"zh-Hans-TW"}, "zh-CN"}, {[]string{"zh_HK"}, "zh-TW"},
		{[]string{"en-US"}, "en"}, {[]string{"fr-FR", "zh-TW"}, "zh-TW"},
		{[]string{"C"}, "en"}, {nil, "en"},
	} {
		if got := Match(test.values...); got != test.want {
			t.Fatalf("Match(%q) = %q, want %q", test.values, got, test.want)
		}
	}
	if Resolve("system", "zh-Hant") != "zh-TW" || Resolve("en", "zh-CN") != "en" {
		t.Fatal("explicit selection did not override system")
	}
}

func TestCatalogCompletenessAndPlaceholders(t *testing.T) {
	base := Catalog("zh-CN")
	placeholder := regexp.MustCompile(`\{\d+\}|%(?:lu|d|s|v|w|@)`)
	for _, language := range languages {
		translated := Catalog(language)
		if len(translated) != len(base) {
			t.Fatalf("%s: key count differs", language)
		}
		for key := range base {
			if translated[key] == "" {
				t.Fatalf("%s: missing %q", language, key)
			}
			if !reflect.DeepEqual(placeholder.FindAllString(key, -1), placeholder.FindAllString(translated[key], -1)) {
				t.Fatalf("%s: placeholders differ in %q", language, key)
			}
		}
	}
	english := Catalog("en")
	english["发送"] = "mutated"
	if Text("en", "发送") != "Send" {
		t.Fatal("catalog leaked mutable shared state")
	}
}
