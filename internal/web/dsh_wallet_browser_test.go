// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"archive/zip"
	"bytes"
	"context"
	bridge "github.com/onllm-dev/onwatch/v2/docs/integrations/deepseek-harness"
	"github.com/onllm-dev/onwatch/v2/internal/dshmanaged"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDSHWalletDashboardBrowser(t *testing.T) {
	if os.Getenv("ORBITRUN_DSH_BROWSER") != "1" {
		t.Skip("ORBITRUN_DSH_BROWSER=1: existing Playwright + Chromium")
	}
	for _, mode := range []string{"off", "wallet", "managed", "missingcli"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "DSH_HOME"} {
				t.Setenv(key, dir)
			}
			for _, key := range []string{"ORBITRUN_DSH_HOME", "ORBITRUN_DSH_WALLET_FILE", "ORBITRUN_DSH_READ_LOCAL"} {
				t.Setenv(key, "")
			}
			if e := os.Mkdir(filepath.Join(dir, "sessions"), 0700); e != nil {
				t.Fatal(e)
			}
			if mode == "wallet" {
				t.Setenv("ORBITRUN_DSH_WALLET_FILE", filepath.Join(dir, "wallet.json"))
			}
			st := openRelayDesktopStore(t)
			cfg := createTestConfigWithCodex()
			const user = "dsh-fixture"
			const password = "dsh-local-isolated"
			hash, e := HashPassword(password)
			if e != nil {
				t.Fatal(e)
			}
			h := NewHandler(st, nil, slog.Default(), NewSessionStore(user, hash, st), cfg)
			if mode == "managed" {
				node, e := exec.LookPath("node")
				if e != nil {
					t.Fatal(e)
				}
				entry, e := filepath.Abs("../../tests/browser/dsh-owned-fixture.mjs")
				if e != nil {
					t.Fatal(e)
				}
				h.dshManager = dshmanaged.NewWithDetector(func() (dshmanaged.Runtime, string) {
					return dshmanaged.Runtime{Node: node, Entry: entry, Version: "0.2.3-alpha.4", Home: dir, Engine: ">=1.0.0"}, "detected"
				})
				t.Setenv("ORBITRUN_FIXTURE_PASSWORD", "do-not-inherit")
				// An unrelated manual snapshot should survive connection and disconnect.
				legacy := filepath.Join(dir, "do-not-remove.json")
				if os.WriteFile(legacy, []byte("unrelated"), 0600) != nil {
					t.Fatal("fixture")
				}
				t.Setenv("ORBITRUN_DSH_WALLET_FILE", legacy)
			} else if mode == "missingcli" {
				h.dshManager = dshmanaged.NewWithDetector(func() (dshmanaged.Runtime, string) { return dshmanaged.Runtime{}, "unverified" })
			}
			server := NewServer(0, h, slog.Default(), user, hash, "127.0.0.1", "", "", nil)
			ln, e := net.Listen("tcp4", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			ticket := strings.Repeat("e", 64)
			go func() { _ = server.StartDesktop(ln, ticket, user, password) }()
			defer func() {
				ctx, c := context.WithTimeout(context.Background(), time.Second)
				defer c()
				_ = server.httpServer.Shutdown(ctx)
			}()
			script, e := filepath.Abs("../../tests/browser/dsh-wallet.spec.cjs")
			if e != nil {
				t.Fatal(e)
			}
			ctx, c := context.WithTimeout(context.Background(), time.Minute)
			defer c()
			cmd := exec.CommandContext(ctx, "node", script)
			cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL=http://"+ln.Addr().String(), "ORBITRUN_DESKTOP_TICKET="+ticket, "ORBITRUN_DSH_CASE="+mode, "ORBITRUN_DSH_FIXTURE_SCOPE="+dir)
			out, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("%v\n%s", e, out)
			}
			t.Logf("%s", out)
		})
	}
}

func TestDSHWalletBridgeStaticDownload(t *testing.T) {
	h := &Handler{}
	for _, tc := range []struct {
		desktop bool
		method  string
		want    int
	}{{false, "GET", 404}, {true, "POST", 405}, {true, "GET", 200}} {
		h.desktopUI = tc.desktop
		w := httptest.NewRecorder()
		h.DSHWalletBridge(w, httptest.NewRequest(tc.method, "/api/v1/dsh-wallet-bridge.zip", nil))
		if w.Code != tc.want {
			t.Fatal(w.Code)
		}
		if tc.want != 200 {
			continue
		}
		z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != 5 {
			t.Fatal("unexpected archive contents")
		}
		for _, name := range []string{"README.zh-CN.md", "README.md", "MANAGED.md", "wallet-overlay.yml", "wallet.mjs"} {
			f, e := z.Open(name)
			if e != nil {
				t.Fatal(e)
			}
			got, e := io.ReadAll(f)
			f.Close()
			want, er := bridge.Files.ReadFile(name)
			if e != nil || er != nil || !bytes.Equal(got, want) {
				t.Fatal("unexpected archive entry", name)
			}
		}
	}
}
