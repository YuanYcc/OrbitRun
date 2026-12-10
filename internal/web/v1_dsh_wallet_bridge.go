// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"archive/zip"
	"bytes"
	"net/http"

	bridge "github.com/onllm-dev/onwatch/v2/docs/integrations/deepseek-harness"
)

func (h *Handler) DSHWalletBridge(w http.ResponseWriter, r *http.Request) {
	if !h.desktopUI {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	// All paths are fixed embedded assets; there is no filesystem picker, wallet
	// import, account lookup or process launch on this endpoint.
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range []string{"README.zh-CN.md", "README.md", "MANAGED.md", "wallet-overlay.yml", "wallet.mjs"} {
		src, err := bridge.Files.ReadFile(name)
		if err != nil {
			http.Error(w, "bridge files unavailable", 500)
			return
		}
		dst, err := z.Create(name)
		if err == nil {
			_, err = dst.Write(src)
		}
		if err != nil {
			http.Error(w, "bridge files unavailable", 500)
			return
		}
	}
	if z.Close() != nil {
		http.Error(w, "bridge files unavailable", 500)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="OrbitRun-DSH-Wallet-Bridge.zip"`)
	_, _ = w.Write(buf.Bytes())
}
