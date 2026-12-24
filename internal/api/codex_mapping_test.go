package api

import (
	"testing"
	"time"
)

// ParseCodexUsageResponse - invalid JSON path

func TestParseCodexUsageResponse_InvalidJSON(t *testing.T) {
	_, err := ParseCodexUsageResponse([]byte(`{invalid`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// codexFloat64.UnmarshalJSON - invalid float string path

func TestCodexFloat64_UnmarshalJSON_InvalidFloatString(t *testing.T) {
	// A JSON string that cannot be parsed as float
	var f codexFloat64
	err := f.UnmarshalJSON([]byte(`"not-a-number"`))
	if err == nil {
		t.Fatal("expected error for invalid float string")
	}
}

func TestCodexFloat64_UnmarshalJSON_ValidFloat(t *testing.T) {
	var f codexFloat64
	err := f.UnmarshalJSON([]byte(`123.45`))
	if err != nil {
		t.Fatalf("UnmarshalJSON failed: %v", err)
	}
	if f.Value == nil || *f.Value != 123.45 {
		t.Errorf("Value = %v, want 123.45", f.Value)
	}
}

func TestCodexFloat64_UnmarshalJSON_NullValue(t *testing.T) {
	var f codexFloat64
	err := f.UnmarshalJSON([]byte(`null`))
	if err != nil {
		t.Fatalf("UnmarshalJSON(null) failed: %v", err)
	}
	if f.Value != nil {
		t.Errorf("Value should be nil for null JSON, got %v", f.Value)
	}
}

func TestCodexFloat64_UnmarshalJSON_ValidFloatString(t *testing.T) {
	var f codexFloat64
	err := f.UnmarshalJSON([]byte(`"42.5"`))
	if err != nil {
		t.Fatalf("UnmarshalJSON(string float) failed: %v", err)
	}
	if f.Value == nil || *f.Value != 42.5 {
		t.Errorf("Value = %v, want 42.5", f.Value)
	}
}

func TestCodexFloat64_UnmarshalJSON_InvalidValue(t *testing.T) {
	// Something that's neither a number, string, nor null
	var f codexFloat64
	err := f.UnmarshalJSON([]byte(`[1,2,3]`))
	if err == nil {
		t.Fatal("expected error for array value")
	}
}

// CodexUsageResponse.ToSnapshot - sort tie-break path (line 134 codex_types.go)

func TestCodexToSnapshot_SortTieBreak(t *testing.T) {
	now := time.Now().UTC()
	// Create a response where two quotas have the same sort order (both unknown)
	resp := CodexUsageResponse{
		PlanType: "pro",
		RateLimit: codexRateLimit{
			PrimaryWindow:   &codexWindow{UsedPercent: 10, ResetAtUnix: 1766000000, LimitWindowSeconds: 18000},
			SecondaryWindow: &codexWindow{UsedPercent: 20, ResetAtUnix: 1766000000, LimitWindowSeconds: 604800},
		},
		CodeReviewRateLimit: codexRateLimit{
			PrimaryWindow: &codexWindow{UsedPercent: 5, ResetAtUnix: 1766000000, LimitWindowSeconds: 18000},
		},
	}

	snapshot := resp.ToSnapshot(now)
	if len(snapshot.Quotas) != 3 {
		t.Fatalf("expected 3 quotas, got %d", len(snapshot.Quotas))
	}
	// Verify sort order: five_hour (0), seven_day (1), code_review (2)
	if snapshot.Quotas[0].Name != "five_hour" {
		t.Errorf("Quotas[0].Name = %q, want five_hour", snapshot.Quotas[0].Name)
	}
	if snapshot.Quotas[1].Name != "seven_day" {
		t.Errorf("Quotas[1].Name = %q, want seven_day", snapshot.Quotas[1].Name)
	}
	if snapshot.Quotas[2].Name != "code_review" {
		t.Errorf("Quotas[2].Name = %q, want code_review", snapshot.Quotas[2].Name)
	}
}

// CodexUsageResponse.ToSnapshot - with credits balance

func TestCodexToSnapshot_WithCredits(t *testing.T) {
	// Test the credits balance path in ToSnapshot
	balance := 150.75
	resp := CodexUsageResponse{
		PlanType: "pro",
		Credits: &codexCredits{
			Balance: codexFloat64{Value: &balance},
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	if snapshot.CreditsBalance == nil {
		t.Fatal("CreditsBalance should not be nil")
	}
	if *snapshot.CreditsBalance != 150.75 {
		t.Errorf("CreditsBalance = %f, want 150.75", *snapshot.CreditsBalance)
	}
}

// CodexUsageResponse.ToSnapshot - with primary and secondary windows

func TestCodexToSnapshot_WithBothWindows(t *testing.T) {
	primary := &codexWindow{
		UsedPercent:        25.0,
		ResetAtUnix:        1766000000,
		LimitWindowSeconds: 3600,
	}
	secondary := &codexWindow{
		UsedPercent:        50.0,
		ResetAtUnix:        1766000000,
		LimitWindowSeconds: 604800,
	}
	resp := CodexUsageResponse{
		PlanType: "pro",
		RateLimit: codexRateLimit{
			PrimaryWindow:   primary,
			SecondaryWindow: secondary,
		},
	}

	snapshot := resp.ToSnapshot(time.Now())
	if len(snapshot.Quotas) != 2 {
		t.Fatalf("expected 2 quotas, got %d", len(snapshot.Quotas))
	}
	// Verify sort order: five_hour (order 0) before seven_day (order 1)
	if snapshot.Quotas[0].Name != "five_hour" {
		t.Errorf("first quota = %q, want five_hour", snapshot.Quotas[0].Name)
	}
	if snapshot.Quotas[1].Name != "seven_day" {
		t.Errorf("second quota = %q, want seven_day", snapshot.Quotas[1].Name)
	}
}
