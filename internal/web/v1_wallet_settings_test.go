package web

import (
	"github.com/onllm-dev/onwatch/v2/internal/agents"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMiniMaxCashRecordStaysSeparateFromPlan(t *testing.T) {
	h := &Handler{desktopUI: true, store: openV1Store(t)}
	run := func(body string) int {
		w := httptest.NewRecorder()
		h.WalletPreferences(w, httptest.NewRequest("PUT", "/api/v1/wallet-preferences", strings.NewReader(body)))
		return w.Code
	}
	if status := run(`{"action":"minimax","amount":"0","currency":"CNY"}`); status != 200 {
		t.Fatal(status)
	}
	r := agents.StoreReader{DB: h.store}
	got := r.Wallet("minimax", time.Now())
	if got == nil || got.Source != "manual" || got.Amounts[0].Cash == nil || *got.Amounts[0].Cash != 0 || got.Amounts[0].Available != nil {
		t.Fatal(got)
	}
	if v := r.Wallet("minimax", time.Now().Add(26*time.Hour)); v == nil || !v.Stale {
		t.Fatal(v)
	}
	if status := run(`{"action":"minimax","amount":"NaN","currency":"CNY"}`); status != 400 {
		t.Fatal(status)
	}
	if status := run(`{"action":"clear_minimax"}`); status != 200 || r.Wallet("minimax", time.Now()) != nil {
		t.Fatal(status)
	}
}
