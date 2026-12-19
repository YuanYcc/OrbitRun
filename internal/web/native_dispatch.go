// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/codexprobe"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchflow"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchqueue"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"html/template"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// The trusted desktop host may install an account-verified provider registry.
// There is intentionally no HTTP endpoint for assigning it or submitting fake telemetry.
type nativeDispatchRegistry struct {
	atomic.Pointer[nativeWorkbench]
}
type nativeWorkbench struct{ resolver dispatchapp.Resolver }

func (h *Handler) SetNativeDispatchResolver(r dispatchapp.Resolver) {
	h.dispatchNative.Store(&nativeWorkbench{r})
}
func (h *Handler) nativeDispatchLocal(r *http.Request) bool {
	if !h.desktopUI || !isLoopbackRequest(r) {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
func (h *Handler) NativeDispatchPage(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) {
		http.NotFound(w, r)
		return
	}
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data := map[string]interface{}{"BasePath": h.getBasePath(), "DesktopLanguage": h.desktopLanguage()}
	h.firstPaint(data, r)
	if e := dispatchPage.ExecuteTemplate(w, "dispatch.html", data); e != nil {
		http.Error(w, "could not render", 500)
	}
}

var dispatchPage = template.Must(template.New("queue-workbench").Funcs(template.FuncMap{"dispatchVersion": dispatchVersion}).ParseFS(templatesFS, "templates/dispatch.html"))

type dispatchInput struct {
	CodingEffort        string             `json:"codingEffort,omitempty"`
	CodingScope         string             `json:"codingScope,omitempty"`
	NativeRun           string             `json:"nativeRun,omitempty"`
	Priority            *int               `json:"priority,omitempty"`
	DependsOn           []string           `json:"dependsOn,omitempty"`
	ExpectedReplyDigest string             `json:"expectedReplyDigest"`
	Action              string             `json:"action"`
	ID                  string             `json:"id"`
	Revision            int64              `json:"revision"`
	Choice              dispatchapp.Choice `json:"choice"`
	Text                string             `json:"text"`
	Reviewed            bool               `json:"reviewed"`
}

// Reject ambiguous payloads BEFORE interpreting consent, paths, or exact targets.
func readDispatchInput(w http.ResponseWriter, r *http.Request, v *dispatchInput) bool {
	const limit = 22 << 10
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || !dispatchadapter.UnambiguousObject(body, limit) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil
}
func (h *Handler) NativeDispatch(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" && r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	var in dispatchInput
	var notice noticeRequest
	_, noticeRoute := r.Context().Value(noticeRouteKey{}).(bool)
	if r.Method == "POST" {
		// The authenticated desktop window is served by StartDesktop on a pre-bound loopback
		// listener. Normal servers, forwarded requests, off-origin form posts and requests
		// that attempt to supply transport/limits/native evidence are never accepted.
		if r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Requested-With") != "OrbitRun-Dispatch" || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" || (!noticeRoute && !readDispatchInput(w, r, &in)) || (noticeRoute && !readNoticeRequest(w, r, &notice)) {
			respondError(w, 400, "invalid_desktop_request")
			return
		}
	}
	if r.Method == "POST" && ((in.CodingScope != "" || in.CodingEffort != "") && in.Action != "codex-coding-fresh" || in.NativeRun != "" && in.Action != "codex-coding-interrupt" && in.Action != "codex-coding-read-owned") {
		respondError(w, 400, "invalid_desktop_request")
		return
	}
	if r.Method == "POST" && (in.Priority != nil || in.DependsOn != nil) && in.Action != "queue-plan" {
		respondError(w, 400, "invalid_desktop_request")
		return
	}
	if r.Method == "POST" && in.Action == "observe-codex" {
		if !in.Reviewed || in.Choice.Platform != "codex" || in.ID != "" || in.Text != "" || in.ExpectedReplyDigest != "" || in.Revision != 0 || in.Choice.Account != "" || in.Choice.Workspace != "" {
			respondError(w, 400, "read_consent_required")
			return
		}
		n := h.dispatchNative.Load()
		if n == nil {
			respondError(w, 409, codexprobe.ErrUnconfigured.Error())
			return
		}
		registry, ok := n.resolver.(*codexprobe.Registry)
		if !ok {
			respondError(w, 409, codexprobe.ErrUnconfigured.Error())
			return
		}
		report, err := registry.Probe(r.Context(), in.Choice.Model)
		if err != nil {
			code := 409
			if errors.Is(err, codexprobe.ErrBusy) {
				code = 429
			}
			respondError(w, code, err.Error())
			return
		}
		respondJSON(w, 200, report)
		return
	}
	svc, closeDB, err := h.openNativeDispatchService(r.Context())
	if err != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	defer closeDB()
	if noticeRoute {
		serveNotices(w, r, svc, notice)
		return
	}
	var out any
	var result dispatchapp.Result
	ctx := r.Context()
	code := 200
	if r.Method == "GET" {
		if id := r.URL.Query().Get("id"); id != "" {
			result, err = svc.Inspect(ctx, id)
			if err == nil {
				out = struct {
					dispatchapp.Result
					Observation dispatchObservation `json:"observation"`
				}{result, h.observeNative(result.Task.Choice, time.Now())}
			}
		} else {
			out, err = svc.List(ctx)
		}
	} else {
		switch in.Action {
		case "queue-plan", "queue-bind":
			if in.Choice != (dispatchapp.Choice{}) || in.Text != "" || in.ExpectedReplyDigest != "" || len(in.ID) != 32 || in.Revision != 0 {
				err = dispatchapp.ErrInput
				break
			}
			if in.Action == "queue-plan" {
				if in.Priority == nil || in.Reviewed {
					err = dispatchapp.ErrInput
					break
				}
				err = svc.PlanQueue(ctx, []dispatchapp.QueueSpec{{Task: in.ID, Priority: *in.Priority, DependsOn: in.DependsOn}})
				if err == nil {
					out, err = svc.Read(ctx, in.ID)
				}
			} else {
				out, err = svc.BindQueue(ctx, in.ID, in.Revision, in.Reviewed)
			}
		case "create":
			out, err = svc.Create(ctx, in.Choice, in.Text, in.ExpectedReplyDigest)
			code = 201
		case "verify":
			out, err = svc.Verify(ctx, in.ID, in.Revision)
		case "cancel":
			out, err = svc.Cancel(ctx, in.ID, in.Revision)
		case "codex-coding-fresh":
			if !in.Reviewed || in.CodingScope != "fresh-workspace-write-no-extra-charge" || in.ExpectedReplyDigest != "" {
				err = dispatchapp.ErrReview
				break
			}
			out, err = svc.ConfirmCodexCoding(ctx, in.ID, in.Revision, in.Choice, in.CodingEffort, in.Text, in.Reviewed)
		case "codex-coding-interrupt", "codex-coding-read-owned":
			if !in.Reviewed || in.Choice != (dispatchapp.Choice{}) || in.Text != "" || in.ExpectedReplyDigest != "" || in.Revision != 0 {
				err = dispatchapp.ErrReview
				break
			}
			if in.Action == "codex-coding-interrupt" {
				out, err = svc.RequestCodexInterrupt(ctx, in.ID, in.NativeRun)
			} else {
				out, err = svc.ReconcileOwnedCodexRun(ctx, in.ID, in.NativeRun)
			}
		case "run":
			result, err = svc.Confirm(ctx, in.ID, in.Revision, in.Choice, in.Text, in.Reviewed)
			out = result
		case "checkpoint":
			out, err = svc.Checkpoint(ctx, in.ID, in.Revision)
		case "continue":
			result, err = svc.Continue(ctx, in.ID, in.Revision, in.Choice, in.Text, in.Reviewed)
			out = result
		case "reconcile":
			out, err = svc.Reconcile(ctx, in.ID)
		default:
			err = dispatchapp.ErrInput
		}
	}
	if err != nil {
		switch {
		case errors.Is(err, dispatchflow.ErrUncertain):
			respondError(w, 409, "check_evidence_do_not_retry")
		case errors.Is(err, dispatchapp.ErrOriginalRunMismatch):
			respondError(w, 409, dispatchapp.ErrOriginalRunMismatch.Error())
		case errors.Is(err, dispatchapp.ErrCodingLocked):
			respondError(w, 409, dispatchapp.ErrCodingLocked.Error())
		case errors.Is(err, dispatchapp.ErrNoBinding):
			respondError(w, 409, "queue_workspace_not_bound")
		case errors.Is(err, dispatchqueue.ErrDuplicate):
			respondError(w, 409, "queue_already_planned_or_bound")
		case errors.Is(err, dispatchqueue.ErrDependency):
			respondError(w, 409, "queue_dependency_not_verified")
		case errors.Is(err, dispatchqueue.ErrCycle):
			respondError(w, 400, "queue_dependency_cycle")
		case errors.Is(err, dispatchqueue.ErrInput):
			respondError(w, 400, "check_reviewed_input")
		case errors.Is(err, dispatchqueue.ErrCapacity):
			respondError(w, 409, "local_task_capacity")
		case errors.Is(err, dispatchapp.ErrBlocked):
			respondJSON(w, 409, result)
		case errors.Is(err, sql.ErrNoRows):
			respondError(w, 404, "task_not_found")
		case errors.Is(err, dispatchstate.ErrRevision), errors.Is(err, dispatchstate.ErrTransition):
			respondError(w, 409, "reload_before_retry")
		case errors.Is(err, dispatchapp.ErrCapacity):
			respondError(w, 409, "local_task_capacity")
		case errors.Is(err, dispatchapp.ErrInput), errors.Is(err, dispatchapp.ErrReview):
			respondError(w, 400, "check_reviewed_input")
		default:
			respondError(w, 503, "storage_or_profile_unavailable")
		}
		return
	}
	respondJSON(w, code, out)
}

func (h *Handler) openNativeDispatchService(ctx context.Context) (*dispatchapp.Service, func(), error) {
	db, err := h.openDispatchDB()
	if err != nil {
		return nil, nil, errors.New("storage_unavailable")
	}
	var res dispatchapp.Resolver
	if n := h.dispatchNative.Load(); n != nil {
		res = n.resolver
	}
	svc, err := dispatchapp.New(ctx, db, res)
	if err != nil {
		_ = db.Close()
		return nil, nil, errors.New("storage_unavailable")
	}
	return svc, func() { _ = db.Close() }, nil
}
