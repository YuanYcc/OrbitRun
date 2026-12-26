package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

func TestPrintBannerAndHelp(t *testing.T) {
	cfg := &config.Config{
		SyntheticAPIKey:    "syn_abcdefghijkl",
		ZaiAPIKey:          "zai-abcdef",
		AnthropicToken:     "anthropic-token",
		AnthropicAutoToken: true,
		CopilotToken:       "copilot-token",
		CodexToken:         "codex-token",
		CodexAutoToken:     true,
		AntigravityEnabled: true,
		PollInterval:       60 * time.Second,
		Port:               9211,
		DBPath:             "/tmp/onwatch.db",
		AdminUser:          "admin",
		TestMode:           true,
	}

	banner := captureStdout(t, func() {
		printBanner(cfg, "1.2.3")
	})
	for _, want := range []string{"OrbitRun v1.2.3", "Providers:", "Synthetic API Key:", "Codex (auto):", "Mode:      TEST"} {
		if !strings.Contains(banner, want) {
			t.Fatalf("banner should contain %q, got:\n%s", want, banner)
		}
	}

	help := captureStdout(t, func() {
		printHelp()
	})
	for _, want := range []string{"OrbitRun (onwatch) - Multi-Provider API Usage Tracker", "Commands:", "Test Mode (--test):"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help should contain %q, got:\n%s", want, help)
		}
	}
}

func TestRun_CommandDispatchDeterministic(t *testing.T) {
	t.Run("help command", func(t *testing.T) {
		setTestArgs(t, []string{"onwatch", "--help"})
		out := captureStdout(t, func() {
			if err := run(); err != nil {
				t.Fatalf("run help error: %v", err)
			}
		})
		if !strings.Contains(out, "Usage: onwatch") {
			t.Fatalf("expected help output, got: %s", out)
		}
	})

	t.Run("version command", func(t *testing.T) {
		setTestArgs(t, []string{"onwatch", "version"})
		out := captureStdout(t, func() {
			if err := run(); err != nil {
				t.Fatalf("run version error: %v", err)
			}
		})
		if !strings.Contains(out, "OrbitRun v") {
			t.Fatalf("expected version output, got: %s", out)
		}
	})

	t.Run("update command dev mode", func(t *testing.T) {
		origVersion := version
		version = "dev"
		t.Cleanup(func() { version = origVersion })

		setTestArgs(t, []string{"onwatch", "update"})
		out := captureStdout(t, func() {
			if err := run(); err != nil {
				t.Fatalf("run update error: %v", err)
			}
		})
		if !strings.Contains(out, "Already at the latest version") {
			t.Fatalf("expected no-update output, got: %s", out)
		}
	})
}

func TestRun_HelpCommand(t *testing.T) {
	setTestArgs(t, []string{"onwatch", "--help"})
	out := captureStdout(t, func() {
		if err := run(); err != nil {
			t.Fatalf("run --help error: %v", err)
		}
	})
	if !strings.Contains(out, "Usage: onwatch") {
		t.Fatalf("expected help output, got:\n%s", out)
	}
}

func TestMain_ErrorPath(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("ONWATCH_PORT", "1")
	// Clear all API keys
	for _, key := range []string{
		"SYNTHETIC_API_KEY", "SYNTHETIC_COOKIE",
		"ZAI_API_KEY", "ANTHROPIC_TOKEN",
		"COPILOT_TOKEN", "CODEX_TOKEN",
		"ANTIGRAVITY_ENABLED", "ANTIGRAVITY_BASE_URL", "ANTIGRAVITY_CSRF_TOKEN",
	} {
		t.Setenv(key, "")
	}

	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	setTestArgs(t, []string{"onwatch"})

	err := run()
	if err == nil {
		t.Fatal("expected error from run() with no config")
	}
	if !strings.Contains(err.Error(), "failed to load config") &&
		!strings.Contains(err.Error(), "failed to setup logging") &&
		!strings.Contains(err.Error(), "server error") {
		t.Fatalf("expected startup error, got: %v", err)
	}
}
