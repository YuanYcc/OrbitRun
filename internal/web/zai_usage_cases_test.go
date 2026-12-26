package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"github.com/onllm-dev/onwatch/v2/internal/tracker"
)

// Z.ai Provider Tests

func TestHandler_Current_WithZaiProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit field")
	}
	if _, ok := response["timeLimit"]; !ok {
		t.Error("expected timeLimit field")
	}
}

func TestHandler_Current_ZaiReturnsTokensAndTimeLimits(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	// Z.ai API: "usage" = budget/capacity, "currentValue" = actual consumption
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         200000000, // budget
		TokensCurrentValue:  200000000, // 100% consumed
		TokensRemaining:     0,
		TokensPercentage:    100,
		TimeUsage:           1000, // budget
		TimeCurrentValue:    19,   // actual consumption
		TimeRemaining:       981,
		TimePercentage:      2,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	tokensLimit, ok := response["tokensLimit"].(map[string]interface{})
	if !ok {
		t.Fatal("expected tokensLimit in response")
	}

	// usage = TokensCurrentValue (actual consumption)
	if usage, ok := tokensLimit["usage"].(float64); !ok || usage != 200000000 {
		t.Errorf("expected tokens usage 200000000, got %v", usage)
	}

	// limit = TokensUsage (budget/capacity)
	if limit, ok := tokensLimit["limit"].(float64); !ok || limit != 200000000 {
		t.Errorf("expected tokens limit 200000000, got %v", limit)
	}

	timeLimit, ok := response["timeLimit"].(map[string]interface{})
	if !ok {
		t.Fatal("expected timeLimit in response")
	}

	// usage = TimeCurrentValue (actual consumption)
	if usage, ok := timeLimit["usage"].(float64); !ok || usage != 19 {
		t.Errorf("expected time usage 19, got %v", usage)
	}
}

func TestHandler_Summary_WithZaiProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensLimit:         200000000,
		TokensUsage:         200112618,
		TokensRemaining:     0,
		TokensPercentage:    100,
		TimeLimit:           1000,
		TimeUsage:           19,
		TimeRemaining:       981,
		TimePercentage:      1,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit field")
	}
	if _, ok := response["timeLimit"]; !ok {
		t.Error("expected timeLimit field")
	}
}

func TestHandler_Current_ZaiWithMockData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	// Z.ai API: "usage" = budget/capacity, "currentValue" = actual consumption
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         200000000, // budget
		TokensCurrentValue:  100000000, // 50% consumed
		TokensRemaining:     100000000,
		TokensPercentage:    50,
		TimeUsage:           1000, // budget
		TimeCurrentValue:    500,  // 50% consumed
		TimeRemaining:       500,
		TimePercentage:      50,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	tokensLimit, ok := response["tokensLimit"].(map[string]interface{})
	if !ok {
		t.Fatal("expected tokensLimit in response")
	}

	// usage = TokensCurrentValue (actual consumption)
	if usage, ok := tokensLimit["usage"].(float64); !ok || usage != 100000000 {
		t.Errorf("expected usage 100000000, got %v", usage)
	}

	if percent, ok := tokensLimit["percent"].(float64); !ok || percent != 50.0 {
		t.Errorf("expected percent 50.0, got %v", percent)
	}
}

func TestBuildZaiTrackerSummaryResponse_WithRenewsAt(t *testing.T) {
	t.Parallel()
	renewsAt := time.Now().UTC().Add(3 * time.Hour)
	summary := &tracker.ZaiSummary{
		QuotaType:       "tokens",
		CurrentUsage:    500,
		CurrentLimit:    1000,
		UsagePercent:    50.0,
		RenewsAt:        &renewsAt,
		TimeUntilReset:  3 * time.Hour,
		CurrentRate:     10.0,
		ProjectedUsage:  800,
		CompletedCycles: 5,
		AvgPerCycle:     600,
		PeakCycle:       900,
		TotalTracked:    3000,
		TrackingSince:   time.Now().UTC().Add(-24 * time.Hour),
	}

	result := buildZaiTrackerSummaryResponse(summary)

	if result["quotaType"] != "tokens" {
		t.Errorf("expected quotaType tokens, got %v", result["quotaType"])
	}
	if result["currentUsage"] != 500.0 {
		t.Errorf("expected currentUsage 500, got %v", result["currentUsage"])
	}
	if result["renewsAt"] == nil {
		t.Error("expected renewsAt to be set")
	}
	if result["timeUntilReset"] == "N/A" {
		t.Error("expected timeUntilReset to not be N/A when renewsAt is set")
	}
	if result["trackingSince"] == nil {
		t.Error("expected trackingSince to be set")
	}
}

func TestBuildZaiTrackerSummaryResponse_WithoutRenewsAt(t *testing.T) {
	t.Parallel()
	summary := &tracker.ZaiSummary{
		QuotaType:    "time",
		CurrentUsage: 100,
		CurrentLimit: 200,
	}

	result := buildZaiTrackerSummaryResponse(summary)

	if result["timeUntilReset"] != "N/A" {
		t.Errorf("expected timeUntilReset N/A, got %v", result["timeUntilReset"])
	}
	if result["trackingSince"] != nil {
		t.Errorf("expected trackingSince nil, got %v", result["trackingSince"])
	}
}

func TestHandler_BuildZaiSummaryMap_StoreFallback(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	snapshot := &api.ZaiSnapshot{
		CapturedAt:         now,
		TokensUsage:        10000,
		TokensCurrentValue: 3000,
		TokensPercentage:   30,
		TimeUsage:          3600,
		TimeCurrentValue:   1200,
		TimePercentage:     33,
	}
	s.InsertZaiSnapshot(snapshot)

	cfg := createTestConfigWithZai()
	// No zaiTracker set - forces store fallback
	h := NewHandler(s, nil, nil, nil, cfg)

	result := h.buildZaiSummaryMap()

	if result["tokensLimit"] == nil {
		t.Error("expected tokensLimit in result")
	}
	if result["timeLimit"] == nil {
		t.Error("expected timeLimit in result")
	}

	tokensMap, ok := result["tokensLimit"].(map[string]interface{})
	if !ok {
		t.Fatal("expected tokensLimit to be map")
	}
	if tokensMap["currentUsage"] != float64(3000) {
		t.Errorf("expected currentUsage=3000, got %v", tokensMap["currentUsage"])
	}
}

func TestHandler_BuildZaiCurrent_WithStoreData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()
	snapshot := &api.ZaiSnapshot{
		CapturedAt:         now,
		TokensUsage:        10000,
		TokensCurrentValue: 3000,
		TokensPercentage:   30,
		TimeUsage:          3600,
		TimeCurrentValue:   1200,
		TimePercentage:     33,
		TimeUsageDetails:   `[{"type":"code_completion","usage":500},{"type":"chat","usage":300}]`,
	}
	s.InsertZaiSnapshot(snapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	result := h.buildZaiCurrent()

	if result["toolCalls"] == nil {
		t.Error("expected toolCalls in result")
	}

	toolCalls, ok := result["toolCalls"].(map[string]interface{})
	if !ok {
		t.Fatal("expected toolCalls to be map")
	}
	if toolCalls["usage"].(float64) <= 0 {
		t.Error("expected positive tool calls usage")
	}
	if toolCalls["usageDetails"] == nil {
		t.Error("expected usageDetails in tool calls response")
	}
}

// TestHandler_buildZaiSummaryMap_NilSnapshot exercises the fallback path when
// store has no snapshot.
func TestHandler_Summary_ZaiWithNilSnapshot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)
	// No zai snapshot inserted, no zai tracker

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// With no snapshot, still returns structure with empty values
	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit field even with no data")
	}
}

// TestHandler_Summary_ZaiWithSnapshotAndNoTracker exercises snapshot-only summary.
func TestHandler_Summary_ZaiWithSnapshotAndNoTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         100000000,
		TokensCurrentValue:  50000000,
		TokensPercentage:    50,
		TimeUsage:           1000,
		TimeCurrentValue:    200,
		TimePercentage:      20,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)
	// No zai tracker set

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	tokensLimit, ok := response["tokensLimit"].(map[string]interface{})
	if !ok {
		t.Fatal("expected tokensLimit map")
	}
	if tokensLimit["currentLimit"] != float64(100000000) {
		t.Errorf("expected currentLimit 100000000, got %v", tokensLimit["currentLimit"])
	}
}

// TestHandler_Current_Zai_NilResetTime exercises the path where TokensNextResetTime is nil.
func TestHandler_Current_Zai_NilResetTime(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         100000000,
		TokensCurrentValue:  50000000,
		TokensPercentage:    50,
		TimeUsage:           1000,
		TimeCurrentValue:    200,
		TimePercentage:      20,
		TokensNextResetTime: nil, // Explicitly nil
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	tokensLimit, ok := response["tokensLimit"].(map[string]interface{})
	if !ok {
		t.Fatal("expected tokensLimit map")
	}

	// When no reset time, timeUntilReset should be "N/A"
	if tokensLimit["timeUntilReset"] != "N/A" {
		t.Errorf("expected timeUntilReset N/A when no reset time, got %v", tokensLimit["timeUntilReset"])
	}
}

// TestHandler_Summary_Zai_WithTracker exercises the tracker-based summary path.
func TestHandler_Summary_Zai_WithTracker(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	// Insert a zai snapshot to give tracker data
	zaiSnapshot := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         100000000,
		TokensCurrentValue:  30000000,
		TokensPercentage:    30,
		TimeUsage:           1000,
		TimeCurrentValue:    200,
		TimePercentage:      20,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(zaiSnapshot)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	// Set zai tracker
	zaiTr := tracker.NewZaiTracker(s, nil)
	h.zaiTracker = zaiTr

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit field")
	}
}

// TestHandler_Current_Zai_WithSnapshot exercises buildZaiCurrent full data path.
func TestHandler_Current_Zai_WithSnapshot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	snap := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         100000000,
		TokensCurrentValue:  30000000,
		TokensPercentage:    30,
		TimeUsage:           3600000,
		TimeCurrentValue:    720000,
		TimePercentage:      20,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(snap)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit field in Zai current response")
	}
}

// TestHandler_Current_Zai_WithTrackerAndData exercises the tracker rate path.
func TestHandler_Current_Zai_WithTrackerAndData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 5; i++ {
		snap := &api.ZaiSnapshot{
			CapturedAt:          time.Now().UTC().Add(time.Duration(-i) * 10 * time.Minute),
			TokensUsage:         100000000,
			TokensCurrentValue:  float64(1000000 * (i + 1)),
			TokensPercentage:    i + 1,
			TimeUsage:           3600000,
			TimeCurrentValue:    float64(100000 * (i + 1)),
			TimePercentage:      i + 1,
			TokensNextResetTime: &resetTime,
		}
		s.InsertZaiSnapshot(snap)
	}

	zaiTr := tracker.NewZaiTracker(s, nil)
	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg, zaiTr)

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit field")
	}
}

// TestHandler_Summary_Zai_WithSnapshot exercises the zai summary data path.
func TestHandler_Summary_Zai_WithSnapshot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	snap := &api.ZaiSnapshot{
		CapturedAt:          time.Now().UTC(),
		TokensUsage:         100000000,
		TokensCurrentValue:  30000000,
		TokensPercentage:    30,
		TimeUsage:           3600000,
		TimeCurrentValue:    720000,
		TimePercentage:      20,
		TokensNextResetTime: &resetTime,
	}
	s.InsertZaiSnapshot(snap)

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Summary_Zai_WithTracker2 exercises the tracker-based zai summary path.
func TestHandler_Summary_Zai_WithTracker2(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	resetTime := time.Now().Add(24 * time.Hour)
	for i := 0; i < 5; i++ {
		snap := &api.ZaiSnapshot{
			CapturedAt:          time.Now().UTC().Add(time.Duration(-i) * 10 * time.Minute),
			TokensUsage:         100000000,
			TokensCurrentValue:  float64(i) * 2000000,
			TokensPercentage:    i * 2,
			TimeUsage:           3600000,
			TimeCurrentValue:    float64(i) * 50000,
			TimePercentage:      i,
			TokensNextResetTime: &resetTime,
		}
		s.InsertZaiSnapshot(snap)
	}

	cfg := createTestConfigWithZai()
	zaiTr := tracker.NewZaiTracker(s, nil)
	h := NewHandler(s, nil, nil, nil, cfg, zaiTr)

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	if _, ok := response["tokensLimit"]; !ok {
		t.Error("expected tokensLimit key in zai summary response")
	}
}

// TestHandler_Summary_ZaiNilStore exercises nil store summary for zai provider.
func TestHandler_Summary_ZaiNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/summary?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Summary(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Current_Zai_NilStoreCov exercises nil store in buildZaiCurrent.
func TestHandler_Current_Zai_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithZai())

	req := httptest.NewRequest(http.MethodGet, "/api/current?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Current(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
