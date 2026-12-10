// SPDX-License-Identifier: AGPL-3.0-only
package agents

import (
	"encoding/json"
	"math"
	"strconv"
	"time"
)

type Wallet struct {
	Source     string         `json:"source"`
	ObservedAt time.Time      `json:"observed_at"`
	Stale      bool           `json:"stale"`
	Amounts    []WalletAmount `json:"amounts"`
}
type WalletAmount struct {
	Currency  string   `json:"currency"`
	Available *float64 `json:"available,omitempty"`
	Cash      *float64 `json:"cash,omitempty"`
	Bonus     *float64 `json:"bonus,omitempty"`
}

func Money(s string) *float64 {
	if len(s) > 80 || !dshDecimal.MatchString(s) {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e12 {
		return nil
	}
	return &v
}
func (w *Wallet) Valid(now time.Time) bool {
	if w == nil || w.ObservedAt.IsZero() || w.ObservedAt.After(now.Add(time.Minute)) || len(w.Amounts) < 1 || len(w.Amounts) > 8 {
		return false
	}
	for _, a := range w.Amounts {
		if a.Currency != "CNY" && a.Currency != "USD" || a.Available == nil && a.Cash == nil && a.Bonus == nil {
			return false
		}
		for _, v := range []*float64{a.Available, a.Cash, a.Bonus} {
			if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || math.Abs(*v) > 1e12) {
				return false
			}
		}
	}
	return true
}
func WalletKey(provider string) string { return "orbitrun_wallet_v1_" + provider }
func (r StoreReader) Wallet(provider string, now time.Time) *Wallet {
	if r.DB == nil {
		return nil
	}
	source := map[string]string{"deepseek": "deepseek_api", "moonshot": "moonshot_api", "minimax": "manual"}[provider]
	if source == "" {
		return nil
	}
	raw, err := r.DB.GetSetting(WalletKey(provider))
	if err != nil || raw == "" || len(raw) > 8192 {
		return nil
	}
	var w Wallet
	if json.Unmarshal([]byte(raw), &w) != nil || w.Source != source || !w.Valid(now) {
		return nil
	}
	limit := 15 * time.Minute
	if source == "manual" {
		limit = 24 * time.Hour
	}
	w.Stale = now.Sub(w.ObservedAt) > limit
	return &w
}

func WriteWallet(db interface{ SetSetting(string, string) error }, provider string, w Wallet) error {
	if !w.Valid(time.Now()) {
		return db.SetSetting(WalletKey(provider), "")
	}
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return db.SetSetting(WalletKey(provider), string(b))
}
