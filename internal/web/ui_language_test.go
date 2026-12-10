package web

import (
	"github.com/onllm-dev/onwatch/v2/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopLanguageUsesTheProfileRatherThanTheLoopbackOrigin(t *testing.T) {
	store := openV1Store(t)
	old := &Handler{desktopUI: true, store: store}
	request := func(h *Handler, method, body, origin string) int {
		rr := httptest.NewRecorder()
		r := httptest.NewRequest(method, origin+"/api/v1/ui-language", strings.NewReader(body))
		r.Header.Set("X-Requested-With", "soundingline")
		csrfMiddleware(http.HandlerFunc(h.DesktopLanguage), "").ServeHTTP(rr, r)
		return rr.Code
	}
	if code := request(old, "PUT", `{"language":"zh-CN"}`, "http://127.0.0.1:41310"); code != 200 {
		t.Fatal(code)
	}
	reopened := &Handler{desktopUI: true, store: store}
	if got := reopened.desktopLanguage(); got != "zh-CN" {
		t.Fatalf("language after reopening: %q", got)
	}
	for _, bad := range []string{`{"language":"zh"}`, `{"language":"en","extra":true}`, `{"language":"ja"}{}`} {
		if code := request(reopened, "PUT", bad, "http://127.0.0.1:42300"); code != 400 {
			t.Fatal(code)
		}
	}
	web := &Handler{store: store}
	if code := request(web, "PUT", `{"language":"en"}`, "http://127.0.0.1:42300"); code != 404 {
		t.Fatal(code)
	}
	if got := reopened.desktopLanguage(); got != "zh-CN" {
		t.Fatal(got)
	}
}

func TestLanguageCatalogRevalidates(t *testing.T) {
	rr := httptest.NewRecorder()
	contentTypeHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
		ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/i18n/zh-CN.json", nil))
	if got := rr.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatal(got)
	}
}

func TestAgentLayoutPersistsAcrossFreshDatabaseHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile.db")
	db, e := store.New(path)
	if e != nil {
		t.Fatal(e)
	}
	h := &Handler{desktopUI: true, store: db}
	submit := func(body string) int {
		rr := httptest.NewRecorder()
		h.DesktopAgentLayout(rr, httptest.NewRequest("PUT", "/", strings.NewReader(body)))
		return rr.Code
	}
	if got := submit(`{"order":["codex","deepseek-harness"],"currency":"CNY","rate":7.1,"day":"2026-10-02"}`); got != 204 {
		t.Fatal(got)
	}
	if got := submit(`{"order":["codex","codex"],"currency":"CNY"}`); got != 400 {
		t.Fatal(got)
	}
	db.Close()
	db, e = store.New(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	h = &Handler{desktopUI: true, store: db}
	data := map[string]any{}
	h.firstPaint(data, httptest.NewRequest("GET", "http://127.0.0.1:43145", nil))
	stored, ok := data["AgentLayout"].(string)
	if !ok || !strings.Contains(stored, `["codex","deepseek-harness"]`) || !strings.Contains(stored, `"rate":7.1`) {
		t.Fatalf("preference missing %v", stored)
	}
}
