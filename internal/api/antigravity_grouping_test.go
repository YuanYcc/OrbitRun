package api

import (
	"testing"
	"time"
)

// buildPoolName - edge cases (empty list, 4+ names)

func TestBuildPoolName_Empty(t *testing.T) {
	got := buildPoolName(nil)
	if got != "Unknown" {
		t.Errorf("buildPoolName(nil) = %q, want Unknown", got)
	}
}

func TestBuildPoolName_EmptySlice(t *testing.T) {
	got := buildPoolName([]string{})
	if got != "Unknown" {
		t.Errorf("buildPoolName([]) = %q, want Unknown", got)
	}
}

func TestBuildPoolName_SingleName(t *testing.T) {
	got := buildPoolName([]string{"Gemini 3 Pro"})
	if got != "Gemini 3 Pro" {
		t.Errorf("buildPoolName([1]) = %q, want Gemini 3 Pro", got)
	}
}

func TestBuildPoolName_TwoNamesSameBase(t *testing.T) {
	// Two names with same base should be combined
	names := []string{"Gemini 3.1 Pro (High)", "Gemini 3.1 Pro (Low)"}
	got := buildPoolName(names)
	// combineModelNames should extract base "Gemini 3.1 Pro"
	if got == "" {
		t.Fatal("buildPoolName returned empty for similar names")
	}
}

func TestBuildPoolName_TwoNamesDifferentBase(t *testing.T) {
	// Two names with different base should be joined with " / "
	names := []string{"Claude Sonnet", "Gemini Pro"}
	got := buildPoolName(names)
	if got != "Claude Sonnet / Gemini Pro" {
		t.Errorf("buildPoolName = %q, want Claude Sonnet / Gemini Pro", got)
	}
}

func TestBuildPoolName_ThreeNames(t *testing.T) {
	// Three names with different bases should be joined with " / "
	names := []string{"Alpha", "Beta", "Gamma"}
	got := buildPoolName(names)
	if got != "Alpha / Beta / Gamma" {
		t.Errorf("buildPoolName([3]) = %q, want Alpha / Beta / Gamma", got)
	}
}

func TestBuildPoolName_FourOrMoreNames(t *testing.T) {
	// Four names should use "X + N more" format
	names := []string{"Alpha", "Beta", "Gamma", "Delta"}
	got := buildPoolName(names)
	// Should be "Alpha + 3 more"
	if got != "Alpha + 3 more" {
		t.Errorf("buildPoolName([4]) = %q, want Alpha + 3 more", got)
	}
}

func TestBuildPoolName_FiveNames(t *testing.T) {
	names := []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon"}
	got := buildPoolName(names)
	if got != "Alpha + 4 more" {
		t.Errorf("buildPoolName([5]) = %q, want Alpha + 4 more", got)
	}
}

// combineModelNames - edge cases

func TestCombineModelNames_LessThanTwo(t *testing.T) {
	got := combineModelNames([]string{"only one"})
	if got != "" {
		t.Errorf("combineModelNames([1]) = %q, want empty", got)
	}
}

func TestCombineModelNames_DifferentBases(t *testing.T) {
	got := combineModelNames([]string{"Claude Sonnet", "Gemini Pro"})
	if got != "" {
		t.Errorf("combineModelNames(different bases) = %q, want empty", got)
	}
}

func TestCombineModelNames_SameBase(t *testing.T) {
	got := combineModelNames([]string{"Gemini 3.1 Pro (High)", "Gemini 3.1 Pro (Low)"})
	if got != "Gemini 3.1 Pro" {
		t.Errorf("combineModelNames(same base) = %q, want Gemini 3.1 Pro", got)
	}
}

func TestCombineModelNames_ThreeWithSameBase(t *testing.T) {
	got := combineModelNames([]string{"Gemini 3.1 Pro (High)", "Gemini 3.1 Pro (Low)", "Gemini 3.1 Pro (Medium)"})
	if got != "Gemini 3.1 Pro" {
		t.Errorf("combineModelNames([3 same base]) = %q, want Gemini 3.1 Pro", got)
	}
}

// AntigravityQuotaGroupOrder - 0% coverage

func TestAntigravityQuotaGroupOrder_ReturnsCopy(t *testing.T) {
	order := AntigravityQuotaGroupOrder()
	if len(order) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(order))
	}
	if order[0] != AntigravityQuotaGroupClaudeGPT {
		t.Errorf("order[0] = %q, want %q", order[0], AntigravityQuotaGroupClaudeGPT)
	}
	if order[1] != AntigravityQuotaGroupGemini {
		t.Errorf("order[1] = %q, want %q", order[1], AntigravityQuotaGroupGemini)
	}

	// Verify it returns a copy - mutation should not affect the original
	order[0] = "mutated"
	order2 := AntigravityQuotaGroupOrder()
	if order2[0] == "mutated" {
		t.Error("AntigravityQuotaGroupOrder should return a copy, not a reference")
	}
}

func TestAntigravityQuotaGroupDisplayName_Default(t *testing.T) {
	// Unknown key should return the key itself
	got := AntigravityQuotaGroupDisplayName("unknown_group_key")
	if got != "unknown_group_key" {
		t.Errorf("AntigravityQuotaGroupDisplayName(unknown) = %q, want key itself", got)
	}
}

func TestAntigravityQuotaGroupDisplayName_Known(t *testing.T) {
	got := AntigravityQuotaGroupDisplayName(AntigravityQuotaGroupClaudeGPT)
	if got != "Claude + GPT Quota" {
		t.Errorf("display name = %q, want Claude + GPT Quota", got)
	}
}

func TestAntigravityQuotaGroupColor_Default(t *testing.T) {
	// Unknown key should return default purple
	got := AntigravityQuotaGroupColor("unknown_group_key")
	if got != "#6e40c9" {
		t.Errorf("AntigravityQuotaGroupColor(unknown) = %q, want #6e40c9", got)
	}
}

func TestAntigravityQuotaGroupColor_Known(t *testing.T) {
	got := AntigravityQuotaGroupColor(AntigravityQuotaGroupClaudeGPT)
	if got != "#D97757" {
		t.Errorf("color = %q, want #D97757", got)
	}
}

// appendUniqueString - duplicate detection path

func TestAppendUniqueString_AddNew(t *testing.T) {
	result := appendUniqueString([]string{"alpha", "beta"}, "gamma")
	if len(result) != 3 {
		t.Fatalf("expected 3 elements, got %d", len(result))
	}
	if result[2] != "gamma" {
		t.Errorf("result[2] = %q, want gamma", result[2])
	}
}

func TestAppendUniqueString_SkipDuplicate(t *testing.T) {
	result := appendUniqueString([]string{"alpha", "beta"}, "alpha")
	if len(result) != 2 {
		t.Fatalf("expected 2 elements (no duplicate added), got %d", len(result))
	}
}

func TestAppendUniqueString_SkipEmpty(t *testing.T) {
	result := appendUniqueString([]string{"alpha"}, "")
	if len(result) != 1 {
		t.Fatalf("expected 1 element (empty string not added), got %d", len(result))
	}
}

func TestAppendUniqueString_EmptySliceAddNew(t *testing.T) {
	result := appendUniqueString(nil, "first")
	if len(result) != 1 {
		t.Fatalf("expected 1 element, got %d", len(result))
	}
	if result[0] != "first" {
		t.Errorf("result[0] = %q, want first", result[0])
	}
}

func TestAppendUniqueString_DuplicateLastElement(t *testing.T) {
	result := appendUniqueString([]string{"a", "b", "c"}, "c")
	if len(result) != 3 {
		t.Fatalf("expected 3 elements (no dup of last), got %d", len(result))
	}
}

// GroupAntigravityModelsByLogicalQuota - edge cases for remaining bounds

func TestGroupAntigravityModelsByLogicalQuota_NegativeRemaining(t *testing.T) {
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: -0.5, // negative remaining
			IsExhausted:       true,
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	for _, g := range groups {
		if g.RemainingPercent < 0 {
			t.Errorf("RemainingPercent = %f, should not be negative", g.RemainingPercent)
		}
		if g.UsagePercent > 100 {
			t.Errorf("UsagePercent = %f, should not exceed 100", g.UsagePercent)
		}
	}
}

func TestGroupAntigravityModelsByLogicalQuota_OverOneRemaining(t *testing.T) {
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: 1.5, // over 1.0
			IsExhausted:       false,
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	for _, g := range groups {
		if g.RemainingPercent > 100 {
			t.Errorf("RemainingPercent = %f, should not exceed 100", g.RemainingPercent)
		}
		if g.UsagePercent < 0 {
			t.Errorf("UsagePercent = %f, should not be negative", g.UsagePercent)
		}
	}
}

// GroupAntigravityModelsByLogicalQuota - cover edge cases

func TestGroupAntigravityModelsByLogicalQuota_ExhaustedGroup(t *testing.T) {
	// Test that anyExhausted=true is propagated to the group
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: 0.0, // exhausted
			IsExhausted:       true,
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}

	// Find the Claude+GPT group
	var claudeGPT *AntigravityGroupedQuota
	for i := range groups {
		if groups[i].GroupKey == AntigravityQuotaGroupClaudeGPT {
			claudeGPT = &groups[i]
			break
		}
	}
	if claudeGPT == nil {
		t.Fatal("Claude+GPT group not found")
	}
	if !claudeGPT.IsExhausted {
		t.Error("Claude+GPT group should be exhausted")
	}
}

func TestGroupAntigravityModelsByLogicalQuota_WithResetTime(t *testing.T) {
	// Test that earliestReset is picked correctly
	now := time.Now().UTC()
	soon := now.Add(1 * time.Hour)
	later := now.Add(5 * time.Hour)

	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: 0.8,
			ResetTime:         &later,
		},
		{
			ModelID:           "gpt-5",
			Label:             "GPT 5",
			RemainingFraction: 0.5,
			ResetTime:         &soon, // earlier reset
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	var claudeGPT *AntigravityGroupedQuota
	for i := range groups {
		if groups[i].GroupKey == AntigravityQuotaGroupClaudeGPT {
			claudeGPT = &groups[i]
			break
		}
	}
	if claudeGPT == nil {
		t.Fatal("Claude+GPT group not found")
	}
	if claudeGPT.ResetTime == nil {
		t.Fatal("ResetTime should not be nil")
	}
	// Should pick the earliest reset (soon)
	if !claudeGPT.ResetTime.Equal(soon) {
		t.Errorf("expected earliest reset = %v, got %v", soon, claudeGPT.ResetTime)
	}
}

// GroupModelsByQuota - ensure missing pool name path (empty label + no display)

func TestGroupModelsByQuota_ModelWithEmptyLabel(t *testing.T) {
	models := []AntigravityModelQuota{
		{
			ModelID:           "unknown-model-xyz",
			Label:             "", // empty label - falls back to AntigravityDisplayName
			RemainingFraction: 0.5,
		},
	}

	pools := GroupModelsByQuota(models)
	if len(pools) != 1 {
		t.Fatalf("expected 1 pool, got %d", len(pools))
	}
	// The model name should fall back to the model ID since it's not in the display map
	if pools[0].Name == "" {
		t.Error("pool name should not be empty")
	}
}

func TestGroupAntigravityModelsByLogicalQuota_RemainingClampedTo1(t *testing.T) {
	// If RemainingFraction > 1.0, it should be clamped to 1.0
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: 1.5, // > 1.0, should be clamped
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	var claudeGPT *AntigravityGroupedQuota
	for i := range groups {
		if groups[i].GroupKey == AntigravityQuotaGroupClaudeGPT {
			claudeGPT = &groups[i]
			break
		}
	}
	if claudeGPT == nil {
		t.Fatal("Claude+GPT group not found")
	}
	if claudeGPT.RemainingFraction > 1.0 {
		t.Errorf("RemainingFraction should be clamped to 1.0, got %f", claudeGPT.RemainingFraction)
	}
	if claudeGPT.UsagePercent < 0 {
		t.Errorf("UsagePercent should not be negative, got %f", claudeGPT.UsagePercent)
	}
}

func TestGroupAntigravityModelsByLogicalQuota_EmptyLabelFallsToDisplayName(t *testing.T) {
	// Model with empty label after cleaning should fall back to AntigravityDisplayName
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "(Thinking)", // will be cleaned to ""
			RemainingFraction: 0.7,
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	var claudeGPT *AntigravityGroupedQuota
	for i := range groups {
		if groups[i].GroupKey == AntigravityQuotaGroupClaudeGPT {
			claudeGPT = &groups[i]
			break
		}
	}
	if claudeGPT == nil {
		t.Fatal("Claude+GPT group not found")
	}
	// The label should be filled via AntigravityDisplayName
	if len(claudeGPT.Labels) == 0 {
		t.Fatal("expected at least one label from display name")
	}
}

func TestGroupAntigravityModelsByLogicalQuota_PastResetTimeClamped(t *testing.T) {
	// When the reset time has already passed, TimeUntilReset should be clamped to 0
	pastTime := time.Now().Add(-5 * time.Hour).UTC()

	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: 0.5,
			ResetTime:         &pastTime,
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	var claudeGPT *AntigravityGroupedQuota
	for i := range groups {
		if groups[i].GroupKey == AntigravityQuotaGroupClaudeGPT {
			claudeGPT = &groups[i]
			break
		}
	}
	if claudeGPT == nil {
		t.Fatal("Claude+GPT group not found")
	}
	if claudeGPT.TimeUntilReset < 0 {
		t.Errorf("TimeUntilReset should not be negative, got %v", claudeGPT.TimeUntilReset)
	}
}

func TestGroupAntigravityModelsByLogicalQuota_RemainingClampedTo0(t *testing.T) {
	// If averaged RemainingFraction < 0 (shouldn't happen normally), it gets clamped to 0
	// Simulate with a model that has negative fraction (invalid input, tests defensive clamping)
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: -0.5, // < 0, should be clamped to 0
			IsExhausted:       true,
		},
	}

	groups := GroupAntigravityModelsByLogicalQuota(models)
	var claudeGPT *AntigravityGroupedQuota
	for i := range groups {
		if groups[i].GroupKey == AntigravityQuotaGroupClaudeGPT {
			claudeGPT = &groups[i]
			break
		}
	}
	if claudeGPT == nil {
		t.Fatal("Claude+GPT group not found")
	}
	if claudeGPT.RemainingFraction < 0 {
		t.Errorf("RemainingFraction should be clamped to 0, got %f", claudeGPT.RemainingFraction)
	}
	if claudeGPT.UsagePercent > 100 {
		t.Errorf("UsagePercent should not exceed 100, got %f", claudeGPT.UsagePercent)
	}
}

// GroupModelsByQuota - with reset time (covers ResetTime field set path)

func TestGroupModelsByQuota_WithResetTime(t *testing.T) {
	resetTime := time.Now().Add(2 * time.Hour).UTC()
	models := []AntigravityModelQuota{
		{
			ModelID:           "claude-4-5-sonnet",
			Label:             "Claude Sonnet",
			RemainingFraction: 0.5,
			ResetTime:         &resetTime,
			TimeUntilReset:    2 * time.Hour,
		},
		{
			ModelID:           "gpt-4o",
			Label:             "GPT-4o",
			RemainingFraction: 0.5,
			ResetTime:         &resetTime,
			TimeUntilReset:    2 * time.Hour,
		},
	}

	pools := GroupModelsByQuota(models)
	// Both models share the same fraction + reset time → same pool
	if len(pools) != 1 {
		t.Fatalf("expected 1 pool (same fraction+reset), got %d", len(pools))
	}
	if pools[0].ResetTime == nil {
		t.Error("pool should have ResetTime set")
	}
	if len(pools[0].Models) != 2 {
		t.Errorf("expected 2 model names, got %d", len(pools[0].Models))
	}
}
