package main

import (
	"log/slog"
	"os"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

type providerClients struct {
	synthetic   *api.Client
	zai         *api.ZaiClient
	anthropic   *api.AnthropicClient
	copilot     *api.CopilotClient
	antigravity *api.AntigravityClient
	openrouter  *api.OpenRouterClient
	moonshot    *api.MoonshotClient
	deepseek    *api.DeepSeekClient
	gemini      *api.GeminiClient
	cursor      *api.CursorClient
	grok        *api.GrokClient
	muse        *api.MuseClient
	commandCode *api.CommandCodeClient
	kimi        *api.KimiClient
}

func newProviderClients(cfg *config.Config, db *store.Store, logger *slog.Logger) *providerClients {
	clients := &providerClients{}

	if cfg.HasProvider("synthetic") {
		clients.synthetic = api.NewClient(cfg.SyntheticAPIKey, logger)
		logger.Info("Synthetic API client configured")
	}

	if cfg.HasProvider("zai") {
		zaiBaseURL := cfg.ZaiBaseURL + "/monitor/usage/quota/limit"
		clients.zai = api.NewZaiClient(cfg.ZaiAPIKey, logger, api.WithZaiBaseURL(zaiBaseURL))
		logger.Info("Z.ai API client configured", "base_url", cfg.ZaiBaseURL, "region", cfg.ZaiRegion)
	}

	if cfg.AnthropicToken != "" {
		clients.anthropic = api.NewAnthropicClient(cfg.AnthropicToken, logger)
		logger.Info("Anthropic API client configured")
	}

	if cfg.HasProvider("copilot") {
		clients.copilot = api.NewCopilotClient(cfg.CopilotToken, logger)
		logger.Info("Copilot API client configured")
	}

	// Codex and MiniMax create clients per account in their managers.
	if cfg.HasProvider("antigravity") {
		if cfg.AntigravityBaseURL != "" {
			// Manual configuration (Docker mode)
			conn := &api.AntigravityConnection{
				BaseURL:   cfg.AntigravityBaseURL,
				CSRFToken: cfg.AntigravityCSRFToken,
				Protocol:  "https",
			}
			clients.antigravity = api.NewAntigravityClient(logger, api.WithAntigravityConnection(conn))
			logger.Info("Antigravity API client configured (manual)", "baseURL", cfg.AntigravityBaseURL)
		} else {
			// Auto-detection mode
			clients.antigravity = api.NewAntigravityClient(logger)
			logger.Info("Antigravity API client configured (auto-detect)")
		}
	}

	if cfg.HasProvider("openrouter") {
		clients.openrouter = api.NewOpenRouterClient(cfg.OpenRouterAPIKey, logger)
		logger.Info("OpenRouter API client configured")
	}

	if cfg.HasProvider("moonshot") {
		var moonshotOpts []api.MoonshotOption
		if cfg.MoonshotBaseURL != "" {
			moonshotOpts = append(moonshotOpts, api.WithMoonshotBaseURL(strings.TrimRight(cfg.MoonshotBaseURL, "/")))
		}
		clients.moonshot = api.NewMoonshotClient(cfg.MoonshotAPIKey, logger, moonshotOpts...)
		logger.Info("Moonshot API client configured", "base_url_override", cfg.MoonshotBaseURL != "")
	}

	if cfg.HasProvider("deepseek") {
		var deepseekOpts []api.DeepSeekOption
		if cfg.DeepSeekBaseURL != "" {
			deepseekOpts = append(deepseekOpts, api.WithDeepSeekBaseURL(strings.TrimRight(cfg.DeepSeekBaseURL, "/")))
		}
		clients.deepseek = api.NewDeepSeekClient(cfg.DeepSeekAPIKey, logger, deepseekOpts...)
		logger.Info("DeepSeek API client configured", "base_url_override", cfg.DeepSeekBaseURL != "")
	}

	// Gemini provider - env vars or auto-detect from ~/.gemini/oauth_creds.json
	if os.Getenv("GEMINI_ENABLED") != "false" {
		geminiCreds := api.DetectGeminiCredentials(logger, db)
		if geminiCreds != nil {
			cfg.GeminiEnabled = true
			cfg.GeminiAutoToken = true
			token := geminiCreds.AccessToken
			// If only refresh token available (no access token), agent will refresh on first poll
			if token == "" && geminiCreds.RefreshToken != "" {
				token = "pending-refresh"
			}
			if token != "" {
				clients.gemini = api.NewGeminiClient(token, logger)
				source := "auto-detected"
				if os.Getenv("GEMINI_REFRESH_TOKEN") != "" || os.Getenv("GEMINI_ACCESS_TOKEN") != "" {
					source = "environment variables"
				}
				logger.Info("Gemini API client configured", "source", source)
			}
		}
	}

	if cfg.HasProvider("cursor") {
		clients.cursor = api.NewCursorClient(cfg.CursorToken, logger)
		logger.Info("Cursor API client configured")
	}

	if cfg.HasProvider("grok") {
		clients.grok = api.NewGrokClient(cfg.GrokToken, logger)
		logger.Info("Grok API client configured")
	}

	if cfg.HasProvider("muse") && strings.TrimSpace(cfg.MuseAPIKey) == "" {
		// MUSE_ENABLED alone is enough for HasProvider, and the setup wizard
		// writes it whenever the user picks auto-detect. If preflight
		// detection then found nothing (no keychain item, or the approval
		// dialog timed out), polling with an empty key would log an error
		// every interval forever and still show an empty tab.
		logger.Warn("Muse enabled but no API key resolved; skipping Muse polling (run `muse login` or set META_API_KEY)")
	} else if cfg.HasProvider("muse") {
		museModel := cfg.MuseModel
		if museModel == "" {
			museModel = api.ResolveMuseModel()
		}
		museOpts := []api.MuseClientOption{}
		if cfg.MuseBaseURL != "" {
			museOpts = append(museOpts, api.WithMuseBaseURL(cfg.MuseBaseURL))
		}
		clients.muse = api.NewMuseClient(cfg.MuseAPIKey, museModel, logger, museOpts...)
		logger.Info("Muse API client configured", "auto_token", cfg.MuseAutoToken, "model", museModel,
			"base_url_override", cfg.MuseBaseURL != "")
	}

	if cfg.HasProvider("commandcode") && strings.TrimSpace(cfg.CommandCodeAPIKey) == "" {
		// COMMANDCODE_ENABLED=true alone is enough for HasProvider. Polling
		// with an empty key would log a 401 every interval forever, so the
		// client is skipped and the tab shows nothing until a key resolves.
		logger.Warn("Command Code enabled but no API key resolved; skipping polling (set COMMAND_CODE_API_KEY or log in with the cmd CLI binary)")
	} else if cfg.HasProvider("commandcode") {
		commandCodeOpts := []api.CommandCodeClientOption{}
		if cfg.CommandCodeBaseURL != "" {
			commandCodeOpts = append(commandCodeOpts, api.WithCommandCodeBaseURL(cfg.CommandCodeBaseURL))
		}
		clients.commandCode = api.NewCommandCodeClient(cfg.CommandCodeAPIKey, logger, commandCodeOpts...)
		logger.Info("Command Code API client configured",
			"auto_token", cfg.CommandCodeAutoToken,
			"base_url_override", cfg.CommandCodeBaseURL != "")
	}

	if cfg.HasProvider("kimi") {
		// Auto-detected OAuth access tokens expire quickly (~15m). Never freeze
		// them as a static client token — that skips disk re-read + refresh and
		// produces permanent 401s after the first expiry (kimi-code store only).
		// Only explicit KIMI_TOKEN / KIMI_CODE_TOKEN (Docker/CI) use staticToken.
		kimiToken := ""
		if !cfg.KimiAutoToken {
			kimiToken = cfg.KimiToken
		}
		clients.kimi = api.NewKimiClient(kimiToken, logger)
		logger.Info("Kimi Code API client configured",
			"auto_token", cfg.KimiAutoToken,
			"static_token", kimiToken != "",
		)
	}

	return clients
}
