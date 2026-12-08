// Package vault stores short secrets outside the process environment.
//
// The backend in use is reported by Name. A file protected only by directory
// permissions is named file-aes-gcm and is not described as an OS keychain.
// Linux uses secret-tool when it is on PATH. Windows uses DPAPI. Those paths
// are selected in openPlatform.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	fileMagic = "SLV1"
	keyName   = "vault.key"
	blobName  = "vault.bin"
)

// ErrNotFound is returned when the account has no secret.
var ErrNotFound = errors.New("vault: secret not found")

// Store is one local secret store.
type Store interface {
	Name() string
	Put(account, secret string) error
	Get(account string) (string, error)
	Delete(account string) error
	Accounts() ([]string, error)
}

// Open opens the store in dir, creating it with mode 0700 when needed.
func Open(dir string) (Store, error) {
	if dir == "" {
		return nil, errors.New("vault: directory is required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return openPlatform(dir)
}

type blobStore struct {
	dir     string
	name    string
	loadKey func() ([]byte, error)
}

func (s *blobStore) Name() string { return s.name }

func (s *blobStore) Put(account, secret string) error {
	if err := validateAccount(account); err != nil {
		return err
	}
	if secret == "" {
		return errors.New("vault: secret is empty")
	}
	items, err := s.read()
	if err != nil {
		return err
	}
	items[account] = secret
	return s.write(items)
}

func (s *blobStore) Get(account string) (string, error) {
	if err := validateAccount(account); err != nil {
		return "", err
	}
	items, err := s.read()
	if err != nil {
		return "", err
	}
	v, ok := items[account]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (s *blobStore) Delete(account string) error {
	if err := validateAccount(account); err != nil {
		return err
	}
	items, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := items[account]; !ok {
		return ErrNotFound
	}
	delete(items, account)
	return s.write(items)
}

func (s *blobStore) Accounts() ([]string, error) {
	items, err := s.read()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(items))
	for name := range items {
		names = append(names, name)
	}
	return names, nil
}

func (s *blobStore) read() (map[string]string, error) {
	key, err := s.loadKey()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(s.dir, blobName)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	plain, err := decrypt(key, data)
	if err != nil {
		return nil, err
	}
	if len(plain) == 0 {
		return map[string]string{}, nil
	}
	var items map[string]string
	if err := json.Unmarshal(plain, &items); err != nil {
		return nil, fmt.Errorf("vault: blob is not valid json")
	}
	if items == nil {
		items = map[string]string{}
	}
	return items, nil
}

func (s *blobStore) write(items map[string]string) error {
	key, err := s.loadKey()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(items)
	if err != nil {
		return err
	}
	sealed, err := encrypt(key, plain)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, blobName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func validateAccount(account string) error {
	if account == "" || len(account) > 128 {
		return errors.New("vault: account name is empty or too long")
	}
	for _, r := range account {
		if r <= ' ' || r == '/' || r == '\\' {
			return errors.New("vault: account name has an unsupported character")
		}
	}
	return nil
}

func encrypt(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nil, nonce, plain, []byte(fileMagic))
	out := make([]byte, 0, len(fileMagic)+len(nonce)+len(sealed))
	out = append(out, fileMagic...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

func decrypt(key, data []byte) ([]byte, error) {
	if len(data) < len(fileMagic) || string(data[:len(fileMagic)]) != fileMagic {
		return nil, errors.New("vault: blob header is not recognized")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	rest := data[len(fileMagic):]
	if len(rest) < gcm.NonceSize() {
		return nil, errors.New("vault: blob is truncated")
	}
	nonce := rest[:gcm.NonceSize()]
	body := rest[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, body, []byte(fileMagic))
	if err != nil {
		return nil, errors.New("vault: blob could not be decrypted")
	}
	return plain, nil
}

func newKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

func openFile(dir string) (Store, error) {
	return &blobStore{
		dir:  dir,
		name: "file-aes-gcm",
		loadKey: func() ([]byte, error) {
			return fileKey(dir)
		},
	}, nil
}

func fileKey(dir string) ([]byte, error) {
	path := filepath.Join(dir, keyName)
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) != 32 {
			return nil, errors.New("vault: key file has the wrong length")
		}
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0600); err != nil {
		return nil, err
	}
	return key, nil
}
