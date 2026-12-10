// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"github.com/onllm-dev/onwatch/v2/internal/i18n"
	"net/http"
	"strconv"
	"strings"
)

// Resolve before sending HTML. Slow or blocked JS must not expose the English
// fallback for a browser or desktop profile that already requested Chinese.
func (h *Handler) firstPaint(data map[string]interface{}, r *http.Request, extraLocales ...string) {
	match := func(tag string) (string, bool) {
		tag = strings.TrimSpace(strings.ToLower(tag))
		for _, lang := range extraLocales {
			if tag == lang || strings.HasPrefix(tag, lang+"-") {
				return lang, true
			}
		}
		return i18n.Match(tag)
	}
	selected, _ := data["DesktopLanguage"].(string)
	if selected == "" {
		if c, err := r.Cookie("orbitrun-ui-lang"); err == nil && validUILanguage(c.Value) {
			selected = c.Value
		}
	}
	locale := "en"
	if selected != "" && selected != "auto" {
		if l, ok := match(selected); ok {
			locale = l
		} else {
			locale = i18n.Normalize(selected)
		}
	} else {
		best := 0.
		for _, entry := range strings.Split(r.Header.Get("Accept-Language"), ",") {
			tag, param, _ := strings.Cut(strings.TrimSpace(entry), ";")
			score := 1.
			if param != "" {
				var err error
				score, err = strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(param), "q="), 64)
				if err != nil || score > 1 {
					continue
				}
			}
			if l, ok := match(tag); ok && score > best {
				locale, best = l, score
			}
		}
	}
	if h.desktopUI && h.store != nil {
		if v, err := h.store.GetSetting("desktop_agent_layout"); err == nil {
			data["AgentLayout"] = v
		}
		if v, _ := h.store.GetSetting("desktop_agent_primary"); v == "wallet" || v == "quota" {
			data["AgentPrimary"] = v
		}
	}
	data["UILocale"] = locale
	data["UICatalog"], _ = i18n.Catalog(locale)
}
func uiText(locale any, key string) string { lang, _ := locale.(string); return i18n.TLang(lang, key) }
