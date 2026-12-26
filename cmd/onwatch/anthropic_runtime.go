package main

import (
	"context"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

func (p *providerRuntime) setupAnthropic(clients *providerClients, storedProviders map[string]map[string]interface{}, anthropicProfiles []agent.AnthropicAccountProfile) {
	cfg, db, logger := p.cfg, p.db, p.logger
	agents, trackers := p.agents, p.trackers
	idleTimeout := cfg.SessionIdleTimeout
	// Create Anthropic tracker
	if cfg.HasProvider("anthropic") {
		trackers.anthropic = tracker.NewAnthropicTracker(db, logger)
	}

	if clients.anthropic != nil {
		// Load provider settings from DB (overrides .env)
		if anthSettings, ok := storedProviders["anthropic"]; ok {
			if src, ok := anthSettings["source"].(string); ok && src != "" {
				cfg.AnthropicSource = src
			}
		}

		// ANTHROPIC_SOURCE controls how onWatch gets Anthropic usage data:
		//   "auto"       - statusline when fresh, API polling as fallback (default)
		//   "statusline" - statusline only, no API polling
		//   "api"        - API polling only, no statusline
		anthropicSource := cfg.AnthropicSource
		logger.Info("Anthropic data source configured", "source", anthropicSource)

		// Claude logins in other config dirs (ANTHROPIC_CONFIG_DIRS) get the
		// statusline hook too, so their sessions report like ~/.claude's.
		anthropicConfigDirs := agent.ValidAnthropicConfigDirs(cfg.AnthropicConfigDirs, logger)

		// Set up statusline bridge for "auto" and "statusline" modes
		if anthropicSource == "auto" || anthropicSource == "statusline" {
			agent.SetStatuslineBridgeConfigDirs(anthropicConfigDirs)
			agent.SetupStatuslineBridge(logger)
		} else if len(anthropicConfigDirs) > 0 {
			logger.Warn("ANTHROPIC_CONFIG_DIRS needs ANTHROPIC_SOURCE=auto or statusline; ignored in api mode")
		}

		anthropicSm := agent.NewSessionManager(db, "anthropic", idleTimeout, logger)
		agents.anthropic = agent.NewAnthropicAgent(clients.anthropic, db, trackers.anthropic, cfg.PollInterval, logger, anthropicSm)

		// Enable API polling for "auto" and "api" modes
		if anthropicSource == "auto" || anthropicSource == "api" {
			agents.anthropic.SetTokenRefresh(func() string {
				return api.DetectAnthropicToken(logger)
			})
			agents.anthropic.SetCredentialsRefresh(func() *api.AnthropicCredentials {
				return api.DetectAnthropicCredentials(logger)
			})
		}

		// In "api" mode the router only notices a /login switch in ~/.claude,
		// so each account keeps its own history. That needs the token to be
		// ~/.claude's own, so an explicit ANTHROPIC_TOKEN skips it.
		if anthropicSource == "api" && cfg.AnthropicAutoToken {
			agents.anthropic.SetAccountRouter(agent.NewAnthropicAccountRouter(db, logger))
		}

		// Enable statusline bridge for "auto" and "statusline" modes
		if anthropicSource == "auto" || anthropicSource == "statusline" {
			agents.anthropic.EnableStatuslineBridge()
			// Every Claude login's sessions write the statusline; keep each
			// login's samples on its own account (read-only for non-default).
			anthropicRouter := agent.NewAnthropicAccountRouter(db, logger)
			// An explicit ANTHROPIC_TOKEN polled through the API is that
			// token's account whoever is signed in to ~/.claude; statusline
			// data is always ~/.claude's own login.
			anthropicRouter.SetFollowDefaultLogin(cfg.AnthropicAutoToken || anthropicSource == "statusline")
			agents.anthropic.SetAccountRouter(anthropicRouter)
			agent.RegisterAnthropicConfigDirs(anthropicRouter, anthropicConfigDirs, logger)
			// Quotas only the usage API reports (Weekly Fable on Max) need
			// API polls for those logins too. Their tokens are only read,
			// never refreshed or written; "statusline" mode makes no API
			// calls at all, so this runs in "auto" only.
			if anthropicSource == "auto" {
				loginClient := api.NewAnthropicClient("", logger)
				agents.anthropicLogins = agent.NewAnthropicAccountPoller(anthropicRouter, logger,
					api.ReadAnthropicConfigDirCredentials,
					func(ctx context.Context, token string) (*api.AnthropicQuotaResponse, error) {
						loginClient.SetToken(token)
						return loginClient.FetchQuotas(ctx)
					})
			}
			// In "statusline" mode, disable hybrid API polling since no API
			// credentials are configured. Hybrid only works in "auto" mode.
			// SetAPIPollingDisabled(true) also blocks the stale-statusline
			// fallback so "statusline only" never hits the usage API (issue #82
			// follow-up: headless usage leaves the statusline file stale).
			if anthropicSource == "statusline" {
				agents.anthropic.SetAPIPollCycleInterval(0)
				agents.anthropic.SetAPIPollingDisabled(true)
			}
			// Apply DB-configured cycle interval (overrides default 10)
			if anthSettings, ok := storedProviders["anthropic"]; ok {
				if interval, ok := anthSettings["api_poll_cycle_interval"].(float64); ok && int(interval) > 0 {
					agents.anthropic.SetAPIPollCycleInterval(int(interval))
				}
				if sm, ok := anthSettings["staleness_minutes"].(float64); ok && sm > 0 {
					agents.anthropic.SetStatuslineStaleness(time.Duration(sm) * time.Minute)
				}
				if cc, ok := anthSettings["cc_detection"].(string); ok {
					agents.anthropic.SetCCDetectionEnabled(cc != "off")
				}
			}
		}
	}

	// One agent per Anthropic profile account, each with its own client,
	// tracker and credentials file. A profile holding a token of a Claude
	// login on this machine, or the same tokens as another profile, is
	// skipped: refreshing it would sign that login out or break the other.
	// The same check runs again before every refresh, since an overlap can
	// appear after startup. Local credentials are only read here.
	localAnthropicTokens := func() []string {
		toks := []string{cfg.AnthropicToken}
		if c := api.DetectAnthropicCredentials(logger); c != nil {
			toks = append(toks, c.AccessToken, c.RefreshToken)
		}
		if dirs, err := db.AnthropicConfigDirs(); err == nil {
			for _, dir := range dirs {
				if c, err := api.ReadAnthropicConfigDirCredentials(dir); err == nil && c != nil {
					toks = append(toks, c.AccessToken, c.RefreshToken)
				}
			}
		}
		return toks
	}
	if len(anthropicProfiles) > 0 {
		anthropicProfiles = agent.SkipLocalLoginProfiles(anthropicProfiles, localAnthropicTokens(), logger)
		anthropicProfiles = agent.DropDuplicateAnthropicProfiles(anthropicProfiles, logger)
	}
	for _, prof := range anthropicProfiles {
		profAg, profTr, err := agent.NewAnthropicProfileAgent(prof, db, cfg.PollInterval, logger)
		if err != nil {
			logger.Error("Failed to set up Anthropic profile account", "account", prof.Name, "error", err)
			continue
		}
		profAg.SetRefreshGuard(agent.AnthropicProfileRefreshGuard(prof, anthropicProfiles, localAnthropicTokens, logger))
		agents.anthropicProfiles = append(agents.anthropicProfiles, profAg)
		trackers.anthropicProfiles = append(trackers.anthropicProfiles, profTr)
		logger.Info("Anthropic profile account configured", "account", prof.Name, "account_id", profAg.AccountID())
	}
	if cfg.AnthropicHasAccounts && len(agents.anthropicProfiles) == 0 {
		cfg.WithWrite(func() { cfg.AnthropicHasAccounts = false })
	}
}
