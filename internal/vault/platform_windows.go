//go:build windows

package vault

import (
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openPlatform(dir string) (Store, error) {
	if os.Getenv("SOUNDINGLINE_VAULT_BACKEND") == "file" {
		return openFile(dir)
	}
	return &dpapiStore{dir: dir}, nil
}

// dpapiStore seals the whole secret map with CryptProtectData. The blob can
// be unprotected only by the same Windows user on this machine.
type dpapiStore struct {
	dir string
}

func (s *dpapiStore) Name() string { return "windows-dpapi" }

func (s *dpapiStore) Put(account, secret string) error {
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

func (s *dpapiStore) Get(account string) (string, error) {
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

func (s *dpapiStore) Delete(account string) error {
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

func (s *dpapiStore) Accounts() ([]string, error) {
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

func (s *dpapiStore) path() string { return filepath.Join(s.dir, "vault.dpapi") }

func (s *dpapiStore) read() (map[string]string, error) {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	plain, err := dpapiUnprotect(data)
	if err != nil {
		return nil, err
	}
	return decodeItems(plain)
}

func (s *dpapiStore) write(items map[string]string) error {
	plain, err := encodeItems(items)
	if err != nil {
		return err
	}
	sealed, err := dpapiProtect(plain)
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

func dpapiProtect(plain []byte) ([]byte, error) {
	in := blobFrom(plain)
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, errors.New("vault: DPAPI protect failed")
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data))))
	return copyBlob(out), nil
}

func dpapiUnprotect(data []byte) ([]byte, error) {
	in := blobFrom(data)
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, errors.New("vault: DPAPI unprotect failed")
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data))))
	return copyBlob(out), nil
}

func blobFrom(b []byte) windows.DataBlob {
	if len(b) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func copyBlob(b windows.DataBlob) []byte {
	if b.Size == 0 || b.Data == nil {
		return nil
	}
	out := make([]byte, b.Size)
	src := unsafe.Slice(b.Data, b.Size)
	copy(out, src)
	return out
}
