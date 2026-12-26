// SPDX-License-Identifier: AGPL-3.0-only
package web

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchadapter"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchapp"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchstate"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
	"github.com/onllm-dev/onwatch/v2/internal/personalai"
	"github.com/onllm-dev/onwatch/v2/internal/redact"
	"html/template"
	"io"
	"net/http"
	"strings"
)

var personalPage = template.Must(template.New("personal-planner").Funcs(template.FuncMap{"dispatchVersion": dispatchVersion}).ParseFS(templatesFS, "templates/personal-ai.html"))

func (h *Handler) PersonalAIPage(w http.ResponseWriter, r *http.Request) {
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
	data := map[string]any{"BasePath": h.getBasePath(), "DesktopLanguage": h.desktopLanguage()}
	h.firstPaint(data, r)
	// The planner ships four translations independently of the main catalog.
	switch lang := r.URL.Query().Get("lang"); lang {
	case "en", "zh-CN", "ja", "ko":
		data["UILocale"] = lang
	default:
		if r.URL.Query().Get("lang") == "" && (data["DesktopLanguage"] == "" || data["DesktopLanguage"] == "auto") {
			if _, e := r.Cookie("orbitrun-ui-lang"); e != nil && strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "ko") {
				data["UILocale"] = "ko"
			}
		}
	}
	if data["UILocale"] == "zh-TW" {
		data["UILocale"] = "zh-CN"
	}
	if e := personalPage.ExecuteTemplate(w, "personal-ai.html", data); e != nil {
		http.Error(w, "could not render", 500)
	}
}

type planSource struct{ s *dispatchapp.Service }

func (p planSource) Snapshot(ctx context.Context, id string) (personalai.Draft, error) {
	t, proof, e := p.s.PlanningSnapshot(ctx, id)
	c, v, r := proof.Candidate, proof.Verifier, proof.Ready
	if e != nil {
		return personalai.Draft{}, e
	}
	if c.Target == (dispatchplan.Target{}) {
		c.Target = dispatchplan.Target{Platform: string(t.Choice.Platform), Account: t.Choice.Account, Model: t.Choice.Model}
	}
	d := personalai.Draft{RequiredContext: proof.RequiredContext, PriceObservedAt: proof.PriceObservedAt, ID: t.ID, InputHash: t.Digest, VerifyHash: v, Workspace: t.Choice.Workspace, Revision: t.Revision, Pending: t.Phase == dispatchstate.Pending, Queued: t.Queue != nil, Binding: r.Eligible, Candidate: c}
	for _, why := range r.Reasons {
		d.Blocks = append(d.Blocks, why.Code)
	}
	// When exact permission is absent, don't expose host profile/environment or reasons carrying user strings.
	return d, nil
}
func (p planSource) Outcome(ctx context.Context, id string) (string, *bool, error) {
	t, e := p.s.Read(ctx, id)
	if e != nil {
		return "", nil, e
	}
	// Only a terminal transition of the precommitted verifier on a finished
	// native turn proves pass/fail. A native crash, missing receipt, or a
	// turn still awaiting verification is not a negative verifier result.
	var verified *bool
	if t.HasVerifier && t.Evidence != nil && t.Evidence.Status == dispatchadapter.NativeTurnFinished &&
		(t.Phase == dispatchstate.Completed || t.Phase == dispatchstate.Failed) {
		passed := t.Phase == dispatchstate.Completed
		verified = &passed
	}
	return string(t.Phase), verified, nil
}

type personalInput struct {
	Action      string                `json:"action"`
	ID          string                `json:"id,omitempty"`
	Revision    int                   `json:"revision,omitempty"`
	Fingerprint string                `json:"fingerprint,omitempty"`
	Blueprint   *personalai.Blueprint `json:"blueprint,omitempty"`
	Policy      *personalai.Policy    `json:"policy,omitempty"`
	AdviceStep  string                `json:"adviceStep,omitempty"`
	AdviceOrder []int                 `json:"adviceOrder,omitempty"`
	Away        *personalAwayInput    `json:"away,omitempty"`
}

func (i personalInput) valid() bool {
	if strings.HasPrefix(i.Action, "away-") {
		if len(i.ID) != 32 || i.Revision < 1 || len(i.Fingerprint) != 64 || i.Blueprint != nil || i.Policy != nil || i.AdviceStep != "" || i.AdviceOrder != nil {
			return false
		}
		switch i.Action {
		case "away-authorize":
			return i.Away != nil
		case "away-status", "away-revoke":
			return i.Away == nil
		default:
			return false
		}
	}
	if i.Away != nil {
		return false
	}
	if i.Action == "advise" {
		return len(i.ID) == 32 && i.Revision >= 1 && len(i.Fingerprint) == 64 && i.Blueprint == nil && i.Policy == nil &&
			i.AdviceStep != "" && (i.AdviceOrder == nil || len(i.AdviceOrder) >= 2 && len(i.AdviceOrder) <= personalai.MaxChoices)
	}
	if i.AdviceStep != "" || i.AdviceOrder != nil {
		return false
	}
	switch i.Action {
	case "enable", "disable":
		return i.ID == "" && i.Revision == 0 && i.Fingerprint == "" && i.Blueprint == nil && i.Policy == nil
	case "create":
		return i.ID == "" && i.Revision == 0 && i.Fingerprint == "" && i.Blueprint != nil && i.Policy != nil
	case "refresh", "forget":
		return len(i.ID) == 32 && i.Revision >= 1 && i.Fingerprint == "" && i.Blueprint == nil && i.Policy == nil
	case "adopt", "stage-offline":
		return len(i.ID) == 32 && i.Revision >= 1 && len(i.Fingerprint) == 64 && i.Blueprint == nil && i.Policy == nil
	}
	return false
}

type draftView struct {
	ID        string `json:"id"`
	Platform  string `json:"platform"`
	Account   string `json:"account"`
	Model     string `json:"model"`
	Workspace string `json:"workspace"`
	Verifier  bool   `json:"verifier"`
}

func safeLabel(v string) string {
	if handoff.ContainsSecret(v) || redact.Redact(v) != v {
		return "[redacted]"
	}
	return v
}
func (h *Handler) PersonalAI(w http.ResponseWriter, r *http.Request) {
	if !h.nativeDispatchLocal(r) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" && r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if r.Method == "GET" && len(r.URL.Query()) == 1 && len(r.URL.Query()["away"]) == 1 && r.URL.Query().Get("away") == "overview" {
		h.personalAwayOverview(w, r)
		return
	}
	var in personalInput
	if r.Method == "POST" {
		const limit = 24 << 10
		if r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("X-Requested-With") != "OrbitRun-Personal-Plan" || strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" || len(r.URL.Query()) != 0 {
			respondError(w, 400, "invalid_desktop_request")
			return
		}
		body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if e != nil || !dispatchadapter.UnambiguousObject(body, limit) {
			respondError(w, 400, "invalid_plan")
			return
		}
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || !in.valid() {
			respondError(w, 400, "invalid_plan")
			return
		}
	}
	db, e := h.openDispatchDB()
	if e != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	defer db.Close()
	ctx := r.Context()
	var resolver dispatchapp.Resolver
	if n := h.dispatchNative.Load(); n != nil {
		resolver = n.resolver
	}
	svc, e := dispatchapp.New(ctx, db, resolver)
	if e != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	s, e := personalai.New(ctx, db, planSource{svc}, svc)
	if e != nil {
		respondError(w, 503, "storage_unavailable")
		return
	}
	var out any
	if r.Method == "GET" {
		query := r.URL.Query()
		if len(query) > 1 || len(query) > 0 && (len(query["id"]) != 1 || query.Get("id") == "") {
			respondError(w, 400, "invalid_plan")
			return
		}
		if id := query.Get("id"); id != "" {
			out, e = s.Read(ctx, id)
		} else {
			var on bool
			on, e = s.Enabled(ctx)
			view := map[string]any{"enabled": on, "maxReplans": personalai.MaxReplans}
			if on && e == nil {
				var plans []personalai.Summary
				plans, e = s.List(ctx)
				view["plans"] = plans
				if e == nil {
					var tasks []dispatchapp.Task
					tasks, e = svc.List(ctx)
					drafts := []draftView{}
					for _, t := range tasks {
						if t.Phase == dispatchstate.Pending && t.Queue == nil {
							drafts = append(drafts, draftView{t.ID, safeLabel(string(t.Choice.Platform)), safeLabel(t.Choice.Account), safeLabel(t.Choice.Model), safeLabel(t.Choice.Workspace), t.HasVerifier})
						}
					}
					view["drafts"] = drafts
				}
				templates := map[string]personalai.Blueprint{}
				for _, k := range []string{"investigate", "document", "compare"} {
					templates[k], _ = personalai.Template(k)
				}
				view["templates"] = templates
			}
			out = view
		}
	} else {
		switch in.Action {
		case "enable", "disable":
			e = s.SetEnabled(ctx, in.Action == "enable")
			out = map[string]bool{"enabled": in.Action == "enable"}
		case "away-authorize", "away-status", "away-revoke":
			out, e = h.personalAway(ctx, s, resolver, in)
		case "advise":
			var advice personalai.Advice
			advice, e = s.Advise(ctx, in.ID, in.Revision, in.Fingerprint, in.AdviceStep, in.AdviceOrder)
			if e == nil {
				type advisorChoice struct {
					Alias    int    `json:"alias"`
					Platform string `json:"platform"`
					Model    string `json:"model"`
				}
				choices := make([]advisorChoice, 0, len(advice.Drafts))
				for i, id := range advice.Drafts {
					task, err := svc.Read(ctx, id)
					if err != nil || task.Phase != dispatchstate.Pending || task.Queue != nil {
						e = personalai.ErrState
						break
					}
					choices = append(choices, advisorChoice{i + 1, safeLabel(string(task.Choice.Platform)), safeLabel(task.Choice.Model)})
				}
				out = struct {
					Role    string          `json:"role"`
					Choices []advisorChoice `json:"choices"`
					Order   []int           `json:"order,omitempty"`
				}{advice.Role, choices, advice.Order}
			}
		case "create":
			out, e = s.Create(ctx, *in.Blueprint, *in.Policy)
		case "refresh":
			out, e = s.Replan(ctx, in.ID, in.Revision)
		case "adopt", "stage-offline":
			out, e = s.Adopt(ctx, in.ID, in.Revision, in.Fingerprint, in.Action == "stage-offline")
		case "forget":
			e = s.Forget(ctx, in.ID, in.Revision)
			out = map[string]bool{"forgotten": e == nil}
		}
	}
	if e != nil {
		for _, known := range []error{personalai.ErrInput, personalai.ErrOff, personalai.ErrBlocked, personalai.ErrReview, personalai.ErrLimit, personalai.ErrState} {
			if errors.Is(e, known) {
				status := 409
				if known == personalai.ErrInput {
					status = 400
				}
				respondError(w, status, known.Error())
				return
			}
		}
		if errors.Is(e, sql.ErrNoRows) {
			respondError(w, 404, "plan_not_found")
			return
		}
		respondError(w, 409, "planning_state_unavailable")
		return
	}
	// A reviewed or queued draft may no longer be in the picker. Resolve the
	// exact approved labels from the same local store, never from queue inputs.
	if v, ok := out.(personalai.Saved); ok {
		targets := map[string]draftView{}
		for _, ids := range v.Policy.Drafts {
			for _, id := range ids {
				d, err := svc.Read(ctx, id)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					respondError(w, 409, "planning_state_unavailable")
					return
				}
				targets[id] = draftView{d.ID, safeLabel(string(d.Choice.Platform)), safeLabel(d.Choice.Account), safeLabel(d.Choice.Model), safeLabel(d.Choice.Workspace), d.HasVerifier}
			}
		}
		out = struct {
			personalai.Saved
			Targets map[string]draftView `json:"targets"`
		}{v, targets}
	}
	respondJSON(w, 200, out)
}
