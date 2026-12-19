// SPDX-License-Identifier: AGPL-3.0-only

// Package codexprobe reads official read-only app-server observations following an
// explicit local UI request. It never issues a login, thread, turn, reset or write RPC.
package codexprobe

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

var (
	ErrUnconfigured = errors.New("probe_requires_pinned_cli_and_dedicated_profile")
	ErrPin          = errors.New("probe_installation_or_profile_not_verified")
	ErrProtocol     = errors.New("official_read_protocol_not_confirmed")
	ErrIdentity     = errors.New("active_account_not_stable")
	ErrModel        = errors.New("exact_openai_model_not_observed")
	ErrQuota        = errors.New("account_quota_not_confirmed")
	ErrBusy         = errors.New("probe_busy_or_too_frequent")
)
var label = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$`)

type Window struct {
	BlockReported bool      `json:"providerBlockReported"`
	Scope         string    `json:"scope"`
	DisplayModel  string    `json:"aliasDisplayModel,omitempty"`
	Minutes       int       `json:"minutes"`
	RemainingBPS  int       `json:"remainingBps"`
	Resets        time.Time `json:"resetsAt"`
}
type Report struct {
	Account           string    `json:"account"` // only an opaque correlation id of the jointly-observed identities
	Model             string    `json:"model"`
	From              time.Time `json:"horizonStarted"`
	To                time.Time `json:"horizonFinished"`
	CatalogRows       int       `json:"catalogRows"`
	QuotaReads        int       `json:"quotaReads"`
	OrdinaryAllowed   bool      `json:"ordinaryIncludedUsageAllowed"`
	RelatedQuotaAlias bool      `json:"relatedQuotaAlias"`
	Windows           []Window  `json:"windows"`
	// Provider responses lack a backend observation timestamp. Receipt horizon is NOT a source timestamp.
	BackendSampleTimeKnown bool `json:"backendSampleTimeKnown"`
}
type Registry struct {
	program, hash, home string
	mu                  sync.RWMutex
	busy                bool
	last                time.Time
	reports             map[string]Report
}

func New(get func(string) string) *Registry {
	return &Registry{program: get("ORBITRUN_CODEX_PROBE_EXE"), hash: get("ORBITRUN_CODEX_PROBE_SHA256"), home: get("ORBITRUN_CODEX_PROBE_HOME"), reports: map[string]Report{}}
}
func (r *Registry) Last(account, model string) (Report, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.reports[model]
	if !ok || v.Account != account {
		return Report{}, false
	}
	v.Windows = slices.Clone(v.Windows)
	return v, true
}

// Resolver is wired into the NORMAL desktop host. It can expose genuine metadata and refusal
// reasons, but never promotes observations alone to a spend/execution permit.
func (r *Registry) Resolve(_ context.Context, c dispatchapp.Choice) (dispatchapp.Profile, error) {
	if c.Platform != dispatchadapter.Codex {
		return dispatchapp.Profile{}, dispatchapp.ErrNoBinding
	}
	v, ok := r.Last(c.Account, c.Model)
	if !ok {
		return dispatchapp.Profile{}, dispatchapp.ErrNoBinding
	}
	p := dispatchapp.Profile{Choice: c, Binding: dispatchadapter.Binding{Platform: c.Platform, Account: c.Account},
		Candidate: dispatchplan.Candidate{Target: dispatchplan.Target{Platform: string(c.Platform), Model: c.Model, Account: c.Account}}}
	p.Blocks = []dispatchplan.Reason{{Code: "workspace_read_boundary_unverified"}, {Code: "included_only_execution_not_enforced"}, {Code: "provider_sample_age_unknown"}}
	if time.Since(v.To) > 2*time.Minute {
		p.Blocks = append(p.Blocks, dispatchplan.Reason{Code: "observation_expired"})
	}
	// normalModelSlug is an alias's display model, not proof of metering for it.
	p.Blocks = append(p.Blocks, dispatchplan.Reason{Code: "model_specific_quota_unproven"})
	if !v.OrdinaryAllowed {
		p.Blocks = append(p.Blocks, dispatchplan.Reason{Code: "ordinary_included_usage_blocked"})
	}
	for _, w := range v.Windows {
		if w.BlockReported {
			p.Blocks = append(p.Blocks, dispatchplan.Reason{Code: "reported_bucket_block_metering_unconfirmed", Window: w.Scope})
		}
		if w.RemainingBPS == 0 {
			p.Blocks = append(p.Blocks, dispatchplan.Reason{Code: "observed_bucket_exhausted_metering_unconfirmed", Window: w.Scope})
		}
	}
	return p, nil
}
func knownModel(s string) bool {
	if !label.MatchString(s) || !strings.ContainsAny(s, "0123456789") {
		return false
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune("-_.:", r) }) {
		if w == "auto" || w == "latest" || w == "default" || w == "inherit" {
			return false
		}
	}
	return true
}
func canonical(path string, dir bool) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `\\`) || filepath.Dir(path) == path {
		return false
	}
	actual, e := filepath.EvalSymlinks(path)
	if e != nil || actual != path {
		return false
	}
	f, e := os.Stat(path)
	return e == nil && ((dir && f.IsDir()) || (!dir && f.Mode().IsRegular())) && (runtime.GOOS == "windows" || f.Mode().Perm()&022 == 0 && (!dir || f.Mode().Perm()&077 == 0))
}
func (r *Registry) verifyInstallation(ctx context.Context, stage io.Writer) error {
	if r.program == "" || r.hash == "" || r.home == "" {
		return ErrUnconfigured
	}
	expected, e := hex.DecodeString(r.hash)
	if e != nil || len(expected) != 32 || !canonical(r.program, false) || !canonical(r.home, true) {
		return ErrPin
	}
	if base := strings.ToLower(filepath.Base(r.program)); base != "codex" && base != "codex.exe" {
		return ErrPin
	}
	// Only a pinned native executable; never interpret a PATH shim/.cmd/script.
	f, e := os.Open(r.program)
	if e != nil {
		return ErrPin
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || st.Size() <= 0 || st.Size() > 512<<20 {
		return ErrPin
	}
	var magic [4]byte
	if _, e = io.ReadFull(f, magic[:]); e != nil {
		return ErrPin
	}
	native := bytes.Equal(magic[:], []byte{0x7f, 'E', 'L', 'F'}) || string(magic[:2]) == "MZ" || slices.Contains([]string{"feedface", "feedfacf", "cefaedfe", "cffaedfe", "cafebabe"}, hex.EncodeToString(magic[:]))
	if !native {
		return ErrPin
	}
	h := sha256.New()
	w := io.MultiWriter(h, stage)
	if _, e = w.Write(magic[:]); e != nil {
		return ErrPin
	}
	copied, e := io.Copy(w, io.LimitReader(f, (512<<20)+1))
	if e != nil || copied+4 != st.Size() || ctx.Err() != nil || subtle.ConstantTimeCompare(expected, h.Sum(nil)) != 1 {
		return ErrPin
	}
	// The operator must provision a dedicated login profile with no project/config/hook overlays.
	// We only check known customization entry names; never open an auth file or enumerate sessions.
	for _, n := range []string{"config.toml", "hooks.json", "AGENTS.md", "plugins", "hooks", "rules", "agents", ".env", "mcp.json", "skills-custom", "skills", ".agents", ".codex-plugin"} {
		_, e := os.Lstat(filepath.Join(r.home, n))
		if !os.IsNotExist(e) {
			return ErrPin
		}
	}
	if rel, e := filepath.Rel(r.home, r.program); e == nil && filepath.IsLocal(rel) {
		return ErrPin
	}
	return nil
}

type rpcFunc func(string, any) (json.RawMessage, error)

func observe(call rpcFunc, model string) (Report, error) {
	from := time.Now().UTC()
	type accountResult struct {
		User    *string `json:"userId"`
		Account *struct {
			Type string `json:"type"`
		} `json:"account"`
	}
	getAcc := func() (string, error) {
		msg, e := call("account/read", map[string]bool{"refreshToken": false})
		var a accountResult
		if e != nil || !dispatchadapter.UnambiguousObject(msg, 512<<10) || json.Unmarshal(msg, &a) != nil || a.Account == nil || a.Account.Type != "chatgpt" || a.User == nil || *a.User == "" || len(*a.User) > 256 {
			return "", ErrIdentity
		}
		return *a.User, nil
	}
	getQuota := func() (json.RawMessage, string, error) {
		msg, e := call("account/rateLimits/read", map[string]bool{"supportsLunaReserve": false, "excludeResetCreditDetails": true})
		var q struct {
			Account *string `json:"accountId"`
		}
		if e != nil || !dispatchadapter.UnambiguousObject(msg, 512<<10) || json.Unmarshal(msg, &q) != nil || q.Account == nil || *q.Account == "" || len(*q.Account) > 256 {
			return nil, "", ErrQuota
		}
		return msg, *q.Account, nil
	}
	who, e := getAcc()
	if e != nil {
		return Report{}, e
	}
	q1, aid, e := getQuota()
	if e != nil {
		return Report{}, e
	}
	a, e := dispatchadapter.ReadCodexUsage(q1, aid, model)
	if e != nil {
		return Report{}, ErrQuota
	}
	var total, found int
	var cursor string
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		args := map[string]any{"limit": 100, "includeHidden": false, "modelProvider": "openai"}
		if cursor != "" {
			args["cursor"] = cursor
		}
		body, e := call("model/list", args)
		var list struct {
			Data []struct {
				ID     string `json:"id"`
				Model  string `json:"model"`
				Hidden *bool  `json:"hidden"`
			} `json:"data"`
			Next *string `json:"nextCursor"`
		}
		if e != nil || !dispatchadapter.UnambiguousObject(body, 512<<10) || json.Unmarshal(body, &list) != nil || len(list.Data) > 100 {
			return Report{}, ErrModel
		}
		for _, entry := range list.Data {
			total++
			if entry.ID == model && entry.Model == model && entry.Hidden != nil && !*entry.Hidden {
				found++
			}
		}
		if list.Next == nil || *list.Next == "" {
			break
		}
		if i == 4 || seen[*list.Next] || len(*list.Next) > 2048 {
			return Report{}, ErrModel
		}
		cursor = *list.Next
		seen[cursor] = true
	}
	if found != 1 {
		return Report{}, ErrModel
	}
	q2, last, e := getQuota()
	if e != nil {
		return Report{}, e
	}
	after, e := getAcc()
	if e != nil || who != after || aid != last {
		return Report{}, ErrIdentity
	}
	b, e := dispatchadapter.ReadCodexUsage(q2, aid, model)
	if e != nil {
		return Report{}, ErrQuota
	}
	// Across a reset/catalog transition use neither snapshot. New reads are required.
	if a.OrdinaryIncludedUsage != b.OrdinaryIncludedUsage || a.RelatedQuotaAlias != b.RelatedQuotaAlias || len(a.Windows) != len(b.Windows) {
		return Report{}, ErrQuota
	}
	type observedKey struct {
		scope, model string
		mins         int
	}
	old := map[observedKey]time.Time{}
	for _, w := range a.Windows {
		k := observedKey{w.ScopeID, w.DisplayModel, w.DurationMins}
		if _, ok := old[k]; ok {
			return Report{}, ErrQuota
		}
		old[k] = w.Resets
	}
	scope, _ := json.Marshal([]string{"orbitrun:codex-scope:v1", who, aid})
	digest := sha256.Sum256(scope)
	to := time.Now().UTC()
	out := Report{Account: "codex:" + hex.EncodeToString(digest[:16]), Model: model, From: from, To: to, CatalogRows: total, QuotaReads: 2, OrdinaryAllowed: a.OrdinaryIncludedUsage && b.OrdinaryIncludedUsage, RelatedQuotaAlias: b.RelatedQuotaAlias}
	for _, w := range b.Windows {
		if before, ok := old[observedKey{w.ScopeID, w.DisplayModel, w.DurationMins}]; !ok || !before.Equal(w.Resets) || !w.Resets.After(to) {
			return Report{}, ErrQuota
		}
		out.Windows = append(out.Windows, Window{BlockReported: w.BlockedByProvider, Scope: w.ScopeID, DisplayModel: w.DisplayModel, Minutes: w.DurationMins, RemainingBPS: w.RemainingBPS, Resets: w.Resets})
	}
	return out, nil
}
func (r *Registry) Probe(parent context.Context, model string) (Report, error) {
	if !knownModel(model) {
		return Report{}, ErrModel
	}
	if r.program == "" || r.hash == "" || r.home == "" {
		return Report{}, ErrUnconfigured
	}
	r.mu.Lock()
	if r.busy || (!r.last.IsZero() && time.Since(r.last) < time.Minute) {
		r.mu.Unlock()
		return Report{}, ErrBusy
	}
	r.busy = true
	r.last = time.Now()
	r.reports = map[string]Report{}
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.busy = false; r.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	private, e := os.MkdirTemp("", "orbitrun-codex-read-")
	if e != nil {
		return Report{}, ErrPin
	}
	defer os.RemoveAll(private)
	// Run the same verified bytes, not a pathname that can change after hashing.
	// Private temporary installation/work directories have separate purposes.
	bin := filepath.Join(private, "bin")
	wd := filepath.Join(private, "empty")
	if os.Mkdir(bin, 0700) != nil || os.Mkdir(wd, 0700) != nil {
		return Report{}, ErrPin
	}
	// Derive fixed staging filename on this OS; the original must separately pass check.
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe := filepath.Join(bin, name)
	tmp, e := os.OpenFile(exe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return Report{}, ErrPin
	}
	verified := r.verifyInstallation(ctx, tmp)
	closeErr := tmp.Close()
	if verified != nil {
		return Report{}, verified
	}
	if closeErr != nil || os.Chmod(exe, 0500) != nil {
		return Report{}, ErrPin
	}
	// Fresh workspace/HOME and explicit dedicated CODEX_HOME; no environment-supplied
	// model credential, proxy, shell, plugin, or arbitrary executable passed from UI.
	cmd := exec.CommandContext(ctx, exe, "app-server", "--listen", "stdio://")
	cmd.Dir = wd
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"HOME=" + wd, "USERPROFILE=" + wd, "CODEX_HOME=" + r.home, "TMPDIR=" + wd, "TEMP=" + wd, "TMP=" + wd, "PATH=" + bin}
	if runtime.GOOS == "windows" {
		cmd.Env = append(cmd.Env, "SYSTEMROOT="+os.Getenv("SYSTEMROOT"))
	}
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return Report{}, ErrProtocol
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return Report{}, ErrProtocol
	}
	cmd.Stderr = io.Discard
	if e = cmd.Start(); e != nil {
		return Report{}, ErrProtocol
	}
	defer func() { stdin.Close(); cancel(); _ = cmd.Wait() }()
	stream := &io.LimitedReader{R: stdout, N: 4 << 20}
	scan := bufio.NewScanner(stream)
	scan.Buffer(make([]byte, 4096), 512<<10)
	enc := json.NewEncoder(stdin)
	id := 0
	call := func(method string, params any) (json.RawMessage, error) {
		id++
		if enc.Encode(map[string]any{"id": id, "method": method, "params": params}) != nil {
			return nil, ErrProtocol
		}
		for i := 0; i < 32 && scan.Scan(); i++ {
			var msg struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
				Method string          `json:"method"`
			}
			if stream.N <= 0 || !dispatchadapter.UnambiguousObject(scan.Bytes(), 512<<10) || json.Unmarshal(scan.Bytes(), &msg) != nil {
				return nil, ErrProtocol
			}
			if msg.ID == nil {
				if msg.Method == "" {
					return nil, ErrProtocol
				}
				continue
			}
			if *msg.ID != id || msg.Method != "" || len(msg.Error) > 0 || len(msg.Result) == 0 {
				return nil, ErrProtocol
			}
			return msg.Result, nil
		}
		return nil, ErrProtocol
	}
	if _, e = call("initialize", map[string]any{"clientInfo": map[string]string{"name": "orbitrun-usage", "version": "1.4.0"}, "capabilities": map[string]bool{"experimentalApi": false}}); e != nil {
		return Report{}, e
	}
	if enc.Encode(map[string]any{"method": "initialized"}) != nil {
		return Report{}, ErrProtocol
	}
	out, e := observe(call, model)
	if e != nil {
		return Report{}, e
	}
	r.mu.Lock()
	cached := out
	cached.Windows = slices.Clone(out.Windows)
	r.reports[model] = cached
	r.mu.Unlock()
	return out, nil
}
