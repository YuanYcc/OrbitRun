// SPDX-License-Identifier: AGPL-3.0-only

package update

import "testing"

func TestOrbitRunReleaseSource(t *testing.T) {
	u := NewUpdater("1.0.0", nil)
	for _, tc := range []struct{ name, got, want string }{
		{"latest API", u.apiURL, "https://api.github.com/repos/mianbaodami-codeee/OrbitRun/releases/latest"},
		{"release list", u.listURL, "https://api.github.com/repos/mianbaodami-codeee/OrbitRun/releases"},
		{"web fallback", u.redirectURL, "https://github.com/mianbaodami-codeee/OrbitRun/releases/latest"},
		{"binary asset", u.binaryDownloadURL("1.0.1"), "https://github.com/mianbaodami-codeee/OrbitRun/releases/download/v1.0.1/" + binaryAssetName()},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}
