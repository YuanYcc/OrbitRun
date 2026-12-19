// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDSHWalletDiagnostics(t *testing.T) {
	now := time.Date(2026, 1, 7, 15, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	file := filepath.Join(dir, "wallet.json")
	states := func(path, want string) {
		t.Helper()
		snap, got := inspectDSHWallet(path, now)
		if got != want || (snap != nil) != (want == "ready" || want == "stale" || want == "empty") {
			t.Fatalf("want %s, got %s (sample=%v)", want, got, snap != nil)
		}
	}
	states("", "off")
	states("relative.json", "invalid")
	states(file, "missing")
	states(dir, "invalid")
	states("//never-access-network/path", "invalid")
	snapshot := func(at time.Time, balances string) string {
		return fmt.Sprintf(`{"version":1,"source":"deepseek-harness-account","observed_at":%q,"balances":%s,"bonus_balances":[]}`, at.Format(time.RFC3339), balances)
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(snapshot(now, `[{"currency":"CNY","balance":"0"}]`))
	states(file, "ready")
	write(snapshot(now.Add(-5*time.Minute-time.Nanosecond), `[{"currency":"USD","balance":"2"}]`))
	states(file, "stale")
	write(snapshot(now, "[]"))
	states(file, "empty")
	write(snapshot(now.Add(time.Hour), "[]"))
	states(file, "invalid")
	write(`{"credential":"never-display-this"}`)
	states(file, "invalid")
}
