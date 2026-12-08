package web

import (
	"path/filepath"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestLegacyPasswordUpgradesToBcrypt(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "onwatch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const password = "correct horse battery"
	legacy := legacyHashPassword(password)
	if err := s.UpsertUser("admin", legacy); err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore("admin", legacy, s)
	if _, ok := sessions.Authenticate("admin", password); !ok {
		t.Fatal("legacy password was rejected")
	}
	stored, err := s.GetUser("admin")
	if err != nil {
		t.Fatal(err)
	}
	if IsLegacyHash(stored) {
		t.Fatal("stored hash is still SHA-256")
	}
	if !CheckPasswordHash(password, stored) {
		t.Fatal("upgraded hash does not match the password")
	}
	if _, ok := sessions.Authenticate("admin", password); !ok {
		t.Fatal("login failed after the upgrade")
	}
}
