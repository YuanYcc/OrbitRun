// SPDX-License-Identifier: AGPL-3.0-only

package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCatalogsHaveTheSameKeys(t *testing.T) {
	en, err := Catalog(English)
	if err != nil {
		t.Fatal(err)
	}
	zh, err := Catalog(Chinese)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range en {
		got, ok := zh[key]
		if !ok {
			t.Errorf("zh-CN is missing %s", key)
		}
		if strings.TrimSpace(value) == "" || strings.TrimSpace(got) == "" {
			t.Errorf("empty text for %s", key)
		}
		if strings.Contains(value, " ") && len(value) > 24 && got == value {
			t.Errorf("zh-CN copies English for %s", key)
		}
	}
	for key := range zh {
		if _, ok := en[key]; !ok {
			t.Errorf("en is missing %s", key)
		}
	}
	for _, lang := range []string{ChineseTW, Japanese} {
		other, err := Catalog(lang)
		if err != nil {
			t.Fatal(err)
		}
		for key := range en {
			if _, ok := other[key]; !ok {
				t.Errorf("%s missing %s", lang, key)
			}
		}
	}
}

func TestUIKeysExistInBothCatalogs(t *testing.T) {
	en, err := Catalog(English)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	var keys []string
	attr := regexp.MustCompile(`data-i18n(?:-aria|-placeholder)?="([^"]+)"`)
	call := regexp.MustCompile(`i18n\.T(?:Lang)?\(\s*"([^"]+)"`)
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if strings.Contains(path, string(filepath.Separator)+"i18n"+string(filepath.Separator)+"locales") {
			return nil
		}
		switch filepath.Ext(path) {
		case ".html", ".go", ".js":
		default:
			return nil
		}
		if strings.Contains(path, "node_modules") || strings.Contains(path, "static"+string(filepath.Separator)+"lib") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, re := range []*regexp.Regexp{attr, call} {
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				keys = append(keys, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) == 0 {
		t.Fatal("no UI keys found")
	}
	zh, _ := Catalog(Chinese)
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, ok := en[key]; !ok {
			t.Errorf("catalog missing key used in the tree: %s", key)
		}
		if _, ok := zh[key]; !ok {
			t.Errorf("zh-CN missing key used in the tree: %s", key)
		}
	}
}

func TestStaticCopiesMatchTheCatalog(t *testing.T) {
	for _, name := range []string{"en.json", "zh-CN.json", "zh-TW.json", "ja.json"} {
		src, err := os.ReadFile(filepath.Join("locales", name))
		if err != nil {
			t.Fatal(err)
		}
		dst, err := os.ReadFile(filepath.Join("..", "web", "static", "i18n", name))
		if err != nil {
			t.Fatal(err)
		}
		if string(src) != string(dst) {
			t.Fatalf("%s differs between the CLI catalog and the dashboard copy", name)
		}
	}
}

func TestUnsupportedLocaleFallsBackToEnglish(t *testing.T) {
	for _, tag := range []string{"fr", "fr_FR.UTF-8", "de_DE", "ko", "ko_KR.UTF-8", "pt-BR", "th", "es", "ru", "C", "POSIX", ""} {
		if got := Normalize(tag); got != English {
			t.Errorf("Normalize(%q) = %s, want en", tag, got)
		}
		if _, ok := Match(tag); ok {
			t.Errorf("Match(%q) reported a shipped language", tag)
		}
	}
	for _, tag := range []string{"en", "en_US.UTF-8", "en-GB", "zh", "zh_CN", "zh-Hans", "zh_TW", "zh-HK", "ja", "ja_JP.UTF-8"} {
		if _, ok := Match(tag); !ok {
			t.Errorf("Match(%q) should be shipped", tag)
		}
	}
	t.Setenv("SOUNDINGLINE_LANG", "")
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LC_MESSAGES", "de_DE")
	t.Setenv("LANG", "ja_JP.UTF-8")
	if Locale() != English {
		t.Fatalf("locale %s", Locale())
	}
	if TLang("fr_FR.UTF-8", "setup.title") != TLang(English, "setup.title") {
		t.Fatal("unsupported locale did not use the English catalog")
	}
	if TLang("zh_TW.UTF-8", "setup.title") == TLang(English, "setup.title") {
		t.Fatal("zh-TW should use its own catalog")
	}
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	if Locale() != Japanese {
		t.Fatalf("ja locale %s", Locale())
	}
}

func TestChineseAutoDetect(t *testing.T) {
	t.Setenv("SOUNDINGLINE_LANG", "")
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")
	if Locale() != Chinese {
		t.Fatalf("locale %s", Locale())
	}
	t.Setenv("SOUNDINGLINE_LANG", "en")
	if Locale() != English {
		t.Fatalf("explicit locale %s", Locale())
	}
	if TLang(Chinese, "setup.title") == TLang(English, "setup.title") {
		t.Fatal("setup title was not translated")
	}
}
