// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/continuation"
	"github.com/onllm-dev/onwatch/v2/internal/continuation/localstore"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
)

type relay142Input struct {
	NativeRun string              `json:"nativeRun,omitempty"`
	Action    string              `json:"action"`
	ID        string              `json:"id"`
	Digest    string              `json:"digest"`
	Format    string              `json:"format"`
	Spec      *continuation.Spec  `json:"spec"`
	Rules     *continuation.Rules `json:"rules"`
	Event     *continuation.Facts `json:"event"`
}

func parseRelay142(r *http.Request, w http.ResponseWriter) (relay142Input, bool) {
	var in relay142Input
	const limit = 52 << 10
	if r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-OrbitRun-Relay") != "1" || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		return in, false
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if e != nil || !dispatchadapter.UnambiguousObject(raw, limit) {
		return in, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil {
		return in, false
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &fields) != nil {
		return in, false
	}
	var required []string
	switch in.Action {
	case "draft":
		required = []string{"spec"}
		if in.Spec == nil || (in.Spec.Mode != "fixture" && in.Spec.Mode != "provider") {
			return in, false
		}
	case "edit-rules":
		required = []string{"id", "rules"}
		if in.Rules == nil {
			return in, false
		}
	case "dry-run":
		required = []string{"id", "event"}
		if in.Event == nil {
			return in, false
		}
	case "b-source-checkpoint":
		required = []string{"id", "nativeRun"}
		if len(in.NativeRun) != 32 {
			return in, false
		}
	case "source", "destination", "allow-auto-api":
		required = []string{"id", "digest"}
	case "preview", "status", "run", "cancel", "b-receipt-check":
		required = []string{"id"}
	case "render":
		required = []string{"id", "format"}
		if in.Format != "json" && in.Format != "text" && in.Format != "markdown" {
			return in, false
		}
	default:
		return in, false
	}
	required = append(required, "action")
	if len(required) != len(fields) {
		return in, false
	}
	for _, f := range required {
		if _, ok := fields[f]; !ok {
			return in, false
		}
	}
	if in.Action != "draft" && len(in.ID) != 32 {
		return in, false
	}
	return in, true
}

// Relay142 is registered in the authenticated app, never in public/menubar
// exceptions. No transport, credential, real provider or user path is accepted.
func (h *Handler) Relay142(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.nativeDispatchLocal(r) {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet {
		// Pure discovery: no reads of profile/route credentials or private DB files.
		respondJSON(w, 200, map[string]any{"fixtureExample": continuation.Example(time.Now().UTC()), "providerAvailable": false})
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	in, ok := parseRelay142(r, w)
	if !ok {
		respondError(w, 400, "invalid_desktop_relay_request")
		return
	}
	if h.store == nil || h.store.Path() == "" || h.store.Path() == ":memory:" {
		respondError(w, 503, "private_state_unavailable")
		return
	}
	p, e := filepath.Abs(h.store.Path())
	if e != nil {
		respondError(w, 503, "private_state_unavailable")
		return
	}
	// The simulation broker stays in a separate private directory. The
	// desktop task state and account leases use the shared app ledger.
	dir := p + ".relay142"
	if in.Action == "draft" {
		if er := localstore.MkdirPrivate(dir); er != nil && !errors.Is(er, fs.ErrExist) {
			respondError(w, 503, "private_state_unavailable")
			return
		}
	}
	root, abs, e := localstore.OpenDir(dir)
	if e != nil {
		slog.Debug("relay state unavailable", "reason", e.Error())
		respondError(w, 409, "private_state_unavailable_or_draft_first")
		return
	}
	defer root.Close()
	ctx := r.Context()
	ledgerRoot, ledgerDir, e := localstore.OpenDir(filepath.Dir(p))
	if e != nil {
		respondError(w, 409, "private_dispatch_ledger_unavailable")
		return
	}
	defer ledgerRoot.Close()
	db, e := localstore.OpenDesktopLedger(ctx, ledgerRoot, ledgerDir, filepath.Base(p)+".dispatch.sqlite", in.Action == "draft")
	if e != nil {
		if in.Action == "draft" {
			slog.Warn("private dispatch ledger unavailable", "reason", e.Error())
		}
		respondError(w, 409, "private_dispatch_ledger_unavailable_or_draft_first")
		return
	}
	defer db.Close()
	svc, e := continuation.New(ctx, db, nil)
	if e != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	if in.Action == "run" || in.Action == "cancel" {
		before, err := svc.Read(ctx, in.ID)
		if err != nil {
			respondError(w, 404, "unknown_relay")
			return
		}
		canStart := in.Action == "run" && before.Mode == "fixture" && before.SourceApproved && before.DestinationApproved && before.APIAllowed && !before.CancelRequested && before.Plan.ExpiresAt.After(time.Now())
		// Cancel before any claim and read-only/dry-run operations never create
		// even a fixture provider database. Existing runs can only be reconciled.
		if before.Mode == "fixture" && (canStart || before.RunID != "") {
			provider, er := localstore.OpenDB(ctx, root, abs, "fixture-provider.sqlite3", canStart && before.RunID == "")
			if er == nil {
				defer provider.Close()
				broker, er := continuation.NewFixture(ctx, provider)
				if er != nil {
					respondError(w, 503, "fixture_store_unavailable")
					return
				}
				svc, er = continuation.New(ctx, db, broker)
				if er != nil {
					respondError(w, 503, "storage_unavailable")
					return
				}
			} else if in.Action != "cancel" {
				respondError(w, 409, "fixture_store_unavailable_no_replay")
				return
			}
		}
	}
	var v continuation.View
	var out = map[string]any{}
	switch in.Action {
	case "draft":
		if in.Spec.SourceTaskID != "" {
			// Never trust a client to assert a queue task belongs to a provider
			// identity. Read the existing local task; do not import its prompt,
			// open a provider route, or reuse that task's authorization.
			d, er := dispatchapp.New(ctx, db, nil)
			if er == nil {
				var source dispatchapp.Task
				source, er = d.Read(ctx, in.Spec.SourceTaskID)
				if er == nil && (in.Spec.Source.Platform != string(source.Choice.Platform) || in.Spec.Source.Account != source.Choice.Account ||
					in.Spec.Source.Model != source.Choice.Model || in.Spec.Workspace != source.Choice.Workspace) {
					er = continuation.ErrInput
				}
			}
			if er != nil {
				respondError(w, 400, "source_task_mismatch")
				return
			}
		}
		v, e = svc.Draft(ctx, *in.Spec)
	case "edit-rules":
		v, e = svc.EditRules(ctx, in.ID, *in.Rules)
	case "b-receipt-check":
		// No credential or remote lookup. Browser request contains only the linked relay ID.
		var reader continuation.B3LocalReceiptReader
		if slot := h.dispatchNative.Load(); slot != nil {
			reader, _ = slot.resolver.(continuation.B3LocalReceiptReader)
		}
		// Manifest detection is separate from receipt verification and never
		// starts DSH or reads a profile. It cannot change maySend/taskPassed.
		if h.dshManager != nil {
			state, version := h.dshManager.Installed()
			out["dshInstall"] = map[string]string{"state": state, "version": version}
		}
		var b continuation.B3ReceiptCheck
		b, e = svc.CheckB3Receipt(ctx, in.ID, reader)
		out["bReceipt"] = b
	case "b-source-checkpoint":
		// The browser supplies only exact task/run references; its process/receipt,
		// paths, endpoint claims and status booleans are never accepted.
		git, er := exec.LookPath("git")
		if er != nil || !filepath.IsAbs(git) {
			out["error"] = "local_git_unavailable"
			respondJSON(w, 409, out)
			return
		}
		var resolver dispatchapp.Resolver
		if slot := h.dispatchNative.Load(); slot != nil {
			resolver = slot.resolver
		}
		var b continuation.BSourceCheck
		b, e = svc.PinBSource(ctx, in.ID, in.NativeRun, git, resolver)
		out["bSource"] = b
	case "status":
		v, e = svc.Read(ctx, in.ID)
	case "source", "destination":
		v, e = svc.Approve(ctx, in.ID, in.Action, in.Digest)
	case "allow-auto-api":
		v, e = svc.AllowAutoAPI(ctx, in.ID, in.Digest)
	case "run":
		v, e = svc.Run(ctx, in.ID)
	case "cancel":
		v, e = svc.Cancel(ctx, in.ID)
	case "preview", "dry-run":
		var p continuation.Preview
		if in.Action == "preview" {
			p, e = svc.Preview(ctx, in.ID)
		} else {
			p, e = svc.DryRun(ctx, in.ID, *in.Event)
		}
		if e == nil {
			out["preview"] = p
		}
	case "render":
		var b []byte
		b, e = svc.Render(ctx, in.ID, in.Format)
		if e == nil {
			out["rendered"] = string(b)
		}
	}
	if v.ID != "" {
		out["view"] = v
	}
	code := 200
	if e != nil {
		code = 409
		reason := "relay_not_advanced"
		switch {
		case errors.Is(e, continuation.ErrInput):
			code, reason = 400, "invalid_plan_rule_or_evidence"
		case errors.Is(e, continuation.ErrApproval):
			reason = "scoped_permission_missing_or_stale"
		case errors.Is(e, continuation.ErrBlocked):
			reason = "contract_or_budget_blocked"
		case errors.Is(e, continuation.ErrUncertain):
			reason = "unconfirmed_never_replay"
		case errors.Is(e, sql.ErrNoRows):
			code, reason = 404, "unknown_relay"
		}
		out["error"] = reason
	}
	respondJSON(w, code, out)
}
