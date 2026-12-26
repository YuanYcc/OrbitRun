package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_Sessions_ReturnsList(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	s.CreateSession("session-1", time.Now().Add(-2*time.Hour), 60, "synthetic")
	s.CreateSession("session-2", time.Now().Add(-1*time.Hour), 60, "synthetic")

	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) != 2 {
		t.Errorf("expected 2 sessions, got %d", len(response))
	}
}

func TestHandler_Sessions_IncludesMaxRequests(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	s.CreateSession("session-1", time.Now(), 60, "synthetic")
	s.UpdateSessionMaxRequests("session-1", 100, 20, 50)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if len(response) == 0 {
		t.Fatal("expected at least one session")
	}

	session := response[0]

	for _, field := range []string{"maxSubRequests", "maxSearchRequests", "maxToolRequests"} {
		if _, ok := session[field]; !ok {
			t.Errorf("expected %s field", field)
		}
	}
}

func TestHandler_Sessions_IncludesActiveSession(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	s.CreateSession("active-session", time.Now(), 60, "synthetic")
	s.CreateSession("closed-session", time.Now().Add(-2*time.Hour), 60, "synthetic")
	s.CloseSession("closed-session", time.Now().Add(-1*time.Hour))

	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	var response []map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)

	if len(response) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(response))
	}

	var foundActive bool
	for _, session := range response {
		if session["id"] == "active-session" {
			foundActive = true
			if session["endedAt"] != nil {
				t.Error("active session should have nil endedAt")
			}
		}
	}

	if !foundActive {
		t.Error("expected to find active session")
	}
}

func TestHandler_Sessions_EmptyDB(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response == nil {
		t.Error("expected empty array, not null")
	}

	if len(response) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(response))
	}
}

func TestHandler_Sessions_BothIncludesCodexAndAntigravity(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	if err := s.CreateSession("codex-session", time.Now().Add(-30*time.Minute), 60, "codex", 12.0, 8.0, 0); err != nil {
		t.Fatalf("failed to create codex session: %v", err)
	}
	if err := s.CreateSession("antigravity-session", time.Now().Add(-20*time.Minute), 60, "antigravity", 10.0, 20.0, 30.0); err != nil {
		t.Fatalf("failed to create antigravity session: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string][]map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	codexSessions, ok := response["codex"]
	if !ok {
		t.Fatal("expected codex field in both sessions response")
	}
	if len(codexSessions) != 1 {
		t.Fatalf("expected 1 codex session, got %d", len(codexSessions))
	}
	if codexSessions[0]["id"] != "codex-session" {
		t.Fatalf("expected codex session id codex-session, got %v", codexSessions[0]["id"])
	}

	antigravitySessions, ok := response["antigravity"]
	if !ok {
		t.Fatal("expected antigravity field in both sessions response")
	}
	if len(antigravitySessions) != 1 {
		t.Fatalf("expected 1 antigravity session, got %d", len(antigravitySessions))
	}
	if antigravitySessions[0]["id"] != "antigravity-session" {
		t.Fatalf("expected antigravity session id antigravity-session, got %v", antigravitySessions[0]["id"])
	}
}

func TestHandler_Sessions_CodexAccountFiltering(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	if err := s.CreateSession("codex-legacy", now.Add(-40*time.Minute), 60, "codex", 11, 7, 0); err != nil {
		t.Fatalf("failed to create legacy codex session: %v", err)
	}
	if err := s.CreateSession("codex-account-1", now.Add(-30*time.Minute), 60, "codex:1", 12, 8, 0); err != nil {
		t.Fatalf("failed to create codex account 1 session: %v", err)
	}
	if err := s.CreateSession("codex-account-2", now.Add(-20*time.Minute), 60, "codex:2", 13, 9, 0); err != nil {
		t.Fatalf("failed to create codex account 2 session: %v", err)
	}

	reqAccount2 := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=codex&account=2", nil)
	rrAccount2 := httptest.NewRecorder()
	h.Sessions(rrAccount2, reqAccount2)
	if rrAccount2.Code != http.StatusOK {
		t.Fatalf("expected status 200 for account 2, got %d", rrAccount2.Code)
	}

	var account2Sessions []map[string]interface{}
	if err := json.Unmarshal(rrAccount2.Body.Bytes(), &account2Sessions); err != nil {
		t.Fatalf("failed to parse account 2 sessions: %v", err)
	}
	if len(account2Sessions) != 1 || account2Sessions[0]["id"] != "codex-account-2" {
		t.Fatalf("expected only codex-account-2, got %#v", account2Sessions)
	}

	reqAccount1 := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=codex&account=1", nil)
	rrAccount1 := httptest.NewRecorder()
	h.Sessions(rrAccount1, reqAccount1)
	if rrAccount1.Code != http.StatusOK {
		t.Fatalf("expected status 200 for account 1, got %d", rrAccount1.Code)
	}

	var account1Sessions []map[string]interface{}
	if err := json.Unmarshal(rrAccount1.Body.Bytes(), &account1Sessions); err != nil {
		t.Fatalf("failed to parse account 1 sessions: %v", err)
	}
	if len(account1Sessions) != 2 {
		t.Fatalf("expected 2 sessions for account 1 (legacy + codex:1), got %d", len(account1Sessions))
	}
}

func TestHandler_Sessions_BothCodexAccountFiltering(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	now := time.Now().UTC()
	if err := s.CreateSession("codex-account-1", now.Add(-35*time.Minute), 60, "codex:1", 12, 8, 0); err != nil {
		t.Fatalf("failed to create codex account 1 session: %v", err)
	}
	if err := s.CreateSession("codex-account-2", now.Add(-25*time.Minute), 60, "codex:2", 13, 9, 0); err != nil {
		t.Fatalf("failed to create codex account 2 session: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both&account=2", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var response map[string][]map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse both sessions response: %v", err)
	}

	codexSessions := response["codex"]
	if len(codexSessions) != 1 || codexSessions[0]["id"] != "codex-account-2" {
		t.Fatalf("expected only codex-account-2 in both response, got %#v", codexSessions)
	}
}

func TestHandler_Sessions_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=synthetic", nil)
	w := httptest.NewRecorder()

	h.Sessions(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

func TestHandler_Sessions_Both(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	w := httptest.NewRecorder()

	h.Sessions(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
}

// TestHandler_Sessions_WithZaiProvider returns sessions for zai provider.
func TestHandler_Sessions_WithZaiProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	s.CreateSession("zai-session-1", time.Now().Add(-1*time.Hour), 60, "zai")

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if len(response) != 1 {
		t.Errorf("expected 1 session, got %d", len(response))
	}
}

// TestHandler_Sessions_WithBothProvider returns sessions map for both providers.
func TestHandler_Sessions_WithBothProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithBoth()
	h := NewHandler(s, nil, nil, nil, cfg)

	s.CreateSession("syn-session", time.Now().Add(-2*time.Hour), 60, "synthetic")
	s.CreateSession("zai-session", time.Now().Add(-1*time.Hour), 60, "zai")

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["synthetic"]; !ok {
		t.Error("expected 'synthetic' key in response")
	}
	if _, ok := response["zai"]; !ok {
		t.Error("expected 'zai' key in response")
	}
}

// TestHandler_Sessions_WithAllProviders exercises the full sessionsBoth path.
func TestHandler_Sessions_WithAllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAll()
	h := NewHandler(s, nil, nil, nil, cfg)

	s.CreateSession("syn-session", time.Now().Add(-1*time.Hour), 60, "synthetic")

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if _, ok := response["anthropic"]; !ok {
		t.Error("expected 'anthropic' key in response")
	}
}

// TestHandler_Sessions_WithAnthropicProvider returns sessions for anthropic.
func TestHandler_Sessions_WithAnthropicProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response == nil {
		t.Error("expected empty array, not null")
	}
}

// TestHandler_Sessions_WithCopilotProvider returns sessions for copilot.
func TestHandler_Sessions_WithCopilotProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response == nil {
		t.Error("expected empty array, not null")
	}
}

// TestHandler_Sessions_WithCodexProvider returns sessions for codex.
func TestHandler_Sessions_WithCodexProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response == nil {
		t.Error("expected empty array, not null")
	}
}

// TestHandler_Sessions_WithAntigravityProvider returns sessions for antigravity.
func TestHandler_Sessions_WithAntigravityProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	var response []map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	if response == nil {
		t.Error("expected empty array, not null")
	}
}

// TestHandler_Sessions_NilStore returns empty array without panic.
func TestHandler_Sessions_NilStore(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_Anthropic_WithData exercises the anthropic session path.
func TestHandler_Sessions_Anthropic_WithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_Both_AllProviders exercises sessionsBoth covering all providers.
func TestHandler_Sessions_Both_AllProviders(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAllProviders()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}
	// Response should have provider keys
	if _, ok := response["synthetic"]; !ok {
		t.Error("expected synthetic key in sessions both response")
	}
}

// TestHandler_Sessions_Copilot exercises the copilot sessions path.
func TestHandler_Sessions_Copilot(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_Codex exercises the codex sessions path.
func TestHandler_Sessions_Codex(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_Antigravity exercises the antigravity sessions path.
func TestHandler_Sessions_Antigravity(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_Zai exercises the zai session path.
func TestHandler_Sessions_Zai(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_Unknown exercises the unknown provider path.
func TestHandler_Sessions_Unknown(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_Sessions_NilStoreCov exercises the nil store branch.
func TestHandler_Sessions_NilStoreCov(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_BothNilStore exercises the both provider nil store.
func TestHandler_Sessions_BothNilStore(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, createTestConfigWithAllProviders())

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Sessions_UnknownProvider exercises unknown provider in Sessions.
func TestHandler_Sessions_UnknownProviderCov(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=unknown", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

// TestHandler_Sessions_BothWithData exercises sessionsBoth with actual snapshots.
func TestHandler_Sessions_BothWithData(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	now := time.Now().UTC()

	s.InsertSnapshot(&api.Snapshot{
		CapturedAt: now,
		Sub:        api.QuotaInfo{Requests: 50, Limit: 500},
		Search:     api.QuotaInfo{Requests: 5, Limit: 50},
		ToolCall:   api.QuotaInfo{Requests: 20, Limit: 2000},
	})

	s.InsertZaiSnapshot(&api.ZaiSnapshot{
		CapturedAt:         now,
		TokensUsage:        1000,
		TokensCurrentValue: 1000,
		TokensPercentage:   1,
		TimeUsage:          100,
		TimeCurrentValue:   100,
		TimePercentage:     1,
	})

	h := NewHandler(s, nil, nil, nil, createTestConfigWithBoth())

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestHandler_Sessions_StoreError(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	s.Close()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/sessions?provider=synthetic", nil)
	rr := httptest.NewRecorder()
	h.Sessions(rr, req)
	// Sessions handler may return error or empty on closed store
	if rr.Code != http.StatusOK && rr.Code != http.StatusInternalServerError {
		t.Errorf("unexpected status %d", rr.Code)
	}
}
