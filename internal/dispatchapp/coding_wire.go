// SPDX-License-Identifier: AGPL-3.0-only
package dispatchapp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	a "github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
)

var errCodingScopeDrift = errors.New("native_coding_route_or_scope_changed")

func codingDrift(m string) bool {
	return m == "model/rerouted" || m == "account/updated" || m == "thread/settings/updated"
}

const maxCodingFrame = 512 << 10

type codingFrame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Params json.RawMessage `json:"params"`
	Error  json.RawMessage `json:"error"`
}
type codingWire struct {
	cmd      *exec.Cmd
	in       io.WriteCloser
	out      io.ReadCloser
	lines    chan []byte
	done     chan struct{}
	seq      int
	stageDir string
	early    json.RawMessage
}

func nativeID(s string) bool { return idPattern.MatchString(s) && s != "null" && s != "unknown" }

// A child exit or kill is never provider stop evidence. Stdin/pipe closure bounds local
// cleanup, not a provider turn, sandbox descendant tree or external billing.
// LocalExitCode is wait(2) on THIS app-server peer, not a remote turn result.
// Close stdio first; reserve forced kill for bounded cleanup of an unresponsive peer.
func (x *codingWire) close() (code *int, how string) {
	defer os.RemoveAll(x.stageDir)
	close(x.done)
	_ = x.in.Close()
	_ = x.out.Close()
	waited := make(chan struct{})
	go func() { _ = x.cmd.Wait(); close(waited) }()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-waited:
		how = "wait-after-stdio-close"
	case <-timer.C:
		how = "wait-after-stdio-close"
		if e := x.cmd.Process.Kill(); e == nil {
			how = "forced-local-kill"
		}
		// An OS may not reap even a killed process immediately. Never invent an
		// exit or block the caller indefinitely; the Wait goroutine owns reaping.
		reap := time.NewTimer(750 * time.Millisecond)
		defer reap.Stop()
		select {
		case <-waited:
		case <-reap.C:
			return nil, how + "-exit-unconfirmed"
		}
	}
	if x.cmd.ProcessState != nil && x.cmd.ProcessState.ExitCode() >= 0 {
		n := x.cmd.ProcessState.ExitCode()
		return &n, how
	}
	return nil, how + "-no-numeric-exit"
}
func openCoding(ctx context.Context, h CodexCodingHost, p Profile, sc CodingScope, readOnly bool, identity string) (*codingWire, error) {
	proof, e := checkCoding(ctx, h, sc, readOnly, identity)
	if e != nil {
		return nil, e
	}
	cmd, e := h.CodingCommand(ctx, sc)
	if e != nil || cmd == nil {
		return nil, ErrCodingLocked
	}
	base := strings.ToLower(filepath.Base(cmd.Path))
	if runtime.GOOS != "linux" || (base != "codex" && base != "codex.exe") || cmd.Path != p.Binding.Executable || cmd.Path != filepath.Clean(cmd.Path) || !filepath.IsAbs(cmd.Path) || !filepath.IsAbs(cmd.Dir) || filepath.Clean(cmd.Dir) != cmd.Dir || cmd.Dir == sc.Directory || !slices.Equal(cmd.Args, []string{cmd.Path, "app-server", "--listen", "stdio://"}) || cmd.Env == nil || cmd.Stdin != nil || cmd.Stdout != nil || cmd.Stderr != nil || len(cmd.ExtraFiles) != 0 {
		return nil, ErrCodingLocked
	}
	if rel, e := filepath.Rel(sc.Directory, cmd.Path); e == nil && filepath.IsLocal(rel) {
		return nil, ErrCodingLocked
	}
	if rel, e := filepath.Rel(sc.Directory, cmd.Dir); e == nil && filepath.IsLocal(rel) {
		return nil, ErrCodingLocked
	}
	for _, path := range []string{cmd.Path, cmd.Dir} {
		canonical, e := filepath.EvalSymlinks(path)
		if e != nil || canonical != path {
			return nil, ErrCodingLocked
		}
	}
	// The trusted host supplies a sealed account/run profile. Never inherit the shell
	// environment (especially API keys, proxies, inherited handles or arbitrary plugins).
	allow := map[string]bool{"HOME": true, "USERPROFILE": true, "CODEX_HOME": true, "PATH": true, "TMP": true, "TEMP": true, "TMPDIR": true, "SYSTEMROOT": true, "LANG": true, "LC_ALL": true}
	seen := map[string]bool{}
	for _, v := range cmd.Env {
		k, s, ok := strings.Cut(v, "=")
		if !ok || s == "" || !allow[k] || seen[k] || strings.ContainsAny(s, "\x00\r\n") {
			return nil, ErrCodingLocked
		}
		seen[k] = true
	}
	if !seen["HOME"] || !seen["CODEX_HOME"] || !seen["PATH"] {
		return nil, ErrCodingLocked
	}
	// Verify one open descriptor and execute exactly that staged image, not a reopened
	// candidate path. Sidecar-dependent or unverifiable installations stay unavailable.
	src, e := os.Open(cmd.Path)
	if e != nil {
		return nil, ErrCodingLocked
	}
	defer src.Close()
	// Official standalone Linux executable only: a pinned shell/npm wrapper can
	// change interpreters or invoke another binary outside the hash boundary.
	var magic [4]byte
	if _, e = io.ReadFull(src, magic[:]); e != nil || magic != [4]byte{0x7f, 'E', 'L', 'F'} {
		return nil, ErrCodingLocked
	}
	if _, e = src.Seek(0, 0); e != nil {
		return nil, ErrCodingLocked
	}
	st, e := src.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 512<<20 {
		return nil, ErrCodingLocked
	}
	dir, e := os.MkdirTemp("", "orbitrun-codex-image-")
	if e != nil {
		return nil, ErrCodingLocked
	}
	owned := false
	defer func() {
		if !owned {
			_ = os.RemoveAll(dir)
		}
	}()
	dst := filepath.Join(dir, "codex")
	f, e := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0500)
	if e != nil {
		return nil, ErrCodingLocked
	}
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(src, (512<<20)+1))
	ce := f.Close()
	if e != nil || ce != nil || n != st.Size() || hex.EncodeToString(hash.Sum(nil)) != proof.ExecutableSHA256 || ctx.Err() != nil {
		return nil, ErrCodingLocked
	}
	cmd.Path = dst
	cmd.Args[0] = dst
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 500 * time.Millisecond
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, ErrCodingLocked
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		_ = in.Close()
		return nil, ErrCodingLocked
	}
	if e = cmd.Start(); e != nil {
		_ = in.Close()
		_ = out.Close()
		return nil, ErrCodingLocked
	}
	owned = true
	x := &codingWire{stageDir: dir, cmd: cmd, in: in, out: out, lines: make(chan []byte, 1), done: make(chan struct{})}
	go func() {
		defer close(x.lines)
		rd := bufio.NewScanner(io.LimitReader(out, 16<<20))
		rd.Buffer(make([]byte, 4096), maxCodingFrame)
		for n := 0; n < 16384 && rd.Scan(); n++ {
			b := bytes.Clone(rd.Bytes())
			if !a.UnambiguousObject(b, maxCodingFrame) {
				return
			}
			select {
			case x.lines <- b:
			case <-x.done:
				return
			}
		}
	}()
	handshake, end := context.WithTimeout(ctx, 4*time.Second)
	defer end()
	if _, e = x.call(handshake, "initialize", map[string]any{"clientInfo": map[string]string{"name": "orbitrun", "version": "1.4.2"}, "capabilities": map[string]bool{"experimentalApi": false}}); e == nil {
		e = x.send(handshake, map[string]any{"method": "initialized"})
	}
	if e != nil {
		x.close()
		return nil, dispatchflow.ErrUncertain
	}
	return x, nil
}
func (x *codingWire) send(ctx context.Context, v any) error {
	b, e := json.Marshal(v)
	if e != nil || len(b) > maxCodingFrame || ctx.Err() != nil {
		return dispatchflow.ErrUncertain
	}
	ch := make(chan error, 1)
	go func() { _, e := x.in.Write(append(b, '\n')); ch <- e }()
	select {
	case e := <-ch:
		if e == nil {
			return nil
		}
	case <-ctx.Done():
	}
	return dispatchflow.ErrUncertain
}
func (x *codingWire) request(ctx context.Context, method string, params any) (int, error) {
	x.seq++
	return x.seq, x.send(ctx, map[string]any{"id": x.seq, "method": method, "params": params})
}
func (x *codingWire) next(ctx context.Context) (v codingFrame, e error) {
	select {
	case b, ok := <-x.lines:
		if ok && json.Unmarshal(b, &v) == nil && !(v.Method != "" && len(v.ID) != 0) {
			return v, nil
		}
	case <-ctx.Done():
	}
	return codingFrame{}, dispatchflow.ErrUncertain
}
func (x *codingWire) call(ctx context.Context, m string, p any) (json.RawMessage, error) {
	id, e := x.request(ctx, m, p)
	if e != nil {
		return nil, e
	}
	for {
		f, e := x.next(ctx)
		if e != nil {
			return nil, e
		}
		if len(f.ID) != 0 {
			if string(f.ID) != strconv.Itoa(id) || len(f.Error) != 0 || len(f.Result) == 0 || f.Result[0] != '{' {
				return nil, dispatchflow.ErrUncertain
			}
			return f.Result, nil
		}
		if f.Method == "" {
			return nil, dispatchflow.ErrUncertain
		}
		if codingDrift(f.Method) {
			return nil, errCodingScopeDrift
		}
		if f.Method == "turn/completed" {
			if m != "turn/start" || x.early != nil {
				return nil, dispatchflow.ErrUncertain
			}
			x.early = f.Params
		}
	}
}

type codingSandbox struct {
	Type    string   `json:"type"`
	Network *bool    `json:"networkAccess"`
	Tmp     *bool    `json:"excludeSlashTmp"`
	EnvTmp  *bool    `json:"excludeTmpdirEnvVar"`
	Roots   []string `json:"writableRoots"`
}

func (a codingSandbox) limited(dir string) bool {
	if a.Type != "workspaceWrite" || a.Network == nil || *a.Network || a.Tmp == nil || !*a.Tmp || a.EnvTmp == nil || !*a.EnvTmp {
		return false
	}
	return len(a.Roots) == 0 || len(a.Roots) == 1 && a.Roots[0] == dir
}

type codingItem struct {
	Type, ClientID, ID string
	Content            []struct{ Type, Text string }
}
type codingTurn struct {
	ID, Status string
	Items      []codingItem
	Error      json.RawMessage
}
type codingThread struct {
	ID, SessionID, Cwd, Model, ModelProvider, ReasoningEffort string
	Ephemeral                                                 *bool
	Turns                                                     []codingTurn
}

func (t codingThread) target(sc CodingScope) bool {
	return nativeID(t.ID) && nativeID(t.SessionID) && t.Cwd == sc.Directory && t.ModelProvider == "openai" && t.Ephemeral != nil && !*t.Ephemeral
}
func terminalStatus(s string) bool { return s == "completed" || s == "interrupted" || s == "failed" }
func fitsTerminal(t codingTurn) bool {
	return terminalStatus(t.Status) && nativeID(t.ID) && (t.Status == "failed" || len(t.Error) == 0 || string(t.Error) == "null")
}
func (s *Service) runNewCoding(action, life context.Context, h CodexCodingHost, p Profile, sc CodingScope, message, prompt, identity string) error {
	if action.Err() != nil || !p.QueueWorktree.BoundTo(sc.Directory) || s.queue.CheckCommittedRun(action, sc.Task, sc.Run, p.QueueWorktree, sc.Directory) != nil {
		return dispatchflow.ErrUncertain
	}
	wire, e := openCoding(life, h, p, sc, false, identity)
	if e != nil {
		return e
	}
	defer func() {
		code, how := wire.close()
		save, end := context.WithTimeout(context.Background(), time.Second)
		defer end()
		// Do not overwrite this with the exit of a subsequent thread/read process.
		_, _ = s.db.ExecContext(save, "UPDATE dispatch_coding_v1 SET local_exit_code=?,local_wait=? WHERE task=? AND run=? AND scope=? AND local_wait=''", code, how, sc.Task, sc.Run, sc.Digest())
	}()
	if e = s.codingStage(action, sc, "reserved", "thread-requested", "", ""); e != nil {
		return e
	}
	config := map[string]any{"model_reasoning_effort": sc.Effort, "sandbox_workspace_write": map[string]any{"exclude_slash_tmp": true, "exclude_tmpdir_env_var": true, "network_access": false, "writable_roots": []string{}}}
	b, e := wire.call(action, "thread/start", map[string]any{"model": sc.Choice.Model, "modelProvider": "openai", "cwd": sc.Directory, "sandbox": "workspace-write", "approvalPolicy": "never", "ephemeral": false, "config": config})
	if e != nil {
		return e
	}
	var th struct {
		Thread                                                     codingThread
		Model, ModelProvider, Cwd, ReasoningEffort, ApprovalPolicy string
		Sandbox                                                    codingSandbox
		InstructionSources                                         []json.RawMessage
	}
	if json.Unmarshal(b, &th) != nil || !th.Thread.target(sc) || th.Thread.Model != "" && th.Thread.Model != sc.Choice.Model || th.Thread.ReasoningEffort != "" && th.Thread.ReasoningEffort != sc.Effort || th.Thread.Turns == nil || len(th.Thread.Turns) != 0 || th.Model != sc.Choice.Model || th.ModelProvider != "openai" || th.Cwd != sc.Directory || th.ReasoningEffort != sc.Effort || th.ApprovalPolicy != "never" || !th.Sandbox.limited(sc.Directory) || len(th.InstructionSources) != 0 {
		return dispatchflow.ErrUncertain
	}
	thread := th.Thread.ID
	rr0, e := s.db.ExecContext(action, "UPDATE dispatch_coding_v1 SET stage='thread-known',thread=?,session=?,observed_ms=? WHERE task=? AND run=? AND scope=? AND stage='thread-requested'", thread, th.Thread.SessionID, time.Now().UnixMilli(), sc.Task, sc.Run, sc.Digest())
	if e != nil {
		return e
	}
	n0, e := rr0.RowsAffected()
	if e != nil || n0 != 1 {
		return dispatchflow.ErrUncertain
	}
	if _, e = checkCoding(action, h, sc, false, identity); e != nil {
		return e
	}
	if !p.QueueWorktree.BoundTo(sc.Directory) || s.queue.CheckCommittedRun(action, sc.Task, sc.Run, p.QueueWorktree, sc.Directory) != nil {
		return dispatchflow.ErrUncertain
	}
	// LAST no-spend point. Persist BEFORE transmitting the very first prompt bytes.
	rr, e := s.db.ExecContext(action, `UPDATE dispatch_coding_v1 SET stage='turn-requested',fenced_ms=? WHERE task=? AND run=? AND scope=? AND thread=? AND stage='thread-known' AND stop=0`, time.Now().UnixMilli(), sc.Task, sc.Run, sc.Digest(), thread)
	if e != nil {
		return e
	}
	n, e := rr.RowsAffected()
	if e != nil || n != 1 {
		return dispatchflow.ErrUncertain
	}
	b, e = wire.call(action, "turn/start", map[string]any{"threadId": thread, "clientUserMessageId": message, "cwd": sc.Directory, "model": sc.Choice.Model, "effort": sc.Effort, "approvalPolicy": "never", "sandboxPolicy": map[string]any{"type": "workspaceWrite", "writableRoots": []string{}, "networkAccess": false, "excludeSlashTmp": true, "excludeTmpdirEnvVar": true}, "input": []any{map[string]string{"type": "text", "text": prompt}}})
	if e != nil {
		return e
	}
	var ack struct{ Turn codingTurn }
	if json.Unmarshal(b, &ack) != nil || !nativeID(ack.Turn.ID) || ack.Turn.Status != "inProgress" {
		return dispatchflow.ErrUncertain
	}
	turn := ack.Turn.ID
	if e = s.bindObservedCodingTurn(life, sc, th.Thread.SessionID, thread, turn, message); e != nil {
		return e
	}
	st, e := s.states.Read(life, sc.Task)
	if e != nil {
		return e
	}
	if st.Phase == dispatchstate.Starting {
		_, e = s.states.Apply(life, sc.Task, st.Revision, dispatchstate.ConfirmStarted, dispatchstate.Evidence{RunID: sc.Run, Receipt: codingTurnAckReceipt(sc.Digest(), thread, turn)})
		if e != nil {
			return e
		}
	}
	return s.trackCoding(action, life, wire, sc, p.QueueWorktree, thread, turn)
}
func (s *Service) acceptCodingTerminal(ctx context.Context, sc CodingScope, physical dispatchqueue.Worktree, thread, turn string, b json.RawMessage) error {
	var n struct {
		ThreadID string
		Turn     codingTurn
	}
	if json.Unmarshal(b, &n) != nil || n.ThreadID != thread || n.Turn.ID != turn || !fitsTerminal(n.Turn) {
		return dispatchflow.ErrUncertain
	}
	return s.codingTerminal(ctx, sc, physical, thread, turn, n.Turn.Status, "turn/completed")
}
func (s *Service) trackCoding(action, life context.Context, w *codingWire, sc CodingScope, physical dispatchqueue.Worktree, thread, turn string) error {
	if w.early != nil {
		return s.acceptCodingTerminal(life, sc, physical, thread, turn, w.early)
	}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var interrupt int
	var grace <-chan time.Time
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	cancelC := action.Done()
	requestStop := func() error {
		if interrupt != 0 {
			return nil
		}
		timer = time.NewTimer(3 * time.Second)
		grace = timer.C
		var e error
		c, end := context.WithTimeout(life, 1500*time.Millisecond)
		defer end()
		interrupt, e = w.request(c, "turn/interrupt", map[string]string{"threadId": thread, "turnId": turn})
		return e
	}
	for {
		select {
		case <-life.Done():
			return dispatchflow.ErrUncertain
		case <-grace:
			return dispatchflow.ErrUncertain
		case <-cancelC:
			cancelC = nil
			if e := requestStop(); e != nil {
				return e
			}
		case <-tick.C:
			row, e := s.codingRow(life, sc.Task, sc.Run)
			if e != nil {
				return e
			}
			if row.StopRequested {
				if e = requestStop(); e != nil {
					return e
				}
			}
		case b, ok := <-w.lines:
			var f codingFrame
			if !ok || json.Unmarshal(b, &f) != nil || len(f.Error) > 0 {
				return dispatchflow.ErrUncertain
			}
			if len(f.ID) > 0 {
				if f.Method != "" || interrupt == 0 || string(f.ID) != strconv.Itoa(interrupt) || !bytes.Equal(bytes.TrimSpace(f.Result), []byte("{}")) {
					return dispatchflow.ErrUncertain
				}
				continue
			} // ACK is NOT a terminal.
			if f.Method == "" {
				return dispatchflow.ErrUncertain
			}
			if codingDrift(f.Method) {
				_ = requestStop()
				return errCodingScopeDrift
			}
			if f.Method == "turn/completed" {
				return s.acceptCodingTerminal(life, sc, physical, thread, turn, f.Params)
			}
			if f.Method == "item/completed" {
				var q struct{ ThreadID, TurnID string }
				if json.Unmarshal(f.Params, &q) != nil || q.ThreadID != thread || q.TurnID != turn {
					return dispatchflow.ErrUncertain
				}
				if _, e := s.db.ExecContext(life, `UPDATE dispatch_coding_v1 SET items=items+1 WHERE task=? AND run=? AND stage='tracking' AND items<16384`, sc.Task, sc.Run); e != nil {
					return e
				}
			}
		}
	}
}

// ReconcileCodexCoding never uses thread/resume, turn/start, an unbound list or "last".
// Read-only matching uses the same exact fresh thread; if the turn ACK was lost, accept
// only a single persisted userMessage carrying BOTH our client ID and exact input digest.
func (s *Service) ReconcileCodexCoding(ctx context.Context, id string) (Task, error) {
	t, e := s.Read(ctx, id)
	if e != nil {
		return t, e
	}
	return s.reconcileLoadedCodexCoding(ctx, t)
}

// reconcileLoadedCodexCoding uses only the snapshot that the entry point read
// and (for an external caller) matched to the original run. Do not reselect
// the run by task ID before opening the peer.
func (s *Service) reconcileLoadedCodexCoding(ctx context.Context, t Task) (Task, error) {
	id := t.ID
	if t.Coding == nil {
		return t, ErrInput
	}
	if t.Coding.Terminal != "" || t.Coding.Stage == "no-turn-submitted" {
		return t, nil
	}
	row, e := s.codingRow(ctx, id, t.RunID)
	if e != nil {
		return t, e
	}
	if !nativeID(row.Thread) || (row.Stage != "turn-requested" && row.Stage != "tracking") {
		return t, dispatchflow.ErrUncertain
	}
	h, p, e := s.codingTarget(ctx, t, row.Effort, true)
	if e != nil {
		return t, e
	}
	sc := CodingScope{id, t.RunID, t.Choice, p.Binding.Workspace, row.Effort, t.Digest}
	if sc.Digest() != row.scope {
		return t, ErrCodingLocked
	}
	// Do not reconnect if this specific account, dedicated home, scope and budget policy
	// cannot be re-attested. No account rotation/fresh process-as-proof. Read never sends a turn.
	if s.queue.CheckHeldCodingRun(ctx, sc.Task, sc.Run, p.QueueWorktree, sc.Directory) != nil {
		return t, ErrCodingLocked
	}
	if _, e = checkCoding(ctx, h, sc, true, row.binding); e != nil {
		return t, e
	}
	bounded, end := context.WithTimeout(ctx, 5*time.Second)
	defer end()
	wire, e := openCoding(bounded, h, p, sc, true, row.binding)
	if e != nil {
		return t, e
	}
	defer wire.close()
	b, e := wire.call(bounded, "thread/read", map[string]any{"threadId": row.Thread, "includeTurns": true})
	if e != nil {
		return t, e
	}
	var got struct{ Thread codingThread }
	if json.Unmarshal(b, &got) != nil || !got.Thread.target(sc) || got.Thread.ID != row.Thread || got.Thread.SessionID != row.Session || got.Thread.Model != sc.Choice.Model || got.Thread.ReasoningEffort != sc.Effort || len(got.Thread.Turns) != 1 {
		return t, dispatchflow.ErrUncertain
	}
	turn := got.Thread.Turns[0]
	ongoing := turn.Status == "inProgress" && (len(turn.Error) == 0 || string(turn.Error) == "null")
	if !nativeID(turn.ID) || (row.Turn != "" && row.Turn != turn.ID) || (!ongoing && !fitsTerminal(turn)) {
		return t, dispatchflow.ErrUncertain
	}
	matched := 0
	for _, j := range turn.Items {
		if j.Type == "userMessage" {
			if j.ClientID != row.message || len(j.Content) != 1 || j.Content[0].Type != "text" || a.TextDigest(j.Content[0].Text) != sc.InputDigest {
				return t, dispatchflow.ErrUncertain
			}
			matched++
		}
	}
	if matched != 1 {
		return t, dispatchflow.ErrUncertain
	}
	if ongoing {
		// A single native thread/read confirmed the identity, not success, a stop,
		// fresh task execution, or continuing authority to spend. Do not apply a
		// synthetic launch/terminal receipt or release either reservation.
		if s.queue.CheckHeldCodingRun(bounded, sc.Task, sc.Run, p.QueueWorktree, sc.Directory) != nil {
			return t, ErrCodingLocked
		}
		if _, e = checkCoding(bounded, h, sc, true, row.binding); e != nil {
			return t, e
		}
		if e = s.bindObservedCodingTurn(bounded, sc, row.Session, row.Thread, turn.ID, row.message); e != nil {
			return t, e
		}
		return s.Read(ctx, id)
	}
	if e = s.codingTerminal(bounded, sc, p.QueueWorktree, row.Thread, turn.ID, turn.Status, "thread/read"); e != nil {
		return t, e
	}
	return s.Read(ctx, id)
}
