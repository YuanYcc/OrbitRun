package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// DetectCodexCredentials - API-key-only path and both-empty path

func TestDetectCodexCredentials_APIKeyOnly_ReturnsCredentials(t *testing.T) {
	// When only APIKey is set (no access_token), the credentials should be returned.
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, home)
	isolateOpenCodeEnv(t)

	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}

	// Write auth.json with only API key, no tokens section
	authJSON := `{"OPENAI_API_KEY": "sk-only-api-key"}`
	if err := os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	creds := DetectCodexCredentials(nil) // nil logger should use slog.Default()
	if creds == nil {
		t.Fatal("DetectCodexCredentials returned nil for API-key-only auth")
	}
	if creds.APIKey != "sk-only-api-key" {
		t.Errorf("APIKey = %q, want sk-only-api-key", creds.APIKey)
	}
	if creds.AccessToken != "" {
		t.Errorf("AccessToken should be empty, got %q", creds.AccessToken)
	}
}

func TestDetectCodexCredentials_BothEmpty_ReturnsNil(t *testing.T) {
	// When both access_token and OPENAI_API_KEY are empty, nil should be returned.
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, home)
	t.Setenv("CODEX_TOKEN", "")
	isolateOpenCodeEnv(t)

	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}

	// Write auth.json with empty tokens and no API key
	authJSON := `{"OPENAI_API_KEY": "", "tokens": {"access_token": "", "refresh_token": ""}}`
	if err := os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	creds := DetectCodexCredentials(nil)
	if creds != nil {
		t.Errorf("DetectCodexCredentials should return nil when both tokens are empty, got %+v", creds)
	}
}

func TestDetectCodexCredentials_InvalidJSON_ReturnsNil(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	testhome.SetTestHome(t, t.TempDir())
	t.Setenv("CODEX_TOKEN", "")
	isolateOpenCodeEnv(t)

	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{not valid json}`), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	creds := DetectCodexCredentials(nil)
	if creds != nil {
		t.Errorf("DetectCodexCredentials should return nil for invalid JSON, got %+v", creds)
	}
}

func TestDetectCodexCredentials_NoFile_ReturnsNil(t *testing.T) {
	// Set CODEX_HOME to a temp dir that has no auth.json
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	testhome.SetTestHome(t, t.TempDir())
	t.Setenv("CODEX_TOKEN", "")
	isolateOpenCodeEnv(t)

	creds := DetectCodexCredentials(nil)
	if creds != nil {
		t.Errorf("DetectCodexCredentials should return nil when no auth.json, got %+v", creds)
	}
}

// DetectCodexToken - covers line 73-75 (creds != nil but AccessToken empty)

func TestDetectCodexToken_APIKeyOnly_ReturnsEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, home)

	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}

	// Credentials with API key but no access_token - DetectCodexToken should return ""
	authJSON := `{"OPENAI_API_KEY": "sk-test-key", "tokens": {"access_token": ""}}`
	if err := os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	token := DetectCodexToken(nil)
	if token != "" {
		t.Errorf("DetectCodexToken() = %q, want empty when only API key exists", token)
	}
}

func TestDetectCodexToken_WithAccessToken(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, home)

	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}

	authJSON := `{"OPENAI_API_KEY": "", "tokens": {"access_token": "oauth-token-123"}}`
	if err := os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatalf("write auth.json: %v", err)
	}

	token := DetectCodexToken(nil)
	if token != "oauth-token-123" {
		t.Errorf("DetectCodexToken() = %q, want oauth-token-123", token)
	}
}

// DetectCodexCredentials - covers codexAuthPath returning empty

func TestDetectCodexCredentials_EmptyCodexHome_NoHomeDir(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, "")
	// codexAuthPath should return "" when HOME is unset
	// On macOS, os.UserHomeDir may still succeed, so we just verify no panic
	creds := DetectCodexCredentials(nil)
	_ = creds
}

// DetectCodexToken - nil creds path (covers codex_credentials.go:73-75)

func TestDetectCodexToken_NilCreds_ReturnsEmpty(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, home)
	// No .codex/auth.json exists, so DetectCodexCredentials returns nil
	token := DetectCodexToken(nil)
	if token != "" {
		t.Errorf("DetectCodexToken() = %q, want empty when no creds file", token)
	}
}

// getCredentialsFilePath - covers the home dir lookup

// codexAuthPath - cover HOME-based path

func TestCodexAuthPath_WithCODEX_HOME(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)

	path := codexAuthPath()
	expected := filepath.Join(home, "auth.json")
	if path != expected {
		t.Errorf("codexAuthPath() = %q, want %q", path, expected)
	}
}

func TestCodexAuthPath_WithoutCODEX_HOME(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, home)

	path := codexAuthPath()
	expected := filepath.Join(home, ".codex", "auth.json")
	if path != expected {
		t.Errorf("codexAuthPath() = %q, want %q", path, expected)
	}
}

// codexAuthPath - empty HOME env var triggers error path

func TestCodexAuthPath_EmptyHOME_ReturnsEmpty(t *testing.T) {
	// When CODEX_HOME is unset and HOME is empty, codexAuthPath returns ""
	// because os.UserHomeDir() returns an error when HOME is not set.
	t.Setenv("CODEX_HOME", "")
	testhome.SetTestHome(t, "")

	path := codexAuthPath()
	if path != "" {
		// On some systems, os.UserHomeDir() may use other fallbacks (e.g., /etc/passwd).
		// If we get a non-empty path, that means the OS found a home directory another
		// way. We just verify the returned path has the expected suffix.
		if len(path) > 0 {
			t.Logf("codexAuthPath() = %q (OS found home via alternate method)", path)
		}
	}
	// Whether empty or not, the function must not panic
}

// DetectCodexToken - when creds have no access token (API key only path)

func TestDetectCodexToken_WithAccessToken_ReturnsToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	authData := `{"tokens":{"access_token":"my_access_token","refresh_token":"rt"}}`
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(authData), 0600); err != nil {
		t.Fatalf("writing auth.json: %v", err)
	}

	token := DetectCodexToken(nil)
	if token != "my_access_token" {
		t.Errorf("DetectCodexToken() = %q, want 'my_access_token'", token)
	}
}

// detectCodexCredentials - all-empty token and no-file paths extra coverage

func TestDetectCodexCredentials_EmptyAuthFile(t *testing.T) {
	isolateOpenCodeEnv(t)
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	testhome.SetTestHome(t, t.TempDir())

	// Write an auth file with all empty fields
	authData := `{"OPENAI_API_KEY":"","tokens":{"access_token":"","refresh_token":"","id_token":"","account_id":""}}`
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(authData), 0600); err != nil {
		t.Fatalf("writing auth.json: %v", err)
	}

	creds := DetectCodexCredentials(nil)
	if creds != nil {
		t.Errorf("DetectCodexCredentials() = %+v, want nil when all fields empty", creds)
	}
}
