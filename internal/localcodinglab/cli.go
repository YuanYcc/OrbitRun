// SPDX-License-Identifier: AGPL-3.0-only
// Package localcodinglab owns a separate opt-in, one-synthetic-task product command.
// It is not a generic shell, Codex host, web server, account profile, or desktop button.
package localcodinglab

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	Case     = "elapsed-python-intervals-v2"
	Model    = "Qwen/Qwen3.5-4B"
	Revision = "851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a"
	Base     = "a4e5cb2d63b5200cb7979b61f49b34da5434b572"
	Before   = "2c11e40bd6ae67e840b7c8fa0f201f309b33b3a12bbcf590d94c95f8727a0419"
	Pins     = "f9e070be07b619ba8e10e631ce97e26d1c3783571fa4eed10aa9635af3597000"
	Approval = "one-local-free-t4-fixture"
)

var PythonFixedFiles = map[string]string{"README.md": "5477c050e4d6f75b4ede95ce409e43392d3f6078e0afccc13e6b0e18447effff", "test_elapsed.py": "8730ae42ef9f2d5b0f0c592ccbc6f273e453b8f6722b540a68efc9777530ea2a"}
var Names = []string{"cell_main.py", "provider.py", "verifier_payload.py"}

//go:embed runtime/*.py
var sources embed.FS
var ErrScope = errors.New("local_lab_scope_or_physical_evidence_not_verified")
var ErrHost = errors.New("requires_preconfigured_free_colab_linux_t4_with_exact_offline_weights_and_toolchain")
var ErrReplay = errors.New("attempt_already_recorded_inspect_only_do_not_retry")

type Plan struct {
	TaskID   string `json:"taskID"`
	Scope    string `json:"scopeSHA256"`
	Case     string `json:"case"`
	Model    string `json:"model"`
	Revision string `json:"modelRevision"`
	Base     string `json:"baseCommit"`
	Runtime  string `json:"embeddedRunnerSHA256"`
	Created  int64  `json:"createdUnixMs"`
}
type Attempt struct {
	TaskID string `json:"taskID"`
	RunID  string `json:"runID"`
	Scope  string `json:"scopeSHA256"`
	Job    string `json:"workerDirectoryName"`
	Start  int64  `json:"startedUnixMs"`
}
type Report struct {
	Plan             Plan     `json:"plan"`
	RunID            string   `json:"runID,omitempty"`
	State            string   `json:"state"`
	End              int64    `json:"endedUnixMs,omitempty"`
	Started          int64    `json:"startedUnixMs,omitempty"`
	Artifact         string   `json:"evidenceSHA256,omitempty"`
	Fixture          string   `json:"fixtureRelativeToWorker,omitempty"`
	WorkerDirectory  string   `json:"workerDirectory,omitempty"`
	Changed          []string `json:"changedFiles,omitempty"`
	Passed           int      `json:"passedCases,omitempty"`
	Total            int      `json:"checkedCases,omitempty"`
	ProviderReturned bool     `json:"localModelReturned"`
	NativeCodex      bool     `json:"nativeCodex"`
}

func digest(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func sourceID() string {
	h := sha256.New()
	for _, n := range Names {
		b, e := sources.ReadFile("runtime/" + n)
		if e != nil {
			return ""
		}
		h.Write([]byte(n + "\x00"))
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
func isID(s string, n int) bool {
	v, e := hex.DecodeString(s)
	return e == nil && len(v)*2 == n && len(s) == n && strings.ToLower(s) == s && strings.Trim(s, "0") != ""
}
func id() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return hex.EncodeToString(b[:]), nil
}
func scope(p Plan) string {
	return digest([]byte(strings.Join([]string{"orbitrun-product-local-coding-lab-python-v2", p.TaskID, p.Case, p.Model, p.Revision, p.Base, p.Runtime}, "\x00")))
}
func argsMap(v []string, keys ...string) (map[string]string, error) {
	m := map[string]string{}
	ok := map[string]bool{}
	for _, k := range keys {
		ok[k] = true
	}
	if len(v) != 2*len(keys) {
		return nil, ErrScope
	}
	for i := 0; i < len(v); i += 2 {
		k := v[i]
		if !ok[k] || m[k] != "" || v[i+1] == "" || strings.HasPrefix(v[i+1], "--") {
			return nil, ErrScope
		}
		m[k] = v[i+1]
	}
	return m, nil
}
func CLI(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Fprintln(out, `OrbitRun local-coding-lab — one local coding agent, not Codex. Python fixture only; this is not the former Go acceptance. No system Go toolchain or external account is used. Ordinary desktop execution is unchanged.
plan --case elapsed-python-intervals-v2 --model Qwen/Qwen3.5-4B --revision 851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a
status --task <taskID>
run --task <taskID> --scope <scopeSHA256> --confirm one-local-free-t4-fixture
Run only after confirming the active Colab T4 is free and has no mounted Drive. Offline preloaded official weights only; no downloader, account, listening port, shell or arbitrary code. No automatic replay. Use status after interruption.`)
		return nil
	}
	var v any
	var e error
	switch args[0] {
	case "plan":
		m, er := argsMap(args[1:], "--case", "--model", "--revision")
		if er != nil || m["--case"] != Case || m["--model"] != Model || m["--revision"] != Revision {
			return ErrScope
		}
		v, e = platformPlan()
	case "status":
		m, er := argsMap(args[1:], "--task")
		if er != nil || !isID(m["--task"], 32) {
			return ErrScope
		}
		v, e = platformStatus(m["--task"])
	case "run":
		m, er := argsMap(args[1:], "--task", "--scope", "--confirm")
		if er != nil || !isID(m["--task"], 32) || !isID(m["--scope"], 64) || m["--confirm"] != Approval {
			return ErrScope
		}
		v, e = platformRun(ctx, m["--task"], m["--scope"])
	default:
		return ErrScope
	}
	if v != nil {
		if x := json.NewEncoder(out).Encode(v); e == nil {
			e = x
		}
	}
	return e
}
