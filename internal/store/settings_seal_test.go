package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderSettingsAreSealedAtRestAndMigrate(t *testing.T) {
	t.Setenv("SOUNDINGLINE_VAULT_BACKEND", "file")
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "onwatch.db")
	s, err := New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	const plain = `{"deepseek":{"api_key":"sk-seal-test-value"}}`
	if _, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES ('provider_settings', ?)`, plain); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSetting("provider_settings")
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Fatalf("read %s", got)
	}
	var stored string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'provider_settings'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "enc:") {
		t.Fatalf("stored value was not encrypted: %s", stored)
	}
	if strings.Contains(stored, "sk-seal-test-value") {
		t.Fatal("ciphertext contains the api key")
	}

	s2, err := New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	again, err := s2.GetSetting("provider_settings")
	if err != nil || again != plain {
		t.Fatalf("reopen %q err %v", again, err)
	}

	if err := s2.SetSetting("provider_settings", `{"deepseek":{"api_key":"sk-rotated"}}`); err != nil {
		t.Fatal(err)
	}
	if err := s2.db.QueryRow(`SELECT value FROM settings WHERE key = 'provider_settings'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "sk-rotated") || !strings.HasPrefix(stored, "enc:") {
		t.Fatalf("write left a readable secret: %s", stored)
	}
}
