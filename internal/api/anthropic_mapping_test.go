package api

import (
	"testing"
)

// AntigravityClient.Detect - exercise detectProcess (runs ps aux on darwin/linux)

// AnthropicQuotaResponse.ActiveQuotaNames - disabled entry path

func TestAnthropicActiveQuotaNames_DisabledEntry(t *testing.T) {
	boolFalse := false
	utilization := 10.0
	resp := AnthropicQuotaResponse{
		"extra_usage": &AnthropicQuotaEntry{
			Utilization: &utilization,
			IsEnabled:   &boolFalse, // disabled - should be skipped
		},
	}

	names := resp.ActiveQuotaNames()
	if len(names) != 0 {
		t.Errorf("expected 0 names (disabled entry skipped), got %d: %v", len(names), names)
	}
}

func TestAnthropicActiveQuotaNames_NilEntry(t *testing.T) {
	resp := AnthropicQuotaResponse{
		"nil_entry": nil, // nil entry - should be skipped
	}

	names := resp.ActiveQuotaNames()
	if len(names) != 0 {
		t.Errorf("expected 0 names (nil entry skipped), got %d: %v", len(names), names)
	}
}

func TestAnthropicActiveQuotaNames_NilUtilization(t *testing.T) {
	boolTrue := true
	resp := AnthropicQuotaResponse{
		"no_utilization": &AnthropicQuotaEntry{
			// No Utilization - should be skipped
			IsEnabled: &boolTrue,
		},
	}

	names := resp.ActiveQuotaNames()
	if len(names) != 0 {
		t.Errorf("expected 0 names (nil utilization skipped), got %d: %v", len(names), names)
	}
}
