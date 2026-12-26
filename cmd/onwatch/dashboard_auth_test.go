package main

import (
	"bytes"
	"encoding/hex"
	"path/filepath"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/web"
)

// initEncryptionSalt() - test with existing valid salt in DB

func TestInitEncryptionSalt_ExistingSalt(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	db, err := store.New(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	logger := testLogger()

	// First call generates and stores a salt
	if err := initEncryptionSalt(db, logger); err != nil {
		t.Fatalf("first initEncryptionSalt: %v", err)
	}

	// Second call should load the existing salt
	if err := initEncryptionSalt(db, logger); err != nil {
		t.Fatalf("second initEncryptionSalt: %v", err)
	}
}

// initEncryptionSalt() - test with invalid salt in DB (should regenerate)

func TestInitEncryptionSalt_InvalidSaltInDB(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	db, err := store.New(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	logger := testLogger()

	// Set an invalid salt (wrong length)
	if err := db.SetSetting("encryption_salt", "short"); err != nil {
		t.Fatalf("set setting: %v", err)
	}

	// Should detect invalid salt and regenerate
	if err := initEncryptionSalt(db, logger); err != nil {
		t.Fatalf("initEncryptionSalt with invalid salt: %v", err)
	}

	// Verify a valid salt is now stored
	salt, err := db.GetSetting("encryption_salt")
	if err != nil {
		t.Fatalf("get setting: %v", err)
	}
	if len(salt) != 32 { // 16 bytes = 32 hex chars
		t.Fatalf("expected 32 hex chars, got %d: %s", len(salt), salt)
	}
}

func TestInitEncryptionSalt_LoadsAndGenerates(t *testing.T) {
	t.Run("loads existing valid salt", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		defer s.Close()

		existing := make([]byte, 16)
		for i := range existing {
			existing[i] = byte(i + 1)
		}
		if err := s.SetSetting("encryption_salt", hex.EncodeToString(existing)); err != nil {
			t.Fatalf("set setting: %v", err)
		}

		if err := initEncryptionSalt(s, testLogger()); err != nil {
			t.Fatalf("initEncryptionSalt error: %v", err)
		}
		if got := web.GetEncryptionSalt(); !bytes.Equal(got, existing) {
			t.Fatalf("loaded salt mismatch: got %x want %x", got, existing)
		}
	})

	t.Run("generates and stores when missing", func(t *testing.T) {
		s, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		defer s.Close()

		if err := initEncryptionSalt(s, testLogger()); err != nil {
			t.Fatalf("initEncryptionSalt error: %v", err)
		}

		saltHex, err := s.GetSetting("encryption_salt")
		if err != nil {
			t.Fatalf("get setting: %v", err)
		}
		salt, err := hex.DecodeString(saltHex)
		if err != nil {
			t.Fatalf("decode stored salt: %v", err)
		}
		if len(salt) != 16 {
			t.Fatalf("expected 16-byte salt, got %d", len(salt))
		}
	})
}
