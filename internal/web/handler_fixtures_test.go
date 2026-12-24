package web

import (
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/config"
)

func testMiniMaxNonSharedSnapshot(capturedAt time.Time, usedA, usedB int) *api.MiniMaxSnapshot {
	totalA := 1500
	totalB := 900
	remainA := totalA - usedA
	remainB := totalB - usedB
	resetAt := capturedAt.Add(3 * time.Hour)
	windowStart := capturedAt.Add(-1 * time.Hour)
	windowEnd := resetAt

	return &api.MiniMaxSnapshot{
		CapturedAt: capturedAt,
		Models: []api.MiniMaxModelQuota{
			{
				ModelName:      "MiniMax-M2",
				Total:          totalA,
				Used:           usedA,
				Remain:         remainA,
				UsedPercent:    float64(usedA) / float64(totalA) * 100,
				ResetAt:        &resetAt,
				WindowStart:    &windowStart,
				WindowEnd:      &windowEnd,
				TimeUntilReset: 3 * time.Hour,
			},
			{
				ModelName:      "MiniMax-M2.1",
				Total:          totalB,
				Used:           usedB,
				Remain:         remainB,
				UsedPercent:    float64(usedB) / float64(totalB) * 100,
				ResetAt:        &resetAt,
				WindowStart:    &windowStart,
				WindowEnd:      &windowEnd,
				TimeUntilReset: 3 * time.Hour,
			},
		},
	}
}

func testMiniMaxSingleModelSnapshot(capturedAt time.Time, used int) *api.MiniMaxSnapshot {
	total := 1200
	remain := total - used
	resetAt := capturedAt.Add(2 * time.Hour)
	windowStart := capturedAt.Add(-1 * time.Hour)
	windowEnd := resetAt
	return &api.MiniMaxSnapshot{
		CapturedAt: capturedAt,
		Models: []api.MiniMaxModelQuota{
			{
				ModelName:      "MiniMax-M2",
				Total:          total,
				Used:           used,
				Remain:         remain,
				UsedPercent:    float64(used) / float64(total) * 100,
				ResetAt:        &resetAt,
				WindowStart:    &windowStart,
				WindowEnd:      &windowEnd,
				TimeUntilReset: 2 * time.Hour,
			},
		},
	}
}

func testAntigravitySnapshot(capturedAt time.Time, remain float64, resetAt time.Time) *api.AntigravitySnapshot {
	return &api.AntigravitySnapshot{
		CapturedAt: capturedAt,
		Models: []api.AntigravityModelQuota{
			{
				ModelID:           "claude-4-5-sonnet",
				Label:             "Claude Sonnet",
				RemainingFraction: remain,
				RemainingPercent:  remain * 100,
				IsExhausted:       remain <= 0,
				ResetTime:         &resetAt,
				TimeUntilReset:    resetAt.Sub(capturedAt),
			},
			{
				ModelID:           "gpt-4o",
				Label:             "GPT-4o",
				RemainingFraction: remain,
				RemainingPercent:  remain * 100,
				IsExhausted:       remain <= 0,
				ResetTime:         &resetAt,
				TimeUntilReset:    resetAt.Sub(capturedAt),
			},
		},
	}
}

func containsString(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

// Test helper functions for creating configurations
func createTestConfigWithSynthetic() *config.Config {
	return &config.Config{
		SyntheticAPIKey: "syn_test_key",
		PollInterval:    60 * time.Second,
		Port:            9211,
		AdminUser:       "admin",
		AdminPass:       "test",
		DBPath:          "./test.db",
	}
}

func createTestConfigWithZai() *config.Config {
	return &config.Config{
		ZaiAPIKey:    "zai_test_key",
		ZaiBaseURL:   "https://api.z.ai/api",
		PollInterval: 60 * time.Second,
		Port:         9211,
		AdminUser:    "admin",
		AdminPass:    "test",
		DBPath:       "./test.db",
	}
}

func createTestConfigWithBoth() *config.Config {
	return &config.Config{
		SyntheticAPIKey: "syn_test_key",
		ZaiAPIKey:       "zai_test_key",
		ZaiBaseURL:      "https://api.z.ai/api",
		PollInterval:    60 * time.Second,
		Port:            9211,
		AdminUser:       "admin",
		AdminPass:       "test",
		DBPath:          "./test.db",
	}
}

func createTestConfigWithAnthropic() *config.Config {
	return &config.Config{
		AnthropicToken: "test_anthropic_token",
		PollInterval:   60 * time.Second,
		Port:           9211,
		AdminUser:      "admin",
		AdminPass:      "test",
		DBPath:         "./test.db",
	}
}

func createTestConfigWithAll() *config.Config {
	return &config.Config{
		SyntheticAPIKey:    "syn_test_key",
		ZaiAPIKey:          "zai_test_key",
		ZaiBaseURL:         "https://api.z.ai/api",
		AnthropicToken:     "test_anthropic_token",
		CodexToken:         "codex_test_token",
		AntigravityEnabled: true,
		PollInterval:       60 * time.Second,
		Port:               9211,
		AdminUser:          "admin",
		AdminPass:          "test",
		DBPath:             "./test.db",
	}
}

func createTestConfigWithCodex() *config.Config {
	return &config.Config{
		CodexToken:   "codex_test_token",
		PollInterval: 60 * time.Second,
		Port:         9211,
		AdminUser:    "admin",
		AdminPass:    "test",
		DBPath:       "./test.db",
	}
}

// mockNotifier implements the Notifier interface for testing.
type mockNotifier struct {
	sendTestErr            error
	reloadCalled           bool
	webhookTestErr         error
	configureWebhookCalled bool
}

func (m *mockNotifier) Reload() error { m.reloadCalled = true; return nil }

func (m *mockNotifier) ConfigureSMTP() error { return nil }

func (m *mockNotifier) ConfigurePush() error { return nil }

func (m *mockNotifier) SendTestEmail() error { return m.sendTestErr }

func (m *mockNotifier) SendTestPush() error { return nil }

func (m *mockNotifier) TestSMTPDiag() (string, error) { return "", m.sendTestErr }

func (m *mockNotifier) SetEncryptionKey(_ string) {}

func (m *mockNotifier) GetVAPIDPublicKey() string { return "" }

func (m *mockNotifier) SendTestWebhook() error { return m.webhookTestErr }

func (m *mockNotifier) ConfigureWebhook() error {
	m.configureWebhookCalled = true
	return nil
}

func createTestConfigWithCopilot() *config.Config {
	return &config.Config{
		CopilotToken: "ghp_test_copilot_token",
		PollInterval: 60 * time.Second,
		Port:         9211,
		AdminUser:    "admin",
		AdminPass:    "test",
		DBPath:       "./test.db",
	}
}

func createTestConfigWithAntigravity() *config.Config {
	return &config.Config{
		AntigravityEnabled: true,
		PollInterval:       60 * time.Second,
		Port:               9211,
		AdminUser:          "admin",
		AdminPass:          "test",
		DBPath:             "./test.db",
	}
}

func createTestConfigWithAllProviders() *config.Config {
	return &config.Config{
		SyntheticAPIKey:    "syn_test_key",
		ZaiAPIKey:          "zai_test_key",
		ZaiBaseURL:         "https://api.z.ai/api",
		AnthropicToken:     "test_anthropic_token",
		CopilotToken:       "ghp_test_copilot_token",
		CodexToken:         "codex_test_token",
		AntigravityEnabled: true,
		PollInterval:       60 * time.Second,
		Port:               9211,
		AdminUser:          "admin",
		AdminPass:          "test",
		DBPath:             "./test.db",
	}
}

type mockNotifierWithVAPID struct {
	sendTestErr  error
	sendPushErr  error
	reloadCalled bool
	vapidKey     string
}

func (m *mockNotifierWithVAPID) Reload() error { m.reloadCalled = true; return nil }

func (m *mockNotifierWithVAPID) ConfigureSMTP() error { return nil }

func (m *mockNotifierWithVAPID) ConfigurePush() error { return nil }

func (m *mockNotifierWithVAPID) SendTestEmail() error { return m.sendTestErr }

func (m *mockNotifierWithVAPID) SendTestPush() error { return m.sendPushErr }

func (m *mockNotifierWithVAPID) TestSMTPDiag() (string, error) { return "", m.sendTestErr }

func (m *mockNotifierWithVAPID) SetEncryptionKey(_ string) {}

func (m *mockNotifierWithVAPID) GetVAPIDPublicKey() string { return m.vapidKey }

func (m *mockNotifierWithVAPID) ConfigureWebhook() error { return nil }

func (m *mockNotifierWithVAPID) SendTestWebhook() error { return nil }
