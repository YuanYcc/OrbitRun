// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"html/template"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

type crossReviewRegistration struct {
	git  string
	host cr.Host
}
type crossReviewRegistry struct {
	atomic.Pointer[crossReviewRegistration]
}

// Desktop host only. No website endpoint accepts provider binaries or permissions.
func (h *Handler) SetCrossReviewHost(trustedGit string, host cr.Host) {
	h.reviewNative.Store(&crossReviewRegistration{trustedGit, host})
}

var crossPage = template.Must(template.New("cross").Funcs(template.FuncMap{"dispatchVersion": dispatchVersion}).ParseFS(templatesFS, "templates/cross-review.html"))

func (h *Handler) CrossReviewPage(w http.ResponseWriter, r *http.Request) {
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
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	data := map[string]any{"BasePath": h.getBasePath(), "DesktopLanguage": h.desktopLanguage()}
	h.firstPaint(data, r)
	if e := crossPage.ExecuteTemplate(w, "cross-review.html", data); e != nil {
		http.Error(w, "could not render", 500)
	}
}

type reviewPreview struct {
	Action           string
	Task, Base, Head string
	Files            []string
}
type reviewCreate struct {
	Action string
	dispatchapp.ReviewDraft
}
type reviewConfirm struct {
	Action, ID, Digest string
	Round              int
	Reviewer           cr.Target
	Reviewed           bool
}
type reviewLookup struct {
	Action, ID string
	Reviewer   cr.Target
}
type reviewRevision struct {
	Action, ID, Head, Digest string
	Revision                 int64
	Reviewed                 bool
}

func decodeReview(b []byte, d any) error {
	v := json.NewDecoder(bytes.NewReader(b))
	v.DisallowUnknownFields()
	return v.Decode(d)
}
func (h *Handler) CrossReview(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" && r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	var raw []byte
	var action struct{ Action string }
	var e error
	if r.Method == "POST" {
		if r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Requested-With") != "OrbitRun-CrossReview" || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
			respondError(w, 400, "invalid_desktop_request")
			return
		}
		raw, e = io.ReadAll(http.MaxBytesReader(w, r.Body, 12<<10))
		if e != nil || !dispatchadapter.UnambiguousObject(raw, 12<<10) || json.Unmarshal(raw, &action) != nil {
			respondError(w, 400, "invalid_review_input")
			return
		}
	}
	s, done, e := h.openNativeDispatchService(r.Context())
	if e != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	defer done()
	var git string
	var provider cr.Host
	if reg := h.reviewNative.Load(); reg != nil {
		git = reg.git
		provider = reg.host
	}
	ctx := r.Context()
	wb, e := s.CrossReviews(ctx, git, provider)
	if e != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	metadata := func(c cr.Case) any {
		return map[string]any{"case": c, "summary": c.Summary(), "transportConfigured": wb.TransportConfigured()}
	}
	var out any
	var c cr.Case
	var isCase bool
	if r.Method == "GET" {
		if r.URL.Query().Get("sources") == "1" {
			if len(r.URL.Query()) != 1 || len(r.URL.Query()["sources"]) != 1 {
				respondError(w, 400, "invalid_review_scope")
				return
			}
			var names []dispatchapp.ReviewSourceName
			names, e = wb.Sources(ctx)
			out = struct {
				Sources             []dispatchapp.ReviewSourceName `json:"sources"`
				TransportConfigured bool                           `json:"transportConfigured"`
			}{names, wb.TransportConfigured()}
		} else if id := r.URL.Query().Get("id"); id != "" {
			c, e = wb.Read(ctx, id)
			isCase = true
		} else {
			out, e = wb.List(ctx)
		}
	} else {
		switch action.Action {
		case "preview":
			var v reviewPreview
			if decodeReview(raw, &v) != nil {
				e = cr.ErrScope
				break
			}
			var src cr.Source
			var p cr.Packet
			src, p, e = wb.Preview(ctx, v.Task, v.Base, v.Head, v.Files)
			out = map[string]any{"source": src, "packet": p}
		case "create":
			var v reviewCreate
			if decodeReview(raw, &v) != nil {
				e = cr.ErrScope
				break
			}
			c, e = wb.Create(ctx, v.ReviewDraft)
			isCase = true
		case "confirm":
			var v reviewConfirm
			if decodeReview(raw, &v) != nil {
				e = cr.ErrScope
				break
			}
			c, e = wb.Confirm(ctx, cr.Grant{Case: v.ID, Round: v.Round, Digest: v.Digest, Reviewer: v.Reviewer, Expires: time.Now().Add(30 * time.Second), Approved: v.Reviewed})
			isCase = true
		case "reconcile":
			var v reviewLookup
			if decodeReview(raw, &v) != nil {
				e = cr.ErrScope
				break
			}
			c, e = wb.Reconcile(ctx, v.ID, v.Reviewer)
			isCase = true
		case "revision":
			var v reviewRevision
			if decodeReview(raw, &v) != nil {
				e = cr.ErrScope
				break
			}
			c, e = wb.Revise(ctx, v.ID, v.Revision, v.Head, v.Digest, v.Reviewed)
			isCase = true
		default:
			e = cr.ErrScope
		}
	}
	if e != nil {
		code, msg := 503, "review_storage_unavailable"
		switch {
		case errors.Is(e, cr.ErrApproval):
			code, msg = 400, "review_approval_required"
		case errors.Is(e, cr.ErrPacketReader):
			code, msg = 409, "trusted_local_git_reader_unavailable"
		case errors.Is(e, cr.ErrUnavailable):
			code, msg = 409, "review_scope_or_reviewer_unavailable"
		case errors.Is(e, cr.ErrScope), errors.Is(e, cr.ErrLimit), errors.Is(e, dispatchapp.ErrInput):
			code, msg = 400, "invalid_review_scope"
		case errors.Is(e, cr.ErrConflict):
			code, msg = 409, "review_state_changed"
		case errors.Is(e, cr.ErrUncertain):
			code, msg = 409, "check_original_review_receipt"
		case errors.Is(e, sql.ErrNoRows):
			code, msg = 404, "review_or_source_not_found"
		}
		respondError(w, code, msg)
		return
	}
	if isCase {
		out = metadata(c)
	}
	respondJSON(w, 200, out)
}
