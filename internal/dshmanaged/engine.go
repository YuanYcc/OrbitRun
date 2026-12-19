// SPDX-License-Identifier: AGPL-3.0-only
package dshmanaged

import (
	"bytes"
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var simpleVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func triple(v string) ([3]int, bool) {
	var t [3]int
	m := simpleVersion.FindStringSubmatch(v)
	if len(m) != 4 {
		return t, false
	}
	for i := range t {
		t[i], _ = strconv.Atoi(m[i+1])
	}
	return t, true
}
func satisfies(v, r string) bool {
	a, ok := triple(v)
	if !ok || r == "" || len(r) > 120 {
		return false
	}
	hit := false
	for _, term := range strings.Split(r, "||") {
		term = strings.TrimSpace(term)
		op := ""
		for _, o := range []string{">=", "^"} {
			if strings.HasPrefix(term, o) {
				op = o
				term = term[len(o):]
				break
			}
		}
		b, ok := triple(term)
		if !ok {
			return false
		}
		cmp := 0
		for i := range a {
			if a[i] < b[i] {
				cmp = -1
				break
			}
			if a[i] > b[i] {
				cmp = 1
				break
			}
		}
		if op == "" && cmp == 0 || op == ">=" && cmp >= 0 || op == "^" && cmp >= 0 && a[0] == b[0] && (b[0] != 0 || a[1] == b[1] && (b[1] != 0 || a[2] == b[2])) {
			hit = true
		}
	}
	return hit
}

type versionOutput struct{ bytes.Buffer }

func (w *versionOutput) Write(b []byte) (int, error) {
	n := len(b)
	space := 96 - w.Len()
	if space > 0 {
		if len(b) > space {
			b = b[:space]
		}
		w.Buffer.Write(b)
	}
	return n, nil
}
func nodeSupports(r Runtime, dir string, env []string) bool {
	// Only on confirmed Connect. Query the verified Node binary, never dsh or
	// a shim, and don't read DSH stdout (its Web entry can contain a login token).
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Node, "--version")
	cmd.Env = env
	cmd.Dir = dir
	quietProbe(cmd)
	out := &versionOutput{}
	cmd.Stdout = out
	if cmd.Run() != nil {
		return false
	}
	return satisfies(strings.TrimPrefix(strings.TrimSpace(out.String()), "v"), r.Engine)
}
