package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/vault"
)

// providerSettingsKey is the settings row that holds dashboard provider
// credentials. It is the only row sealed by the vault key.
const providerSettingsKey = "provider_settings"

const providerSettingsAccount = "provider-settings-key"

func (s *Store) getSettingRaw(key string) (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("store.GetSetting: %w", err)
	}
	return value, nil
}

func (s *Store) setSettingRaw(key, value string) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, value)
	if err != nil {
		return fmt.Errorf("store.SetSetting: %w", err)
	}
	return nil
}

// openProviderSettings returns the plaintext. migrated is true when raw was
// legacy plaintext and sealed is the ciphertext that should replace it.
func (s *Store) openProviderSettings(raw string) (plain, sealed string, migrated bool, err error) {
	key, err := s.providerSettingsKey()
	if err != nil {
		return "", "", false, err
	}
	if strings.HasPrefix(raw, "enc:") {
		plain, err = decryptSetting(strings.TrimPrefix(raw, "enc:"), key)
		return plain, raw, false, err
	}
	sealed, err = encryptSetting(raw, key)
	if err != nil {
		return "", "", false, err
	}
	return raw, sealed, true, nil
}

func (s *Store) sealProviderSettings(plain string) (string, error) {
	if plain == "" || strings.HasPrefix(plain, "enc:") {
		return plain, nil
	}
	key, err := s.providerSettingsKey()
	if err != nil {
		return "", err
	}
	return encryptSetting(plain, key)
}

func (s *Store) compareAndSetProviderSettings(expected, value string) (bool, error) {
	raw, err := s.getSettingRaw(providerSettingsKey)
	if err != nil {
		return false, err
	}
	current := raw
	if raw != "" {
		plain, _, _, err := s.openProviderSettings(raw)
		if err != nil {
			return false, err
		}
		current = plain
	}
	if current != expected {
		return false, nil
	}
	sealed, err := s.sealProviderSettings(value)
	if err != nil {
		return false, err
	}
	if err := s.setSettingRaw(providerSettingsKey, sealed); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) providerSettingsKey() (string, error) {
	s.sealMu.Lock()
	defer s.sealMu.Unlock()
	if s.sealReady {
		return s.sealKey, s.sealErr
	}
	key, err := s.loadProviderSettingsKey()
	s.sealKey = key
	s.sealErr = err
	s.sealReady = err == nil
	return key, err
}

func (s *Store) loadProviderSettingsKey() (string, error) {
	if s.dbPath == "" || s.dbPath == ":memory:" {
		return newSettingsKey()
	}
	dir := filepath.Join(filepath.Dir(s.dbPath), "vault")
	store, err := vault.Open(dir)
	if err != nil {
		return "", fmt.Errorf("store: open settings vault: %w", err)
	}
	existing, err := store.Get(providerSettingsAccount)
	if err == nil && existing != "" {
		return existing, nil
	}
	if err != nil && !errors.Is(err, vault.ErrNotFound) {
		return "", err
	}
	key, err := newSettingsKey()
	if err != nil {
		return "", err
	}
	if err := store.Put(providerSettingsAccount, key); err != nil {
		return "", err
	}
	return key, nil
}

// encryptSetting matches notify.EncryptForStorage (enc: + base64 nonce and
// ciphertext) so a row written here is the same shape as onWatch pull
// request 131. The key is the vault secret, not the dashboard password.
func encryptSetting(plain, keyHex string) (string, error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != 32 {
		return "", errors.New("store: settings key is not 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), []byte("provider_settings"))
	return "enc:" + base64.StdEncoding.EncodeToString(sealed), nil
}

func decryptSetting(encoded, keyHex string) (string, error) {
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != 32 {
		return "", errors.New("store: settings key is not 32 bytes")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("store: settings ciphertext is truncated")
	}
	nonce, body := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, []byte("provider_settings"))
	if err != nil {
		return "", errors.New("store: settings ciphertext could not be decrypted")
	}
	return string(plain), nil
}

func newSettingsKey() (string, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return "", err
	}
	return hex.EncodeToString(key), nil
}
