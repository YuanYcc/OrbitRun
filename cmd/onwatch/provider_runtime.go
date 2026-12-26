package main

import (
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

type providerTrackers struct {
	synthetic         *tracker.Tracker
	opencode          *tracker.OpenCodeTracker
	zai               *tracker.ZaiTracker
	anthropic         *tracker.AnthropicTracker
	anthropicProfiles []*tracker.AnthropicTracker
	copilot           *tracker.CopilotTracker
	codex             *tracker.CodexTracker
	antigravity       *tracker.AntigravityTracker
	minimax           *tracker.MiniMaxTracker
	alibaba           *tracker.AlibabaTracker
	openrouter        *tracker.OpenRouterTracker
	moonshot          *tracker.MoonshotTracker
	deepseek          *tracker.DeepSeekTracker
	gemini            *tracker.GeminiTracker
	cursor            *tracker.CursorTracker
	grok              *tracker.GrokTracker
	kimi              *tracker.KimiTracker
	ollama            *tracker.OllamaTracker
	muse              *tracker.MuseTracker
	commandCode       *tracker.CommandCodeTracker
}

type providerAgents struct {
	synthetic         *agent.Agent
	zai               *agent.ZaiAgent
	anthropic         *agent.AnthropicAgent
	anthropicLogins   *agent.AnthropicAccountPoller
	anthropicProfiles []*agent.AnthropicAgent
	copilot           *agent.CopilotAgent
	codex             *agent.CodexAgentManager
	antigravity       *agent.AntigravityAgent
	minimax           *agent.MiniMaxAgentManager
	alibaba           *agent.AlibabaAgentManager
	openrouter        *agent.OpenRouterAgent
	moonshot          *agent.MoonshotAgent
	deepseek          *agent.DeepSeekAgent
	gemini            *agent.GeminiAgent
	cursor            *agent.CursorAgent
	grok              *agent.GrokAgent
	kimi              *agent.KimiAgent
	ollama            *agent.OllamaAgent
	muse              *agent.MuseAgent
	commandCode       *agent.CommandCodeAgent
	apiIntegrations   *agent.APIIntegrationsIngestAgent
}

// providerRuntime owns one dashboard's provider set. All factories and
// HTTP handlers must use the same trackers, notification engine and manager.
type providerRuntime struct {
	cfg      *config.Config
	db       *store.Store
	logger   *slog.Logger
	agents   *providerAgents
	trackers *providerTrackers
	notifier *notify.NotificationEngine
	manager  *agent.AgentManager
}

func newProviderRuntime(cfg *config.Config, db *store.Store, logger *slog.Logger, profiles []agent.AnthropicAccountProfile) *providerRuntime {
	p := &providerRuntime{cfg: cfg, db: db, logger: logger, agents: &providerAgents{}, trackers: &providerTrackers{}}
	clients := newProviderClients(cfg, db, logger)
	storedProviders := loadProviderOverrides(db, logger)
	p.setupPrimary(clients)
	p.setupAnthropic(clients, storedProviders, profiles)
	p.setupAccounts(clients, storedProviders)
	p.setupTrackers()
	p.setupAgents(clients)
	p.notifier = newNotifier(cfg, db, logger)
	p.agents.setNotifier(p.notifier)
	p.configurePolling()
	p.configureResetNotifications()
	p.registerAgents()
	return p
}

func (p *providerRuntime) setupPrimary(clients *providerClients) {
	cfg, db, logger := p.cfg, p.db, p.logger
	agents, trackers := p.agents, p.trackers
	// Create components
	trackers.synthetic = tracker.New(db, logger)

	// Create agents with usage-based session managers
	idleTimeout := cfg.SessionIdleTimeout

	if clients.synthetic != nil {
		sm := agent.NewSessionManager(db, "synthetic", idleTimeout, logger)
		agents.synthetic = agent.New(clients.synthetic, db, trackers.synthetic, cfg.PollInterval, logger, sm)
	}

	// Create Z.ai tracker
	if cfg.HasProvider("zai") {
		trackers.zai = tracker.NewZaiTracker(db, logger)
	}

	if clients.zai != nil {
		zaiSm := agent.NewSessionManager(db, "zai", idleTimeout, logger)
		agents.zai = agent.NewZaiAgent(clients.zai, db, trackers.zai, cfg.PollInterval, logger, zaiSm)
	}
}

func (p *providerRuntime) setupAccounts(clients *providerClients, storedProviders map[string]map[string]interface{}) {
	cfg, db, logger := p.cfg, p.db, p.logger
	agents, trackers := p.agents, p.trackers
	idleTimeout := cfg.SessionIdleTimeout
	// Create Copilot tracker
	if cfg.HasProvider("copilot") {
		trackers.copilot = tracker.NewCopilotTracker(db, logger)
	}

	if clients.copilot != nil {
		copilotSm := agent.NewSessionManager(db, "copilot", idleTimeout, logger)
		agents.copilot = agent.NewCopilotAgent(clients.copilot, db, trackers.copilot, cfg.PollInterval, logger, copilotSm)
	}

	// Create Codex tracker
	if cfg.HasProvider("codex") {
		trackers.codex = tracker.NewCodexTracker(db, logger)
	}

	// Create Codex agent manager for multi-account support
	if cfg.HasProvider("codex") {
		agents.codex = agent.NewCodexAgentManager(db, trackers.codex, cfg.PollInterval, logger)
		agents.codex.SetProfilesDir(codexProfilesDirWithDataDir(filepath.Dir(cfg.DBPath)))
		// Override profiles dir from DB if configured via UI
		if s := storedProviders["codex"]; s != nil {
			if dir, _ := s["profiles_dir"].(string); dir != "" {
				agents.codex.SetProfilesDir(dir)
				logger.Info("Codex profiles directory overridden from UI", "dir", dir)
			}
		}
	}
}

func (p *providerRuntime) setupTrackers() {
	cfg, db, logger := p.cfg, p.db, p.logger
	trackers := p.trackers
	// Create Antigravity tracker
	if cfg.HasProvider("antigravity") {
		trackers.antigravity = tracker.NewAntigravityTracker(db, logger)
	}

	if cfg.HasProvider("minimax") {
		trackers.minimax = tracker.NewMiniMaxTracker(db, logger)
	}

	// Alibaba accounts can live only in the database (added from the dashboard),
	// so start the tracker and manager for those too. Marking the provider
	// enabled makes the dashboard, menubar and API list it.
	if !cfg.HasProvider("alibaba") && !cfg.AlibabaDisabled && hasAlibabaAccounts(db) {
		cfg.WithWrite(func() { cfg.AlibabaEnabled = true })
	}
	if cfg.HasProvider("alibaba") {
		trackers.alibaba = tracker.NewAlibabaTracker(db, logger)
	}

	if cfg.HasProvider("openrouter") {
		trackers.openrouter = tracker.NewOpenRouterTracker(db, logger)
	}

	if cfg.HasProvider("moonshot") {
		trackers.moonshot = tracker.NewMoonshotTracker(db, logger)
	}

	if cfg.HasProvider("deepseek") {
		trackers.deepseek = tracker.NewDeepSeekTracker(db, logger)
	}

	if cfg.HasProvider("gemini") {
		trackers.gemini = tracker.NewGeminiTracker(db, logger)
	}

	if cfg.HasProvider("cursor") {
		trackers.cursor = tracker.NewCursorTracker(db, logger)
	}

	if cfg.HasProvider("grok") {
		trackers.grok = tracker.NewGrokTracker(db, logger)
	}

	if cfg.HasProvider("kimi") {
		trackers.kimi = tracker.NewKimiTracker(db, logger)
	}
	// Always constructed: OpenCode can be enabled at runtime from Settings, so
	// the tracker and its agent factory must exist even when no key is set at
	// startup.
	trackers.opencode = tracker.NewOpenCodeTracker(db, logger)
	if cfg.HasProvider("ollama") {
		trackers.ollama = tracker.NewOllamaTracker(db, logger)
	}
	if cfg.HasProvider("muse") {
		trackers.muse = tracker.NewMuseTracker(db, logger)
	}
	if cfg.HasProvider("commandcode") {
		trackers.commandCode = tracker.NewCommandCodeTracker(db, logger)
	}
}

func (p *providerRuntime) setupAgents(clients *providerClients) {
	cfg, db, logger := p.cfg, p.db, p.logger
	agents, trackers := p.agents, p.trackers
	idleTimeout := cfg.SessionIdleTimeout
	if clients.antigravity != nil {
		antigravitySm := agent.NewSessionManager(db, "antigravity", idleTimeout, logger)
		agents.antigravity = agent.NewAntigravityAgent(clients.antigravity, db, trackers.antigravity, cfg.PollInterval, logger, antigravitySm)
	}

	// Create MiniMax agent manager for multi-account support.
	// If a legacy MINIMAX_API_KEY is configured, seed the default account metadata.
	if cfg.HasProvider("minimax") || trackers.minimax != nil {
		agents.minimax = agent.NewMiniMaxAgentManager(db, trackers.minimax, cfg.PollInterval, logger)
		agents.minimax.SetRegion(cfg.MiniMaxRegion)
		// Seed the default account with the legacy API key if it has no metadata yet
		if cfg.MiniMaxAPIKey != "" {
			if accounts, err := db.QueryActiveProviderAccounts("minimax"); err == nil {
				for _, acc := range accounts {
					if acc.Name == "default" && (acc.Metadata == "" || acc.Metadata == "{}") {
						meta := fmt.Sprintf(`{"api_key":%q,"region":%q}`, cfg.MiniMaxAPIKey, cfg.MiniMaxRegion)
						if err := db.UpdateProviderAccountMetadata(acc.ID, meta); err != nil {
							logger.Warn("Failed to seed MiniMax account", "id", acc.ID, "error", err)
							break
						}
						logger.Info("Seeded default MiniMax account with legacy API key", "id", acc.ID)
						break
					}
				}
			}
		}
	}

	// Create Alibaba agent manager for multi-account support. Cookies from
	// ALIBABA_COOKIES / ALIBABA_COOKIES_FILE seed the default account.
	if cfg.HasProvider("alibaba") || trackers.alibaba != nil {
		agents.alibaba = agent.NewAlibabaAgentManager(db, trackers.alibaba, cfg.PollInterval, logger)
		agents.alibaba.SetRegion(cfg.AlibabaRegion)
		seedAlibabaDefaultAccount(db, cfg, logger)
	}

	if clients.openrouter != nil {
		openrouterSm := agent.NewSessionManager(db, "openrouter", idleTimeout, logger)
		agents.openrouter = agent.NewOpenRouterAgent(clients.openrouter, db, trackers.openrouter, cfg.PollInterval, logger, openrouterSm)
	}

	if clients.moonshot != nil {
		moonshotSm := agent.NewSessionManager(db, "moonshot", idleTimeout, logger)
		agents.moonshot = agent.NewMoonshotAgent(clients.moonshot, db, trackers.moonshot, cfg.PollInterval, logger, moonshotSm)
	}

	if clients.deepseek != nil {
		deepseekSm := agent.NewSessionManager(db, "deepseek", idleTimeout, logger)
		agents.deepseek = agent.NewDeepSeekAgent(clients.deepseek, db, trackers.deepseek, cfg.PollInterval, logger, deepseekSm)
	}

	if clients.gemini != nil {
		geminiSm := agent.NewSessionManager(db, "gemini", idleTimeout, logger)
		agents.gemini = agent.NewGeminiAgent(clients.gemini, db, trackers.gemini, cfg.PollInterval, logger, geminiSm)
		agents.gemini.SetCredentialsRefresh(func() *api.GeminiCredentials {
			return api.DetectGeminiCredentials(logger, db)
		})
		agents.gemini.SetClientCredentials(api.DetectGeminiClientCredentials())
	}

	if clients.cursor != nil {
		cursorSm := agent.NewSessionManager(db, "cursor", idleTimeout, logger)
		agents.cursor = agent.NewCursorAgent(clients.cursor, db, trackers.cursor, cfg.PollInterval, logger, cursorSm)
		agents.cursor.SetTokenRefresh(func() string {
			return api.DetectCursorToken(logger)
		})
		agents.cursor.SetCredentialsRefresh(func() *api.CursorCredentials {
			return api.DetectCursorCredentials(logger)
		})
		agents.cursor.SetTokenSave(func(accessToken, refreshToken, source, previousRefreshToken string) error {
			return api.WriteCursorCredentials(accessToken, refreshToken, source, previousRefreshToken)
		})
	}

	if clients.grok != nil {
		grokSm := agent.NewSessionManager(db, "grok", idleTimeout, logger)
		agents.grok = agent.NewGrokAgent(clients.grok, db, trackers.grok, cfg.PollInterval, logger, grokSm)
	}

	if clients.kimi != nil {
		kimiSm := agent.NewSessionManager(db, "kimi", idleTimeout, logger)
		agents.kimi = agent.NewKimiAgent(clients.kimi, db, trackers.kimi, cfg.PollInterval, logger, kimiSm)
	}
	if cfg.HasProvider("ollama") {
		ollamaClient := api.NewOllamaClient(cfg.OllamaAPIKey, logger, api.WithOllamaMonthlyLimit(cfg.OllamaMonthlyLimit), api.WithOllamaResetDay(cfg.OllamaResetDay))
		ollamaSm := agent.NewSessionManager(db, "ollama", idleTimeout, logger)
		agents.ollama = agent.NewOllamaAgent(ollamaClient, db, trackers.ollama, cfg, cfg.PollInterval, logger, ollamaSm)
		logger.Info("Ollama API client configured")
	}
	if clients.muse != nil {
		museSm := agent.NewSessionManager(db, "muse", idleTimeout, logger)
		agents.muse = agent.NewMuseAgent(clients.muse, db, trackers.muse, cfg.PollInterval, logger, museSm)
	}
	if clients.commandCode != nil {
		commandCodeSm := agent.NewSessionManager(db, "commandcode", idleTimeout, logger)
		agents.commandCode = agent.NewCommandCodeAgent(clients.commandCode, db, trackers.commandCode, cfg.PollInterval, logger, commandCodeSm)
	}

	if cfg.APIIntegrationsEnabled {
		agents.apiIntegrations = agent.NewAPIIntegrationsIngestAgent(db, cfg.APIIntegrationsDir, cfg.APIIntegrationsRetention, logger)
	}
}
