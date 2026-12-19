// SPDX-License-Identifier: AGPL-3.0-only

// Package continuation coordinates one authorized A -> B handoff. It does not
// discover credentials, interpret natural-language rules, run shell commands,
// dial provider URLs, retry uncertain sends, or forward a native session.
package continuation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"github.com/onllm-dev/onwatch/v2/internal/handoff"
)

var (
	ErrInput     = errors.New("invalid relay plan, rule or evidence")
	ErrApproval  = errors.New("exact scoped automatic permission missing or obsolete")
	ErrBlocked   = errors.New("verified route, budget or authorization unavailable")
	ErrUncertain = errors.New("receipt unconfirmed; no replay")
	ErrConflict  = errors.New("state changed; reload")
)
var slug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$`)
var hexTask = regexp.MustCompile(`^[0-9a-f]{32}$`)
var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func hash(v any) string   { b, _ := json.Marshal(v); return sum(b) }
func nonce() (string, error) {
	var b [16]byte
	_, e := rand.Read(b[:])
	return hex.EncodeToString(b[:]), e
}

type Target struct {
	Platform string `json:"platform"`
	Account  string `json:"account"`
	Model    string `json:"model"`
}

func (t Target) t() dispatchplan.Target {
	return dispatchplan.Target{Platform: t.Platform, Account: t.Account, Model: t.Model}
}
func (t Target) label() handoff.Source { return handoff.Source{Provider: t.Platform, Model: t.Model} }
func (t Target) valid() bool {
	if !slug.MatchString(t.Platform) || !slug.MatchString(t.Account) || !slug.MatchString(t.Model) || handoff.ContainsSecret(t.Platform+" "+t.Account+" "+t.Model) {
		return false
	}
	_, e := handoff.NewManual(t.label(), t.label(), "check label")
	return e == nil
}

type Step struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}
type Spec struct {
	Mode         string `json:"mode"`
	SourceTaskID string `json:"sourceTaskId,omitempty"`
	Workspace    string `json:"workspace"`
	Source       Target `json:"source"`
	Destination  Target `json:"destination"`
	Goal         string `json:"goal"`
	Steps        []Step `json:"steps"`
	Rules        Rules  `json:"rules"`
	// Explicit zero is a hard zero-charge ceiling. Missing limits are not zero.
	SourceLimitMicros      *int64    `json:"sourceLimitMicros"`
	DestinationLimitMicros *int64    `json:"destinationLimitMicros"`
	ExpectedResultSHA256   string    `json:"expectedResultSha256,omitempty"`
	ExpiresAt              time.Time `json:"expiresAt"`
}

func (s Spec) validate() error {
	// A desktop queue reference is local metadata carried in the permission
	// digest, not provider input or proof of live launch, stop or delivery.
	if s.SourceTaskID != "" && (s.Mode != "provider" || !hexTask.MatchString(s.SourceTaskID)) {
		return ErrInput
	}
	if (s.Mode != "fixture" && s.Mode != "provider") || !slug.MatchString(s.Workspace) || handoff.ContainsSecret(s.Workspace) || !s.Source.valid() || !s.Destination.valid() || strings.EqualFold(s.Source.Platform, s.Destination.Platform) || s.ExpiresAt.IsZero() || s.SourceLimitMicros == nil || s.DestinationLimitMicros == nil || *s.SourceLimitMicros < 0 || *s.DestinationLimitMicros < 0 || *s.SourceLimitMicros > 100000000 || *s.DestinationLimitMicros > 100000000 || len(s.Steps) < 1 || len(s.Steps) > 32 || len(s.Goal) > 2048 || s.ExpectedResultSHA256 != "" && !hex64.MatchString(s.ExpectedResultSHA256) {
		return ErrInput
	}
	if _, e := handoff.NewManual(s.Source.label(), s.Destination.label(), s.Goal); e != nil {
		return ErrInput
	}
	ids := map[string]bool{}
	for _, k := range s.Steps {
		if !slug.MatchString(k.ID) || ids[k.ID] || len(k.Text) > 512 || strings.ContainsAny(k.Text, "\r\n") || strings.ContainsRune(k.Text, '\t') {
			return ErrInput
		}
		if _, e := handoff.NewManual(s.Source.label(), s.Destination.label(), k.Text); e != nil {
			return ErrInput
		}
		ids[k.ID] = true
	}
	return s.Rules.validate()
}

type ReceiptView struct {
	Run        string    `json:"run"`
	State      string    `json:"state"`
	Accepted   bool      `json:"accepted"`
	Stopped    bool      `json:"stopAcknowledged"`
	Model      string    `json:"model"`
	ObservedAt time.Time `json:"observedAt,omitempty"`
}
type View struct {
	SourceReceipt       *ReceiptView `json:"sourceReceipt,omitempty"`
	DestinationReceipt  *ReceiptView `json:"destinationReceipt,omitempty"`
	ID                  string       `json:"id"`
	Phase               string       `json:"phase"`
	Mode                string       `json:"mode"`
	Plan                Spec         `json:"plan"`
	SourceApproval      string       `json:"sourceApproval"`
	DestinationApproval string       `json:"destinationApproval"`
	APIPermission       string       `json:"apiPermission"`
	SourceApproved      bool         `json:"sourceApproved"`
	DestinationApproved bool         `json:"destinationApproved"`
	APIAllowed          bool         `json:"apiAllowed"`
	CancelRequested     bool         `json:"cancelRequested"`
	CheckpointDigest    string       `json:"checkpointDigest,omitempty"`
	ResultDigest        string       `json:"resultDigest,omitempty"`
	RunID               string       `json:"runId,omitempty"`
	Reason              string       `json:"reason,omitempty"`
}
type key struct {
	Task        string
	Run         string
	Role        string
	Target      Target
	Workspace   string
	Binding     string
	InputDigest string
	Cap         int64
}

// Bindings and receipts can only come from a compiled, reviewed implementation;
// files, web requests, CLI arguments, manual routes and env config cannot mint them.
type binding struct {
	Contract, ID, Mode, Workspace string
	Target                        Target
	HardCapMicros                 int64
	HardEnforced, Isolated, API   bool
	Candidate                     dispatchplan.Candidate
}
type receipt struct {
	Key           key
	Session       string
	Seq           int64
	StopID        string
	InputAccepted bool
	// Observed model/account/workspace must be supplied by the bound adapter,
	// not inferred from an available model list or a prompt echo.
	Facts        Facts
	Completed    []string
	ResultDigest string
	ChargeMicros int64
}
type Broker interface {
	bind(context.Context, Target, string, int64) (binding, error)
	start(context.Context, key, []byte) (receipt, error)
	observe(context.Context, key) (receipt, error)      // read-only, keyed, no implicit create
	stop(context.Context, key, string) (receipt, error) // acknowledge this unique stop
}

const fixtureContract = "orbitrun.offline-two-agent.v1"

func checkBinding(b binding, s Spec, target Target, cap int64, now time.Time) (bool, string) {
	// No consumer OAuth, configured API URL, CLI presence or real production
	// adapter is recognized here until a supported contract is implemented.
	if b.Contract != fixtureContract || b.Mode != "fixture" || s.Mode != b.Mode || !slug.MatchString(b.ID) || b.Workspace != s.Workspace || b.Target != target || !b.HardEnforced || !b.Isolated || b.HardCapMicros < 0 || b.HardCapMicros > cap || b.Candidate.Target != target.t() || len(b.Candidate.Windows) == 0 || !b.Candidate.ApplicableLimitsKnown {
		return false, "unverified_contract_identity_scope_or_hard_cap"
	}
	if cap != 0 || b.HardCapMicros != 0 || !b.API || len(b.Candidate.Windows) != 2 {
		return false, "complete_offline_quota_contract_required"
	}
	if len(b.Candidate.Samples) != 2 {
		return false, "sample_unknown"
	}
	windows := map[string]bool{}
	for _, w := range b.Candidate.Windows {
		if (w.ID != "short" && w.ID != "weekly") || windows[w.ID] || w.FloorBPS <= 0 || w.ReserveBPS <= 0 {
			return false, "mandatory_quota_window_missing"
		}
		windows[w.ID] = true
	}
	p := dispatchplan.Evaluate(planRequest(target, cap), []dispatchplan.Candidate{b.Candidate}, now)
	if len(p.Assessments) != 1 || !p.Assessments[0].Eligible {
		if len(p.Assessments) == 1 && len(p.Assessments[0].Reasons) > 0 {
			return false, p.Assessments[0].Reasons[0].Code
		}
		return false, "quota_unknown"
	}
	if b.Candidate.EstimatedChargeMicros > b.HardCapMicros {
		return false, "estimate_exceeds_enforced_cap"
	}
	return true, ""
}
func planRequest(t Target, cap int64) dispatchplan.Request {
	return dispatchplan.Request{AuthorizedTargets: []dispatchplan.Target{t.t()}, Capabilities: []string{"isolated-checkpoint-v1"}, MaxChargeMicros: cap, MaxSampleAge: 2 * time.Minute}
}
func validateReceipt(r receipt, k key) bool {
	return r.Key == k && r.InputAccepted && slug.MatchString(r.Session) && r.Seq > 0 && r.ChargeMicros >= 0 && r.ChargeMicros <= k.Cap && r.Facts.Source == k.Target && !r.Facts.ObservedAt.IsZero() && len(r.Completed) <= 32 && len(r.Facts.Milestones) <= 32 && len(r.Facts.Quota) <= 2 && (r.Facts.State == "running" || r.Facts.State == "stopped" || r.Facts.State == "failed" || r.Facts.State == "returned") &&
		(r.StopID == "" || slug.MatchString(r.StopID) && (r.Facts.State == "stopped" || r.Facts.State == "failed" || r.Facts.State == "returned")) && (r.ResultDigest == "" || hex64.MatchString(r.ResultDigest))
}
