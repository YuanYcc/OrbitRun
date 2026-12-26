package main

import (
	"encoding/json"
	"fmt"
)

func (p *providerRuntime) pollingEnabled(providerKey string) bool {
	v, err := p.db.GetSetting("provider_visibility")
	if err != nil || v == "" {
		return true // default: polling enabled
	}
	var vis map[string]map[string]bool
	if json.Unmarshal([]byte(v), &vis) != nil {
		return true
	}
	if pv, ok := vis[providerKey]; ok {
		if polling, exists := pv["polling"]; exists {
			return polling
		}
	}
	return true
}

// Per-account switches take precedence over the provider-wide value.
// Read on every poll so Settings changes take effect without a restart.
func (p *providerRuntime) accountPollingCheck(provider string) func(int64) bool {
	return func(accountID int64) bool {
		v, err := p.db.GetSetting("provider_visibility")
		if err != nil || v == "" {
			return true
		}
		var vis map[string]interface{}
		if json.Unmarshal([]byte(v), &vis) != nil {
			return true
		}
		for _, key := range []string{fmt.Sprintf("%s:%d", provider, accountID), provider} {
			settings, _ := vis[key].(map[string]interface{})
			if enabled, ok := settings["polling"].(bool); ok {
				return enabled
			}
		}
		return true
	}
}

func (p *providerRuntime) configurePolling() {
	cfg, db, agents := p.cfg, p.db, p.agents
	isPollingEnabled := p.pollingEnabled
	if agents.synthetic != nil {
		agents.synthetic.SetPollingCheck(func() bool { return isPollingEnabled("synthetic") })
	}
	if agents.zai != nil {
		agents.zai.SetPollingCheck(func() bool { return isPollingEnabled("zai") })
	}
	if agents.anthropic != nil {
		agents.anthropic.SetPollingCheck(func() bool { return isPollingEnabled("anthropic") })
		if agents.anthropicLogins != nil {
			agents.anthropicLogins.SetPollingCheck(func() bool { return isPollingEnabled("anthropic") })
		}
		// Auto quota-starter (Beta, issue #162): read fresh from provider_settings
		// each poll so the dashboard toggle needs no restart; falls back to
		// ANTHROPIC_AUTO_START_5H.
		agents.anthropic.SetAutoStartCheck(anthropicAutoStartCheck(cfg, db))
	}
	for _, profAg := range agents.anthropicProfiles {
		profAg.SetPollingCheck(func() bool { return isPollingEnabled("anthropic") })
	}
	if agents.copilot != nil {
		agents.copilot.SetPollingCheck(func() bool { return isPollingEnabled("copilot") })
	}
	if agents.codex != nil {
		agents.codex.SetPollingCheck(func() bool { return isPollingEnabled("codex") })
		// Per-account polling check for Codex multi-account support
		// Uses flat keys like "codex:1", "codex:2" for per-account settings
		agents.codex.SetAccountPollingCheck(p.accountPollingCheck("codex"))
		// Auto quota-starter (Beta): enablement is read fresh from provider_settings
		// each poll, so a dashboard toggle takes effect without a daemon restart.
		// Falls back to the env defaults. The agent fires when it observes a window
		// in the unstarted state (reset countdown pinned at ~the full window).
		agents.codex.SetAutoStartCheck(codexAutoStartCheck(cfg, db))
	}
	if agents.antigravity != nil {
		agents.antigravity.SetPollingCheck(func() bool { return isPollingEnabled("antigravity") })
		// Source preference is read fresh each poll so a settings-UI change
		// (ide/cli/both) takes effect without a daemon restart.
		agents.antigravity.SetSourceCheck(func() string {
			v, err := db.GetSetting("provider_settings")
			if err == nil && v != "" {
				var ps map[string]map[string]interface{}
				if json.Unmarshal([]byte(v), &ps) == nil {
					if ag, ok := ps["antigravity"]; ok {
						if src, ok := ag["source"].(string); ok && src != "" {
							return src
						}
					}
				}
			}
			return cfg.AntigravitySource
		})
	}
	if agents.minimax != nil {
		agents.minimax.SetPollingCheck(func() bool { return isPollingEnabled("minimax") })
		agents.minimax.SetAccountPollingCheck(p.accountPollingCheck("minimax"))
	}
	if agents.alibaba != nil {
		agents.alibaba.SetPollingCheck(func() bool { return isPollingEnabled("alibaba") })
		agents.alibaba.SetAccountPollingCheck(p.accountPollingCheck("alibaba"))
	}
	if agents.openrouter != nil {
		agents.openrouter.SetPollingCheck(func() bool { return isPollingEnabled("openrouter") })
	}
	if agents.moonshot != nil {
		agents.moonshot.SetPollingCheck(func() bool { return isPollingEnabled("moonshot") })
	}
	if agents.deepseek != nil {
		agents.deepseek.SetPollingCheck(func() bool { return isPollingEnabled("deepseek") })
	}
	if agents.gemini != nil {
		agents.gemini.SetPollingCheck(func() bool { return isPollingEnabled("gemini") })
	}
	if agents.cursor != nil {
		agents.cursor.SetPollingCheck(func() bool { return isPollingEnabled("cursor") })
	}
	if agents.grok != nil {
		agents.grok.SetPollingCheck(func() bool { return isPollingEnabled("grok") })
	}
	if agents.kimi != nil {
		agents.kimi.SetPollingCheck(func() bool { return isPollingEnabled("kimi") })
	}
	if agents.ollama != nil {
		agents.ollama.SetPollingCheck(func() bool { return isPollingEnabled("ollama") })
	}
	if agents.muse != nil {
		agents.muse.SetPollingCheck(func() bool { return isPollingEnabled("muse") })
	}
	if agents.commandCode != nil {
		agents.commandCode.SetPollingCheck(func() bool { return isPollingEnabled("commandcode") })
	}
}
