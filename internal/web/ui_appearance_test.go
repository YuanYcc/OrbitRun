// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDesktopAppearancePersistsAcrossOriginsAndGuardsWrites(t *testing.T) {
	store := openV1Store(t)
	app := &Handler{desktopUI: true, store: store}
	reopened := &Handler{desktopUI: true, store: store}
	good := `{"mode":"dark","accent":"#abc123","background":"#111222","backgroundMode":"dark","glass":78,"blur":16,"font":100,"density":1,"radius":1,"motion":"on","perf":"off"}`
	req := func(h *Handler, origin, body string, csrf bool) int {
		r := httptest.NewRequest(http.MethodPut, origin+"/api/v1/ui-appearance", strings.NewReader(body))
		if csrf {
			r.Header.Set("X-Requested-With", "soundingline")
		}
		rr := httptest.NewRecorder()
		csrfMiddleware(http.HandlerFunc(h.DesktopAppearance), "").ServeHTTP(rr, r)
		return rr.Code
	}
	if got := req(app, "http://127.0.0.1:41001", good, false); got != 403 {
		t.Fatal(got)
	}
	if got := req(app, "http://127.0.0.1:41001", good, true); got != 204 {
		t.Fatal(got)
	}
	if got := reopened.desktopAppearance(); got != good {
		t.Fatalf("saved state: %s", got)
	}
	for _, bad := range []string{strings.Replace(good, "#abc123", "url(evil)", 1), strings.Replace(good, `"font":100`, `"font":999`, 1), good + "{}"} {
		if got := req(reopened, "http://127.0.0.1:42001", bad, true); got != 400 {
			t.Fatal(got)
		}
	}
	if got := reopened.desktopAppearance(); got != good {
		t.Fatal("invalid request changed the saved state", got)
	}
	if got := req(&Handler{store: store}, "http://127.0.0.1:42001", good, true); got != 404 {
		t.Fatal(got)
	}
}
