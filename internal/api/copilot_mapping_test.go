package api

import (
	"testing"
	"time"
)

// CopilotUserResponse.ToSnapshot - Unlimited: true path

func TestCopilotToSnapshot_UnlimitedQuota(t *testing.T) {
	now := time.Now().UTC()
	resp := CopilotUserResponse{
		Login:       "testuser",
		CopilotPlan: "individual_pro",
		QuotaSnapshots: map[string]*CopilotQuotaSnapshot{
			"chat": {
				Entitlement:      0,
				Remaining:        0,
				PercentRemaining: 100.0,
				Unlimited:        true, // The target path
				OverageCount:     0,
			},
		},
	}

	snapshot := resp.ToSnapshot(now)
	if snapshot == nil {
		t.Fatal("ToSnapshot returned nil")
	}
	if len(snapshot.Quotas) != 1 {
		t.Fatalf("expected 1 quota, got %d", len(snapshot.Quotas))
	}

	q := snapshot.Quotas[0]
	if !q.Unlimited {
		t.Error("Unlimited should be true")
	}
	if q.Name != "chat" {
		t.Errorf("Name = %q, want chat", q.Name)
	}
	if q.Entitlement != 0 {
		t.Errorf("Entitlement = %d, want 0 for unlimited", q.Entitlement)
	}
}

func TestCopilotToSnapshot_MultipleMixedQuotas(t *testing.T) {
	now := time.Now().UTC()
	resp := CopilotUserResponse{
		CopilotPlan:       "business",
		QuotaResetDateUTC: "2026-04-01T00:00:00Z",
		QuotaSnapshots: map[string]*CopilotQuotaSnapshot{
			"premium_interactions": {
				Entitlement:      500,
				Remaining:        250,
				PercentRemaining: 50.0,
				Unlimited:        false,
			},
			"chat": {
				Unlimited: true,
			},
			"completions": {
				Unlimited: true,
			},
		},
	}

	snapshot := resp.ToSnapshot(now)
	if len(snapshot.Quotas) != 3 {
		t.Fatalf("expected 3 quotas, got %d", len(snapshot.Quotas))
	}

	// Verify Unlimited=true quotas appear in snapshot
	var unlimitedCount int
	for _, q := range snapshot.Quotas {
		if q.Unlimited {
			unlimitedCount++
		}
	}
	if unlimitedCount != 2 {
		t.Errorf("expected 2 unlimited quotas, got %d", unlimitedCount)
	}
}

// CopilotToSnapshot - alternative date format (line 92-94 of copilot_types.go)

func TestCopilotToSnapshot_AlternativeDateFormat(t *testing.T) {
	now := time.Now().UTC()
	// Use the alternative date format: "2006-01-02T15:04:05.000Z"
	resp := CopilotUserResponse{
		CopilotPlan:       "pro",
		QuotaResetDateUTC: "2026-04-15T12:30:45.000Z",
		QuotaSnapshots: map[string]*CopilotQuotaSnapshot{
			"chat": {Unlimited: true},
		},
	}

	snapshot := resp.ToSnapshot(now)
	if snapshot.ResetDate == nil {
		t.Fatal("ResetDate should not be nil for alternative date format")
	}
	expected := time.Date(2026, 4, 15, 12, 30, 45, 0, time.UTC)
	if !snapshot.ResetDate.Equal(expected) {
		t.Errorf("ResetDate = %v, want %v", snapshot.ResetDate, expected)
	}
}

func TestCopilotToSnapshot_InvalidDateFormat(t *testing.T) {
	now := time.Now().UTC()
	resp := CopilotUserResponse{
		CopilotPlan:       "pro",
		QuotaResetDateUTC: "not-a-date",
		QuotaSnapshots: map[string]*CopilotQuotaSnapshot{
			"chat": {Unlimited: true},
		},
	}

	snapshot := resp.ToSnapshot(now)
	if snapshot.ResetDate != nil {
		t.Errorf("ResetDate should be nil for invalid date, got %v", snapshot.ResetDate)
	}
}

func TestCopilotToSnapshot_EmptyQuotaSnapshots(t *testing.T) {
	now := time.Now().UTC()
	resp := CopilotUserResponse{
		CopilotPlan:    "pro",
		QuotaSnapshots: map[string]*CopilotQuotaSnapshot{},
	}

	snapshot := resp.ToSnapshot(now)
	if len(snapshot.Quotas) != 0 {
		t.Errorf("expected 0 quotas, got %d", len(snapshot.Quotas))
	}
	if snapshot.RawJSON == "" {
		t.Error("RawJSON should not be empty even with no quotas")
	}
}

// GroupAntigravityModelsByLogicalQuota - remaining > 1 clamp path

// CopilotUserResponse.ToSnapshot - date parsing variations

func TestCopilotToSnapshot_DateWithMilliseconds(t *testing.T) {
	now := time.Now().UTC()
	// Use a date format that works across both RFC3339 and alternate parsers
	resp := CopilotUserResponse{
		CopilotPlan:       "pro",
		QuotaResetDateUTC: "2026-04-01T00:00:00.000Z",
		QuotaSnapshots: map[string]*CopilotQuotaSnapshot{
			"chat": {Unlimited: true},
		},
	}

	snapshot := resp.ToSnapshot(now)
	if snapshot.ResetDate == nil {
		t.Error("ResetDate should be non-nil for valid date format")
	}
	expected := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	if !snapshot.ResetDate.Equal(expected) {
		t.Errorf("ResetDate = %v, want %v", snapshot.ResetDate, expected)
	}
}
