package api

import (
	"testing"
	"time"
)

// ParseAntigravityResponse - invalid JSON path

func TestParseAntigravityResponse_InvalidJSON(t *testing.T) {
	_, err := ParseAntigravityResponse([]byte(`{not valid json}`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseAntigravityResponse_NilUserStatus(t *testing.T) {
	resp, err := ParseAntigravityResponse([]byte(`{"message": "not found", "code": "404"}`))
	if err != nil {
		t.Fatalf("ParseAntigravityResponse failed: %v", err)
	}
	if resp.UserStatus != nil {
		t.Errorf("expected nil UserStatus, got %+v", resp.UserStatus)
	}
	if resp.Message != "not found" {
		t.Errorf("Message = %q, want not found", resp.Message)
	}
}

// AntigravityUserStatusResponse.ToSnapshot - without PlanInfo

func TestAntigravityToSnapshot_WithoutPlanInfo(t *testing.T) {
	resp := AntigravityUserStatusResponse{
		UserStatus: &AntigravityUserStatus{
			Email: "user@example.com",
			PlanStatus: &AntigravityPlanStatus{
				AvailablePromptCredits: 100,
				// No PlanInfo
			},
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	if snapshot.PlanName != "" {
		t.Errorf("PlanName should be empty without PlanInfo, got %q", snapshot.PlanName)
	}
	if snapshot.PromptCredits != 100 {
		t.Errorf("PromptCredits = %f, want 100", snapshot.PromptCredits)
	}
}

func TestAntigravityToSnapshot_ModelWithNoAlias(t *testing.T) {
	resp := AntigravityUserStatusResponse{
		UserStatus: &AntigravityUserStatus{
			Email: "user@example.com",
			CascadeModelConfigData: &AntigravityCascadeModelConfigData{
				ClientModelConfigs: []AntigravityClientModelConfig{
					{
						Label: "Some Model",
						// No ModelOrAlias
						QuotaInfo: &AntigravityQuotaInfo{RemainingFraction: 0.5},
					},
				},
			},
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	if len(snapshot.Models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(snapshot.Models))
	}
	// ModelID should be empty when ModelOrAlias is nil
	if snapshot.Models[0].ModelID != "" {
		t.Errorf("ModelID should be empty, got %q", snapshot.Models[0].ModelID)
	}
}

// AntigravityUserStatusResponse.ToSnapshot - past reset time path

func TestAntigravityToSnapshot_PastResetTime(t *testing.T) {
	// When reset time is in the past, TimeUntilReset should be clamped to 0
	pastTime := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)

	resp := AntigravityUserStatusResponse{
		UserStatus: &AntigravityUserStatus{
			Email: "user@example.com",
			CascadeModelConfigData: &AntigravityCascadeModelConfigData{
				ClientModelConfigs: []AntigravityClientModelConfig{
					{
						Label:        "Claude Sonnet",
						ModelOrAlias: &AntigravityModelOrAlias{Model: "claude-4-5-sonnet"},
						QuotaInfo: &AntigravityQuotaInfo{
							RemainingFraction: 0.3,
							ResetTime:         pastTime, // Past time - triggers clamping
						},
					},
				},
			},
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	if len(snapshot.Models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(snapshot.Models))
	}
	// TimeUntilReset should be clamped to 0 (not negative)
	if snapshot.Models[0].TimeUntilReset < 0 {
		t.Errorf("TimeUntilReset should not be negative, got %v", snapshot.Models[0].TimeUntilReset)
	}
}

func TestAntigravityToSnapshot_InvalidResetTime(t *testing.T) {
	// When reset time is an invalid RFC3339 string, it should be ignored
	resp := AntigravityUserStatusResponse{
		UserStatus: &AntigravityUserStatus{
			Email: "user@example.com",
			CascadeModelConfigData: &AntigravityCascadeModelConfigData{
				ClientModelConfigs: []AntigravityClientModelConfig{
					{
						Label:        "Claude Sonnet",
						ModelOrAlias: &AntigravityModelOrAlias{Model: "claude-4-5-sonnet"},
						QuotaInfo: &AntigravityQuotaInfo{
							RemainingFraction: 0.5,
							ResetTime:         "not-a-valid-time", // Invalid - should be ignored
						},
					},
				},
			},
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	if len(snapshot.Models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(snapshot.Models))
	}
	if snapshot.Models[0].ResetTime != nil {
		t.Error("ResetTime should be nil for invalid time string")
	}
}

// AntigravityUserStatusResponse.ToSnapshot - nil UserStatus path

func TestAntigravityToSnapshot_NilUserStatus(t *testing.T) {
	// When UserStatus is nil, ToSnapshot should return a snapshot with just CapturedAt
	resp := AntigravityUserStatusResponse{
		UserStatus: nil,
		Message:    "error",
		Code:       "404",
	}

	now := time.Now().UTC()
	snapshot := resp.ToSnapshot(now)
	if snapshot == nil {
		t.Fatal("ToSnapshot should return non-nil even with nil UserStatus")
	}
	if snapshot.CapturedAt != now {
		t.Errorf("CapturedAt = %v, want %v", snapshot.CapturedAt, now)
	}
	if snapshot.Email != "" {
		t.Errorf("Email should be empty with nil UserStatus, got %q", snapshot.Email)
	}
	if len(snapshot.Models) != 0 {
		t.Errorf("Models should be empty with nil UserStatus, got %d", len(snapshot.Models))
	}
}

// AntigravityToSnapshot - with CascadeModelConfigData, no quota nil check

func TestAntigravityToSnapshot_ModelWithNilQuotaInfo(t *testing.T) {
	// Configs with nil QuotaInfo should be skipped
	resp := AntigravityUserStatusResponse{
		UserStatus: &AntigravityUserStatus{
			Email: "user@example.com",
			CascadeModelConfigData: &AntigravityCascadeModelConfigData{
				ClientModelConfigs: []AntigravityClientModelConfig{
					{
						Label:     "Some Model",
						QuotaInfo: nil, // nil QuotaInfo should be skipped
					},
					{
						Label:     "Another Model",
						QuotaInfo: &AntigravityQuotaInfo{RemainingFraction: 0.5},
					},
				},
			},
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	// Only the model with non-nil QuotaInfo should appear
	if len(snapshot.Models) != 1 {
		t.Fatalf("expected 1 model (nil QuotaInfo skipped), got %d", len(snapshot.Models))
	}
}
