// SPDX-License-Identifier: AGPL-3.0-only
package continuation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/dispatchplan"
)

const fixtureWorkspace = "fixture-workspace"
const fixtureStep = "backend-check"

var fixtureSource = Target{Platform: "Fixture-A", Account: "fixture-account-a", Model: "fixture-source-1"}
var fixtureDestination = Target{Platform: "Fixture-B", Account: "fixture-account-b", Model: "fixture-destination-2"}

type fixtureBroker struct{ db *sql.DB }

// NewFixture wires an intentionally separate SQLite database with two
// independent synthetic provider ledgers. There are no provider clients.
func NewFixture(ctx context.Context, independentDB *sql.DB) (Broker, error) {
	if independentDB == nil {
		return nil, ErrInput
	}
	if _, err := independentDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS relay_fixture_source (
 run TEXT PRIMARY KEY,
 receipt TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS relay_fixture_destination (
 run TEXT PRIMARY KEY,
 receipt TEXT NOT NULL
);`); err != nil {
		return nil, err
	}
	return &fixtureBroker{db: independentDB}, nil
}

func fixtureIdentity(target Target) (id, role string, ok bool) {
	switch target {
	case fixtureSource:
		return "fixture-binding-a", "source", true
	case fixtureDestination:
		return "fixture-binding-b", "destination", true
	default:
		return "", "", false
	}
}

func (b *fixtureBroker) bind(ctx context.Context, target Target, workspace string, cap int64) (binding, error) {
	id, _, ok := fixtureIdentity(target)
	if !ok || workspace != fixtureWorkspace || cap != 0 || ctx.Err() != nil {
		return binding{}, ErrBlocked
	}
	now := time.Now().UTC()
	c := dispatchplan.Candidate{Target: target.t(), Healthy: true, CanStart: true, Capabilities: []string{"isolated-checkpoint-v1"}, ApplicableLimitsKnown: true, ChargeKnown: true}
	for _, v := range []struct {
		id        string
		remaining int
		reset     time.Duration
	}{{"short", 5500, 5 * time.Hour}, {"weekly", 3800, 7 * 24 * time.Hour}} {
		c.Windows = append(c.Windows, dispatchplan.WindowRule{ID: v.id, FloorBPS: 1500, EstimatedBPS: 200, EstimateKnown: true, ReserveBPS: 1000})
		c.Samples = append(c.Samples, dispatchplan.WindowSample{ID: v.id, Target: target.t(), RemainingBPS: v.remaining, ObservedAt: now, ResetsAt: now.Add(v.reset)})
	}
	return binding{Contract: fixtureContract, ID: id, Mode: "fixture", Workspace: workspace, Target: target, HardEnforced: true, Isolated: true, API: true, Candidate: c}, nil
}

func fixtureTable(k key) (string, error) {
	id, role, ok := fixtureIdentity(k.Target)
	if !ok || k.Role != role || k.Binding != id || k.Cap != 0 || k.Workspace != fixtureWorkspace || !slug.MatchString(k.Task) || !slug.MatchString(k.Run) || !hex64.MatchString(k.InputDigest) {
		return "", ErrBlocked
	}
	if role == "source" {
		return "relay_fixture_source", nil
	}
	return "relay_fixture_destination", nil
}

func (b *fixtureBroker) start(ctx context.Context, k key, in []byte) (receipt, error) {
	table, err := fixtureTable(k)
	if err != nil {
		return receipt{}, err
	}
	if len(in) > maxCheckpoint || sum(in) != k.InputDigest {
		return receipt{}, ErrInput
	}
	now := time.Now().UTC()
	r := receipt{Key: k, Session: "fixture-" + k.Role + "-" + hash(k)[:24], Seq: 1, InputAccepted: true, Facts: Facts{Source: k.Target, ObservedAt: now, State: "running"}}
	switch k.Role {
	case "source":
		var p sourcePlan
		if !canonicalDecode(in, &p) || !validSourcePlan(p, fixtureSource.label(), fixtureDestination.label()) {
			return receipt{}, ErrInput
		}
		for _, step := range p.Steps {
			if step.ID == fixtureStep {
				r.Completed = []string{fixtureStep}
				r.Facts.Milestones = []string{"backend-ready"}
				break
			}
		}
		for _, v := range []struct {
			id       string
			from, to int
			reset    time.Duration
		}{{"short", 5500, 4100, 5 * time.Hour}, {"weekly", 3800, 2700, 7 * 24 * time.Hour}} {
			reset := now.Add(v.reset)
			r.Facts.Quota = append(r.Facts.Quota, Crossing{Window: v.id, PreviousBPS: v.from, CurrentBPS: v.to, PreviousAt: now.Add(-time.Second), CurrentAt: now, PreviousReset: reset, CurrentReset: reset})
		}
	case "destination":
		c, err := ExtractEnvelope(in)
		if err != nil || c.Checkpoint.Source != fixtureSource.label() || c.Checkpoint.Destination != fixtureDestination.label() {
			return receipt{}, ErrInput
		}
		r.ResultDigest = fixtureResult(c.Checkpoint)
		r.Facts.State = "returned"
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		return receipt{}, err
	}
	// No SELECT + INSERT time-of-check race. Any duplicate start refuses, even
	// when the caller presents the same key. Observe is the only recovery path.
	res, err := b.db.ExecContext(ctx, "INSERT INTO "+table+"(run,receipt) VALUES (?,?) ON CONFLICT(run) DO NOTHING", k.Run, string(encoded))
	if err != nil {
		return receipt{}, err
	}
	rows, err := res.RowsAffected()
	if err != nil || rows != 1 {
		return receipt{}, ErrConflict
	}
	return r, nil
}

func (b *fixtureBroker) read(ctx context.Context, k key, table string) (receipt, string, error) {
	var r receipt
	var encoded string
	err := b.db.QueryRowContext(ctx, "SELECT receipt FROM "+table+" WHERE run=?", k.Run).Scan(&encoded)
	if errors.Is(err, sql.ErrNoRows) {
		return r, "", ErrUncertain
	}
	if err != nil {
		return r, "", err
	}
	if !canonicalDecode([]byte(encoded), &r) || !validateReceipt(r, k) {
		return receipt{}, "", ErrUncertain
	}
	return r, encoded, nil
}

// The isolated provider's second milestone is scheduled deterministically by
// its committed source start, not by reads. Its sequence and timestamp are
// stable across processes. This models a later upstream event without a
// timer goroutine, provider call, file watcher, or mutable polling endpoint.
func fixtureAt(r receipt, now time.Time) receipt {
	if r.Key.Role != "source" || r.Seq != 1 || r.StopID != "" || r.Facts.State != "running" || len(r.Completed) != 1 || r.Completed[0] != fixtureStep {
		return r
	}
	at := r.Facts.ObservedAt.Add(2 * time.Second)
	if now.Before(at) {
		return r
	}
	r.Seq++
	r.Facts.ObservedAt = at
	r.Facts.Milestones = append(append([]string{}, r.Facts.Milestones...), "backend-ready-later")
	return r
}

func (b *fixtureBroker) observe(ctx context.Context, k key) (receipt, error) {
	table, err := fixtureTable(k)
	if err != nil {
		return receipt{}, err
	}
	r, _, err := b.read(ctx, k, table)
	return fixtureAt(r, time.Now().UTC()), err
}

func (b *fixtureBroker) stop(ctx context.Context, k key, stopID string) (receipt, error) {
	table, err := fixtureTable(k)
	if err != nil {
		return receipt{}, err
	}
	if !slug.MatchString(stopID) {
		return receipt{}, ErrInput
	}
	r, old, err := b.read(ctx, k, table)
	if err != nil {
		return receipt{}, err
	}
	if r.StopID != "" {
		if r.StopID != stopID {
			return receipt{}, ErrConflict
		}
		return r, nil
	}
	r = fixtureAt(r, time.Now().UTC())
	if r.Facts.State == "running" {
		r.Facts.State = "stopped"
	}
	r.StopID = stopID
	r.Seq++
	r.Facts.ObservedAt = time.Now().UTC()
	encoded, err := json.Marshal(r)
	if err != nil {
		return receipt{}, err
	}
	result, err := b.db.ExecContext(ctx, "UPDATE "+table+" SET receipt=? WHERE run=? AND receipt=?", string(encoded), k.Run, old)
	if err != nil {
		return receipt{}, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return receipt{}, ErrConflict
	}
	return r, nil
}

// The synthetic receiving agent derives its answer from the checked
// checkpoint content only. No caller-provided expected hash enters this path.
func fixtureResult(c Checkpoint) string {
	type item struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	finished := []item{}
	pending := []item{}
	for _, step := range c.Steps {
		value := item{step.ID, step.Text}
		if step.Status == "completed" {
			finished = append(finished, value)
		} else {
			pending = append(pending, value)
		}
	}
	return hash(struct {
		Schema    string `json:"schema"`
		Goal      string `json:"goal"`
		Summary   string `json:"summary"`
		Finished  []item `json:"finished"`
		Remaining []item `json:"remaining"`
	}{"orbitrun.fixture.destination.result.v1", c.Goal, fmt.Sprintf("%d completed, %d remaining", len(finished), len(pending)), finished, pending})
}

func Example(now time.Time) Spec {
	zeroSource, zeroDestination := int64(0), int64(0)
	s := Spec{Mode: "fixture", Workspace: fixtureWorkspace, Source: fixtureSource, Destination: fixtureDestination,
		Goal:              "Complete the synthetic frontend after verifying the backend contract.",
		Steps:             []Step{{ID: fixtureStep, Text: "Verify the backend contract."}, {ID: "frontend", Text: "Build and verify the frontend against the reviewed contract."}},
		Rules:             Rules{Match: "all", Conditions: []Rule{{Kind: "milestone", Name: "backend-ready"}, {Kind: "quota-crossing", Window: "short", BelowBPS: 5000}, {Kind: "quota-crossing", Window: "weekly", BelowBPS: 3000}}},
		SourceLimitMicros: &zeroSource, DestinationLimitMicros: &zeroDestination, ExpiresAt: now.UTC().Add(30 * time.Minute)}
	encoded, _, err := makeEnvelope(s, []string{fixtureStep})
	if err != nil {
		return s
	}
	packet, err := ExtractEnvelope(encoded)
	if err == nil {
		s.ExpectedResultSHA256 = fixtureResult(packet.Checkpoint)
	}
	return s
}
