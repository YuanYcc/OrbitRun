// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/config"
)

func TestDesktopEMIMAPDashboard(t *testing.T) {
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	key := d.toggle(t, true)
	for locale, label := range map[string]string{"en": "Local access", "zh-CN": "本机授权", "zh-TW": "本機授權", "ja": "ローカルアクセス"} {
		r, _ := http.NewRequest("GET", d.base+"/", nil)
		r.Header.Set("Accept-Language", locale)
		raw := expectEMIMAP(t, d.session, r, 200)
		if bytes.Contains(raw, []byte(key)) {
			t.Fatal("link key exposed to web view")
		}
		body := string(raw)
		if !strings.Contains(body, `id="emimap-toggle"`) || !strings.Contains(body, `role="switch"`) ||
			!strings.Contains(body, `aria-checked="true"`) || !strings.Contains(body, ">"+label+"<") {
			t.Errorf("%s missing localized first paint or switch", locale)
		}
		for _, name := range []string{"emimap-link.css", "emimap-link.js"} {
			version := staticAssetVersions[name]
			if len(version) != 16 || !strings.Contains(body, "/static/"+name+"?v="+version) {
				t.Errorf("missing versioned asset %s", name)
			}
		}
	}
	h := NewHandler(nil, nil, nil, nil, &config.Config{})
	res := httptest.NewRecorder()
	h.Dashboard(res, httptest.NewRequest("GET", "/", nil))
	if res.Code != 200 || strings.Contains(res.Body.String(), "emimap-toggle") {
		t.Fatal("switch outside desktop")
	}
	res = httptest.NewRecorder()
	h.DesktopEMIMAP(res, httptest.NewRequest("GET", linkUI, nil))
	if res.Code != 404 {
		t.Fatal("link preference outside desktop")
	}
}

func TestDesktopEMIMAPBrowser(t *testing.T) {
	if os.Getenv("ORBITRUN_EMIMAP_BROWSER") != "1" {
		t.Skip("set ORBITRUN_EMIMAP_BROWSER=1 for local Chromium acceptance")
	}
	d := launchEMIMAPDesktop(t, privateEMIMAPRoot(t), true)
	endpoint, _ := url.Parse(d.base)
	var session string
	for _, cookie := range d.session.Jar.Cookies(endpoint) {
		if cookie.Name == sessionCookieName {
			session = cookie.Value
		}
	}
	if session == "" {
		t.Fatal("missing desktop session")
	}
	script, err := filepath.Abs("../../tests/browser/emimap-link.spec.cjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "node", script)
	cmd.Env = append(os.Environ(), "ORBITRUN_TEST_URL="+d.base)
	meta, _ := json.Marshal(map[string]string{"name": sessionCookieName, "value": session})
	cmd.Stdin = bytes.NewReader(meta)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser acceptance failed: %v, %s", err, output)
	}
	d.key(t, false)
}
