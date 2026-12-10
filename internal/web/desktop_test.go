// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDesktopLoginTicket(t *testing.T) {
	const host = "127.0.0.1:12345"
	ticket := strings.Repeat("a", 64)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	login := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.FormValue("username") != "desktop" || r.FormValue("password") != "ephemeral" {
			t.Fatal("invalid bootstrap login")
		}
		http.Redirect(w, r, "/", 302)
	}
	h := desktopHandler(next, login, host, ticket, "desktop", "ephemeral", time.Now().Add(time.Minute))
	for _, tc := range []struct {
		host, path, method string
		code               int
	}{
		{"example.invalid", desktopLoginPrefix + ticket, "GET", 400},
		{host, desktopLoginPrefix + "wrong", "GET", 404},
		{host, desktopLoginPrefix + ticket, "POST", 404},
		{host, desktopLoginPrefix + ticket + "?x=1", "GET", 404},
		{host, desktopLoginPrefix + ticket, "GET", 302},
		{host, desktopLoginPrefix + ticket, "GET", 404},
		{host, "/", "GET", 204},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%s got %d, want %d", tc.method, w.Code, tc.code)
		}
		if w.Code == 302 && (w.Header().Get("Location") != "/" || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store") {
			t.Fatal("unsafe bootstrap redirect")
		}
	}
	expired := desktopHandler(next, login, host, ticket, "desktop", "ephemeral", time.Now().Add(-time.Second))
	w := httptest.NewRecorder()
	expired.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+desktopLoginPrefix+ticket, nil))
	if w.Code != 404 {
		t.Fatalf("expired ticket accepted: %d", w.Code)
	}
}
