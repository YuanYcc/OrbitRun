package main

import (
	"fmt"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/i18n"
)

func printBanner(cfg *config.Config, version string) {
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════╗")
	fmt.Printf("║  OrbitRun v%-25s ║\n", version)
	fmt.Println("╠══════════════════════════════════════╣")

	// Show configured providers
	providers := cfg.AvailableProviders()
	if len(providers) > 0 {
		fmt.Printf("║  Providers: %-24s ║\n", strings.Join(providers, ", "))
	}

	if cfg.HasProvider("synthetic") {
		fmt.Println("║  API:       synthetic.new/v2/quotas  ║")
	}
	if cfg.HasProvider("zai") {
		fmt.Println("║  API:       z.ai/api                ║")
	}
	if cfg.HasProvider("anthropic") {
		if cfg.AnthropicAutoToken {
			fmt.Println("║  API:       anthropic (auto-detect)  ║")
		} else {
			fmt.Println("║  API:       anthropic.com/usage      ║")
		}
	}
	if cfg.HasProvider("copilot") {
		fmt.Println("║  API:       github.com/copilot (β)   ║")
	}
	if cfg.HasProvider("codex") {
		if cfg.CodexAutoSource == "opencode" {
			fmt.Println("║  API:       chatgpt.com/wham (oc)    ║")
		} else if cfg.CodexAutoToken {
			fmt.Println("║  API:       chatgpt.com/wham (auto)  ║")
		} else {
			fmt.Println("║  API:       chatgpt.com/wham         ║")
		}
	}
	if cfg.HasProvider("minimax") {
		fmt.Println("║  API:       minimax.io/coding_plan   ║")
	}
	if cfg.HasProvider("alibaba") {
		fmt.Println("║  API:       modelstudio.console      ║")
	}
	if cfg.HasProvider("openrouter") {
		fmt.Println("║  API:       openrouter.ai/api         ║")
	}
	if cfg.HasProvider("gemini") {
		fmt.Println("║  API:       cloudcode-pa.google.com  ║")
	}

	fmt.Printf("║  Polling:   every %s              ║\n", cfg.PollInterval)
	fmt.Printf("║  Dashboard: http://localhost:%d    ║\n", cfg.Port)
	fmt.Printf("║  Database:  %-24s ║\n", cfg.DBPath)
	fmt.Printf("║  Auth:      %s / ****             ║\n", cfg.AdminUser)
	if cfg.TestMode {
		fmt.Println("║  Mode:      TEST (isolated)          ║")
	}
	fmt.Println("╚══════════════════════════════════════╝")
	fmt.Println()

	// Show API keys
	if cfg.HasProvider("synthetic") {
		fmt.Printf("Synthetic API Key: %s\n", redactAPIKey(cfg.SyntheticAPIKey))
	}
	if cfg.HasProvider("zai") {
		fmt.Printf("Z.ai API Key:      %s\n", redactAPIKey(cfg.ZaiAPIKey))
	}
	if cfg.AnthropicToken != "" {
		label := "Anthropic Token:   "
		if cfg.AnthropicAutoToken {
			label = "Anthropic (auto):  "
		}
		fmt.Printf("%s%s\n", label, redactAPIKey(cfg.AnthropicToken))
	}
	if cfg.HasProvider("copilot") {
		fmt.Printf("Copilot Token:     %s\n", redactAPIKey(cfg.CopilotToken))
	}
	if cfg.HasProvider("codex") {
		label := "Codex Token:       "
		if cfg.CodexAutoSource == "opencode" {
			label = "Codex (OpenCode):  "
		} else if cfg.CodexAutoToken {
			label = "Codex (auto):      "
		}
		fmt.Printf("%s%s\n", label, redactAPIKey(cfg.CodexToken))
	}
	if cfg.HasProvider("antigravity") {
		fmt.Printf("Antigravity:       %s\n", "auto-detect")
	}
	if cfg.HasProvider("minimax") {
		fmt.Printf("MiniMax API Key:   %s\n", redactAPIKey(cfg.MiniMaxAPIKey))
	}
	if cfg.HasProvider("alibaba") {
		source := "console accounts"
		switch {
		case cfg.AlibabaCookiesFile != "":
			source = "file " + cfg.AlibabaCookiesFile
		case cfg.AlibabaCookies != "":
			source = "env var (redacted)"
		}
		fmt.Printf("Alibaba Cookies:   %s (region %s)\n", source, cfg.AlibabaRegion)
	}
	if cfg.HasProvider("openrouter") {
		fmt.Printf("OpenRouter Key:    %s\n", redactAPIKey(cfg.OpenRouterAPIKey))
	}
	if cfg.HasProvider("ollama") {
		fmt.Printf("Ollama API Key:    %s\n", redactAPIKey(cfg.OllamaAPIKey))
	}
	if cfg.HasProvider("muse") {
		source := "auto-detect"
		if !cfg.MuseAutoToken {
			source = "env var"
		}
		fmt.Printf("Muse:              %s\n", source)
	}
	if cfg.HasProvider("commandcode") {
		source := "auto-detect"
		if !cfg.CommandCodeAutoToken {
			source = "env var"
		}
		fmt.Printf("Command Code:      %s\n", source)
	}
	if cfg.HasProvider("gemini") {
		source := "auto-detect"
		if cfg.GeminiRefreshToken != "" || cfg.GeminiAccessToken != "" {
			source = "env vars"
		}
		fmt.Printf("Gemini:            %s\n", source)
	}
	fmt.Println()
}

func printHelp() {
	fmt.Println(i18n.T("cli.help.title"))
	fmt.Println()
	fmt.Println("Usage: onwatch [COMMAND] [OPTIONS]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Printf("  doctor             %s\n", i18n.T("cli.cmd.doctor"))
	fmt.Printf("  sounding fit       %s\n", i18n.T("cli.cmd.soundingFit"))
	fmt.Printf("  sounding now       %s\n", i18n.T("cli.cmd.soundingNow"))
	fmt.Printf("  sounding agents    %s\n", i18n.T("cli.cmd.agents"))
	fmt.Printf("  agents             %s\n", i18n.T("cli.cmd.agents"))
	fmt.Printf("  sounding preview   %s\n", i18n.T("cli.cmd.soundingPreview"))
	fmt.Printf("  price              %s\n", i18n.T("cli.cmd.price"))
	fmt.Printf("  handoff export     %s\n", i18n.T("cli.cmd.handoffExport"))
	fmt.Printf("  handoff verify     %s\n", i18n.T("cli.cmd.handoffVerify"))
	fmt.Println("  handoff brief      Preview a paste-ready handoff for another agent")
	fmt.Printf("  vault              %s\n", i18n.T("cli.cmd.vault"))
	fmt.Printf("  backup / restore   %s\n", i18n.T("cli.cmd.backup"))
	fmt.Printf("  queue              %s\n", i18n.T("cli.cmd.queue"))
	fmt.Println("  setup, --setup     Interactive setup wizard (configure providers and .env)")
	fmt.Println("  stop, --stop       Stop the running onwatch instance")
	fmt.Println("  status, --status   Show status of the running instance")
	fmt.Println("  update, --update   Check for updates and self-update")
	fmt.Println("  service <action>   Manage auto-start at login (macOS): install, uninstall, status")
	fmt.Println()
	fmt.Println("Codex Profile Management:")
	fmt.Println("  codex profile save <name>    Save current Codex credentials as a named profile")
	fmt.Println("  codex profile refresh <name> Refresh a saved profile from current Codex auth session")
	fmt.Println("  codex profile list           List saved Codex profiles")
	fmt.Println("  codex profile delete <name>  Delete a saved Codex profile")
	fmt.Println("  codex profile status         Show polling status for all profiles")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  version, --version Print version and exit")
	fmt.Println("  --help             Print this help message")
	fmt.Println("  --interval SEC     Polling interval in seconds (default: 120)")
	fmt.Println("  --port PORT        Dashboard HTTP port (default: 9211)")
	fmt.Println("  --db PATH          SQLite database file path (default: ~/.onwatch/data/onwatch.db)")
	fmt.Println("  --debug            Run in foreground mode (logs to file, stdout gets warn/error)")
	fmt.Println("  --debugstdout      Run in foreground mode with all logs to stdout")
	fmt.Println("  --test             Test mode: isolated PID/log files, won't affect production")
	fmt.Println("  --log-format FMT   Log output format: text, txt, fmt, or json (default: text)")
	fmt.Println()
	fmt.Println("Environment Variables:")
	fmt.Println("  SYNTHETIC_API_KEY       Synthetic API key")
	fmt.Println("  ZAI_API_KEY            Z.ai API key")
	fmt.Println("  ZAI_BASE_URL           Z.ai base URL (default: https://api.z.ai/api)")
	fmt.Println("  ZAI_REGION             Z.ai region: global or cn (default: global)")
	fmt.Println("  ANTHROPIC_TOKEN         Anthropic token (auto-detected if not set)")
	fmt.Println("  ANTHROPIC_TOKEN_<NAME>  Extra Anthropic account (optional ANTHROPIC_REFRESH_TOKEN_<NAME>)")
	fmt.Println("  ANTHROPIC_CONFIG_DIRS   Extra Claude config dirs (CLAUDE_CONFIG_DIR logins), comma-separated")
	fmt.Println("  COPILOT_TOKEN           GitHub Copilot token (PAT with copilot scope)")
	fmt.Println("  CODEX_TOKEN             Codex OAuth token (recommended; required for Codex-only)")
	fmt.Println("  MINIMAX_API_KEY         MiniMax API key")
	fmt.Println("  MINIMAX_REGION          MiniMax region: global or cn (default: global)")
	fmt.Println("  OPENROUTER_API_KEY      OpenRouter API key")
	fmt.Println("  ALIBABA_COOKIES         Alibaba Token Plan console cookies (Cookie header or Netscape text; keep private)")
	fmt.Println("  ALIBABA_COOKIES_FILE    Path to an Alibaba cookies export (cookies.txt or Cookie header)")
	fmt.Println("  ALIBABA_REGION          Alibaba console region (default: ap-southeast-1)")
	fmt.Println("  ALIBABA_ENABLED         Set true to enable (accounts added in the dashboard) or false to disable")
	fmt.Println("  MISTRAL_ENABLED        Enable Mistral subscription and pay-as-you-go tracking")
	fmt.Println("  MISTRAL_AUTH_COOKIE    Manual Mistral Cookie header (keep private)")
	fmt.Println("  MISTRAL_BROWSER        auto, chrome, firefox, safari, or edge")
	fmt.Println("  MISTRAL_BROWSER_PROFILE Browser profile path/name; optional ::container=ID")
	fmt.Println("  MISTRAL_RETENTION      How long Mistral history is kept (default 2160h; 0 disables)")
	fmt.Println("  OLLAMA_API_KEY          Ollama Cloud API key (ollama.com/settings/keys)")
	fmt.Println("  OLLAMA_MONTHLY_LIMIT    Override monthly included-credit limit in USD (0 = API; legacy windows unaffected)")
	fmt.Println("  OLLAMA_RESET_DAY        Override monthly credit reset day, 1-31, 00:00 UTC (0 = API; legacy unaffected)")
	fmt.Println("  META_API_KEY            Meta Muse API key (auto-detected from `muse login` if unset)")
	fmt.Println("  META_MUSE_MODEL         Muse usage-probe model (default: muse-spark-1.3)")
	fmt.Println("  MUSE_BASE_URL           Muse API base URL (default: https://api.meta.ai)")
	fmt.Println("  MUSE_ENABLED            Set false to disable the Muse provider")
	fmt.Println("  COMMAND_CODE_API_KEY    Command Code API key (auto-detected from the cmd CLI login if unset)")
	fmt.Println("  COMMANDCODE_ENABLED     Set false to disable the Command Code provider")
	fmt.Println("  COMMANDCODE_BASE_URL    Command Code API base URL (default: https://api.commandcode.ai)")
	fmt.Println("  COMMANDCODE_AUTH_PATH   Override the commandcode auth.json path")
	fmt.Println("  ZENMUX_MANAGEMENT_API_KEY  Zenmux Management API Key for subscription quota")
	fmt.Println("  ZENMUX_ENABLED          Set false to disable Zenmux polling")
	fmt.Println("  CODEX_HOME              Optional Codex auth directory (uses CODEX_HOME/auth.json)")
	fmt.Println("  ONWATCH_POLL_INTERVAL   Polling interval in seconds")
	fmt.Println("  ONWATCH_PORT            Dashboard HTTP port")
	fmt.Println("  ONWATCH_ADMIN_USER      Dashboard admin username")
	fmt.Println("  ONWATCH_ADMIN_PASS      Dashboard admin password")
	fmt.Println("  ONWATCH_DB_PATH         SQLite database file path")
	fmt.Println("  ONWATCH_LOG_LEVEL       Log level: debug, info, warn, error")
	fmt.Println("  ONWATCH_LOG_FORMAT      Log output format: text, txt, fmt, or json (default: text)")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  onwatch setup                     # Interactive setup wizard")
	fmt.Println("  onwatch                           # Run in background mode")
	fmt.Println("  onwatch --debug                   # Run in foreground mode")
	fmt.Println("  onwatch --interval 30 --port 8080 # Custom interval and port")
	fmt.Println("  onwatch stop                      # Stop running instance")
	fmt.Println("  onwatch --stop                    # Same as 'stop'")
	fmt.Println("  onwatch status                    # Check if running")
	fmt.Println("  onwatch --status                  # Same as 'status'")
	fmt.Println("  onwatch update                    # Check for updates and self-update")
	fmt.Println("  onwatch service install           # Start automatically at login (macOS)")
	fmt.Println("  onwatch service status            # Show auto-start state")
	fmt.Println("  onwatch --test --debug            # Run test instance (isolated)")
	fmt.Println("  onwatch --test stop               # Stop only test instance")
	fmt.Println("  onwatch --test status             # Check test instance status")
	fmt.Println()
	fmt.Println("Test Mode (--test):")
	fmt.Println("  Uses separate PID file (onwatch-test.pid) and log file (.onwatch-test.log).")
	fmt.Println("  Test instances never kill production instances and vice versa.")
	fmt.Println("  Use --db and --port to further isolate test from production.")
	fmt.Println()
	fmt.Println("Anthropic and Codex tokens can be auto-detected from local auth when another provider is already configured.")
	fmt.Println("Configure providers in .env file or environment variables (or enable via Settings).")
}

func redactAPIKey(key string) string {
	if key == "" {
		return "(not set)"
	}
	if len(key) < 8 {
		return "***"
	}

	// Handle "syn_" prefix for Synthetic keys
	prefix := ""
	if strings.HasPrefix(key, "syn_") {
		prefix = "syn_"
		key = key[4:]
	}

	if len(key) <= 8 {
		return prefix + key[:4] + "***"
	}
	return prefix + key[:4] + "***" + key[len(key)-4:]
}
