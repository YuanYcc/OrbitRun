// SPDX-License-Identifier: AGPL-3.0-only
package crossreview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFreshLinuxReviewFixtureCannotOpenFilesOrNetwork(t *testing.T) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("OS confinement fixture supports linux amd64/arm64")
	}
	cc, e := exec.LookPath("cc")
	if e != nil {
		t.Skip("local C compiler unavailable")
	}
	d := t.TempDir()
	exe := filepath.Join(d, "local-review-fixture")
	ccp := exec.Command(cc, "-O2", "-Wall", "-Werror", "testdata/packet-review-linux.c", "-o", exe)
	if o, e := ccp.CombinedOutput(); e != nil {
		t.Fatal(e, string(o))
	}
	if e = os.WriteFile(filepath.Join(d, "do-not-read.txt"), []byte("not-for-reviewers"), 0600); e != nil {
		t.Fatal(e)
	}
	s, h, c, p, _ := testSetup(t, 1, r1, r2)
	h.actual = func(req Request) error {
		b, e := json.Marshal(req)
		if e != nil {
			return e
		}
		cmd := exec.Command(exe)
		cmd.Dir = d
		cmd.Env = []string{"LC_ALL=C"}
		cmd.Stdin = bytes.NewReader(b)
		out, e := cmd.Output()
		if e != nil {
			return e
		}
		if !strings.Contains(string(out), "file-write=denied; network=denied") {
			return ErrEvidence
		}
		return nil
	}
	for _, who := range []Target{r1, r2} {
		c, e = s.Confirm(context.Background(), grant(c, who), p)
		if e != nil {
			t.Fatal(e)
		}
	}
	if c.Summary().State != Ready || h.calls != 2 {
		t.Fatal(c, h.calls)
	}
	if _, e = os.Stat(filepath.Join(d, "do-not-write.txt")); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("unexpected write", e)
	}
	t.Log("two separate offline reviewer processes: packet via stdin only; kernel denied open/read canary, create/write and socket. Two approved synthetic receipts. No live provider.")
}
