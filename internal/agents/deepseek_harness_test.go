// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

const dshFixture = `{"type":"session","version":4,"id":"fixture"}
{"type":"request/header","data":{"header":{"config":{"provider":"deepseek-official","model":"deepseek-v4-flash"}}}}
{"type":"assistant/message","data":{"turn":1,"step":1,"usage":{"inputTokens":10,"outputTokens":2,"cacheReadTokens":9}}}
{"type":"assistant/message","data":{"turn":1,"step":1,"usage":{"inputTokens":11,"outputTokens":3,"cacheReadTokens":9}}}
{"type":"llm/retry-started","data":{"turn":1,"step":1}}
{"type":"assistant/attempt","data":{"turn":1,"step":1,"stream":[{"chunk":{"type":"usage","usage":{"inputTokens":20,"outputTokens":4,"cacheWriteTokens":5}}}]}}
{"type":"assistant/message","data":{"turn":2,"step":1,"message":{"source":{"kind":"model","provider":"deepseek-official","model":"deepseek-v4-pro"}},"usage":{"inputTokens":30,"outputTokens":6}}}
{"type":"user/message","data":{"turn":3,"step":1,"usage":{"inputTokens":5000,"outputTokens":5000}}}
`

func TestDeepSeekHarnessModelUsage(t *testing.T) {
	log, err := sessionUsage(strings.NewReader(dshFixture), 4)
	if err != nil {
		t.Fatal(err)
	}
	flash := log[dshModel{"deepseek-official", "deepseek-v4-flash"}]
	if flash.Attempts != 2 || flash.UncachedInput != 31 || flash.Output != 7 || flash.CacheRead != 9 || flash.CacheWrite != 5 {
		t.Fatalf("%+v", flash)
	}
	pro := log[dshModel{"deepseek-official", "deepseek-v4-pro"}]
	if pro.Attempts != 1 || pro.UncachedInput != 30 || pro.Output != 6 {
		t.Fatalf("%+v", pro)
	}
	if _, err := sessionUsage(strings.NewReader(dshFixture), 2); err == nil {
		t.Fatal("accepted wrong session generation")
	}
}

func TestDeepSeekHarnessMonitorCompressedAndOptIn(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "project", "session-1")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	encoder, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.Close()
	// Several generations coexist, but only the latest generation is counted.
	if err := os.WriteFile(filepath.Join(dir, "session.v3.jsonl"), []byte(strings.Replace(dshFixture, `"version":4`, `"version":3`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.v4.jsonl.zstd"), encoder.EncodeAll([]byte(dshFixture), nil), 0600); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		rows, err := Monitor(home, func(key string) string {
			if enabled && key == "ORBITRUN_DSH_HOME" {
				return home
			}
			return ""
		}, func(command string) bool { return command == "dsh" }, emptyReader{}, nil, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var harness Row
		for _, row := range rows {
			if row.ID == deepSeekHarnessID {
				harness = row
			}
		}
		if harness.Status != StatusNoSample || harness.RemainingPercent != nil || harness.SecondsRemaining != nil {
			t.Fatalf("%+v", harness)
		}
		if enabled {
			if got := harness.LocalUsage; got == nil || got.Partial || got.Sessions != 1 || len(got.Models) != 2 || got.Models[0].UncachedInput != 31 {
				t.Fatalf("%+v", got)
			}
		} else if harness.LocalUsage != nil {
			t.Fatal("read DSH logs without opt-in")
		}
	}
}

func TestDeepSeekHarnessWalletIsNotQuota(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.json")
	now := time.Date(2026, 12, 8, 0, 2, 0, 0, time.UTC)
	wallet := `{"version":1,"source":"deepseek-harness-account","observed_at":"2026-12-08T00:00:00Z","balances":[{"currency":"CNY","balance":"0E-16"}],"bonus_balances":[{"currency":"USD","balance":"2.005"}]}`
	if err := os.WriteFile(path, []byte(wallet), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readDSHWallet(path, now); got == nil || got.Stale || got.Balances[0].Balance != "0E-16" || got.Bonus[0].Currency != "USD" {
		t.Fatalf("%+v", got)
	}
	rows, err := Monitor("", func(name string) string {
		if name == "ORBITRUN_DSH_WALLET_FILE" {
			return path
		}
		return ""
	}, nil, mapReader{"deepseek-harness": Window{Points: []Point{{At: now, Utilization: 12}}}}, nil, now.Add(6*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == deepSeekHarnessID {
			if row.AccountWallet == nil || !row.AccountWallet.Stale || row.RemainingPercent != nil || row.SecondsRemaining != nil {
				t.Fatalf("%+v", row)
			}
		}
	}
	if err := os.WriteFile(path, []byte(strings.Replace(wallet, `"version":1`, `"version":1,"credential":"sentinel"`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readDSHWallet(path, now); got != nil {
		t.Fatalf("accepted nonconforming snapshot %+v", got)
	}
}
