package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFileVaultRoundTrip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file backend is the non-Windows path")
	}
	dir := t.TempDir()
	// Hide secret-tool so Open selects the file backend.
	t.Setenv("PATH", dir)
	secretToolPath = "secret-tool"

	s, err := Open(filepath.Join(dir, "vault"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Name() != "file-aes-gcm" {
		t.Fatalf("backend %s, want file-aes-gcm when secret-tool is absent", s.Name())
	}
	if err := s.Put("DEEPSEEK_API_KEY", "sk-test-value-not-real"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("DEEPSEEK_API_KEY")
	if err != nil || got != "sk-test-value-not-real" {
		t.Fatalf("get %q err %v", got, err)
	}
	blob, err := os.ReadFile(filepath.Join(dir, "vault", blobName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), "sk-test-value-not-real") {
		t.Fatal("ciphertext file contains the secret")
	}
	if err := s.Delete("DEEPSEEK_API_KEY"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("DEEPSEEK_API_KEY"); err != ErrNotFound {
		t.Fatalf("after delete err %v", err)
	}
}

func TestSecretToolBackend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("secret-tool is the Linux path")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "secret-tool")
	body := `#!/bin/sh
export PATH="/usr/bin:/bin:$PATH"
store="$SOUNDINGLINE_TEST_KEYRING"
mkdir -p "$(dirname "$store")"
if [ "$1" = "lookup" ]; then
  if [ -s "$store" ]; then cat "$store"; exit 0; fi
  exit 1
fi
if [ "$1" = "store" ]; then
  cat > "$store"
  exit 0
fi
exit 1
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SOUNDINGLINE_VAULT_BACKEND", "")
	t.Setenv("SOUNDINGLINE_TEST_KEYRING", filepath.Join(dir, "keyring.txt"))
	secretToolPath = "secret-tool"

	vaultDir := filepath.Join(dir, "vault")
	s, err := Open(vaultDir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" {
		// A Linux utility on PATH must not override the platform backend.
		if s.Name() != "file-aes-gcm" {
			t.Fatalf("unexpected platform backend %s", s.Name())
		}
		if _, err := os.Stat(filepath.Join(dir, "keyring.txt")); !os.IsNotExist(err) {
			t.Fatal("unexpected Linux keyring access")
		}
		return
	}
	if s.Name() != "linux-secret-service" {
		t.Fatalf("backend %s", s.Name())
	}
	if err := s.Put("OPENAI_API_KEY", "sk-live-looking-value"); err != nil {
		t.Fatal(err)
	}
	keyring, err := os.ReadFile(filepath.Join(dir, "keyring.txt"))
	if err != nil {
		t.Fatal(err)
	}
	s2, err := Open(vaultDir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s2.Get("OPENAI_API_KEY")
	if err != nil || got != "sk-live-looking-value" {
		t.Fatalf("reopen get %q err %v", got, err)
	}
	keyring, err = os.ReadFile(filepath.Join(dir, "keyring.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(keyring), "sk-live-looking-value") {
		t.Fatal("keyring received the secret instead of the wrapping key")
	}
}

func TestRejectsEmptySecret(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	secretToolPath = "secret-tool"
	s, err := openFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("A", ""); err == nil {
		t.Fatal("empty secret was stored")
	}
}
