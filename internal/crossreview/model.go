// SPDX-License-Identifier: AGPL-3.0-only
package crossreview

import (
	"context"
	"database/sql"
	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Target = dispatchplan.Target
type Source struct {
	SessionKey string `json:"sessionKey"`
	Task       string `json:"task"`
	Run        string `json:"run"`
	Workspace  string `json:"workspace"`
	Author     Target `json:"author"`
}
type Finding struct {
	Evidence string `json:"evidence"`
	Severity string `json:"severity"`
	Category string `json:"category"`
	Message  string `json:"message"`
}
type Report struct {
	Verdict  string    `json:"verdict"`
	Findings []Finding `json:"findings,omitempty"`
	Reason   string    `json:"reason,omitempty"`
}

const (
	Approve = "approve"
	Changes = "changes-requested"
	Unable  = "cannot-assess"
)

type Receipt struct {
	Session       string // native session observed by the isolated adapter, never a requested model alias
	ObservedModel string
	Terminal      bool // true only when the original native review turn has actually stopped
	Run           string
	Round         int
	Digest        string
	Reviewer      Target
	Proof         string
	Report        Report
}
type Request struct {
	Run      string
	Round    int
	Reviewer Target
	Packet   Packet
}

// Host is a trusted local adapter, not a plugin registration or browser input.
// A production implementation must actually identify a separate model/session
// and deny all workspace, tool, delegation and credential access to that model.
type Host interface {
	Observe(context.Context, Target) (Capabilities, error)
	Review(context.Context, Request) (Receipt, error)
	Lookup(context.Context, Target, string) (Receipt, error)
}
type Capabilities struct {
	Exact                                           Target
	Candidate                                       dispatchplan.Candidate
	FreshSession, PacketOnly, NoTools, IncludedOnly bool
}

// Ledger is implemented by the existing supervised account-capacity repository.
// Both methods MUST operate on the supplied transaction, without external calls.
type Ledger interface {
	Reserve(context.Context, *sql.Tx, dispatchplan.Candidate, string) error
	Finish(context.Context, *sql.Tx, Target, string, time.Time) error
}
type Grant struct {
	Case     string
	Round    int
	Digest   string
	Reviewer Target
	Expires  time.Time
	Approved bool
}
type Slot struct {
	SessionKey string  `json:"sessionKey,omitempty"`
	Reviewer   Target  `json:"reviewer"`
	State      string  `json:"state"`
	Run        string  `json:"run,omitempty"`
	Proof      string  `json:"receipt,omitempty"`
	Result     *Report `json:"result,omitempty"`
}
type Anchor struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Side string `json:"side"`
	Line int    `json:"line"`
}
type Round struct {
	Anchors  []Anchor `json:"anchors"`
	Number   int      `json:"number"`
	Base     string   `json:"base"`
	Head     string   `json:"head"`
	Digest   string   `json:"digest"`
	Evidence []string `json:"evidenceRefs"`
	Slots    []Slot   `json:"reviewers"`
}
type Case struct {
	ID        string   `json:"id"`
	Revision  int64    `json:"revision"`
	Source    Source   `json:"source"`
	Files     []string `json:"files"`
	MaxRounds int      `json:"maxRounds"`
	Rounds    []Round  `json:"rounds"`
}

const (
	Waiting   = "awaiting-independent-reviews"
	Reviewing = "reviewing"
	Held      = "needs-original-run-evidence"
	Ready     = "ready-for-human-decision"
	Revise    = "author-revision-requested"
	Escalated = "human-escalation"
)

func (c Case) Current() Round { return c.Rounds[len(c.Rounds)-1] }

type FindingGroup struct {
	Evidence  string
	Severity  string
	Category  string
	Reviewers []Target
}
type Summary struct {
	State            string         `json:"state"`
	Approved         int            `json:"approved"`
	RequestedChanges int            `json:"requestedChanges"`
	Unable           int            `json:"unable"`
	Findings         []FindingGroup `json:"findings"`
}

func (c Case) Summary() Summary {
	if len(c.Rounds) == 0 {
		return Summary{State: Escalated}
	}
	r := c.Current()
	s := Summary{}
	pending, running, held, incomplete, blocker := false, false, false, false, false
	keys := map[string]int{}
	for _, x := range r.Slots {
		switch x.State {
		case "not-sent":
			s.Unable++
		case "waiting":
			pending = true
		case "claimed":
			running = true
		case "uncertain":
			held = true
		case "reported":
			if x.Result == nil {
				incomplete = true
				continue
			}
			switch x.Result.Verdict {
			case Approve:
				s.Approved++
			case Changes:
				s.RequestedChanges++
			case Unable:
				s.Unable++
			default:
				incomplete = true
			}
			for _, f := range x.Result.Findings {
				k := f.Evidence + ":" + f.Severity + ":" + f.Category
				i, ok := keys[k]
				if !ok {
					i = len(s.Findings)
					keys[k] = i
					s.Findings = append(s.Findings, FindingGroup{f.Evidence, f.Severity, f.Category, nil})
				}
				s.Findings[i].Reviewers = append(s.Findings[i].Reviewers, x.Reviewer)
				if f.Severity == "blocking" {
					blocker = true
				}
			}
		default:
			incomplete = true
		}
	}
	switch {
	case held:
		s.State = Held
	case incomplete || blocker || s.Unable > 0 || (s.Approved > 0 && s.RequestedChanges > 0):
		s.State = Escalated
	case running:
		s.State = Reviewing
	case pending:
		s.State = Waiting
	case s.Approved == len(r.Slots):
		s.State = Ready
	case r.Number >= c.MaxRounds:
		s.State = Escalated
	default:
		s.State = Revise
	}
	return s
}

var tag = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$`)

func known(t Target) bool {
	if !tag.MatchString(t.Platform) || !tag.MatchString(t.Account) || !tag.MatchString(t.Model) || !strings.ContainsAny(t.Model, "0123456789") {
		return false
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(t.Model), func(r rune) bool { return strings.ContainsRune("-_.:", r) }) {
		if slices.Contains([]string{"latest", "default", "auto", "router", "inherit"}, w) {
			return false
		}
	}
	return true
}
func independent(src Source, reviewers []Target, n int) bool {
	if !digestID.MatchString(src.SessionKey) || !tag.MatchString(src.Task) || !tag.MatchString(src.Run) || !tag.MatchString(src.Workspace) || !known(src.Author) || len(reviewers) < 1 || len(reviewers) > 3 || n < 1 || n > 3 {
		return false
	}
	models := map[string]bool{strings.ToLower(src.Author.Model): true}
	accounts := map[string]string{strings.ToLower(src.Author.Platform): src.Author.Account}
	for _, t := range reviewers {
		m, p := strings.ToLower(t.Model), strings.ToLower(t.Platform)
		if !known(t) || models[m] || accounts[p] != "" && accounts[p] != t.Account {
			return false
		}
		models[m] = true
		accounts[p] = t.Account
	}
	return true
}
func validReport(r Report, evidence []string) bool {
	if len(r.Findings) > 16 || !cleanText(r.Reason, 220) {
		return false
	}
	switch r.Verdict {
	case Approve:
		if len(r.Findings) != 0 || r.Reason != "" {
			return false
		}
	case Changes:
		if len(r.Findings) == 0 {
			return false
		}
	case Unable:
		if len(r.Findings) != 0 || strings.TrimSpace(r.Reason) == "" {
			return false
		}
	default:
		return false
	}
	seen := map[string]bool{}
	for _, f := range r.Findings {
		if !slices.Contains(evidence, f.Evidence) || !slices.Contains([]string{"minor", "major", "blocking"}, f.Severity) || !slices.Contains([]string{"correctness", "tests", "clarity", "compatibility"}, f.Category) || !cleanText(f.Message, 280) || strings.TrimSpace(f.Message) == "" {
			return false
		}
		k := f.Evidence + ":" + f.Severity + ":" + f.Category
		if seen[k] {
			return false
		}
		seen[k] = true
	}
	return true
}
func newRound(p Packet, reviewers []Target, n int) Round {
	r := Round{Number: n, Head: p.Head, Base: p.Base, Digest: p.Digest}
	for _, l := range p.Lines {
		r.Evidence = append(r.Evidence, l.ID)
		r.Anchors = append(r.Anchors, Anchor{l.ID, l.File, l.Side, l.Number})
	}
	for _, t := range reviewers {
		r.Slots = append(r.Slots, Slot{Reviewer: t, State: "waiting"})
	}
	return r
}
func assessment(now time.Time, target Target, c Capabilities) bool {
	if target != c.Exact || target != c.Candidate.Target || !c.FreshSession || !c.PacketOnly || !c.NoTools || !c.IncludedOnly || len(c.Candidate.Windows) == 0 {
		return false
	}
	req := dispatchplan.Request{AuthorizedTargets: []Target{target}, MaxSampleAge: 2 * time.Minute, MaxChargeMicros: 0, Capabilities: []string{"scoped-packet-review"}}
	a := dispatchplan.Evaluate(req, []dispatchplan.Candidate{c.Candidate}, now)
	return a.Suggested != nil && *a.Suggested == target
}

// SessionKey enables cross-role/session reuse checks without storing native IDs.
func SessionKey(t Target, session string) string {
	if !known(t) || !tag.MatchString(session) {
		return ""
	}
	return hash([]string{"orbitrun-review-session-v1", strings.ToLower(t.Platform), t.Account, session})
}
