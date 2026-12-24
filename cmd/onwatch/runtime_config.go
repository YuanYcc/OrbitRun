package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func loadRuntimeConfig() (*config.Config, error) {
	var cfg *config.Config
	var err error
	if desktopRun == nil {
		cfg, err = config.Load()
	} else {
		cfg, err = config.LoadDesktop(desktopRun.root)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	if desktopRun != nil {
		desktopRun.configure(cfg)
	}
	return cfg, nil
}

func detectProviderProfiles(cfg *config.Config) []agent.AnthropicAccountProfile {
	// Resolve auth tokens before any banner output so displayed providers
	// match the providers that will actually start.
	preflightLogger := slog.Default()
	if cfg.AnthropicToken == "" {
		if token := api.DetectAnthropicToken(preflightLogger); token != "" {
			cfg.AnthropicToken = token
			cfg.AnthropicAutoToken = true
		}
	}
	if cfg.CodexToken == "" {
		if creds := api.DetectCodexCredentials(preflightLogger); creds != nil && creds.AccessToken != "" {
			cfg.CodexToken = creds.AccessToken
			cfg.CodexAutoToken = true
			if creds.Source == api.CredentialSourceOpenCode {
				cfg.CodexAutoSource = "opencode"
				cfg.OpenCodeEnabled = true
			} else {
				cfg.CodexAutoSource = "codex"
			}
		}
	}

	// If no global Codex token, check if saved profiles exist to bootstrap the provider.
	// This allows Docker containers to start Codex polling from saved profiles alone.
	if !cfg.HasProvider("codex") {
		profilesDir := codexProfilesDirWithDataDir(filepath.Dir(cfg.DBPath))
		if hasSavedCodexProfiles(profilesDir) {
			cfg.CodexHasProfiles = true
			preflightLogger.Info("Codex saved profiles detected, enabling provider", "dir", profilesDir)
		}
	}

	// Anthropic profile accounts: seed <data dir>/anthropic-profiles from
	// ANTHROPIC_TOKEN_<NAME>, then load every profile file. They are polled
	// next to the System default login (or alone, as in Docker).
	anthropicProfilesDir := agent.AnthropicProfilesDir(filepath.Dir(cfg.DBPath))
	agent.SeedAnthropicProfilesFromEnv(anthropicProfilesDir, os.Environ(), preflightLogger)
	anthropicProfiles := agent.LoadAnthropicProfiles(anthropicProfilesDir, preflightLogger)
	cfg.AnthropicHasAccounts = len(anthropicProfiles) > 0

	return anthropicProfiles
}

func detectLocalProviders(cfg *config.Config) {
	preflightLogger := slog.Default()
	// Early Gemini auto-detection for banner display
	if os.Getenv("GEMINI_ENABLED") != "false" && !cfg.GeminiEnabled {
		if creds := api.DetectGeminiCredentials(nil); creds != nil {
			cfg.GeminiEnabled = true
		}
	}

	if cfg.CursorToken == "" {
		if token := api.DetectCursorToken(preflightLogger); token != "" {
			cfg.CursorToken = token
			cfg.CursorAutoToken = true
		}
	}

	// Grok provider auto-detect from ~/.grok/auth.json (or $GROK_HOME). Explicit GROK_TOKEN wins in config.
	if os.Getenv("GROK_ENABLED") != "false" {
		if creds := api.DetectGrokCredentials(preflightLogger); creds != nil && creds.AccessToken != "" {
			if cfg.GrokToken == "" {
				cfg.GrokToken = creds.AccessToken
				cfg.GrokAutoToken = true
			}
			cfg.GrokEnabled = true
		}
	}

	// Kimi Code provider auto-detect from ~/.kimi-code credentials. Explicit KIMI_TOKEN wins.
	kimiEnabledEnv := os.Getenv("KIMI_ENABLED")
	if kimiEnabledEnv == "" {
		kimiEnabledEnv = os.Getenv("KIMI_CODE_ENABLED")
	}
	if kimiEnabledEnv != "false" {
		if creds := api.DetectKimiCredentials(preflightLogger); creds != nil && (creds.AccessToken != "" || creds.RefreshToken != "") {
			if cfg.KimiToken == "" && creds.AccessToken != "" {
				cfg.KimiToken = creds.AccessToken
				cfg.KimiAutoToken = true
			}
			cfg.KimiEnabled = true
		}
	}

	// Muse coding-plan credential resolution from `muse login`. Explicit
	// META_API_KEY wins. Unlike every other auto-detected provider, a Muse poll
	// is a real inference request against the user's own 5h prompt window, so
	// finding credentials resolves the key for an opt-in but never enables
	// tracking on its own.
	if !cfg.MuseDisabled {
		if creds := api.DetectMuseCredentials(preflightLogger); creds != nil && creds.APIKey != "" {
			if cfg.MuseAPIKey == "" {
				cfg.MuseAPIKey = creds.APIKey
				cfg.MuseAutoToken = true
			}
			if cfg.MuseModel == "" {
				cfg.MuseModel = creds.Model
			}
			if !cfg.MuseEnabled {
				preflightLogger.Info("Muse credentials detected but tracking is off - set MUSE_ENABLED=true to opt in (each poll spends one prompt from your 5h window)")
			}
		}
	}

	// Command Code credentials from the Command Code CLI auth file or the pi /
	// OMP agent stores. Explicit COMMAND_CODE_API_KEY wins. Every poll is a
	// read-only billing GET that spends no credits, so a detected key enables
	// tracking directly, matching Grok and Kimi.
	if !cfg.CommandCodeDisabled {
		if creds := api.DetectCommandCodeCredentials(preflightLogger); creds != nil && creds.APIKey != "" {
			if cfg.CommandCodeAPIKey == "" {
				cfg.CommandCodeAPIKey = creds.APIKey
				cfg.CommandCodeAutoToken = true
			}
			cfg.CommandCodeEnabled = true
		}
	}
}

func loadProviderOverrides(db *store.Store, logger *slog.Logger) map[string]map[string]interface{} {
	if db == nil {
		return nil
	}
	raw, err := db.GetSetting("provider_settings")
	if err != nil {
		logger.Warn("Cannot load provider overrides, keeping configuration defaults", "error", err)
		return nil
	}
	var settings map[string]map[string]interface{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &settings); err != nil {
			logger.Warn("Invalid provider overrides, keeping configuration defaults")
			return nil
		}
	}
	return settings
}
