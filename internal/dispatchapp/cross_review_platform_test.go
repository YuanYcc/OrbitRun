// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"github.com/onllm-dev/onwatch/v2/internal/crossreview"
	"testing"
)

type markerHost struct{ crossreview.Host }

func TestUnsupportedReviewHostsCannotDispatch(t *testing.T) {
	h := &markerHost{}
	for _, os := range []string{"windows", "darwin", "unknown"} {
		if supportedReviewHost(os, h) != nil {
			t.Fatal(os)
		}
	}
	if supportedReviewHost("linux", h) != h {
		t.Fatal("accepted Linux registration was dropped")
	}
}
