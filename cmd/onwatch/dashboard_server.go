package main

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/agent"
	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/update"
	"github.com/onllm-dev/onwatch/v2/internal/web"
)

func (p *providerRuntime) dashboardHandler() *web.Handler {
	cfg, db, logger := p.cfg, p.db, p.logger
	agents, trackers := p.agents, p.trackers
	notifier := p.notifier
	// One in-memory registry of last-poll outcome classes (network, auth,
	// rate_limit, ...) so a stale menubar card can say why. Agents publish to
	// the process-wide instance; the handler reads the same one.
	pollStatus := agent.NewPollStatusRegistry()
	agent.SetPollStatusRegistry(pollStatus)

	handler := web.NewHandler(db, trackers.synthetic, logger, nil, cfg, trackers.zai)
	handler.SetPollStatusRegistry(pollStatus)
	handler.SetVersion(version)
	handler.SetNotifier(notifier)
	if trackers.anthropic != nil {
		handler.SetAnthropicTracker(trackers.anthropic)
	}
	if trackers.copilot != nil {
		handler.SetCopilotTracker(trackers.copilot)
	}
	if trackers.codex != nil {
		handler.SetCodexTracker(trackers.codex)
	}
	if agents.codex != nil {
		handler.SetCodexRefresher(agents.codex)
	}
	if trackers.antigravity != nil {
		handler.SetAntigravityTracker(trackers.antigravity)
	}
	if trackers.minimax != nil {
		handler.SetMiniMaxTracker(trackers.minimax)
	}
	if trackers.alibaba != nil {
		handler.SetAlibabaTracker(trackers.alibaba)
	}
	if trackers.openrouter != nil {
		handler.SetOpenRouterTracker(trackers.openrouter)
	}
	if trackers.moonshot != nil {
		handler.SetMoonshotTracker(trackers.moonshot)
	}
	if trackers.deepseek != nil {
		handler.SetDeepSeekTracker(trackers.deepseek)
	}
	if trackers.gemini != nil {
		handler.SetGeminiTracker(trackers.gemini)
	}
	if trackers.cursor != nil {
		handler.SetCursorTracker(trackers.cursor)
	}
	if trackers.grok != nil {
		handler.SetGrokTracker(trackers.grok)
	}
	if trackers.kimi != nil {
		handler.SetKimiTracker(trackers.kimi)
	}
	if trackers.opencode != nil {
		handler.SetOpenCodeTracker(trackers.opencode)
	}
	if trackers.ollama != nil {
		handler.SetOllamaTracker(trackers.ollama)
	}
	if trackers.muse != nil {
		handler.SetMuseTracker(trackers.muse)
	}
	if trackers.commandCode != nil {
		handler.SetCommandCodeTracker(trackers.commandCode)
	}
	handler.SetAgentManager(p.manager)
	if agents.minimax != nil {
		handler.SetMiniMaxAgentManager(agents.minimax)
	}
	if agents.alibaba != nil {
		handler.SetAlibabaAgentManager(agents.alibaba)
	}
	if agents.codex != nil {
		handler.SetCodexPauseReporter(agents.codex)
	}
	updater := update.NewUpdater(version, logger)
	handler.SetUpdater(updater)

	return handler
}

func newDashboardServer(cfg *config.Config, handler *web.Handler, logger *slog.Logger) (*web.Server, *web.LoginRateLimiter, error) {
	// Create login rate limiter for brute force protection
	loginRateLimiter := web.NewLoginRateLimiter(1000)
	handler.SetRateLimiter(loginRateLimiter)

	// The login rate limiter keys on the client IP. X-Forwarded-For/X-Real-Ip
	// are honored only from loopback or ONWATCH_TRUSTED_PROXY_CIDRS peers, in
	// either auth mode. An invalid list trusts no remote proxy (fail closed).
	if len(cfg.TrustedProxyCIDRs) > 0 {
		if nets, err := config.ParseTrustedProxyCIDRs(cfg.TrustedProxyCIDRs); err != nil {
			logger.Warn("ignoring invalid ONWATCH_TRUSTED_PROXY_CIDRS for client IP detection", "error", err)
		} else {
			web.SetTrustedProxyNetworks(nets)
		}
	}

	// Trusted reverse-proxy auth mode (issue #83): validated at config load,
	// re-checked here so a parse failure can never silently disable auth.
	var trustedProxy *web.TrustedProxyAuth
	if cfg.AuthMode == config.AuthModeTrustedProxy {
		nets, err := config.ParseTrustedProxyCIDRs(cfg.TrustedProxyCIDRs)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid trusted proxy configuration: %w", err)
		}
		trustedProxy = web.NewTrustedProxyAuth(nets, cfg.TrustedUserHeader)
		if trustedProxy == nil {
			return nil, nil, errors.New("trusted_proxy auth mode requires ONWATCH_TRUSTED_PROXY_CIDRS and ONWATCH_TRUSTED_USER_HEADER")
		}
		logger.Info("dashboard auth mode: trusted_proxy",
			"trusted_cidrs", strings.Join(cfg.TrustedProxyCIDRs, ","),
			"user_header", cfg.TrustedUserHeader)
	}

	server := web.NewServer(cfg.Port, handler, logger, cfg.AdminUser, cfg.AdminPassHash, cfg.Host, cfg.BasePath, cfg.MetricsToken, trustedProxy)

	return server, loginRateLimiter, nil
}
