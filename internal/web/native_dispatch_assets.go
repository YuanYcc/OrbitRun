// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"crypto/sha256"
	"fmt"
)

var dispatchAssets = func() map[string]string {
	out := map[string]string{}
	for _, name := range []string{"native-dispatch.css", "native-dispatch.js", "native-dispatch-queue.js", "cross-review.js", "cross-review-manual.js", "personal-ai.css", "personal-ai.js"} {
		b, e := staticFS.ReadFile("static/" + name)
		if e != nil {
			panic(e)
		}
		out[name] = fmt.Sprintf("%x", sha256.Sum256(b))[:16]
	}
	return out
}()

func dispatchVersion(name string) string {
	v, ok := dispatchAssets[name]
	if !ok {
		panic("unknown native dispatch asset")
	}
	return v
}
