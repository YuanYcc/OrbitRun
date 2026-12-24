package main

import (
	"fmt"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/api"
)

func (p *providerRuntime) registerAgents() {
	cfg, db, logger := p.cfg, p.db, p.logger
	agents, trackers := p.agents, p.trackers
	idleTimeout, notifier, isPollingEnabled := cfg.SessionIdleTimeout, p.notifier, p.pollingEnabled
	agentMgr := agent.NewAgentManager(logger)
	if agents.synthetic != nil {
		agentMgr.RegisterFactory("synthetic", func() (agent.AgentRunner, error) { return agents.synthetic, nil })
	}
	if agents.zai != nil {
		agentMgr.RegisterFactory("zai", func() (agent.AgentRunner, error) { return agents.zai, nil })
	}
	if agents.anthropic != nil || len(agents.anthropicProfiles) > 0 {
		runner := &agent.AnthropicRunner{Logins: agents.anthropicLogins}
		if agents.anthropic != nil {
			runner.Agent = agents.anthropic
		}
		for _, profAg := range agents.anthropicProfiles {
			runner.Profiles = append(runner.Profiles, profAg)
		}
		agentMgr.RegisterFactory("anthropic", func() (agent.AgentRunner, error) { return runner, nil })
	}
	if agents.copilot != nil {
		agentMgr.RegisterFactory("copilot", func() (agent.AgentRunner, error) { return agents.copilot, nil })
	}
	if agents.codex != nil {
		agentMgr.RegisterFactory("codex", func() (agent.AgentRunner, error) { return agents.codex, nil })
	}
	if agents.antigravity != nil {
		agentMgr.RegisterFactory("antigravity", func() (agent.AgentRunner, error) { return agents.antigravity, nil })
	}
	if agents.minimax != nil {
		agentMgr.RegisterFactory("minimax", func() (agent.AgentRunner, error) { return agents.minimax, nil })
	}
	if agents.alibaba != nil {
		agentMgr.RegisterFactory("alibaba", func() (agent.AgentRunner, error) { return agents.alibaba, nil })
	}
	if agents.openrouter != nil {
		agentMgr.RegisterFactory("openrouter", func() (agent.AgentRunner, error) { return agents.openrouter, nil })
	}
	if agents.moonshot != nil {
		agentMgr.RegisterFactory("moonshot", func() (agent.AgentRunner, error) { return agents.moonshot, nil })
	}
	if agents.deepseek != nil {
		agentMgr.RegisterFactory("deepseek", func() (agent.AgentRunner, error) { return agents.deepseek, nil })
	}
	if agents.gemini != nil {
		agentMgr.RegisterFactory("gemini", func() (agent.AgentRunner, error) { return agents.gemini, nil })
	}
	if agents.cursor != nil {
		agentMgr.RegisterFactory("cursor", func() (agent.AgentRunner, error) { return agents.cursor, nil })
	}
	if agents.grok != nil {
		agentMgr.RegisterFactory("grok", func() (agent.AgentRunner, error) { return agents.grok, nil })
	}
	if agents.kimi != nil {
		agentMgr.RegisterFactory("kimi", func() (agent.AgentRunner, error) { return agents.kimi, nil })
	}
	// Mistral, OpenCode and Zenmux have factories that build a fresh
	// agent and client on every start, so they can be restarted at runtime
	// (a saved key or enable flag takes effect without a daemon restart) and
	// never read the mutable shared config. They are registered unconditionally
	// so a provider first enabled from Settings can be started; every other
	// provider shares one instance built at startup and keeps the old behaviour
	// (changes apply on daemon restart). Mistral's config is copied by value at
	// build time (NewMistralAgent already copies), OpenCode's credentials are
	// snapshotted by NewOpenCodeAgent.
	agentMgr.RegisterFactory("mistral", func() (agent.AgentRunner, error) {
		// Snapshot the shared config under its read lock, so a concurrent
		// settings save cannot mutate it mid-copy (the factory reads several
		// fields, and NewMistralAgent copies the whole struct).
		snapshot := cfg.Snapshot()
		if !snapshot.HasProvider("mistral") {
			return nil, fmt.Errorf("mistral: enable it and set credentials in Settings -> Providers")
		}
		mistralAg := agent.NewMistralAgent(db, &snapshot, logger)
		mistralAg.SetNotifier(notifier)
		mistralAg.SetPollingCheck(func() bool { return isPollingEnabled("mistral") })
		return mistralAg, nil
	})
	agentMgr.RegisterFactory("opencode", func() (agent.AgentRunner, error) {
		snapshot := cfg.Snapshot()
		if !snapshot.OpenCodeGoConfigured() {
			// The settings reconcile path logs this as a warning when the user
			// enables the provider without a credential; keep the startup pass
			// quiet for users who never touch OpenCode.
			logger.Debug("OpenCode Go not configured; skipping polling")
			return nil, fmt.Errorf("opencode: set the Usage API Key (or workspace ID + session cookie) in Settings -> Providers -> OpenCode Go")
		}
		var opencodeOpts []api.OpenCodeClientOption
		if snapshot.OpenCodeGoBaseURL != "" {
			opencodeOpts = append(opencodeOpts, api.WithOpenCodeBaseURL(snapshot.OpenCodeGoBaseURL))
		}
		opencodeClient := api.NewOpenCodeClient(logger, opencodeOpts...)
		opencodeSm := agent.NewSessionManager(db, "opencode", idleTimeout, logger)
		ag := agent.NewOpenCodeAgent(opencodeClient, db, trackers.opencode, &snapshot, snapshot.PollInterval, logger, opencodeSm)
		ag.SetNotifier(notifier)
		ag.SetPollingCheck(func() bool { return isPollingEnabled("opencode") })
		return ag, nil
	})
	if agents.ollama != nil {
		agentMgr.RegisterFactory("ollama", func() (agent.AgentRunner, error) { return agents.ollama, nil })
	}
	if agents.muse != nil {
		agentMgr.RegisterFactory("muse", func() (agent.AgentRunner, error) { return agents.muse, nil })
	}
	if agents.commandCode != nil {
		agentMgr.RegisterFactory("commandcode", func() (agent.AgentRunner, error) { return agents.commandCode, nil })
	}

	agentMgr.RegisterFactory("zenmux", func() (agent.AgentRunner, error) {
		snapshot := cfg.Snapshot()
		if !snapshot.HasProvider("zenmux") {
			return nil, fmt.Errorf("zenmux: set a Management API Key in Settings -> Providers")
		}
		ag := agent.NewZenmuxAgent(api.NewZenmuxClient(snapshot.ZenmuxManagementAPIKey), db, snapshot.PollInterval, logger, notifier)
		ag.SetPollingCheck(func() bool { return isPollingEnabled("zenmux") })
		return ag, nil
	})

	if agents.apiIntegrations != nil {
		agentMgr.RegisterFactory("api_integrations", func() (agent.AgentRunner, error) { return agents.apiIntegrations, nil })
	}
	p.manager = agentMgr
}

func (p *providerRuntime) startAgents() {
	agents, agentMgr, logger, isPollingEnabled := p.agents, p.manager, p.logger, p.pollingEnabled
	// Start configured agents through the manager.
	startedAny := false
	for _, providerKey := range []string{"synthetic", "zai", "anthropic", "copilot", "codex", "antigravity", "minimax", "openrouter", "gemini", "cursor", "grok", "kimi", "moonshot", "deepseek", "opencode", "mistral", "ollama", "muse", "commandcode", "zenmux", "alibaba"} {
		if !isPollingEnabled(providerKey) {
			continue
		}
		if err := agentMgr.Start(providerKey); err == nil {
			startedAny = true
		} else {
			logger.Debug("Provider did not start", "provider", providerKey, "error", err)
		}
	}
	if agents.apiIntegrations != nil {
		if err := agentMgr.Start("api_integrations"); err == nil {
			startedAny = true
		} else {
			logger.Warn("Integration ingest did not start", "error", err)
		}
	}
	if !startedAny {
		logger.Info("No agents configured")
	}
}
