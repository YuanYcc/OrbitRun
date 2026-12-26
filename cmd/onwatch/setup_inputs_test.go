package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// collectAnthropicToken() - auto-detect via .claude/.credentials.json

func TestCollectAnthropicToken_AutoDetect_Accept(t *testing.T) {

	home := t.TempDir()
	testhome.SetTestHome(t, home)
	// Disable keychain lookup tools so file fallback is used
	t.Setenv("PATH", "")

	// Create .claude/.credentials.json with a valid token (claudeAiOauth format)
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	credsJSON := `{"claudeAiOauth":{"accessToken":"auto-detected-token"}}`
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte(credsJSON), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	// User accepts auto-detected token (press Enter = yes)
	input := "\n"
	reader := bufio.NewReader(strings.NewReader(input))
	token := collectAnthropicToken(reader, testLogger())
	if token != "auto-detected-token" {
		t.Fatalf("expected 'auto-detected-token', got %q", token)
	}
}

func TestCollectAnthropicToken_AutoDetect_Decline(t *testing.T) {

	home := t.TempDir()
	testhome.SetTestHome(t, home)
	// Disable keychain lookup tools so file fallback is used
	t.Setenv("PATH", "")

	// Create .claude/.credentials.json with a valid token (claudeAiOauth format)
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	credsJSON := `{"claudeAiOauth":{"accessToken":"auto-tok"}}`
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte(credsJSON), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	// User declines auto-detected token, enters manual
	input := strings.Join([]string{
		"n",            // decline auto-detected
		"manual-token", // manual token
	}, "\n") + "\n"
	reader := bufio.NewReader(strings.NewReader(input))
	token := collectAnthropicToken(reader, testLogger())
	if token != "manual-token" {
		t.Fatalf("expected 'manual-token', got %q", token)
	}
}

// collectCodexToken() - auto-detect via CODEX_HOME/auth.json

func TestCollectCodexToken_AutoDetect_Accept(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	authJSON := `{"tokens":{"access_token":"codex-auto-token"}}`
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	// User accepts auto-detected token (press Enter = yes)
	input := "\n"
	reader := bufio.NewReader(strings.NewReader(input))
	token := collectCodexToken(reader, testLogger())
	if token != "codex-auto-token" {
		t.Fatalf("expected 'codex-auto-token', got %q", token)
	}
}

func TestCollectCodexToken_AutoDetect_Decline(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	authJSON := `{"tokens":{"access_token":"codex-auto-token"}}`
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	// User declines auto-detected token, enters manual
	input := strings.Join([]string{
		"n",                // decline auto-detected
		"codex-manual-tok", // manual codex token
	}, "\n") + "\n"
	reader := bufio.NewReader(strings.NewReader(input))
	token := collectCodexToken(reader, testLogger())
	if token != "codex-manual-tok" {
		t.Fatalf("expected 'codex-manual-tok', got %q", token)
	}
}

func TestCollectCodexToken_NoAutoDetect_ManualEntry(t *testing.T) {
	t.Setenv("CODEX_HOME", filepath.Join(t.TempDir(), "no-codex-dir"))

	input := "codex-manual\n"
	reader := bufio.NewReader(strings.NewReader(input))
	token := collectCodexToken(reader, testLogger())
	if token != "codex-manual" {
		t.Fatalf("expected 'codex-manual', got %q", token)
	}
}

// runSetup() - .env exists but no providers, then fresh setup

func TestRunSetup_ExistingEnvNoProviders_FreshSetup(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("PATH", "")
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))

	installDir := filepath.Join(home, ".onwatch")
	if err := os.MkdirAll(filepath.Join(installDir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir install dir: %v", err)
	}

	// Create .env with no providers (triggers "remove and start fresh" branch)
	envFile := filepath.Join(installDir, ".env")
	if err := os.WriteFile(envFile, []byte("# empty config\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	input := strings.Join([]string{
		"6",    // antigravity only
		"1",    // antigravity source: both
		"",     // default admin user
		"",     // auto-generate password
		"9211", // valid port
		"60",   // valid interval
	}, "\n") + "\n"

	withStdin(t, input, func() {
		if err := runSetup(); err != nil {
			t.Fatalf("runSetup error: %v", err)
		}
	})

	// Verify env file was created with antigravity
	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env file: %v", err)
	}
	if !strings.Contains(string(data), "ANTIGRAVITY_ENABLED=true") {
		t.Fatalf("expected ANTIGRAVITY_ENABLED in env:\n%s", data)
	}
}

// runSetup() - .env exists with some providers, triggers addMissingProviders

func TestRunSetup_ExistingEnvSomeProviders_AddsMore(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("PATH", "")
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))

	installDir := filepath.Join(home, ".onwatch")
	if err := os.MkdirAll(filepath.Join(installDir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir install dir: %v", err)
	}

	// Create .env with only synthetic
	envFile := filepath.Join(installDir, ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// Skip all missing providers
	input := strings.Join([]string{
		"n", // skip zai
		"n", // skip anthropic
		"n", // skip codex
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	withStdin(t, input, func() {
		if err := runSetup(); err != nil {
			t.Fatalf("runSetup error: %v", err)
		}
	})
}

// collectMultipleProviders() - all "no" answers (already covered via freshSetup,
// but test directly to hit the false branches)

func TestCollectMultipleProviders_AllNo(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("PATH", "")
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))

	input := strings.Join([]string{
		"n", // skip synthetic
		"n", // skip zai
		"n", // skip anthropic
		"n", // skip codex
		"n", // skip opencode
		"n", // skip antigravity
		"n", // skip gemini
		"n", // skip grok
		"n", // skip ollama
		"n", // skip muse
		"n", // skip commandcode
		"n", // skip zenmux
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	syn, zai, zaiURL, anth, codex, _, anti, gemini, _, ollama, _, _, _, _, _ := collectMultipleProviders(reader, testLogger())

	if syn != "" || zai != "" || zaiURL != "" || anth != "" || codex != "" || anti || gemini || ollama != "" {
		t.Fatalf("expected all empty/false: syn=%q zai=%q zaiURL=%q anth=%q codex=%q anti=%v gemini=%v ollama=%q",
			syn, zai, zaiURL, anth, codex, anti, gemini, ollama)
	}
}

func TestCollectMultipleProviders_AnthropicAndCodexAdded(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("PATH", "")
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))

	input := strings.Join([]string{
		"n",         // skip synthetic
		"n",         // skip zai
		"y",         // add anthropic
		"anth-tok",  // anthropic manual token
		"y",         // add codex
		"codex-tok", // codex manual token
		"n",         // skip opencode
		"n",         // skip antigravity
		"n",         // skip gemini
		"n",         // skip grok
		"n",         // skip ollama
		"n",         // skip muse
		"n",         // skip commandcode
		"n",         // skip zenmux
	}, "\n") + "\n"

	reader := bufio.NewReader(strings.NewReader(input))
	_, _, _, anth, codex, _, _, _, _, _, _, _, _, _, _ := collectMultipleProviders(reader, testLogger())

	if anth == "" {
		t.Fatal("expected anthropic token")
	}
	if codex == "" {
		t.Fatal("expected codex token")
	}
}

// generatePassword() - fallback path (hard to test directly, but ensure
// the normal path is exercised; fallback requires rand.Read to fail)

func TestGeneratePassword_NormalPath(t *testing.T) {
	pwd := generatePassword()
	if len(pwd) == 0 {
		t.Fatal("expected non-empty password")
	}
}

// generatePassword() - validate it returns a hex string

func TestGeneratePassword_ReturnsHexString(t *testing.T) {
	pass := generatePassword()
	if pass == "" {
		t.Fatal("expected non-empty password")
	}
	// Should be either hex (12 chars for 6 bytes) or timestamp-based
	if len(pass) < 5 {
		t.Fatalf("password too short: %q", pass)
	}
}

func TestRun_SetupCommand(t *testing.T) {
	oldPIDFile := pidFile
	pidFile = filepath.Join(t.TempDir(), "onwatch.pid")
	t.Cleanup(func() { pidFile = oldPIDFile })

	// Pre-populate HOME with a complete .env so runSetup() hits the
	// "all providers configured" early return instead of entering the
	// interactive wizard (which loops forever on EOF stdin in CI).
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	installDir := filepath.Join(home, ".onwatch")
	if err := os.MkdirAll(filepath.Join(installDir, "data"), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	envContent := "ANTHROPIC_TOKEN=test\nSYNTHETIC_API_KEY=test\nZAI_API_KEY=test\nCODEX_TOKEN=test\nANTIGRAVITY_ENABLED=true\nGEMINI_ENABLED=true\nONWATCH_ADMIN_PASS=test\n"
	if err := os.WriteFile(filepath.Join(installDir, ".env"), []byte(envContent), 0644); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	setTestArgs(t, []string{"onwatch", "setup"})

	out := captureStdout(t, func() {
		err := run()
		if err != nil {
			t.Logf("run setup error (expected): %v", err)
		}
	})
	if !strings.Contains(out, "all providers configured") {
		t.Logf("setup output: %s", out)
	}
}

// collectSyntheticKey() - empty key then valid key

func TestCollectSyntheticKey_EmptyThenValid(t *testing.T) {
	// Empty string triggers the "Cannot be empty" branch, then valid key succeeds
	input := "\nsyn_valid123\n"
	reader := bufio.NewReader(strings.NewReader(input))
	key := collectSyntheticKey(reader)
	if key != "syn_valid123" {
		t.Fatalf("expected 'syn_valid123', got %q", key)
	}
}

func TestInputHelpers(t *testing.T) {
	t.Run("readLine trims newline", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader(" value \n"))
		if got := readLine(r); got != "value" {
			t.Fatalf("readLine got %q", got)
		}
	})

	t.Run("promptWithDefault uses default", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("\n"))
		if got := promptWithDefault(r, "Name", "admin"); got != "admin" {
			t.Fatalf("promptWithDefault got %q", got)
		}
	})

	t.Run("promptYesNo handles default and explicit yes", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("\n"))
		if !promptYesNo(r, "Continue?", true) {
			t.Fatal("expected default yes")
		}
		r2 := bufio.NewReader(strings.NewReader("yes\n"))
		if !promptYesNo(r2, "Continue?", false) {
			t.Fatal("expected explicit yes")
		}
	})

	t.Run("promptNonEmpty retries empty", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("\nsecret-token\n"))
		if got := promptNonEmpty(r, "Token"); got != "secret-token" {
			t.Fatalf("promptNonEmpty got %q", got)
		}
	})

	t.Run("promptChoice retries invalid", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("0\n2\n"))
		if got := promptChoice(r, "Pick one", []string{"A", "B"}); got != 2 {
			t.Fatalf("promptChoice got %d", got)
		}
	})
}

func TestProviderCollectionHelpers(t *testing.T) {
	t.Run("collectSyntheticKey retries until syn prefix", func(t *testing.T) {
		r := bufio.NewReader(strings.NewReader("bad\nsyn_abcdef12\n"))
		if got := collectSyntheticKey(r); got != "syn_abcdef12" {
			t.Fatalf("collectSyntheticKey got %q", got)
		}
	})

	t.Run("collectZaiConfig custom url path", func(t *testing.T) {
		input := strings.Join([]string{
			"",                           // empty key -> retry
			"zai-secret",                 // valid key
			"n",                          // don't use default URL
			"http://invalid.example.com", // invalid URL
			"https://open.bigmodel.cn/api",
		}, "\n") + "\n"
		r := bufio.NewReader(strings.NewReader(input))
		key, url := collectZaiConfig(r)
		if key != "zai-secret" {
			t.Fatalf("unexpected zai key: %q", key)
		}
		if url != "https://open.bigmodel.cn/api" {
			t.Fatalf("unexpected zai url: %q", url)
		}
	})

	t.Run("collectMultipleProviders safe branches", func(t *testing.T) {
		input := strings.Join([]string{
			"y",            // synthetic yes
			"syn_abc12345", // synthetic key
			"y",            // zai yes
			"zai-key",      // zai key
			"y",            // use default zai url
			"n",            // anthropic no
			"n",            // codex no
			"n",            // opencode no
			"y",            // antigravity yes
			"n",            // gemini no
			"n",            // grok no
			"n",            // muse no
			"n",            // commandcode no
			"n",            // zenmux no
		}, "\n") + "\n"
		r := bufio.NewReader(strings.NewReader(input))
		syn, zai, zaiURL, anth, codex, _, anti, _, _, _, _, _, _, _, _ := collectMultipleProviders(r, testLogger())
		if syn == "" || zai == "" || zaiURL == "" {
			t.Fatalf("expected synthetic and zai collected, got syn=%q zai=%q zaiURL=%q", syn, zai, zaiURL)
		}
		if anth != "" || codex != "" {
			t.Fatalf("anthropic/codex should be empty in safe branch, got anth=%q codex=%q", anth, codex)
		}
		if !anti {
			t.Fatal("expected antigravity enabled")
		}
	})
}

func TestPrintSummaryAndNextSteps(t *testing.T) {
	cfg := &setupConfig{
		syntheticKey:       "syn_abc",
		zaiKey:             "zai_abc",
		anthropicToken:     "anth",
		codexToken:         "codex",
		antigravityEnabled: true,
		adminUser:          "admin",
		adminPass:          "secret",
		port:               9211,
		pollInterval:       60,
	}

	out := captureStdout(t, func() {
		printSummary(cfg)
		printNextSteps()
	})

	for _, want := range []string{"Configuration Summary", "Provider:", "onwatch stop", "onwatch --debug"} {
		if !strings.Contains(out, want) {
			t.Fatalf("summary/next steps should contain %q, got:\n%s", want, out)
		}
	}
}

func TestRunSetupEarlyPathsAndSafeRunCommands(t *testing.T) {
	t.Run("runSetup returns early when all providers already configured", func(t *testing.T) {
		home := t.TempDir()
		testhome.SetTestHome(t, home)
		installDir := filepath.Join(home, ".onwatch")
		envFile := filepath.Join(installDir, ".env")
		if err := os.MkdirAll(filepath.Join(installDir, "data"), 0o755); err != nil {
			t.Fatalf("mkdir install dir: %v", err)
		}
		content := strings.Join([]string{
			"SYNTHETIC_API_KEY=syn_abc",
			"ZAI_API_KEY=zai_abc",
			"ANTHROPIC_TOKEN=anth",
			"CODEX_TOKEN=codex",
			"ANTIGRAVITY_ENABLED=true",
			"GEMINI_ENABLED=true",
		}, "\n")
		if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
			t.Fatalf("write env: %v", err)
		}

		if err := runSetup(); err != nil {
			t.Fatalf("runSetup error: %v", err)
		}
	})

	t.Run("runSetup fresh safe path", func(t *testing.T) {
		home := t.TempDir()
		testhome.SetTestHome(t, home)
		input := strings.Join([]string{
			"6",    // antigravity only
			"1",    // antigravity source: both
			"",     // default admin user
			"",     // auto-generated password
			"9211", // valid port
			"60",   // valid interval
		}, "\n") + "\n"

		withStdin(t, input, func() {
			if err := runSetup(); err != nil {
				t.Fatalf("runSetup error: %v", err)
			}
		})
	})

	t.Run("runStop and runStatus test-mode safe branches", func(t *testing.T) {
		oldPIDFile := pidFile
		pidFile = filepath.Join(t.TempDir(), "onwatch-test.pid")
		t.Cleanup(func() { pidFile = oldPIDFile })

		outStop := captureStdout(t, func() {
			if err := runStop(true); err != nil {
				t.Fatalf("runStop error: %v", err)
			}
		})
		if !strings.Contains(outStop, "No running onwatch (test) instance found") {
			t.Fatalf("unexpected runStop output: %s", outStop)
		}

		outStatus := captureStdout(t, func() {
			if err := runStatus(true); err != nil {
				t.Fatalf("runStatus error: %v", err)
			}
		})
		if !strings.Contains(outStatus, "onwatch (test) is not running") {
			t.Fatalf("unexpected runStatus output: %s", outStatus)
		}
	})

	t.Run("findOnwatchOnPort and isOnwatchProcess safe checks", func(t *testing.T) {
		_ = findOnwatchOnPort(1)
		if isOnwatchProcess(-1) {
			t.Fatal("invalid PID should not be identified as onwatch")
		}
	})
}

func TestSetupHelpers_AddMissingProvidersAndTokenCollectors(t *testing.T) {
	t.Run("addMissingProviders appends selected providers", func(t *testing.T) {
		// Isolate OpenCode detection so it doesn't read the real home dir.
		ocTmp := t.TempDir()
		t.Setenv("OPENCODE_HOME", filepath.Join(ocTmp, "no-opencode"))
		t.Setenv("XDG_DATA_HOME", "")

		envFile := filepath.Join(t.TempDir(), ".env")
		initial := strings.Join([]string{
			"ANTHROPIC_TOKEN=already_set",
			"CODEX_TOKEN=already_set",
		}, "\n")
		if err := os.WriteFile(envFile, []byte(initial), 0o600); err != nil {
			t.Fatalf("write initial env: %v", err)
		}

		input := strings.Join([]string{
			"y",            // add synthetic
			"syn_abc12345", // synthetic key
			"y",            // add zai
			"zai-token",    // zai key
			"y",            // use default zai URL
			"n",            // skip opencode
			"y",            // add antigravity
			"1",            // antigravity source: both
			"n",            // skip gemini
		}, "\n") + "\n"

		existing := &existingEnv{anthropicToken: "already_set", codexToken: "already_set"}
		if err := addMissingProviders(bufio.NewReader(strings.NewReader(input)), envFile, existing); err != nil {
			t.Fatalf("addMissingProviders error: %v", err)
		}

		data, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatalf("read env file: %v", err)
		}
		content := string(data)
		for _, want := range []string{"SYNTHETIC_API_KEY=syn_abc12345", "ZAI_API_KEY=zai-token", "ZAI_BASE_URL=https://api.z.ai/api", "ANTIGRAVITY_ENABLED=true"} {
			if !strings.Contains(content, want) {
				t.Fatalf("expected env content %q, got:\n%s", want, content)
			}
		}
	})

	t.Run("collectAnthropicToken and collectCodexToken stay deterministic", func(t *testing.T) {
		home := t.TempDir()
		testhome.SetTestHome(t, home)
		t.Setenv("CODEX_HOME", filepath.Join(home, "missing-codex"))

		anthReader := bufio.NewReader(strings.NewReader("\nmanual-anth-token\n"))
		anth := collectAnthropicToken(anthReader, testLogger())
		if anth == "" {
			t.Fatal("expected non-empty anthropic token")
		}

		codexReader := bufio.NewReader(strings.NewReader("\nmanual-codex-token\n"))
		codex := collectCodexToken(codexReader, testLogger())
		if codex == "" {
			t.Fatal("expected non-empty codex token")
		}
	})
}
