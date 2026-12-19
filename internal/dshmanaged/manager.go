// SPDX-License-Identifier: AGPL-3.0-only
// Package dshmanaged owns one explicitly requested, read-only DSH wallet connection
// per authenticated desktop process. It never accepts an executable, path, URL,
// credential, environment, profile name, or CLI argument from the HTTP request.
package dshmanaged

import (
	"encoding/json"
	"errors"
	bridge "github.com/onllm-dev/onwatch/v2/docs/integrations/deepseek-harness"
	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Runtime struct{ Node, Entry, Version, Home, Engine string }
type View struct {
	State  string `json:"state"`
	Active bool   `json:"active"`
}
type child interface {
	Stop()
	Done() <-chan struct{}
}
type launch func(Runtime, string, []string, []string) (child, error)
type Manager struct {
	mu            sync.Mutex
	resolve       func() (Runtime, string)
	start         launch
	proc          child
	dir, terminal string
	used, closed  bool
}

const id = "deepseek-harness-account"

var version = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9a-zA-Z.+-]{1,40})?$`)

func New() *Manager { return NewWithDetector(discover) }

// NewWithDetector installs a process-local metadata detector; this is not an HTTP or configuration hook.
func NewWithDetector(f func() (Runtime, string)) *Manager {
	return &Manager{resolve: f, start: startChild}
}
func (m *Manager) View() (View, string, bool) { m.mu.Lock(); defer m.mu.Unlock(); return m.view() }
func (m *Manager) view() (View, string, bool) {
	if m.proc != nil {
		select {
		case <-m.proc.Done():
			m.clean("exited")
		default:
		}
	}
	if m.proc != nil {
		state := "waiting"
		p := filepath.Join(m.dir, "bridge.state")
		if b, e := smallFile(p, 64); e == nil {
			switch string(b) {
			case "signed_out", "available", "unavailable":
				state = string(b)
			}
		}
		return View{state, true}, filepath.Join(m.dir, "wallet.json"), true
	}
	if m.terminal != "" {
		return View{m.terminal, false}, "", m.used
	}
	_, state := m.resolve()
	return View{state, false}, "", m.used
}

// Installed checks only local package metadata. It neither starts the DSH
// workspace nor reads its account, wallet, credentials, or sessions.
func (m *Manager) Installed() (state, packageVersion string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "unavailable", ""
	}
	r, state := m.resolve()
	switch state {
	case "detected":
		if version.MatchString(r.Version) {
			return state, r.Version
		}
		return "unverified", ""
	case "absent", "unverified":
		return state, ""
	default:
		return "unavailable", ""
	}
}

// Detect forgets only a previous connection error. It never starts a process,
// reads an account, or re-enables a previously disconnected manual snapshot.
func (m *Manager) Detect() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == nil && !m.closed {
		m.terminal = ""
	}
	v, _, _ := m.view()
	return v
}
func (m *Manager) Connect() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return View{"closed", false}
	}
	if m.proc != nil {
		v, _, _ := m.view()
		return v
	}
	m.used = true
	m.terminal = ""
	r, state := m.resolve()
	if state != "detected" {
		return View{state, false}
	}
	dir, e := os.MkdirTemp(tempBase(), "OrbitRun-DSH-wallet-")
	if e != nil {
		m.terminal = "private_dir"
		return View{m.terminal, false}
	}
	m.dir = dir
	fail := func(state string) View { m.clean(state); return View{m.terminal, false} }
	root, _, e := localstore.OpenDir(dir)
	if e != nil {
		return fail("private_dir")
	}
	defer root.Close()
	mod, e := bridge.Files.ReadFile("wallet.mjs")
	if e != nil {
		return fail("start_failed")
	}
	if e = root.WriteFile("wallet.mjs", mod, 0600); e != nil {
		return fail("private_dir")
	}
	// DSH supports absolute file URLs in insert rules. Pin this run's module rather than depending on any working-directory lookup.
	mp := filepath.ToSlash(filepath.Join(dir, "wallet.mjs"))
	if runtime.GOOS == "windows" {
		mp = "/" + mp
	}
	u := url.URL{Scheme: "file", Path: mp}
	overlay, _ := json.Marshal([]any{map[string]any{"insert": []any{map[string]string{"id": "orbitrun-wallet", "name": u.String()}}}})
	if e = root.WriteFile("wallet-overlay.yml", overlay, 0600); e != nil {
		return fail("private_dir")
	}
	// Pass a one-run overlay, never install it into a DSH or npm profile.
	args := []string{r.Entry, "web", "--patch", filepath.Join(dir, "wallet-overlay.yml"), "--host", "127.0.0.1", "--port", "0", "--no-open"}
	env := cleanEnv(r, dir)
	if !nodeSupports(r, dir, env) {
		return fail("unsupported")
	}
	ch, e := m.start(r, dir, args, env)
	if e != nil {
		return fail("start_failed")
	}
	m.proc = ch
	// No infinite "connecting" if the runtime cannot load the account provider.
	// Never reuse this connection or any balance from it after a timeout.
	time.AfterFunc(90*time.Second, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.proc != ch {
			return
		}
		state, _, _ := m.view()
		if state.Active && state.State == "waiting" {
			m.clean("timeout")
		}
	})
	go func() {
		<-ch.Done()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.proc == ch {
			m.clean("exited")
		}
	}()
	return View{"waiting", true}
}
func (m *Manager) clean(state string) {
	if m.proc != nil {
		m.proc.Stop()
		m.proc = nil
	}
	if m.dir != "" {
		if e := os.RemoveAll(m.dir); e != nil {
			state = "cleanup_failed"
		} else {
			m.dir = ""
		}
	}
	m.terminal = state
}
func (m *Manager) Disconnect() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.used = true
	m.clean("off")
	return View{m.terminal, false}
}
func (m *Manager) Close() { m.mu.Lock(); defer m.mu.Unlock(); m.closed = true; m.clean("closed") }

// An explicit allowlist: do not forward platform API keys, proxy auth, NODE_*
// hooks, DSH startup overrides or shell startup scripts. DSH reads its own
// current-user official account storage; OrbitRun never opens those records.
func cleanEnv(r Runtime, dir string) []string {
	env := platformEnv(r)
	env = append(env, "DSH_TELEMETRY_DISABLED=1", "ORBITRUN_DSH_WALLET_FILE="+filepath.Join(dir, "wallet.json"), "ORBITRUN_DSH_STATE_FILE="+filepath.Join(dir, "bridge.state"), "ORBITRUN_DSH_VERSION="+r.Version)
	return env
}
func smallFile(path string, limit int64) ([]byte, error) {
	f, e := os.Lstat(path)
	if e != nil || !f.Mode().IsRegular() || f.Size() > limit {
		return nil, errors.New("not a small regular file")
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	i, e := file.Stat()
	if e != nil || !os.SameFile(f, i) {
		return nil, errors.New("file changed")
	}
	b := make([]byte, limit+1)
	n, e := io.ReadFull(file, b)
	if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF || int64(n) > limit {
		return nil, errors.New("bad data")
	}
	return b[:n], nil
}
func local(p string) bool {
	return filepath.IsAbs(p) && !strings.HasPrefix(p, `\\`) && !strings.HasPrefix(p, "//") && !strings.ContainsRune(p, 0)
}
