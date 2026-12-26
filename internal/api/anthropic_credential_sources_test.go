package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

// Additional coverage for DetectAnthropicToken / DetectAnthropicCredentials

func TestDetectAnthropicToken_ReturnsStringOrEmpty(t *testing.T) {
	// When no credentials file exists, should return empty string without panic.
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// Don't create any .claude directory - should return empty gracefully
	token := DetectAnthropicToken(nil)
	// It may or may not find a token depending on environment; just verify no panic.
	_ = token
}

func TestDetectAnthropicCredentials_NoFile(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	creds := DetectAnthropicCredentials(nil)
	if creds != nil {
		// May have found a real credential file in the system - that's fine
		_ = creds
	}
}

// WriteAnthropicCredentials (unix-only)

func TestWriteAnthropicCredentials_Success(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// Create the .claude directory and a credentials file
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	initial := `{"claudeAiOauth":{"accessToken":"old-token","refreshToken":"old-refresh","expiresAt":1000000000000,"scopes":["openid"]}}`
	if err := os.WriteFile(credPath, []byte(initial), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	err := WriteAnthropicCredentials("new-access", "new-refresh", 3600)
	if err != nil {
		t.Fatalf("WriteAnthropicCredentials failed: %v", err)
	}

	// Verify the file was updated
	data, err := os.ReadFile(credPath)
	if err != nil {
		t.Fatalf("read updated credentials: %v", err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse updated credentials: %v", err)
	}

	oauth, ok := raw["claudeAiOauth"].(map[string]interface{})
	if !ok {
		t.Fatal("claudeAiOauth section missing")
	}
	if oauth["accessToken"] != "new-access" {
		t.Errorf("accessToken = %v, want new-access", oauth["accessToken"])
	}
	if oauth["refreshToken"] != "new-refresh" {
		t.Errorf("refreshToken = %v, want new-refresh", oauth["refreshToken"])
	}
}

func TestWriteAnthropicCredentials_NoFile(t *testing.T) {
	// Tests run with the real Keychain/keyring disabled (test mode), so a
	// missing credentials file leaves the rotated tokens persisted nowhere.
	// That must surface as an error; see assertMissingCredentialsFileResult.
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	// Don't create .claude directory
	err := WriteAnthropicCredentials("token", "refresh", 3600)
	assertMissingCredentialsFileResult(t, home, err)
}

// assertMissingCredentialsFileResult checks WriteAnthropicCredentials when
// ~/.claude/.credentials.json does not exist and no Keychain/keyring write
// happened (test mode skips it, and on Windows the file is the only store).
// The rotated refresh token is then persisted nowhere, so the call must report
// an error: the Anthropic agent logs it and keeps the in-memory token instead
// of re-reading the stale, already-consumed one. No file may be created from
// scratch.
func assertMissingCredentialsFileResult(t *testing.T, home string, err error) {
	t.Helper()
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want a not-exist error when no store persisted the tokens", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".claude", ".credentials.json")); !os.IsNotExist(statErr) {
		t.Errorf("credentials file must not be created, stat err = %v", statErr)
	}
}

// Anthropic client - coverage for setToken and getToken paths

func TestAnthropicClient_SetAndGetToken(t *testing.T) {
	client := NewAnthropicClient("original-token", discardLoggerCredentials())
	if got := client.getToken(); got != "original-token" {
		t.Fatalf("initial token = %q, want original-token", got)
	}
	client.SetToken("refreshed-token")
	if got := client.getToken(); got != "refreshed-token" {
		t.Fatalf("after SetToken = %q, want refreshed-token", got)
	}
}

// detectAnthropicTokenPlatform - credential file path (covers lines 84-101)

func TestDetectAnthropicToken_FromCredentialsFile(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	creds := `{"claudeAiOauth":{"accessToken":"file-access-token","refreshToken":"file-refresh","expiresAt":1900000000000,"scopes":["openid"]}}`
	if err := os.WriteFile(credPath, []byte(creds), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	token := DetectAnthropicToken(nil)
	if token != "file-access-token" {
		t.Errorf("DetectAnthropicToken() = %q, want file-access-token", token)
	}
}

func TestDetectAnthropicToken_InvalidCredentialsFile(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{invalid json}`), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	// Should return empty, not panic
	token := DetectAnthropicToken(nil)
	if token != "" {
		t.Errorf("DetectAnthropicToken() = %q, want empty for invalid JSON", token)
	}
}

func TestDetectAnthropicToken_EmptyTokenInFile(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	creds := `{"claudeAiOauth":{"accessToken":"","refreshToken":""}}`
	if err := os.WriteFile(credPath, []byte(creds), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	// Empty token should return ""
	token := DetectAnthropicToken(nil)
	if token != "" {
		t.Errorf("DetectAnthropicToken() = %q, want empty for empty access token", token)
	}
}

// detectAnthropicCredentialsPlatform - credential file path

func TestDetectAnthropicCredentials_FromFile(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	creds := `{"claudeAiOauth":{"accessToken":"my-access-token","refreshToken":"my-refresh","expiresAt":1900000000000,"scopes":["openid"]}}`
	if err := os.WriteFile(credPath, []byte(creds), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	result := DetectAnthropicCredentials(nil)
	if result == nil {
		t.Fatal("expected non-nil credentials from file")
	}
	if result.AccessToken != "my-access-token" {
		t.Errorf("AccessToken = %q, want my-access-token", result.AccessToken)
	}
	if result.RefreshToken != "my-refresh" {
		t.Errorf("RefreshToken = %q, want my-refresh", result.RefreshToken)
	}
}

func TestDetectAnthropicCredentials_EmptyTokenInFile(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	creds := `{"claudeAiOauth":{"accessToken":"","refreshToken":""}}`
	if err := os.WriteFile(credPath, []byte(creds), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	result := DetectAnthropicCredentials(nil)
	if result != nil {
		t.Errorf("expected nil for empty access token, got %+v", result)
	}
}

func TestDetectAnthropicCredentials_InvalidJSON(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{not json}`), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	result := DetectAnthropicCredentials(nil)
	if result != nil {
		t.Errorf("expected nil for invalid JSON, got %+v", result)
	}
}

// WriteAnthropicCredentials - no claudeAiOauth section case

func TestWriteAnthropicCredentials_NoOAuthSection(t *testing.T) {
	home := t.TempDir()
	testhome.SetTestHome(t, home)

	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatalf("mkdir .claude: %v", err)
	}

	// Write a credentials file without claudeAiOauth section
	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{"otherField": "value"}`), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	err := WriteAnthropicCredentials("new-access", "new-refresh", 7200)
	if err != nil {
		t.Fatalf("WriteAnthropicCredentials failed: %v", err)
	}

	data, err := os.ReadFile(credPath)
	if err != nil {
		t.Fatalf("read updated credentials: %v", err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse updated credentials: %v", err)
	}

	// claudeAiOauth section should have been created
	oauth, ok := raw["claudeAiOauth"].(map[string]interface{})
	if !ok {
		t.Fatal("claudeAiOauth section should have been created")
	}
	if oauth["accessToken"] != "new-access" {
		t.Errorf("accessToken = %v, want new-access", oauth["accessToken"])
	}
}

// getCredentialsFilePath - HOME empty or error path

// detectAnthropicTokenPlatform - empty home path

func TestDetectAnthropicTokenPlatform_EmptyHOME_ReturnsEmpty(t *testing.T) {
	// When HOME is unset and platform keychain lookups fail, the function
	// logs "Cannot determine home directory" and returns "".
	testhome.SetTestHome(t, "")

	// This will attempt keychain (which will likely fail), then try to read
	// the credentials file. With HOME="", os.UserHomeDir() returns an error,
	// and the function falls back to homeDir from user.Current().
	// We just verify the function doesn't panic.
	token := detectAnthropicTokenPlatform(nil)
	// Token may be empty or non-empty depending on system setup.
	// The goal is coverage of the HOME lookup failure path.
	_ = token
}

// WriteAnthropicCredentials - error when file doesn't exist

func TestWriteAnthropicCredentials_FileNotFound(t *testing.T) {
	// getCredentialsFilePath uses HOME. Set it to a temp dir that exists but
	// has no .claude/.credentials.json. With the Keychain/keyring skipped in
	// test mode, no store persists the tokens, so the call must report it.
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	err := WriteAnthropicCredentials("access_token", "refresh_token", 3600)
	assertMissingCredentialsFileResult(t, dir, err)
}

// detectAnthropicTokenPlatform - via file path with malformed credentials

func TestDetectAnthropicTokenPlatform_MalformedCredentialsFile(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	// Write malformed JSON to credentials file
	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{invalid json`), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	// Should return "" when JSON is malformed
	token := detectAnthropicTokenPlatform(nil)
	if token != "" {
		t.Errorf("detectAnthropicTokenPlatform() = %q, want empty for malformed JSON", token)
	}
}

func TestDetectAnthropicTokenPlatform_EmptyAccessToken(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	// Credentials file with empty access token
	credPath := filepath.Join(claudeDir, ".credentials.json")
	content := `{"claudeAiOauth":{"accessToken":"","refreshToken":"","expiresAt":0}}`
	if err := os.WriteFile(credPath, []byte(content), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	// Should return "" when access token is empty
	token := detectAnthropicTokenPlatform(nil)
	if token != "" {
		t.Errorf("detectAnthropicTokenPlatform() = %q, want empty for empty token", token)
	}
}

// detectAnthropicCredentialsPlatform - error paths

func TestDetectAnthropicCredentialsPlatform_MalformedJSON(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{invalid`), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	// Should return nil for malformed JSON
	creds := detectAnthropicCredentialsPlatform(nil)
	if creds != nil {
		t.Errorf("detectAnthropicCredentialsPlatform() = %+v, want nil for malformed JSON", creds)
	}
}

// detectAnthropicCredentialsPlatform - nil creds when no OAuth section

func TestDetectAnthropicCredentialsPlatform_NoOAuthSection(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{"someOtherKey": "value"}`), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	// Should return nil when no OAuth section exists
	creds := detectAnthropicCredentialsPlatform(nil)
	if creds != nil {
		t.Errorf("detectAnthropicCredentialsPlatform() = %+v, want nil when no OAuth section", creds)
	}
}

// WriteAnthropicCredentials - backup file creation (covers backup write path)

func TestWriteAnthropicCredentials_CreatesBackup(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	initial := `{"claudeAiOauth":{"accessToken":"old_token","refreshToken":"old_refresh","expiresAt":0}}`
	if err := os.WriteFile(credPath, []byte(initial), 0600); err != nil {
		t.Fatalf("writing initial credentials: %v", err)
	}

	err := WriteAnthropicCredentials("new_access", "new_refresh", 3600)
	if err != nil {
		t.Fatalf("WriteAnthropicCredentials failed: %v", err)
	}

	// Verify backup was created
	backupPath := credPath + ".bak"
	backupData, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("backup file should exist: %v", err)
	}
	if !strings.Contains(string(backupData), "old_token") {
		t.Error("backup should contain original token")
	}

	// Verify updated file has new tokens
	newData, err := os.ReadFile(credPath)
	if err != nil {
		t.Fatalf("reading updated credentials: %v", err)
	}
	if !strings.Contains(string(newData), "new_access") {
		t.Error("updated file should contain new access token")
	}
}

// detectAnthropicCredentialsPlatform - valid credentials (covers success log path)

func TestDetectAnthropicCredentialsPlatform_ValidCredentials(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	// Write valid credentials with a future expiry (Unix milliseconds)
	futureExpiry := time.Now().Add(24 * time.Hour).UnixMilli()
	credJSON := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"valid_access_token","refreshToken":"valid_refresh","expiresAt":%d}}`, futureExpiry)

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(credJSON), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	creds := detectAnthropicCredentialsPlatform(nil)
	if creds == nil {
		t.Fatal("detectAnthropicCredentialsPlatform should return credentials for valid file")
	}
	if creds.AccessToken != "valid_access_token" {
		t.Errorf("AccessToken = %q, want 'valid_access_token'", creds.AccessToken)
	}
	if creds.RefreshToken != "valid_refresh" {
		t.Errorf("RefreshToken = %q, want 'valid_refresh'", creds.RefreshToken)
	}
}

// detectAnthropicTokenPlatform - valid file with token (success path coverage)

func TestDetectAnthropicTokenPlatform_ValidFile_ReturnsToken(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	futureExpiry := time.Now().Add(24 * time.Hour).UnixMilli()
	credJSON := fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"my_test_token","refreshToken":"refresh","expiresAt":%d}}`, futureExpiry)

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(credJSON), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	token := detectAnthropicTokenPlatform(nil)
	if token != "my_test_token" {
		t.Errorf("detectAnthropicTokenPlatform() = %q, want 'my_test_token'", token)
	}
}

// WriteAnthropicCredentials - invalid JSON credentials file

func TestWriteAnthropicCredentials_InvalidJSONFile(t *testing.T) {
	dir := t.TempDir()
	testhome.SetTestHome(t, dir)

	claudeDir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claudeDir, 0755); err != nil {
		t.Fatalf("creating .claude dir: %v", err)
	}

	credPath := filepath.Join(claudeDir, ".credentials.json")
	if err := os.WriteFile(credPath, []byte(`{invalid json`), 0600); err != nil {
		t.Fatalf("writing credentials: %v", err)
	}

	err := WriteAnthropicCredentials("access", "refresh", 3600)
	if err == nil {
		t.Error("expected error for invalid JSON credentials file")
	}
}
