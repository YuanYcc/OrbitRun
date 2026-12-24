package main

import (
	"fmt"
	"log/slog"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/notify"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func newNotifier(cfg *config.Config, db *store.Store, logger *slog.Logger) *notify.NotificationEngine {
	notifier := notify.New(db, logger)
	notifier.SetEncryptionKey(deriveEncryptionKey(cfg.AdminPassHash))
	notifier.SetLegacyEncryptionKey(deriveLegacyEncryptionKey(cfg.AdminPassHash))
	notifier.Reload()
	notifier.ConfigureSMTP()
	notifier.ConfigurePush()
	notifier.ConfigureWebhook()

	return notifier
}

func (agents *providerAgents) setNotifier(notifier *notify.NotificationEngine) {
	if agents.synthetic != nil {
		agents.synthetic.SetNotifier(notifier)
	}
	if agents.zai != nil {
		agents.zai.SetNotifier(notifier)
	}
	if agents.anthropic != nil {
		agents.anthropic.SetNotifier(notifier)
	}
	if agents.anthropicLogins != nil {
		agents.anthropicLogins.SetNotifier(notifier)
	}
	for _, profAg := range agents.anthropicProfiles {
		profAg.SetNotifier(notifier)
	}
	if agents.copilot != nil {
		agents.copilot.SetNotifier(notifier)
	}
	if agents.codex != nil {
		agents.codex.SetNotifier(notifier)
	}
	if agents.antigravity != nil {
		agents.antigravity.SetNotifier(notifier)
	}
	if agents.minimax != nil {
		agents.minimax.SetNotifier(notifier)
	}
	if agents.alibaba != nil {
		agents.alibaba.SetNotifier(notifier)
	}
	if agents.openrouter != nil {
		agents.openrouter.SetNotifier(notifier)
	}
	if agents.moonshot != nil {
		agents.moonshot.SetNotifier(notifier)
	}
	if agents.deepseek != nil {
		agents.deepseek.SetNotifier(notifier)
	}
	if agents.gemini != nil {
		agents.gemini.SetNotifier(notifier)
	}
	if agents.cursor != nil {
		agents.cursor.SetNotifier(notifier)
	}
	if agents.grok != nil {
		agents.grok.SetNotifier(notifier)
	}
	if agents.kimi != nil {
		agents.kimi.SetNotifier(notifier)
	}
	if agents.ollama != nil {
		agents.ollama.SetNotifier(notifier)
	}
	if agents.muse != nil {
		agents.muse.SetNotifier(notifier)
	}
	if agents.commandCode != nil {
		agents.commandCode.SetNotifier(notifier)
	}
}

func (p *providerRuntime) configureResetNotifications() {
	agents, trackers, notifier := p.agents, p.trackers, p.notifier
	trackers.synthetic.SetOnReset(func(quotaName string) {
		notifier.Check(notify.QuotaStatus{Provider: "synthetic", QuotaKey: quotaName, ResetOccurred: true})
	})
	if trackers.zai != nil {
		trackers.zai.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "zai", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.anthropic != nil {
		trackers.anthropic.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "anthropic", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	for i, profTr := range trackers.anthropicProfiles {
		accountKey := fmt.Sprint(agents.anthropicProfiles[i].AccountID())
		label := agents.anthropicProfiles[i].AccountLabel()
		profTr.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "anthropic", QuotaKey: quotaName, AccountID: accountKey, AccountLabel: label, ResetOccurred: true})
		})
	}
	if trackers.copilot != nil {
		trackers.copilot.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "copilot", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.codex != nil {
		trackers.codex.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "codex", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.antigravity != nil {
		trackers.antigravity.SetOnReset(func(modelID string) {
			notifier.Check(notify.QuotaStatus{Provider: "antigravity", QuotaKey: modelID, ResetOccurred: true})
		})
	}
	if trackers.minimax != nil {
		trackers.minimax.SetOnReset(func(modelName string) {
			notifier.Check(notify.QuotaStatus{Provider: "minimax", QuotaKey: modelName, ResetOccurred: true})
		})
	}
	if trackers.alibaba != nil {
		trackers.alibaba.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "alibaba", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.openrouter != nil {
		trackers.openrouter.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "openrouter", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.moonshot != nil {
		trackers.moonshot.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "moonshot", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.deepseek != nil {
		trackers.deepseek.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "deepseek", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.gemini != nil {
		trackers.gemini.SetOnReset(func(modelID string) {
			notifier.Check(notify.QuotaStatus{Provider: "gemini", QuotaKey: modelID, ResetOccurred: true})
		})
	}
	if trackers.cursor != nil {
		trackers.cursor.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "cursor", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.grok != nil {
		trackers.grok.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "grok", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.kimi != nil {
		trackers.kimi.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "kimi", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.opencode != nil {
		trackers.opencode.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "opencode", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.ollama != nil {
		trackers.ollama.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "ollama", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.muse != nil {
		trackers.muse.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "muse", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
	if trackers.commandCode != nil {
		trackers.commandCode.SetOnReset(func(quotaName string) {
			notifier.Check(notify.QuotaStatus{Provider: "commandcode", QuotaKey: quotaName, ResetOccurred: true})
		})
	}
}
