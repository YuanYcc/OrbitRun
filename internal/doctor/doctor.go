// Package doctor reports whether a local install can run, without printing
// secret values.
package doctor

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/onllm-dev/onwatch/v2/internal/vault"
)

// Report is the first-run checklist.
type Report struct {
	DataDir         string   `json:"data_dir"`
	DataDirWritable bool     `json:"data_dir_writable"`
	DatabasePath    string   `json:"database_path"`
	DatabasePresent bool     `json:"database_present"`
	VaultBackend    string   `json:"vault_backend"`
	VaultAccounts   []string `json:"vault_accounts,omitempty"`
	EnvSecretNames  []string `json:"env_secret_names,omitempty"`
	DefaultPassword bool     `json:"default_password"`
	Notes           []string `json:"notes,omitempty"`
	Ready           bool     `json:"ready"`
}

// Check inspects dir and an optional env file. It opens the vault only when
// dir/vault already exists, so a missing secret service is not probed on a
// fresh machine.
func Check(dataDir, envFile string) (Report, error) {
	report := Report{DataDir: dataDir, DatabasePath: filepath.Join(dataDir, "onwatch.db")}
	if dataDir == "" {
		return report, fmt.Errorf("doctor: data directory is required")
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		report.Notes = append(report.Notes, "data directory is not writable")
		return report, nil
	}
	probe := filepath.Join(dataDir, ".write-probe")
	if err := os.WriteFile(probe, []byte("ok"), 0600); err != nil {
		report.Notes = append(report.Notes, "data directory is not writable")
	} else {
		_ = os.Remove(probe)
		report.DataDirWritable = true
	}
	if st, err := os.Stat(report.DatabasePath); err == nil && !st.IsDir() {
		report.DatabasePresent = true
	} else {
		report.Notes = append(report.Notes, "no database yet; the daemon creates one on first run")
	}

	vaultDir := filepath.Join(dataDir, "vault")
	if st, err := os.Stat(vaultDir); err == nil && st.IsDir() {
		store, err := vault.Open(vaultDir)
		if err != nil {
			report.Notes = append(report.Notes, "vault directory exists but did not open")
			report.VaultBackend = "unavailable"
		} else {
			report.VaultBackend = store.Name()
			names, err := store.Accounts()
			if err != nil {
				report.Notes = append(report.Notes, "vault account names could not be listed")
			} else {
				report.VaultAccounts = names
			}
		}
	} else {
		report.VaultBackend = "not-created"
		report.Notes = append(report.Notes, "vault is not created; provider keys in .env stay in that file")
	}

	pass := os.Getenv("ONWATCH_ADMIN_PASS")
	if pass == "" || pass == "changeme" {
		report.DefaultPassword = true
		report.Notes = append(report.Notes, "ONWATCH_ADMIN_PASS is unset or still changeme")
	}
	if envFile != "" {
		names, err := secretNames(envFile)
		if err != nil {
			report.Notes = append(report.Notes, "env file could not be read")
		} else {
			report.EnvSecretNames = names
		}
	}
	report.Ready = report.DataDirWritable
	return report, nil
}

func secretNames(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var names []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if !ok || value == "" {
			continue
		}
		upper := strings.ToUpper(key)
		if strings.Contains(upper, "KEY") || strings.Contains(upper, "TOKEN") || strings.Contains(upper, "SECRET") || strings.Contains(upper, "PASSWORD") || strings.Contains(upper, "COOKIE") {
			names = append(names, key)
		}
	}
	return names, sc.Err()
}

// Format renders the report for a terminal. It never prints secret values.
func Format(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "data directory: %s\n", r.DataDir)
	fmt.Fprintf(&b, "writable: %t\n", r.DataDirWritable)
	fmt.Fprintf(&b, "database: %s present=%t\n", r.DatabasePath, r.DatabasePresent)
	fmt.Fprintf(&b, "vault: %s\n", r.VaultBackend)
	if len(r.VaultAccounts) > 0 {
		fmt.Fprintf(&b, "vault accounts: %s\n", strings.Join(r.VaultAccounts, ", "))
	}
	if len(r.EnvSecretNames) > 0 {
		fmt.Fprintf(&b, "env secret names: %s\n", strings.Join(r.EnvSecretNames, ", "))
	}
	fmt.Fprintf(&b, "default admin password: %t\n", r.DefaultPassword)
	for _, note := range r.Notes {
		fmt.Fprintf(&b, "note: %s\n", note)
	}
	fmt.Fprintf(&b, "ready: %t\n", r.Ready)
	return b.String()
}
