// SPDX-License-Identifier: AGPL-3.0-only
//go:build windows

package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDPAPIRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store, err := openPlatform(dir)
	if err != nil {
		t.Fatal(err)
	}
	if store.Name() != "windows-dpapi" {
		t.Fatalf("backend %s", store.Name())
	}
	if err := store.Put("quota-token", "not-a-real-secret"); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get("quota-token")
	if err != nil {
		t.Fatal(err)
	}
	if got != "not-a-real-secret" {
		t.Fatalf("got %q", got)
	}
	reopen, err := openPlatform(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err = reopen.Get("quota-token")
	if err != nil || got != "not-a-real-secret" {
		t.Fatalf("reopen %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vault.dpapi")); err != nil {
		t.Fatal(err)
	}
}
