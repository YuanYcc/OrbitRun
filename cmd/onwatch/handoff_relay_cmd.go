// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
)

const relayHelp = `Usage: onwatch handoff relay <command> [options]

  example --fixture                     Print a synthetic specification; writes no state.
  draft --file PATH                     Prepare a local draft from a JSON specification.
  status --id ID                        Read persisted relay state.
  approve --id ID --role source|destination --digest SHA256
                                        Confirm that exact, current role-specific decision.
  allow-auto-api --id ID --digest SHA256
                                        Grant separate exact-pair automatic API opt-in.
  edit-rules --id ID --file PATH        Update explicit typed rules; prior approvals become stale.
  preview --id ID                       Inspect actual available evidence without dispatching.
  dry-run --id ID --event PATH          Evaluate hypothetical JSON facts; never starts a run.
  render --id ID --format text|markdown|json
                                        Export the saved, reviewed report to standard output.
  checkpoint-save --id ID --workspace ABS_GIT_ROOT --notes PATH
                                        Save private local Git/task evidence, without transmitting it.
  checkpoint-check --id ID --workspace ABS_GIT_ROOT --digest SHA256
                                        Recheck the same ledger, checkout and bytes. Never launches.
  checkpoint-inspect --id ID --workspace ABS_GIT_ROOT --digest SHA256
                                        Explicitly show verified private local notes, grant and file facts.
  run --id ID                           Advance or reconcile once, without automatic replay.
  watch --id ID --timeout 30s           Observe a known running task, at most 15m.
  cancel --id ID                        Cancel a relay that has not already started.

All commands except example require --state-dir PATH: an existing, owned private local directory.
--fixture is intentionally opt-in, synthetic, uses a separate database, and never contacts a provider.
No real provider route is registered with this CLI.
`

type relayArgs struct {
	command string
	fixture bool
	values  map[string]string
}

var relayIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
var relayDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var relayOptions = map[string][]string{
	"example":            {},
	"draft":              {"file"},
	"checkpoint-save":    {"id", "workspace", "notes"},
	"checkpoint-check":   {"id", "workspace", "digest"},
	"checkpoint-inspect": {"id", "workspace", "digest"},
	"status":             {"id"},
	"approve":            {"id", "role", "digest"},
	"edit-rules":         {"id", "file"},
	"allow-auto-api":     {"id", "digest"},
	"preview":            {"id"},
	"dry-run":            {"id", "event"},
	"render":             {"id", "format"},
	"run":                {"id"},
	"watch":              {"id", "timeout"},
	"cancel":             {"id"},
}

func relayParse(args []string) (relayArgs, error) {
	var parsed relayArgs
	if len(args) == 0 {
		return parsed, errors.New("handoff relay: choose a command; see --help")
	}
	cmd := args[0]
	opts, ok := relayOptions[cmd]
	if !ok {
		return parsed, errors.New("handoff relay: unknown command; see --help")
	}
	allowed := map[string]bool{"fixture": true}
	if cmd != "example" {
		allowed["state-dir"] = true
	}
	for _, k := range opts {
		allowed[k] = true
	}
	parsed = relayArgs{command: cmd, values: make(map[string]string)}
	for i := 1; i < len(args); i++ {
		k, ok := strings.CutPrefix(args[i], "--")
		if !ok || !allowed[k] {
			return parsed, errors.New("handoff relay: unexpected or unsupported option; see --help")
		}
		if _, present := parsed.values[k]; present {
			return parsed, errors.New("handoff relay: repeated option")
		}
		if k == "fixture" {
			parsed.fixture = true
			parsed.values[k] = "true"
			continue
		}
		if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
			return parsed, fmt.Errorf("handoff relay: --%s requires a value", k)
		}
		i++
		parsed.values[k] = args[i]
	}
	if cmd == "example" && !parsed.fixture {
		return parsed, errors.New("handoff relay: example requires --fixture")
	}
	if cmd != "example" && parsed.values["state-dir"] == "" {
		return parsed, errors.New("handoff relay: --state-dir is required")
	}
	for _, k := range opts {
		if parsed.values[k] == "" {
			return parsed, fmt.Errorf("handoff relay: --%s is required", k)
		}
	}
	if id := parsed.values["id"]; id != "" && !relayIDPattern.MatchString(id) {
		return parsed, errors.New("handoff relay: invalid --id")
	}
	if cmd == "approve" && ((parsed.values["role"] != "source" && parsed.values["role"] != "destination") || !relayDigestPattern.MatchString(parsed.values["digest"])) {
		return parsed, errors.New("handoff relay: require source|destination and a lowercase SHA-256 digest")
	}
	if cmd == "allow-auto-api" && !relayDigestPattern.MatchString(parsed.values["digest"]) {
		return parsed, errors.New("handoff relay: require the exact lowercase API permission digest")
	}
	if strings.HasPrefix(cmd, "checkpoint-") {
		if !filepath.IsAbs(parsed.values["workspace"]) || (cmd != "checkpoint-save" && !relayDigestPattern.MatchString(parsed.values["digest"])) {
			return parsed, errors.New("handoff relay: checkpoint requires an absolute Git root and, for reads, an exact digest")
		}
	}
	if cmd == "watch" {
		deadline, e := time.ParseDuration(parsed.values["timeout"])
		if e != nil || deadline < 2*time.Second || deadline > 15*time.Minute {
			return parsed, errors.New("handoff relay: watch timeout must be between 2s and 15m")
		}
	}
	if cmd == "render" && parsed.values["format"] != "text" && parsed.values["format"] != "markdown" && parsed.values["format"] != "json" {
		return parsed, errors.New("handoff relay: --format must be text, markdown, or json")
	}
	return parsed, nil
}

const relayInputLimit = 64 << 10

func relayReadJSON(path string, value any) error {
	if !filepath.IsLocal(path) && !filepath.IsAbs(path) {
		return errors.New("handoff relay: input must be a local file path")
	}
	if strings.Contains(path, "://") || strings.HasPrefix(path, "//") || strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, `\\?\`) {
		return errors.New("handoff relay: input must be a local file path")
	}
	entry, e := os.Lstat(path)
	if e != nil || !entry.Mode().IsRegular() || entry.Size() > relayInputLimit {
		return errors.New("handoff relay: input must be an existing bounded, regular JSON file, not a symlink")
	}
	input, e := os.Open(path)
	if e != nil {
		return errors.New("handoff relay: could not open JSON input")
	}
	defer input.Close()
	st, e := input.Stat()
	if e != nil || !os.SameFile(st, entry) || !st.Mode().IsRegular() {
		return errors.New("handoff relay: input changed before reading")
	}
	body, e := io.ReadAll(io.LimitReader(input, relayInputLimit+1))
	if e != nil || !dispatchadapter.UnambiguousObject(body, relayInputLimit) {
		return errors.New("handoff relay: ambiguous, invalid or oversized JSON input")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(value) != nil {
		return errors.New("handoff relay: JSON fields do not match this command")
	}
	return nil
}

var relayOpenStateDir = localstore.OpenDir
var relayOpenDB = localstore.OpenDB

func relayWatch(ctx context.Context, id string, run func(context.Context, string) (continuation.View, error), deadline, interval time.Duration) (continuation.View, error) {
	ctx, stop := context.WithTimeout(ctx, deadline)
	defer stop()
	var last continuation.View
	for {
		if err := ctx.Err(); err != nil {
			return last, err
		}
		view, err := run(ctx, id)
		if view.ID != "" {
			last = view
		}
		// Only the acknowledged running phase can be revisited. Every error
		// (including uncertain result, unavailable limits, or conflict) stops.
		if err != nil || view.Phase != "running" {
			return last, err
		}
		delay := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			delay.Stop()
			return last, ctx.Err()
		case <-delay.C:
		}
	}
}
func runHandoffRelay(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return relayCommand(ctx, args, os.Stdout)
}

func relayCommand(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
		_, e := io.WriteString(out, relayHelp)
		return e
	}
	opt, e := relayParse(args)
	if e != nil {
		return e
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if opt.command == "example" {
		return encoder.Encode(continuation.Example(time.Now().UTC()))
	}
	var spec continuation.Spec
	var rules continuation.Rules
	var event continuation.Facts
	var notes continuation.WorkNotes
	switch opt.command {
	case "checkpoint-save":
		e = relayReadJSON(opt.values["notes"], &notes)
	case "draft":
		e = relayReadJSON(opt.values["file"], &spec)
	case "edit-rules":
		e = relayReadJSON(opt.values["file"], &rules)
	case "dry-run":
		e = relayReadJSON(opt.values["event"], &event)
	}
	if e != nil {
		return e
	}
	if opt.command == "draft" {
		expected := "provider"
		if opt.fixture {
			expected = "fixture"
		}
		if string(spec.Mode) != expected {
			return errors.New("handoff relay: specification mode does not match the explicit CLI mode")
		}
	}
	root, dir, e := relayOpenStateDir(opt.values["state-dir"])
	if e != nil {
		return e
	}
	defer root.Close()
	name := "relay.sqlite3"
	if opt.fixture {
		name = "fixture-relay.sqlite3"
	}
	db, e := relayOpenDB(ctx, root, dir, name, opt.command == "draft")
	if e != nil {
		return e
	}
	defer db.Close()

	var broker continuation.Broker
	// A filename is not a trustworthy declaration of mode. Also check the
	// immutable draft, even when an operator deliberately points the CLI at a
	// different private DB directory. Read-only and denied runs need no broker.
	var before continuation.View
	if opt.command != "draft" {
		local, er := continuation.New(ctx, db, nil)
		if er != nil {
			return er
		}
		before, er = local.Read(ctx, opt.values["id"])
		if er != nil {
			return er
		}
		expected := "provider"
		if opt.fixture {
			expected = "fixture"
		}
		if before.Mode != expected {
			return errors.New("handoff relay: stored plan does not match the explicit mode")
		}
	}
	active := before.RunID != "" && before.Phase != "completed" && before.Phase != "failed" && before.Phase != "cancelled" && before.Phase != "verifying"
	action := opt.command == "run" || opt.command == "watch"
	create := opt.fixture && action && before.RunID == "" && before.SourceApproved && before.DestinationApproved && before.APIAllowed && !before.CancelRequested && before.Plan.ExpiresAt.After(time.Now())
	if opt.fixture && (create || active && (action || opt.command == "cancel")) {
		provider, er := relayOpenDB(ctx, root, dir, "fixture-provider.sqlite3", create)
		if er != nil {
			// Do not recreate a missing provider ledger. Cancellation still persists a
			// revocation; Run with no broker records uncertainty, not an inferred stop.
			if create {
				return er
			}
		} else {
			defer provider.Close()
			broker, er = continuation.NewFixture(ctx, provider)
			if er != nil {
				return er
			}
		}
	}
	service, e := continuation.New(ctx, db, broker)
	if e != nil {
		return e
	}
	id := opt.values["id"]
	var value any
	switch opt.command {
	case "checkpoint-save", "checkpoint-check", "checkpoint-inspect":
		git, er := exec.LookPath("git")
		if er != nil || !filepath.IsAbs(git) {
			return errors.New("handoff relay: local Git executable unavailable")
		}
		if opt.command == "checkpoint-save" {
			value, e = service.SaveWorkCheckpoint(ctx, id, git, opt.values["workspace"], notes)
		} else {
			r, err := service.CheckWorkCheckpoint(ctx, id, opt.values["digest"], git, opt.values["workspace"])
			e = err
			if opt.command == "checkpoint-inspect" && err == nil {
				value = r
			} else {
				value = r.WorkSummary
			}
			if err != nil {
				if writeErr := encoder.Encode(value); writeErr != nil {
					return errors.Join(err, writeErr)
				}
				return err
			}
		}
	case "draft":
		value, e = service.Draft(ctx, spec)
	case "status":
		value, e = service.Read(ctx, id)
	case "approve":
		value, e = service.Approve(ctx, id, opt.values["role"], opt.values["digest"])
	case "allow-auto-api":
		value, e = service.AllowAutoAPI(ctx, id, opt.values["digest"])
	case "edit-rules":
		value, e = service.EditRules(ctx, id, rules)
	case "preview":
		value, e = service.Preview(ctx, id)
	case "dry-run":
		value, e = service.DryRun(ctx, id, event)
	case "run":
		value, e = service.Run(ctx, id)
	case "watch":
		limit, _ := time.ParseDuration(opt.values["timeout"])
		value, e = relayWatch(ctx, id, service.Run, limit, 2*time.Second)
	case "cancel":
		value, e = service.Cancel(ctx, id)
	case "render":
		var result []byte
		result, e = service.Render(ctx, id, opt.values["format"])
		if e != nil {
			return e
		}
		// The exact bytes are portable and checksum-checked independently.
		n, e := out.Write(result)
		if e == nil && n != len(result) {
			e = io.ErrShortWrite
		}
		return e
	}
	if e != nil {
		if v, ok := value.(continuation.View); ok && v.ID != "" {
			if writeErr := encoder.Encode(v); writeErr != nil {
				return errors.Join(e, writeErr)
			}
		}
		return e
	}
	return encoder.Encode(value)
}
