// SPDX-License-Identifier: AGPL-3.0-only

// Package i18n holds the English and Simplified Chinese catalogs for
// Soundingline's dashboard and command-line text. Upstream onWatch has no
// message catalog. Missing keys stay as the key, so a gap is visible.
package i18n

import (
	"embed"
	"encoding/json"
	"os"
	"strings"
	"sync"
)

//go:embed locales/en.json locales/zh-CN.json locales/zh-TW.json locales/ja.json
var raw embed.FS

const (
	English   = "en"
	Chinese   = "zh-CN"
	ChineseTW = "zh-TW"
	Japanese  = "ja"
)

var (
	loadOnce sync.Once
	catalogs map[string]map[string]string
	loadErr  error
)

// Locale uses SOUNDINGLINE_LANG, then LC_ALL, LC_MESSAGES, and LANG.
// A tag that is not en or zh-CN (including zh-TW and ja) resolves to English.
func Locale() string {
	if v := strings.TrimSpace(os.Getenv("SOUNDINGLINE_LANG")); v != "" {
		return Normalize(v)
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return Normalize(v)
		}
	}
	return English
}

// supported lists the catalogs this binary ships. Anything else is English.
var supported = map[string]string{
	"en":      English,
	"zh":      Chinese,
	"zh-cn":   Chinese,
	"zh-hans": Chinese,
	"zh-tw":   ChineseTW,
	"zh-hant": ChineseTW,
	"zh-hk":   ChineseTW,
	"ja":      Japanese,
}

// Normalize returns a shipped language. Unsupported tags, including regional
// Chinese catalogs we do not ship, fall back to English.
func Normalize(tag string) string {
	if lang, ok := Match(tag); ok {
		return lang
	}
	return English
}

// Match reports the shipped language for a locale tag. The second result is
// false when the tag is not supported.
func Match(tag string) (string, bool) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	tag = strings.ReplaceAll(tag, "_", "-")
	if i := strings.Index(tag, "."); i >= 0 {
		tag = tag[:i]
	}
	if tag == "" || tag == "c" || tag == "posix" {
		return "", false
	}
	if lang, ok := supported[tag]; ok {
		return lang, true
	}
	if strings.HasPrefix(tag, "en-") {
		return English, true
	}
	if strings.HasPrefix(tag, "zh-hans-") {
		return Chinese, true
	}
	if strings.HasPrefix(tag, "zh-hant-") {
		return ChineseTW, true
	}
	if strings.HasPrefix(tag, "ja-") {
		return Japanese, true
	}
	return "", false
}

// T returns the message for the process locale. Placeholders use {name}.
func T(key string, vars ...string) string {
	return TLang(Locale(), key, vars...)
}

// TLang returns the message for an explicit locale.
func TLang(lang, key string, vars ...string) string {
	loadOnce.Do(load)
	table := catalogs[Normalize(lang)]
	if table == nil {
		table = catalogs[English]
	}
	text, ok := table[key]
	if !ok {
		if lang != English {
			text, ok = catalogs[English][key]
		}
		if !ok {
			return key
		}
	}
	for i := 0; i+1 < len(vars); i += 2 {
		text = strings.ReplaceAll(text, "{"+vars[i]+"}", vars[i+1])
	}
	return text
}

// Keys returns the English key set. Tests use it to compare catalogs.
func Keys() ([]string, error) {
	loadOnce.Do(load)
	if loadErr != nil {
		return nil, loadErr
	}
	out := make([]string, 0, len(catalogs[English]))
	for key := range catalogs[English] {
		out = append(out, key)
	}
	return out, nil
}

// Catalog returns one language table.
func Catalog(lang string) (map[string]string, error) {
	loadOnce.Do(load)
	if loadErr != nil {
		return nil, loadErr
	}
	src := catalogs[Normalize(lang)]
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out, nil
}

func load() {
	catalogs = map[string]map[string]string{}
	for _, name := range []string{English, Chinese, ChineseTW, Japanese} {
		data, err := raw.ReadFile("locales/" + name + ".json")
		if err != nil {
			loadErr = err
			return
		}
		var table map[string]string
		if err := json.Unmarshal(data, &table); err != nil {
			loadErr = err
			return
		}
		catalogs[name] = table
	}
}
