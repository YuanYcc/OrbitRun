package main

import (
	"log/slog"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/config"
	"github.com/onllm-dev/onwatch/v2/internal/web"
)

func TestDashboardServerRejectsInvalidTrustedProxy(t *testing.T) {
	defer web.SetTrustedProxyNetworks(nil)
	for _, cidrs := range [][]string{nil, {"invalid"}, {"127.0.0.1/32"}} {
		cfg := &config.Config{AuthMode: config.AuthModeTrustedProxy, TrustedProxyCIDRs: cidrs}
		server, limiter, err := newDashboardServer(cfg, &web.Handler{}, slog.Default())
		if err == nil || server != nil || limiter != nil {
			t.Errorf("accepted incomplete proxy configuration for %v", cidrs)
		}
	}
}
