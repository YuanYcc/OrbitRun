package web

import (
	"strings"
	"testing"
)

// The Alibaba and MiniMax regions are user-controlled (env or dashboard). The
// places that interpolate them into HTML must escape them.
func TestAppJS_AlibabaRegionIsEscaped(t *testing.T) {
	appJS := readStaticAppJS(t)

	// security.test.js renders the provider sections with actual attribute and
	// text payloads. These assertions cover the separate account editor.
	if !strings.Contains(appJS, "${isDeleted ? 'Deleted' : escapeHTML(regionLabel) + ' - ' + (account.hasCookies ? 'Cookies configured' : 'No cookies set')}") {
		t.Error("the Alibaba account list must escape regionLabel")
	}

	if !strings.Contains(appJS, "${isDeleted ? 'Deleted' : regionLabel + ' - ' + (account.hasKey ? 'Key configured' : 'No key set')}") {
		t.Error("the MiniMax region label render should be left unchanged")
	}
}
