package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

const (
	secretService = "soundingline"
	secretAccount = "vault-key"
)

// secretToolPath is the executable used for Linux secret-service. Tests replace it.
var secretToolPath = "secret-tool"

func openSecretTool(dir string) (Store, error) {
	if _, err := exec.LookPath(secretToolPath); err != nil {
		return nil, err
	}
	return &blobStore{
		dir:  dir,
		name: "linux-secret-service",
		loadKey: func() ([]byte, error) {
			return secretToolKey()
		},
	}, nil
}

func secretToolKey() ([]byte, error) {
	cmd := exec.Command(secretToolPath, "lookup", "service", secretService, "account", secretAccount)
	out, err := cmd.Output()
	trimmed := bytes.TrimSpace(out)
	if err == nil && len(trimmed) == 64 {
		return decodeHexKey(trimmed)
	}
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	encoded := fmt.Sprintf("%x", key)
	store := exec.Command(secretToolPath, "store", "--label=Soundingline vault key", "service", secretService, "account", secretAccount)
	store.Stdin = bytes.NewReader([]byte(encoded + "\n"))
	store.Env = os.Environ()
	if err := store.Run(); err != nil {
		return nil, errors.New("vault: secret-tool could not store the wrapping key")
	}
	return key, nil
}

func decodeHexKey(in []byte) ([]byte, error) {
	if len(in) != 64 {
		return nil, errors.New("vault: secret-service key has the wrong length")
	}
	key := make([]byte, 32)
	for i := 0; i < 32; i++ {
		var v byte
		if _, err := fmt.Sscanf(string(in[i*2:i*2+2]), "%02x", &v); err != nil {
			return nil, errors.New("vault: secret-service key is not hex")
		}
		key[i] = v
	}
	return key, nil
}
