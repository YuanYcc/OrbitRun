// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"github.com/onllm-dev/onwatch/v2/internal/dshmanaged"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManagedDSHConsentBoundary(t *testing.T) {
	calls := 0
	m := dshmanaged.NewWithDetector(func() (dshmanaged.Runtime, string) { calls++; return dshmanaged.Runtime{}, "absent" })
	h := &Handler{dshManager: m}
	for _, v := range []struct {
		desktop                      bool
		method, body, marker, origin string
		code                         int
	}{
		{false, "POST", `{"action":"connect","use_current_dsh_account":true}`, "soundingline", "", 404},
		{true, "GET", "", "soundingline", "", 405},
		{true, "POST", `{"action":"connect","use_current_dsh_account":true}`, "", "", 403},
		{true, "POST", `{"action":"connect","use_current_dsh_account":true}`, "soundingline", "https://external.invalid", 403},
		{true, "POST", `{"action":"connect"}`, "soundingline", "", 400},
		{true, "POST", `{"action":"connect","use_current_dsh_account":true,"path":"/tmp/anything"}`, "soundingline", "", 400},
		{true, "POST", `{"action":"disconnect","use_current_dsh_account":true}`, "soundingline", "", 400},
	} {
		h.desktopUI = v.desktop
		w := httptest.NewRecorder()
		r := httptest.NewRequest(v.method, "http://127.0.0.1/api/v1/dsh-wallet-connection", strings.NewReader(v.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Requested-With", v.marker)
		r.Header.Set("Origin", v.origin)
		h.DSHWalletConnection(w, r)
		if w.Code != v.code {
			t.Errorf("status %d want %d", w.Code, v.code)
		}
	}
	if calls != 0 {
		t.Fatal("denied action reached runtime detector")
	}
}
