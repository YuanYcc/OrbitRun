package main

import (
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// hasAlibabaAccounts reports whether the database holds an active Alibaba
// account with session cookies, so accounts added from the dashboard start
// polling even when no ALIBABA_* environment variable is set.
func hasAlibabaAccounts(db *store.Store) bool {
	if db == nil {
		return false
	}
	accounts, err := db.QueryActiveProviderAccounts("alibaba")
	if err != nil {
		return false
	}
	for _, acc := range accounts {
		var meta struct {
			Cookies string `json:"cookies"`
		}
		if acc.Metadata == "" || json.Unmarshal([]byte(acc.Metadata), &meta) != nil {
			continue
		}
		if strings.TrimSpace(meta.Cookies) != "" {
			return true
		}
	}
	return false
}

// seedAlibabaDefaultAccount stores cookies from ALIBABA_COOKIES (or
// ALIBABA_COOKIES_FILE) on the default Alibaba account when that account has
// no cookies yet. Cookies already saved from the dashboard are never replaced.
func seedAlibabaDefaultAccount(db *store.Store, cfg *config.Config, logger *slog.Logger) {
	// Keep the raw Netscape export (or Cookie header) so the client can send
	// domain-scoped cookies. Flattening here would break the Zelda gateway.
	cookies := strings.TrimSpace(cfg.AlibabaCookies)
	if cookies == "" && cfg.AlibabaCookiesFile != "" {
		loaded, err := api.LoadAlibabaCookiesFile(cfg.AlibabaCookiesFile)
		if err != nil {
			logger.Warn("failed to load ALIBABA_COOKIES_FILE", "path", cfg.AlibabaCookiesFile, "error", err)
			return
		}
		cookies = loaded
	}
	// Drop cookies for unrelated sites before they are stored in plaintext.
	filtered, err := api.FilterAlibabaCookies(cookies)
	if err != nil {
		logger.Warn("Ignoring Alibaba cookies: no alibabacloud.com cookies found")
		return
	}
	cookies = filtered
	if api.ParseAlibabaCookies(cookies) == "" {
		return
	}

	accounts, err := db.QueryActiveProviderAccounts("alibaba")
	if err != nil {
		logger.Warn("failed to query Alibaba accounts for seeding", "error", err)
		return
	}
	for _, acc := range accounts {
		if acc.Name != "default" {
			continue
		}
		var meta struct {
			Cookies string `json:"cookies"`
		}
		if acc.Metadata != "" {
			if err := json.Unmarshal([]byte(acc.Metadata), &meta); err != nil {
				logger.Warn("Cannot seed Alibaba account with invalid metadata", "account_id", acc.ID)
				return
			}
		}
		if strings.TrimSpace(meta.Cookies) != "" {
			return
		}
		metaJSON, err := json.Marshal(map[string]string{"cookies": cookies, "region": cfg.AlibabaRegion})
		if err != nil {
			logger.Warn("Cannot encode Alibaba account metadata", "account_id", acc.ID)
			return
		}
		if err := db.UpdateProviderAccountMetadata(acc.ID, string(metaJSON)); err != nil {
			logger.Warn("failed to seed default Alibaba account", "error", err)
			return
		}
		logger.Info("Seeded default Alibaba account with configured cookies", "id", acc.ID)
		return
	}
}
