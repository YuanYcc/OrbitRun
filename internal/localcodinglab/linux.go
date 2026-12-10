//go:build linux

// SPDX-License-Identifier: AGPL-3.0-only
package localcodinglab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func rootDir() string {
	return filepath.Join("/tmp", "orbitrun-product-local-coding-python-v2-"+strconv.Itoa(os.Getuid()))
}
func strictDir(n string) error {
	s, e := os.Lstat(n)
	resolved, re := filepath.EvalSymlinks(n)
	if e != nil || re != nil || resolved != n || !s.IsDir() || s.Mode().Perm()&0077 != 0 {
		return ErrScope
	}
	st, ok := s.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Getuid()) {
		return ErrScope
	}
	return nil
}
func stateDir(root string, create bool) error {
	if create {
		e := os.Mkdir(root, 0700)
		if e != nil && !os.IsExist(e) {
			return ErrScope
		}
	}
	return strictDir(root)
}
func once(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	n, we := f.Write(b)
	if n != len(b) && we == nil {
		we = io.ErrShortWrite
	}
	sy := f.Sync()
	ce := f.Close()
	dir, e := os.Open(filepath.Dir(path))
	if e == nil {
		e = errors.Join(dir.Sync(), dir.Close())
	}
	return errors.Join(we, sy, ce, e)
}
func put(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return once(path, append(b, 10))
}
func regular(path string, max int) ([]byte, error) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() || s.Size() < 0 || s.Size() > int64(max) {
		return nil, ErrScope
	}
	u, ok := s.Sys().(*syscall.Stat_t)
	if !ok || u.Nlink != 1 || u.Uid != uint32(os.Getuid()) || s.Mode().Perm()&0022 != 0 {
		return nil, ErrScope
	}
	b, e := io.ReadAll(io.LimitReader(f, int64(max+1)))
	if e != nil || len(b) != int(s.Size()) {
		return nil, ErrScope
	}
	return b, nil
}
func decode(b []byte, max int, v any) error {
	if !dispatchadapter.UnambiguousObject(b, max) || json.Unmarshal(b, v) != nil {
		return ErrScope
	}
	return nil
}
func read(path string, max int, v any) error {
	b, e := regular(path, max)
	if e != nil {
		return e
	}
	return decode(b, max, v)
}
func planIn(root string) (Plan, error) {
	if e := stateDir(root, true); e != nil {
		return Plan{}, e
	}
	task, e := id()
	if e != nil {
		return Plan{}, e
	}
	p := Plan{TaskID: task, Case: Case, Model: Model, Revision: Revision, Base: Base, Runtime: sourceID(), Created: time.Now().UnixMilli()}
	p.Scope = scope(p)
	d := filepath.Join(root, task)
	if e = os.Mkdir(d, 0700); e != nil {
		return Plan{}, e
	}
	if e = put(filepath.Join(d, "plan.json"), p); e != nil {
		return Plan{}, e
	}
	return p, nil
}
func load(root, id string) (Plan, string, error) {
	var p Plan
	if !isID(id, 32) || stateDir(root, false) != nil {
		return p, "", ErrScope
	}
	d := filepath.Join(root, id)
	if strictDir(d) != nil || read(filepath.Join(d, "plan.json"), 8192, &p) != nil || p.TaskID != id || p.Scope != scope(p) || p.Case != Case || p.Model != Model || p.Revision != Revision || p.Base != Base || p.Runtime != sourceID() || p.Created < 1 {
		return p, "", ErrScope
	}
	return p, d, nil
}
func entry(a Attempt, p Plan) bool {
	return a.Scope == p.Scope && a.TaskID == p.TaskID && isID(a.RunID, 32) && a.Job == "orbitrun-colab-job-"+a.RunID && a.Start >= p.Created
}

type localResult struct {
	Returned bool `json:"inference_returned"`
	Reserved bool `json:"reservation_issued"`
	Calls    *int `json:"provider_calls_attempted"`

	Schema, Classification, Status string
	Task                           string `json:"task_id"`
	Run                            string `json:"run_id"`
	Scope                          string `json:"scope"`
	Model                          string `json:"model_id"`
	Rev                            string `json:"model_revision"`
	Raw                            string `json:"raw_sha256"`
	Dir                            string `json:"fixture_repo"`
	Native                         bool   `json:"native_A_pass"`
	Provider                       struct {
		Model, Revision, GPU string
		Backend              string `json:"inference_provider"`
		Offline              bool   `json:"offline"`
		Network              string `json:"network"`
		Device               string `json:"device"`
		DeviceID             *int   `json:"cuda_device"`
		Dtype                string `json:"dtype"`
		GenerationCalls      int    `json:"generation_calls"`
		Pins                 string `json:"pins_sha256"`
		P                    int    `json:"prompt_tokens"`
		O                    int    `json:"output_tokens"`
		Params               bool   `json:"all_parameters_cuda0"`
		Buffers              bool   `json:"all_buffers_cuda0"`
		IO                   bool   `json:"input_output_cuda0"`
		Finish               string `json:"finish_reason"`
	} `json:"in_process_generation"`
	Case struct {
		Status        string
		Passed, Total int
		Red           *int     `json:"red_exit"`
		Green         *int     `json:"green_exit"`
		GreenRan      bool     `json:"green_ran"`
		RedOut        string   `json:"red_output"`
		GreenOut      string   `json:"green_output"`
		Changed       []string `json:"changed_files"`
		Diff          string
		Base          string `json:"base_commit"`
		Before        string `json:"before_sha256"`
		After         string `json:"after_sha256"`
		Raw           string `json:"raw_sha256"`
	} `json:"case_result"`
}

func boundedArtifact(job string, p Plan, a Attempt) (Report, error) {
	r := Report{Plan: p, RunID: a.RunID, Started: a.Start, State: "outcome-unknown-no-replay"}
	if strictDir(job) != nil {
		return r, ErrScope
	}
	raw, e := regular(filepath.Join(job, "evidence.json"), 180000)
	if e != nil {
		return r, e
	}
	var v localResult
	if decode(raw, 180000, &v) != nil || v.Task != p.TaskID || v.Run != a.RunID || v.Scope != p.Scope || v.Schema != "orbitrun.product-python-evidence/v2" || v.Classification != "product-local-python-fixture-not-original-go-A" || v.Native || v.Model != Model || v.Rev != Revision {
		return r, ErrScope
	}
	r.Artifact = digest(raw)
	r.WorkerDirectory = job
	switch v.Status {
	case "blocked-before-generation":
		if v.Reserved || v.Returned || v.Calls == nil || *v.Calls != 0 {
			return r, ErrScope
		}
		r.State = "blocked-before-generation"
		return r, nil
	case "blocked-after-fence-no-retry":
		r.State = "fenced-uncertain-no-replay"
		return r, nil
	case "model-proposal-did-not-pass", "isolated-case-passed-not-native-A":
	default:
		return r, ErrScope
	}
	pr, c := v.Provider, v.Case
	if !v.Returned || !v.Reserved || v.Calls == nil || *v.Calls != 1 || pr.GenerationCalls != 1 || !pr.Offline || pr.Backend != "local_transformers" || pr.Network != "seccomp_no_socket" || pr.Device != "cuda:0" || pr.DeviceID == nil || *pr.DeviceID != 0 || pr.Dtype != "torch.float16" || pr.Finish != "eos" || pr.Model != Model || pr.Revision != Revision || pr.Pins != Pins || pr.P < 1 || pr.P > 2048 || pr.O < 1 || pr.O > 1024 || !pr.IO || !pr.Params || !pr.Buffers || !slices.Contains([]string{"Tesla T4", "NVIDIA T4", "NVIDIA Tesla T4"}, pr.GPU) || !isID(v.Raw, 64) || c.Raw != v.Raw || c.Base != Base || c.Before != Before || c.Red == nil || *c.Red != 1 || !strings.Contains(c.RedOut, "test_overlap: FAIL") {
		return r, ErrScope
	}
	rel := strings.Split(v.Dir, "/")
	if len(rel) != 2 || !strings.HasPrefix(rel[0], "orbitrun-a-") || len(rel[0]) > 96 || rel[1] != "case-a" || !filepath.IsLocal(v.Dir) || filepath.ToSlash(filepath.Clean(v.Dir)) != v.Dir {
		return r, ErrScope
	}
	repo := filepath.Join(job, filepath.FromSlash(v.Dir))
	physical, e := filepath.EvalSymlinks(repo)
	if e != nil || repo != physical {
		return r, ErrScope
	}
	b, e := regular(filepath.Join(repo, "elapsed.py"), 131072)
	if e != nil || c.After != digest(b) {
		return r, ErrScope
	}
	for n, h := range PythonFixedFiles {
		fb, fe := regular(filepath.Join(repo, n), 64<<10)
		if fe != nil || digest(fb) != h {
			return r, ErrScope
		}
	}
	r.ProviderReturned = true
	r.Fixture = v.Dir
	r.Passed = c.Passed
	r.Total = c.Total
	if v.Status == "model-proposal-did-not-pass" {
		if c.Status == "passed" {
			return r, ErrScope
		}
		if len(c.Changed) > 0 {
			if !slices.Equal(c.Changed, []string{"elapsed.py"}) || c.After == Before || !strings.HasPrefix(c.Diff, "diff --git a/elapsed.py b/elapsed.py\n") || strings.Count(c.Diff, "diff --git ") != 1 {
				return r, ErrScope
			}
			r.Changed = []string{"elapsed.py"}
		} else if c.After != Before || c.Diff != "" {
			return r, ErrScope
		}
		r.State = "local-proposal-rejected"
		return r, nil
	}
	if c.Status != "passed" || c.Passed != 24 || c.Total != 24 || !c.GreenRan || c.Green == nil || *c.Green != 0 || (!strings.Contains(c.GreenOut, "test_overlap: PASS") || !strings.Contains(c.GreenOut, "OK 24/24")) || c.After == Before || !slices.Equal(c.Changed, []string{"elapsed.py"}) || !strings.HasPrefix(c.Diff, "diff --git a/elapsed.py b/elapsed.py\n") || strings.Count(c.Diff, "diff --git ") != 1 {
		return r, ErrScope
	}
	rb, e := regular(filepath.Join(job, "accepted-program.json"), 16384)
	if e != nil || digest(rb) != v.Raw {
		return r, ErrScope
	}
	db, e := regular(filepath.Join(job, "candidate.diff"), 131072)
	if e != nil || !bytes.Equal(db, []byte(c.Diff)) {
		return r, ErrScope
	}
	r.State = "local-synthetic-case-passed-not-codex"
	r.Changed = []string{"elapsed.py"}
	return r, nil
}

type endInfo struct {
	Run      string
	Scope    string
	Ended    int64
	Evidence string
}

func statusIn(root, id string) (Report, error) {
	p, d, e := load(root, id)
	if e != nil {
		return Report{}, e
	}
	r := Report{Plan: p, State: "planned-no-run"}
	var a Attempt
	e = read(filepath.Join(d, "attempt.json"), 8192, &a)
	if os.IsNotExist(e) {
		if _, e = os.Lstat(filepath.Join(d, "terminal.json")); !os.IsNotExist(e) {
			return r, ErrScope
		}
		return r, nil
	}
	if e != nil || !entry(a, p) {
		return r, ErrScope
	}
	r.RunID = a.RunID
	r.Started = a.Start
	r.State = "reserved-no-terminal-evidence-no-replay"
	var t endInfo
	e = read(filepath.Join(d, "terminal.json"), 8192, &t)
	if os.IsNotExist(e) {
		return r, nil
	}
	if e != nil || t.Run != a.RunID || t.Scope != p.Scope || !isID(t.Evidence, 64) || t.Ended < a.Start {
		return r, ErrScope
	}
	r2, e := boundedArtifact(filepath.Join("/tmp", a.Job), p, a)
	if e != nil || r2.Artifact != t.Evidence {
		return r, ErrScope
	}
	r2.End = t.Ended
	return r2, nil
}

type host interface {
	preflight() error
	execute(context.Context, string, Plan, Attempt) error
}

func runIn(ctx context.Context, root, idArg, scopeArg string, h host) (Report, error) {
	p, d, e := load(root, idArg)
	if e != nil {
		return Report{}, e
	}
	r := Report{Plan: p, State: "not-started"}
	if p.Scope != scopeArg || ctx == nil || ctx.Err() != nil {
		return r, ErrScope
	}
	if _, e = os.Lstat(filepath.Join(d, "attempt.json")); !os.IsNotExist(e) {
		return r, ErrReplay
	}
	if _, te := os.Lstat(filepath.Join(d, "terminal.json")); !os.IsNotExist(te) {
		return r, ErrScope
	}
	if e = h.preflight(); e != nil {
		return r, e
	}
	rid, e := id()
	if e != nil {
		return r, e
	}
	a := Attempt{TaskID: p.TaskID, RunID: rid, Scope: p.Scope, Job: "orbitrun-colab-job-" + rid, Start: time.Now().UnixMilli()}
	job := filepath.Join("/tmp", a.Job)
	if e = os.Mkdir(job, 0700); e != nil {
		return r, e
	}
	for _, n := range Names {
		b, e := sources.ReadFile("runtime/" + n)
		if e != nil {
			return r, e
		}
		if e = once(filepath.Join(job, n), b); e != nil {
			return r, e
		}
	}
	if e = put(filepath.Join(d, "attempt.json"), a); e != nil {
		if os.IsExist(e) {
			return r, ErrReplay
		}
		return r, e
	}
	runctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	hostErr := h.execute(runctx, job, p, a)
	out, e := boundedArtifact(job, p, a)
	if e != nil {
		return out, errors.Join(errors.New("no verified terminal result; do not resubmit"), hostErr)
	}
	if out.State == "local-synthetic-case-passed-not-codex" && hostErr != nil {
		return r, ErrScope
	}
	end := endInfo{a.RunID, p.Scope, time.Now().UnixMilli(), out.Artifact}
	if e = put(filepath.Join(d, "terminal.json"), end); e != nil {
		return out, e
	}
	out.End = end.Ended
	if out.State != "local-synthetic-case-passed-not-codex" {
		return out, errors.New(out.State)
	}
	return out, nil
}

type native struct{}

func python() string {
	for _, path := range []string{"/usr/local/bin/python3", "/usr/bin/python3"} {
		f, e := filepath.EvalSymlinks(path)
		if e != nil || (!strings.HasPrefix(f, "/usr/local/bin/") && !strings.HasPrefix(f, "/usr/bin/")) {
			continue
		}
		s, e := os.Stat(f)
		if e != nil || !s.Mode().IsRegular() || s.Mode().Perm()&0022 != 0 || s.Mode().Perm()&0111 == 0 {
			continue
		}
		u, _ := s.Sys().(*syscall.Stat_t)
		if u != nil && u.Uid == 0 {
			return f
		}
	}
	return ""
}
func (native) preflight() error {
	p, e := filepath.EvalSymlinks("/content")
	if e != nil || p != "/content" || python() == "" {
		return ErrHost
	}
	for _, n := range []string{"COLAB_RELEASE_TAG", "COLAB_BACKEND_VERSION", "COLAB_GPU"} {
		if v := safeMarker(os.Getenv(n)); v != "" {
			return nil
		}
	}
	return ErrHost
}
func safeMarker(v string) string {
	if len(v) > 80 {
		return ""
	}
	for _, x := range v {
		if !(x >= 'a' && x <= 'z' || x >= 'A' && x <= 'Z' || x >= '0' && x <= '9' || strings.ContainsRune("_.-", x)) {
			return ""
		}
	}
	return v
}
func (native) execute(ctx context.Context, job string, p Plan, a Attempt) error {
	if strictDir(job) != nil || !entry(a, p) {
		return ErrScope
	}
	py := python()
	if py == "" {
		return ErrHost
	}
	home := filepath.Join(job, "private-home")
	if e := os.Mkdir(home, 0700); e != nil {
		return ErrScope
	}
	cmd := exec.CommandContext(ctx, py, "-I", "-B", filepath.Join(job, "cell_main.py"), job)
	cmd.Dir = job
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/local/go/bin:/usr/local/cuda/bin:/usr/local/nvidia/bin:/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HF_HOME=" + filepath.Join(home, "hf"), "XDG_CACHE_HOME=" + filepath.Join(home, "cache"), "HF_HUB_OFFLINE=1", "HF_HUB_DISABLE_TELEMETRY=1", "HF_HUB_DISABLE_IMPLICIT_TOKEN=1", "TRANSFORMERS_OFFLINE=1", "DO_NOT_TRACK=1", "CUDA_VISIBLE_DEVICES=0", "TOKENIZERS_PARALLELISM=false", "GOTOOLCHAIN=local", "GOWORK=off", "GOENV=off", "GOPROXY=off", "GOSUMDB=off", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "ORBITRUN_CHECKED_FREE_T4=yes", "ORBITRUN_PRODUCT_TASK_ID=" + p.TaskID, "ORBITRUN_PRODUCT_RUN_ID=" + a.RunID, "ORBITRUN_PRODUCT_SCOPE=" + p.Scope, "LD_LIBRARY_PATH=/usr/local/nvidia/lib64:/usr/local/cuda/lib64:/usr/lib/x86_64-linux-gnu"}
	for _, k := range []string{"COLAB_RELEASE_TAG", "COLAB_BACKEND_VERSION", "COLAB_GPU"} {
		if v := safeMarker(os.Getenv(k)); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		e := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if e == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return e
	}
	cmd.WaitDelay = 4 * time.Second
	if e := cmd.Run(); e != nil {
		return fmt.Errorf("private local worker returned no success: %w", e)
	}
	return nil
}
func platformPlan() (Plan, error)              { return planIn(rootDir()) }
func platformStatus(id string) (Report, error) { return statusIn(rootDir(), id) }
func platformRun(ctx context.Context, id, sc string) (Report, error) {
	return runIn(ctx, rootDir(), id, sc, native{})
}
