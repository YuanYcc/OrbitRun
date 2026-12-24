package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// addMissingProviders() - all providers answered "n"

func TestAddMissingProviders_AllSkipped(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	// Disable keychain tools so no auto-detect occurs
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// All "missing" providers are answered "n"
	input := strings.Join([]string{
		"n", // skip zai
		"n", // skip anthropic
		"n", // skip codex
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	content := string(data)
	// Should only have the original content - no new providers
	if strings.Contains(content, "ZAI_API_KEY") {
		t.Fatal("unexpected ZAI_API_KEY in env")
	}
	if strings.Contains(content, "ANTHROPIC_TOKEN") {
		t.Fatal("unexpected ANTHROPIC_TOKEN in env")
	}
	if strings.Contains(content, "CODEX_TOKEN") {
		t.Fatal("unexpected CODEX_TOKEN in env")
	}
	if strings.Contains(content, "ANTIGRAVITY_ENABLED") {
		t.Fatal("unexpected ANTIGRAVITY_ENABLED in env")
	}
}

func TestAddMissingProviders_ZaiSkippedAnthropicAdded(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	// Disable keychain tools so no auto-detect occurs
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// Zai=n, Anthropic=y (manual), Codex=n, Antigravity=n, Gemini=n
	input := strings.Join([]string{
		"n",        // skip zai
		"y",        // add anthropic (no auto-detect found -> promptYesNo shown)
		"anth-tok", // manual anthropic token
		"n",        // skip codex
		"n",        // skip antigravity
		"n",        // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "ANTHROPIC_TOKEN=anth-tok") {
		t.Fatalf("expected ANTHROPIC_TOKEN in env, got:\n%s", data)
	}
}

// addMissingProviders() - auto-detect anthropic path

func TestAddMissingProviders_AnthropicAutoDetected(t *testing.T) {

	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	// Disable keychain lookup tools so file fallback is used
	t.Setenv("PATH", "")

	// Create .claude/.credentials.json with a valid token (claudeAiOauth format)
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	credsJSON := `{"claudeAiOauth":{"accessToken":"auto-anth-tok"}}`
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte(credsJSON), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// zai=n, anthropic auto-detected -> accept ("y"), codex=n, antigravity=n, gemini=n
	input := strings.Join([]string{
		"n", // skip zai
		"y", // accept auto-detected anthropic
		"n", // skip codex
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "ANTHROPIC_TOKEN=auto-anth-tok") {
		t.Fatalf("expected ANTHROPIC_TOKEN auto-detected in env:\n%s", data)
	}
}

// addMissingProviders() - file open error path

func TestAddMissingProviders_FileOpenError(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	// Use a non-existent env file (can't be opened for append)
	envFile := filepath.Join(t.TempDir(), "nonexistent-dir", ".env")

	existing := &existingEnv{syntheticKey: "existing"}
	reader := bufio.NewReader(strings.NewReader("\n"))
	err := addMissingProviders(reader, envFile, existing)
	if err == nil {
		t.Fatal("expected error when env file can't be opened")
	}
	if !strings.Contains(err.Error(), "failed to open .env") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// addMissingProviders() - zai added path

func TestAddMissingProviders_ZaiAdded(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// zai=y (add), rest=n
	input := strings.Join([]string{
		"y",          // add zai
		"zai-newkey", // zai key
		"y",          // use default URL
		"n",          // skip anthropic
		"n",          // skip codex
		"n",          // skip antigravity
		"n",          // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "ZAI_API_KEY=zai-newkey") {
		t.Fatalf("expected ZAI_API_KEY in env:\n%s", data)
	}
}

// addMissingProviders() - antigravity added path

func TestAddMissingProviders_AntigravityAdded(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// zai=n, anthropic=n, codex=n, opencode=n, antigravity=y, gemini=n
	input := strings.Join([]string{
		"n", // skip zai
		"n", // skip anthropic
		"n", // skip codex
		"n", // skip opencode
		"y", // add antigravity
		"1", // antigravity source: both
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "ANTIGRAVITY_ENABLED=true") {
		t.Fatalf("expected ANTIGRAVITY_ENABLED in env:\n%s", data)
	}
}

// addMissingProviders() - Gemini auto-detected from the home directory

// The Gemini CLI credential lookup must resolve the home directory the same
// way everywhere: on Windows os.UserHomeDir reads USERPROFILE and $HOME is
// normally unset, so reading $HOME directly never detected Gemini there.
func TestAddMissingProviders_GeminiAutoDetectedFromHome(t *testing.T) {
	for _, tc := range []struct {
		name      string
		withCreds bool
	}{
		{"credentials present", true},
		{"credentials absent", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			testhome.SetTestHome(t, home)
			if tc.withCreds {
				credPath := filepath.Join(home, ".gemini", "oauth_creds.json")
				if err := os.MkdirAll(filepath.Dir(credPath), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(credPath, []byte(`{}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			envFile := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
				t.Fatalf("write env: %v", err)
			}

			// Every other provider is already configured, so the Gemini prompt
			// is the first one asked. An empty answer takes the default: yes
			// when credentials were detected, no otherwise.
			existing := &existingEnv{
				syntheticKey:       "syn_existing",
				zaiKey:             "zai",
				anthropicToken:     "anthropic",
				codexToken:         "codex",
				openCodeEnabled:    true,
				antigravityEnabled: true,
				grokEnabled:        true,
				ollamaKey:          "ollama",
			}
			reader := bufio.NewReader(strings.NewReader("\n"))
			captureStdout(t, func() {
				if err := addMissingProviders(reader, envFile, existing); err != nil {
					t.Fatalf("addMissingProviders error: %v", err)
				}
			})

			data, err := os.ReadFile(envFile)
			if err != nil {
				t.Fatalf("read env: %v", err)
			}
			if got := strings.Contains(string(data), "GEMINI_ENABLED=true"); got != tc.withCreds {
				t.Fatalf("GEMINI_ENABLED written = %v, want %v:\n%s", got, tc.withCreds, data)
			}
		})
	}
}

// addMissingProviders() - codex manual path (no auto-detect)

func TestAddMissingProviders_CodexManualPath(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// No codex auto-detect -> user says "y" -> manual entry
	input := strings.Join([]string{
		"n",         // skip zai
		"n",         // skip anthropic
		"y",         // add codex (no auto-detect, manual)
		"codex-man", // codex manual token
		"n",         // skip antigravity
		"n",         // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "CODEX_TOKEN=codex-man") {
		t.Fatalf("expected CODEX_TOKEN in env:\n%s", data)
	}
}

// addMissingProviders() - anthropic auto-detect decline path

func TestAddMissingProviders_AnthropicAutoDetectDeclined(t *testing.T) {

	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	// Create credentials file
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o700); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}
	credsJSON := `{"claudeAiOauth":{"accessToken":"auto-anth"}}`
	if err := os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte(credsJSON), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// zai=n, anthropic auto-detected -> decline ("n"), codex=n, antigravity=n, gemini=n
	input := strings.Join([]string{
		"n", // skip zai
		"n", // decline auto-detected anthropic
		"n", // skip codex
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	// anthropic should NOT have been added
	if strings.Contains(string(data), "ANTHROPIC_TOKEN") {
		t.Fatalf("ANTHROPIC_TOKEN should NOT be in env:\n%s", data)
	}
}

// addMissingProviders() - codex auto-detect decline path

func TestAddMissingProviders_CodexAutoDetectDeclined(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	authJSON := `{"tokens":{"access_token":"auto-codex-tok"}}`
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// zai=n, anthropic=n, codex auto-detected -> decline ("n"), antigravity=n, gemini=n
	input := strings.Join([]string{
		"n", // skip zai
		"n", // skip anthropic (no auto-detect)
		"n", // decline auto-detected codex
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	// codex should NOT have been added
	if strings.Contains(string(data), "CODEX_TOKEN") {
		t.Fatalf("CODEX_TOKEN should NOT be in env:\n%s", data)
	}
}

// addMissingProviders() - synthetic added path

func TestAddMissingProviders_SyntheticAdded(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("ZAI_API_KEY=zai_existing\nZAI_BASE_URL=https://api.z.ai/api\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// synthetic=y, rest=n (zai already configured)
	input := strings.Join([]string{
		"y",            // add synthetic
		"syn_abc12345", // synthetic key
		"n",            // skip anthropic
		"n",            // skip codex
		"n",            // skip antigravity
		"n",            // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{zaiKey: "zai_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "SYNTHETIC_API_KEY=syn_abc12345") {
		t.Fatalf("expected SYNTHETIC_API_KEY in env:\n%s", data)
	}
}

// addMissingProviders() - codex auto-detected path

func TestAddMissingProviders_CodexAutoDetected(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)

	authJSON := `{"tokens":{"access_token":"auto-codex-tok"}}`
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// No anthropic creds -> zai=n, anthropic=n, codex auto-detected -> accept, antigravity=n, gemini=n
	input := strings.Join([]string{
		"n", // skip zai
		"n", // skip anthropic
		"y", // accept auto-detected codex
		"n", // skip antigravity
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing"}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if !strings.Contains(string(data), "CODEX_TOKEN=auto-codex-tok") {
		t.Fatalf("expected CODEX_TOKEN auto-detected in env:\n%s", data)
	}
}

// addMissingProviders() - existing env with antigravity already enabled

func TestAddMissingProviders_AntigravityAlreadyEnabled(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_HOME", filepath.Join(home, "no-codex"))
	t.Setenv("PATH", "")

	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("SYNTHETIC_API_KEY=syn_existing\nANTIGRAVITY_ENABLED=true\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	// Skip all providers
	input := strings.Join([]string{
		"n", // skip zai
		"n", // skip anthropic
		"n", // skip codex
		"n", // skip gemini
	}, "\n") + "\n"

	existing := &existingEnv{syntheticKey: "syn_existing", antigravityEnabled: true}
	reader := bufio.NewReader(strings.NewReader(input))
	if err := addMissingProviders(reader, envFile, existing); err != nil {
		t.Fatalf("addMissingProviders error: %v", err)
	}
}
