package api

import (
	"encoding/json"
	"errors"
	"math"
	"time"
)

// MoonshotBalanceData represents the balance data from Moonshot API.
type MoonshotBalanceData struct {
	AvailableBalance float64 `json:"available_balance"`
	VoucherBalance   float64 `json:"voucher_balance"`
	CashBalance      float64 `json:"cash_balance"`
}

// MoonshotBalanceResponse is the top-level response from GET /v1/users/me/balance.
type MoonshotBalanceResponse struct {
	WalletCurrency string              `json:"-"`
	Code           int                 `json:"code"`
	Data           MoonshotBalanceData `json:"data"`
}

// MoonshotSnapshot is the storage representation (flat, for SQLite).
type MoonshotSnapshot struct {
	ID               int64
	CapturedAt       time.Time
	AvailableBalance float64
	VoucherBalance   float64
	CashBalance      float64
}

// ToSnapshot converts MoonshotBalanceResponse to MoonshotSnapshot.
func (r *MoonshotBalanceResponse) ToSnapshot(capturedAt time.Time) *MoonshotSnapshot {
	return &MoonshotSnapshot{
		CapturedAt:       capturedAt.UTC(),
		AvailableBalance: r.Data.AvailableBalance,
		VoucherBalance:   r.Data.VoucherBalance,
		CashBalance:      r.Data.CashBalance,
	}
}

// ParseMoonshotResponse parses a Moonshot API response from JSON bytes.
func ParseMoonshotResponse(data []byte) (*MoonshotBalanceResponse, error) {
	var wire struct {
		Code   *int  `json:"code"`
		Status *bool `json:"status"`
		Data   struct {
			Available *float64 `json:"available_balance"`
			Voucher   *float64 `json:"voucher_balance"`
			Cash      *float64 `json:"cash_balance"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, err
	}
	if wire.Code == nil || *wire.Code != 0 || (wire.Status != nil && !*wire.Status) {
		return nil, errors.New("Moonshot did not return a successful wallet")
	}
	for _, amount := range []*float64{wire.Data.Available, wire.Data.Voucher, wire.Data.Cash} {
		if amount == nil || math.IsNaN(*amount) || math.IsInf(*amount, 0) || math.Abs(*amount) > 1e12 {
			return nil, errors.New("Moonshot wallet is missing a valid balance field")
		}
	}
	return &MoonshotBalanceResponse{Data: MoonshotBalanceData{AvailableBalance: *wire.Data.Available, VoucherBalance: *wire.Data.Voucher, CashBalance: *wire.Data.Cash}}, nil
}
