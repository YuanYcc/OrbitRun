// SPDX-License-Identifier: AGPL-3.0-only
package codexprobe

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/testutil/testhome"
)

const model = "gpt-fixture-1"

type sample struct {
	mode                            string
	accountReads, quotaReads, pages int
	anchor                          int64
	calls                           []string
}

func (s *sample) read(method string, in any) (json.RawMessage, error) {
	req, _ := json.Marshal(in)
	var data any
	s.calls = append(s.calls, method)
	switch method {
	case "account/read":
		if string(req) != `{"refreshToken":false}` {
			return nil, errors.New("unexpected account read")
		}
		s.accountReads++
		id := "private-test-user"
		if s.mode == "changed-user" && s.accountReads == 2 {
			id += "2"
		}
		typ := "chatgpt"
		if s.mode == "api-key" {
			typ = "apiKey"
		}
		if s.mode == "duplicate-user" {
			return json.RawMessage(`{"userId":"x","UserId":"y","account":{"type":"chatgpt"}}`), nil
		}
		data = map[string]any{"account": map[string]any{"type": typ, "email": "unused@example.invalid", "planType": "plus"}, "userId": id}
	case "account/rateLimits/read":
		if string(req) != `{"excludeResetCreditDetails":true,"supportsLunaReserve":false}` {
			return nil, errors.New("unexpected quota read")
		}
		s.quotaReads++
		aid := "private-test-workspace"
		if s.mode == "changed-account" && s.quotaReads == 2 {
			aid += "2"
		}
		reset := s.anchor + 3600
		if s.mode == "past" {
			reset = s.anchor - 10
		}
		if s.mode == "rollover" && s.quotaReads == 2 {
			reset++
		}
		win := func(mins, used int, r int64) any {
			return map[string]any{"windowDurationMins": mins, "usedPercent": used, "resetsAt": r}
		}
		general := map[string]any{"limitId": "account", "primary": win(300, 8, reset), "secondary": win(10080, 22, reset+86400)}
		scoped := map[string]any{"limitId": "model", "normalModelSlug": model, "primary": win(300, 19, reset), "secondary": win(10080, 33, reset+86400)}
		if s.mode == "no-bucket" {
			scoped["normalModelSlug"] = "other-2"
		}
		if s.mode == "zero" {
			scoped["secondary"] = win(10080, 100, reset+86400)
		}
		if s.mode == "cross-label" {
			general["normalModelSlug"] = "other-2"
		}
		result := map[string]any{"accountId": aid, "ordinaryUsageAllowed": s.mode != "denied", "rateLimits": general, "rateLimitsByLimitId": map[string]any{"model": scoped}}
		if s.mode == "no-allowed" {
			delete(result, "ordinaryUsageAllowed")
		}
		data = result
	case "model/list":
		s.pages++
		args := string(req)
		if !strings.Contains(args, `"modelProvider":"openai"`) || !strings.Contains(args, `"includeHidden":false`) {
			return nil, errors.New("non-official catalog")
		}
		row := map[string]any{"id": model, "model": model, "hidden": s.mode == "hidden"}
		if s.mode == "alias" {
			row["id"] = "alias-2"
		}
		arr := []any{row}
		var next any
		if s.mode == "duplicate" {
			arr = append(arr, row)
		}
		if s.mode == "paging" && s.pages == 1 {
			arr = []any{map[string]any{"id": "other-2", "model": "other-2", "hidden": false}}
			next = "p2"
		}
		if s.mode == "loop" {
			next = "p2"
		}
		data = map[string]any{"data": arr, "nextCursor": next}
	default:
		return nil, errors.New("unapproved method")
	}
	return json.Marshal(data)
}
func TestObservationUsesStableOfficialScope(t *testing.T) {
	for _, tc := range []struct {
		mode string
		err  error
	}{{"changed-user", ErrIdentity}, {"api-key", ErrIdentity}, {"duplicate-user", ErrIdentity}, {"changed-account", ErrIdentity}, {"no-allowed", ErrQuota}, {"past", ErrQuota}, {"rollover", ErrQuota}, {"hidden", ErrModel}, {"duplicate", ErrModel}, {"alias", ErrModel}, {"loop", ErrModel}, {"paging", nil}, {"no-bucket", nil}, {"denied", nil}, {"cross-label", nil}, {"zero", nil}} {
		t.Run(tc.mode, func(t *testing.T) {
			s := &sample{mode: tc.mode, anchor: time.Now().Unix()}
			rep, err := observe(s.read, model)
			if !errors.Is(err, tc.err) {
				t.Fatalf("unexpected error %v expected %v", err, tc.err)
			}
			if tc.err != nil {
				return
			}
			if rep.Account == "" || rep.Model != model || rep.BackendSampleTimeKnown || rep.QuotaReads != 2 || rep.From.After(rep.To) {
				t.Fatalf("incorrect horizon %+v", rep)
			}
			if (rep.RelatedQuotaAlias == (tc.mode == "no-bucket")) || (rep.OrdinaryAllowed == (tc.mode == "denied")) {
				t.Fatalf("scope/entitlement %+v", rep)
			}
			if tc.mode == "paging" && rep.CatalogRows != 2 {
				t.Fatal("missing catalog page")
			}
			for _, w := range rep.Windows {
				if w.DisplayModel != "" && w.DisplayModel != model {
					t.Fatal("foreign model readings")
				}
			}
		})
	}
}

// The production CLI is never run. The test binary is copied to a temporary native
// executable and handles ONLY the fixed read-only JSON-RPC contract below. No network,
// provider credentials, login or model turn is used by the fixture or in tests.
func TestMain(m *testing.M) {
	if len(os.Args) == 4 && (filepath.Base(os.Args[0]) == "codex" || filepath.Base(os.Args[0]) == "codex.exe") && os.Args[1] == "app-server" && os.Args[2] == "--listen" && os.Args[3] == "stdio://" {
		os.Exit(fixtureStdio())
	}
	os.Exit(m.Run())
}
func fixtureStdio() int {
	wd, err := os.Getwd()
	if err != nil || os.Getenv("HOME") != wd || os.Getenv("CODEX_HOME") == wd || os.Getenv("ORBITRUN_PARENT_MUST_NOT_LEAK") != "" {
		return 13
	}
	// This counter lives only in the isolated fixture home created by this test.
	mode, _ := os.ReadFile(filepath.Join(os.Getenv("CODEX_HOME"), "fixture-mode"))
	s := &sample{mode: string(mode), anchor: time.Now().Unix()}
	scanner := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	seq := []string{"initialize", "initialized", "account/read", "account/rateLimits/read", "model/list", "account/rateLimits/read", "account/read"}
	for i := 0; scanner.Scan(); i++ {
		var v struct {
			ID     *int           `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &v) != nil || i >= len(seq) || v.Method != seq[i] {
			return 14
		}
		if v.Method == "initialized" {
			if v.ID != nil {
				return 15
			}
			continue
		}
		var obj any = map[string]any{"userAgent": "fixture", "platformFamily": "test", "platformOs": "fixture"}
		if v.Method != "initialize" {
			resp, e := s.read(v.Method, v.Params)
			if e != nil {
				return 16
			}
			obj = resp
		}
		if v.ID == nil {
			return 17
		}
		if enc.Encode(map[string]any{"id": *v.ID, "result": obj}) != nil {
			return 18
		}
	}
	return 0
}
func setupProbeFixture(t *testing.T) (*Registry, string) {
	t.Helper()
	// Temp folders can be named via a Windows 8.3 alias or /var on macOS.
	// Provision real paths just as an operator must, including the subprocess
	// work directory. The production pin check still rejects all aliases.
	root := testhome.CanonicalTempDir(t)
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, root)
	}
	home, dir := filepath.Join(root, "home"), filepath.Join(root, "program")
	for _, path := range []string{home, dir} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(home, 0700); err != nil {
		t.Fatal(err)
	}
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	p := filepath.Join(dir, name)
	self, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(self)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	dest, e := os.OpenFile(p, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0700)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(dest, h), f)
	closeErr := dest.Close()
	if e := errors.Join(copyErr, closeErr); e != nil {
		t.Fatal(e)
	}
	vars := map[string]string{"ORBITRUN_CODEX_PROBE_EXE": p, "ORBITRUN_CODEX_PROBE_HOME": home, "ORBITRUN_CODEX_PROBE_SHA256": hex.EncodeToString(h.Sum(nil))}
	return New(func(k string) string { return vars[k] }), home
}
func TestRegistryUsesRealStdioButNeverGrantsExecution(t *testing.T) {
	t.Setenv("ORBITRUN_PARENT_MUST_NOT_LEAK", "opaque-test-marker")
	r, home := setupProbeFixture(t)
	ctx := context.Background()
	if _, e := r.Probe(ctx, "latest"); !errors.Is(e, ErrModel) {
		t.Fatal(e)
	}
	out, e := r.Probe(ctx, model)
	if e != nil {
		t.Fatal(e)
	}
	if out.CatalogRows != 1 || out.QuotaReads != 2 || !out.RelatedQuotaAlias || !out.OrdinaryAllowed || out.BackendSampleTimeKnown || len(out.Windows) != 4 {
		t.Fatalf("bad report: %+v", out)
	}
	raw, _ := json.Marshal(out)
	for _, secret := range []string{"private-test-user", "private-test-workspace", "unused@example.invalid"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("returned unmasked identity")
		}
	}
	c := dispatchapp.Choice{Platform: dispatchadapter.Codex, Account: out.Account, Model: model, Workspace: "local-fixture"}
	p, e := r.Resolve(ctx, c)
	if e != nil || p.WorkspaceIsolated || p.IncludedBillingOnly || p.Candidate.CanStart || len(p.Environment) != 0 {
		t.Fatal("an observation must never license execution", e)
	}
	var codes []string
	for _, why := range p.Blocks {
		codes = append(codes, why.Code)
	}
	for _, w := range []string{"workspace_read_boundary_unverified", "included_only_execution_not_enforced", "provider_sample_age_unknown", "model_specific_quota_unproven"} {
		if !slices.Contains(codes, w) {
			t.Fatal("missing blocker", w, codes)
		}
	}
	if _, e = r.Probe(ctx, model); !errors.Is(e, ErrBusy) {
		t.Fatal("repeat was not rate limited")
	}
	if _, ok := r.Last("wrong", model); ok {
		t.Fatal("cross-account cache")
	}
	c.Platform = dispatchadapter.Claude
	if _, e = r.Resolve(ctx, c); !errors.Is(e, dispatchapp.ErrNoBinding) {
		t.Fatal("Claude must remain unavailable")
	}
	got, _ := r.Last(out.Account, model)
	got.Windows[0].RemainingBPS = 2
	again, _ := r.Last(out.Account, model)
	if reflect.DeepEqual(got.Windows, again.Windows) {
		t.Fatal("caller modified cached report")
	}
	r.mu.Lock()
	r.last = time.Time{}
	r.mu.Unlock()
	if e = os.WriteFile(filepath.Join(home, "fixture-mode"), []byte("changed-account"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Probe(ctx, model); !errors.Is(e, ErrIdentity) {
		t.Fatal("changed account", e)
	}
	if _, ok := r.Last(out.Account, model); ok {
		t.Fatal("stale account cached after identity failure")
	}
}
func TestPinAndProfileCannotBeSuppliedByRequests(t *testing.T) {
	ctx := context.Background()
	empty := New(func(string) string { return "" })
	for i := 0; i < 2; i++ {
		if _, e := empty.Probe(ctx, model); !errors.Is(e, ErrUnconfigured) {
			t.Fatal(e)
		}
	}
	r, home := setupProbeFixture(t)
	if runtime.GOOS != "windows" {
		if e := os.Chmod(home, 0755); e != nil {
			t.Fatal(e)
		}
		if !errors.Is(r.verifyInstallation(ctx, io.Discard), ErrPin) {
			t.Fatal("nonprivate account directory accepted")
		}
		if e := os.Chmod(home, 0700); e != nil {
			t.Fatal(e)
		}
	}
	original := r.hash
	r.hash = strings.Repeat("0", 64)
	if !errors.Is(r.verifyInstallation(ctx, io.Discard), ErrPin) {
		t.Fatal("wrong digest accepted")
	}
	r.hash = original
	if e := os.WriteFile(filepath.Join(home, "config.toml"), []byte("# fixture only"), 0600); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(r.verifyInstallation(ctx, io.Discard), ErrPin) {
		t.Fatal("custom profile accepted")
	}
	d := t.TempDir()
	script := filepath.Join(d, filepath.Base(r.program))
	data := []byte("#!/bin/false\n")
	if e := os.WriteFile(script, data, 0700); e != nil {
		t.Fatal(e)
	}
	r.program = script
	r.hash = fmt.Sprintf("%x", sha256.Sum256(data))
	r.home = t.TempDir()
	if e := os.Chmod(r.home, 0700); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(r.verifyInstallation(ctx, io.Discard), ErrPin) {
		t.Fatal("pinned script accepted as official native binary")
	}
}
