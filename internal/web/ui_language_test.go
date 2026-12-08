package web

import (
	"net/http"
	"net/http/httptest"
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
