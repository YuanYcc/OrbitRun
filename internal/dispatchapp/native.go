// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"bytes"
	"context"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Captures one child's stdout only, with a hard memory limit; never logs model
// text, prompts, stderr, ambient environment or command contents.
type bounded struct {
	buf      bytes.Buffer
	overflow bool
}

func (w *bounded) Write(p []byte) (int, error) {
	if len(p) > 4<<20-w.buf.Len() {
		w.overflow = true
		return 0, dispatchadapter.ErrEvidence
	}
	return w.buf.Write(p)
}
func runNative(parent context.Context, p dispatchadapter.Plan, environment []string) (dispatchadapter.Receipt, string, error) {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	v := p.Invocation()
	cmd := exec.CommandContext(ctx, v.Program, v.Args...)
	cmd.Dir = v.Dir
	cmd.Env = append([]string{}, environment...)
	cmd.Stdin = strings.NewReader(v.Stdin)
	cmd.WaitDelay = time.Second
	cmd.Stderr = io.Discard
	var stdout bounded
	cmd.Stdout = &stdout
	err := cmd.Run()
	var exit *exec.ExitError
	if ctx.Err() != nil || stdout.overflow || cmd.ProcessState == nil || (err != nil && !errors.As(err, &exit)) {
		return dispatchadapter.Receipt{}, "", dispatchadapter.ErrEvidence
	}
	var start string
	receipt, err := p.Watch(dispatchadapter.Observation{RunID: p.RunID(), Exited: true, ExitCode: cmd.ProcessState.ExitCode(), Stdout: bytes.NewReader(stdout.buf.Bytes())}, func(r dispatchadapter.Receipt) {
		if r.NativeSessionObserved && start == "" {
			start = r.EvidenceID
		}
	})
	return receipt, start, err
}
