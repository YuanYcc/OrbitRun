// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"crypto/subtle"
	"fmt"
	"github.com/onllm-dev/onwatch/v2/internal/codexprobe"
	"github.com/onllm-dev/onwatch/v2/internal/dshmanaged"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const desktopLoginPrefix = "/_orbitrun/desktop/"

// StartDesktop serves a pre-bound local listener and enables a short-lived,
// one-use login ticket for the embedded window. Normal CLI servers never
// register this endpoint. Account cookies keep their existing security flags.
func (s *Server) StartDesktop(ln net.Listener, ticket, username, password string) error {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) || len(ticket) != 64 ||
		username == "" || password == "" || s.handler == nil || s.handler.sessions == nil {
		return fmt.Errorf("desktop server requires authenticated IPv4 loopback")
	}
	s.handler.desktopUI = true
	if s.handler.dshManager == nil {
		s.handler.dshManager = dshmanaged.New()
	}
	defer s.handler.dshManager.Close()
	// Observation registry only. Construction is local and passive; explicit per-click
	// provider reads are handled by the authenticated desktop-only /dispatch endpoint.
	s.handler.dispatchNative.CompareAndSwap(nil, &nativeWorkbench{resolver: codexprobe.New(os.Getenv)})
	next := s.httpServer.Handler
	if link := newDesktopEMIMAP(s.handler.store, addr.Port); link != nil {
		defer link.close()
		s.handler.emimap = link
		next = link.wrap(next, s.handler)
	}
	s.httpServer.Handler = desktopHandler(next, s.handler.Login, addr.String(), ticket, username, password, time.Now().Add(90*time.Second))
	return s.httpServer.Serve(ln)
}

func desktopHandler(next http.Handler, login http.HandlerFunc, host, ticket, username, password string, until time.Time) http.Handler {
	var spent atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "invalid desktop host", http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(r.URL.Path, desktopLoginPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		supplied := strings.TrimPrefix(r.URL.Path, desktopLoginPrefix)
		if r.Method != http.MethodGet || r.URL.RawQuery != "" || time.Now().After(until) ||
			subtle.ConstantTimeCompare([]byte(supplied), []byte(ticket)) != 1 || !spent.CompareAndSwap(false, true) {
			http.NotFound(w, r)
			return
		}
		form := url.Values{"username": {username}, "password": {password}}
		post, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "/login", strings.NewReader(form.Encode()))
		if err != nil {
			http.Error(w, "desktop sign-in failed", http.StatusInternalServerError)
			return
		}
		post.Host, post.RemoteAddr = host, r.RemoteAddr
		post.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		login(w, post)
	})
}
