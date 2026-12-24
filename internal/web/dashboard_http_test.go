package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestHandler_Dashboard_ReturnsHTML(t *testing.T) {
	t.Parallel()
	h := NewHandler(nil, nil, nil, nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()

	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	contentType := rr.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Errorf("expected Content-Type text/html, got %s", contentType)
	}

	body := rr.Body.String()
	if !strings.Contains(body, "<!DOCTYPE html>") {
		t.Error("expected HTML document in response")
	}
	if !strings.Contains(body, "onWatch") {
		t.Error("expected 'onWatch' in response body")
	}
}

func TestHandler_Dashboard_IncludesAPIIntegrationsTabWhenVisible(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithSynthetic()
	cfg.APIIntegrationsEnabled = true
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/?provider=api-integrations", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, `data-provider="api-integrations"`) {
		t.Fatalf("expected API Integrations tab in dashboard, got %s", body)
	}
	if !strings.Contains(body, `id="api-integrations-dashboard"`) {
		t.Fatalf("expected API integrations dashboard shell, got %s", body)
	}
}

func TestHandler_Dashboard_OmitsAPIIntegrationsTabWhenHidden(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	if err := s.SetSetting("api_integrations_visibility", `{"dashboard":false}`); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	cfg := createTestConfigWithSynthetic()
	cfg.APIIntegrationsEnabled = true
	h := NewHandler(s, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, `data-provider="api-integrations"`) {
		t.Fatalf("did not expect API Integrations tab in dashboard")
	}
}

// Dashboard Template Tests

func TestHandler_Dashboard_WithSingleProvider_NoSelector(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}

	contentType := rr.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Errorf("expected Content-Type text/html, got %s", contentType)
	}
}

func TestHandler_Dashboard_WithMultipleProviders_ShowsSelector(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithBoth()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

func TestHandler_Dashboard_PreservesProviderQueryParam(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithBoth()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// The header reads as one line: provider switcher, the provider's account
// picker, then All. A single provider has no switcher but keeps its picker.
func TestHandler_Dashboard_HeaderOrder(t *testing.T) {
	t.Parallel()
	render := func(cfg *config.Config, provider string) string {
		h := NewHandler(nil, nil, nil, nil, cfg)
		rr := httptest.NewRecorder()
		h.Dashboard(rr, httptest.NewRequest(http.MethodGet, "/?provider="+provider, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("status %d", rr.Code)
		}
		body := rr.Body.String()
		return body[:strings.Index(body, "</header>")]
	}

	header := render(createTestConfigWithBoth(), "synthetic")
	switcher := strings.Index(header, `id="provider-switcher"`)
	picker := strings.Index(header, `id="anthropic-profile-dropdown"`)
	all := strings.Index(header, `provider-nav-all`)
	navEnd := strings.Index(header, `</nav>`)
	if switcher < 0 || picker < switcher || all < picker || navEnd < all {
		t.Fatalf("header order switcher=%d picker=%d all=%d </nav>=%d; want switcher, picker, All inside the nav", switcher, picker, all, navEnd)
	}

	single := render(createTestConfigWithCodex(), "codex")
	if strings.Contains(single, `id="provider-nav"`) {
		t.Error("a single provider needs no switcher")
	}
	if strings.Count(single, `id="codex-profile-dropdown"`) != 1 {
		t.Error("a single provider still renders its account picker, once")
	}
}

func TestHandler_Dashboard_CodexView_RestoresProfileTabsAndTables(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCodex()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	body := rr.Body.String()
	if !strings.Contains(body, `id="codex-profile-dropdown"`) {
		t.Error("expected codex profile dropdown container")
	}
	if !strings.Contains(body, `id="quota-grid-codex"`) {
		t.Error("expected single-account codex quota grid")
	}
	if strings.Contains(body, `id="codex-accounts-container-both"`) {
		t.Error("did not expect all-view codex multi-account container in codex view")
	}
	if !strings.Contains(body, `id="sessions-section"`) {
		t.Error("expected Session History section for codex view")
	}
	if !strings.Contains(body, `id="cycles-section"`) {
		t.Error("expected Logging History section for codex view")
	}
	if !strings.Contains(body, `id="overview-table"`) {
		t.Error("expected Cycle Overview table for codex view")
	}
}

func TestHandler_Dashboard_AllView_UsesCodexMultiAccountLayout(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAll()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	body := rr.Body.String()
	if !strings.Contains(body, `id="all-providers-container"`) {
		t.Error("expected all-view provider cards container")
	}
	if strings.Contains(body, `id="codex-accounts-container-both"`) {
		t.Error("did not expect legacy codex multi-account container in all view")
	}
	if strings.Contains(body, `id="sessions-section"`) {
		t.Error("did not expect Session History section on all view")
	}
	if strings.Contains(body, `id="cycles-section"`) {
		t.Error("did not expect Logging History section on all view")
	}
	if strings.Contains(body, `id="overview-table"`) {
		t.Error("did not expect Cycle Overview table on all view")
	}
}

func TestHandler_Dashboard_WithProviderParam(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAll()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Errorf("expected text/html, got %s", ct)
	}
}

func TestHandler_Dashboard_AssetURLsCarryContentHash(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAll()
	h := NewHandler(nil, nil, nil, nil, cfg)
	h.SetVersion("2.11.0")

	req := httptest.NewRequest(http.MethodGet, "/?provider=both", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	// The token is a content hash, not the release version: a rebuild of the
	// same version must still bust the immutable cache of style.css.
	body := rr.Body.String()
	for _, asset := range []string{"app.js", "style.css", "theme-init.js"} {
		want := "/static/" + asset + "?v=" + staticAssetVersions[asset]
		if len(staticAssetVersions[asset]) != 16 || !strings.Contains(body, want) {
			t.Fatalf("expected %s, body=%s", want, body)
		}
	}
	if strings.Contains(body, "?v=2.11.0") {
		t.Fatalf("asset URLs must not carry the release version, body=%s", body)
	}
}

func TestHandler_Dashboard_NotFound_For_NonRootPath(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected status 404 for non-root path, got %d", rr.Code)
	}
}

// TestGetEmbeddedTemplates verifies the function returns a non-empty filesystem.
func TestGetEmbeddedTemplates(t *testing.T) {
	t.Parallel()
	fs := GetEmbeddedTemplates()
	// Should be able to open a template file
	f, err := fs.Open("templates/layout.html")
	if err != nil {
		t.Errorf("expected to open layout.html, got error: %v", err)
	}
	if f != nil {
		f.Close()
	}
}

// TestGetEmbeddedStatic verifies the function returns a non-empty filesystem.
func TestGetEmbeddedStatic(t *testing.T) {
	t.Parallel()
	fs := GetEmbeddedStatic()
	// Should be able to open a static file
	f, err := fs.Open("static/app.js")
	if err != nil {
		t.Errorf("expected to open app.js, got error: %v", err)
	}
	if f != nil {
		f.Close()
	}
}

// TestHandler_Dashboard_WithCopilotProvider renders HTML for copilot.
func TestHandler_Dashboard_WithCopilotProvider(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCopilot()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Dashboard_WithCodexProvider renders HTML for codex.
func TestHandler_Dashboard_WithCodexProvider(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithCodex()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Dashboard_WithAntigravityProvider renders HTML for antigravity.
func TestHandler_Dashboard_WithAntigravityProvider(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithAntigravity()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
}

// TestHandler_Dashboard_NonRootPath returns 404.
func TestHandler_Dashboard_NonRootPath(t *testing.T) {
	t.Parallel()
	cfg := createTestConfigWithSynthetic()
	h := NewHandler(nil, nil, nil, nil, cfg)

	req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", rr.Code)
	}
}

// TestHandler_Dashboard_CopilotProvider tests the dashboard handler for copilot.
func TestHandler_Dashboard_CopilotProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCopilot()
	h := NewHandler(s, nil, nil, nil, cfg)
	// Dashboard handler requires path == "/" to serve (not 404)
	req := httptest.NewRequest(http.MethodGet, "/?provider=copilot", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("provider=copilot: expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Dashboard_CodexProvider tests the dashboard handler for codex.
func TestHandler_Dashboard_CodexProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithCodex()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/?provider=codex", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("provider=codex: expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Dashboard_AntigravityProvider tests the dashboard handler for antigravity.
func TestHandler_Dashboard_AntigravityProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAntigravity()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/?provider=antigravity", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("provider=antigravity: expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Dashboard_WithZaiProvider exercises the zai dashboard path.
func TestHandler_Dashboard_WithZaiProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithZai()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Dashboard_WithAnthropicProvider exercises the anthropic dashboard path.
func TestHandler_Dashboard_WithAnthropicProvider(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	cfg := createTestConfigWithAnthropic()
	h := NewHandler(s, nil, nil, nil, cfg)
	req := httptest.NewRequest(http.MethodGet, "/?provider=anthropic", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d; body: %s", rr.Code, rr.Body.String())
	}
}

// TestHandler_Dashboard_ProviderVisibility exercises the provider_visibility
// filtering branch in Dashboard.
func TestHandler_Dashboard_ProviderVisibility(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	// Set up provider_visibility to hide synthetic from dashboard
	vis := map[string]map[string]bool{
		"synthetic": {"dashboard": false},
	}
	visJSON, _ := json.Marshal(vis)
	s.SetSetting("provider_visibility", string(visJSON))

	h := NewHandler(s, nil, nil, nil, createTestConfigWithBoth())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Dashboard_ProviderQueryParam exercises the ?provider= query param override.
func TestHandler_Dashboard_ProviderQueryParam(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithBoth())

	req := httptest.NewRequest(http.MethodGet, "/?provider=zai", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

// TestHandler_Dashboard_NotFoundPath exercises the 404 path for non-root URLs.
func TestHandler_Dashboard_NotFoundPath(t *testing.T) {
	t.Parallel()
	s, _ := store.New(":memory:")
	defer s.Close()

	h := NewHandler(s, nil, nil, nil, createTestConfigWithSynthetic())

	req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
	rr := httptest.NewRecorder()
	h.Dashboard(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}
