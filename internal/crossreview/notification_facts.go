// SPDX-License-Identifier: AGPL-3.0-only
package crossreview

import (
	"context"
	"database/sql"
	"errors"
)

// NotificationState reads only closed flags/integers from the current persisted
// case. Do not load reports, prompts, reviewer/account names, paths, proofs,
// or packets into the notification layer. No Host, Lookup, or Store is needed.
// Reuse the same verdict reducer as the workbench instead of guessing from a
// returned HTTP error or duplicating summary precedence in another package.
func NotificationState(ctx context.Context, tx *sql.Tx, id, task string, rev int64) (string, error) {
	var rounds, cap, slots int
	// TEXT cast is deliberate: established case snapshots are JSON in BLOBs.
	// The guarded CASE keeps malformed/oversized old rows out of JSON operators.
	const doc = `CASE WHEN length(data)<=524288 AND json_valid(CAST(data AS TEXT)) THEN CAST(data AS TEXT) ELSE '{}' END`
	const framed = `WITH snap AS (SELECT ` + doc + ` AS d,source_run FROM crossreview_cases WHERE id=? AND source_task=? AND version=?) `
	err := tx.QueryRowContext(ctx, framed+`
SELECT json_array_length(d,'$.rounds'),json_extract(d,'$.maxRounds'),json_array_length(d,'$.rounds[#-1].reviewers')
FROM snap WHERE json_extract(d,'$.id')=? AND json_extract(d,'$.source.task')=?
 AND json_extract(d,'$.source.run')=source_run AND json_type(d,'$.revision')='integer' AND json_extract(d,'$.revision')=?
 AND json_type(d,'$.maxRounds')='integer' AND json_extract(d,'$.maxRounds') BETWEEN 1 AND 3 AND json_type(d,'$.rounds')='array'
 AND json_type(d,'$.rounds[#-1].number')='integer' AND json_type(d,'$.rounds[#-1].reviewers')='array' AND json_array_length(d,'$.rounds')=json_extract(d,'$.rounds[#-1].number')
`, id, task, rev, id, task, rev).Scan(&rounds, &cap, &slots)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrEvidence
	}
	if err != nil {
		return "", err
	}
	if cap < 1 || cap > 3 || rounds < 1 || rounds > cap || slots < 1 || slots > 3 {
		return "", ErrEvidence
	}
	c := Case{MaxRounds: cap, Rounds: []Round{{Number: rounds}}}
	// SQL returns enum indices/booleans only, including for a malformed value.
	// A terminal reported slot needs actual stored session and proof digests.
	rows, err := tx.QueryContext(ctx, framed+`
SELECT CASE CASE WHEN j.type='object' THEN json_extract(j.value,'$.state') END
 WHEN 'waiting' THEN 1 WHEN 'claimed' THEN 2 WHEN 'uncertain' THEN 3 WHEN 'not-sent' THEN 4 WHEN 'reported' THEN 5 ELSE 0 END,
 CASE CASE WHEN j.type='object' THEN json_extract(j.value,'$.result.verdict') END
 WHEN 'approve' THEN 1 WHEN 'changes-requested' THEN 2 WHEN 'cannot-assess' THEN 3 ELSE 0 END,
 CASE WHEN j.type='object' THEN coalesce(length(json_extract(j.value,'$.run'))=32 AND json_extract(j.value,'$.run') NOT GLOB '*[^0-9a-f]*',0) ELSE 0 END,
 CASE WHEN j.type='object' THEN coalesce(length(json_extract(j.value,'$.receipt'))=64 AND json_extract(j.value,'$.receipt') NOT GLOB '*[^0-9a-f]*'
 AND length(json_extract(j.value,'$.sessionKey'))=64 AND json_extract(j.value,'$.sessionKey') NOT GLOB '*[^0-9a-f]*',0) ELSE 0 END,
 CASE WHEN j.type='object' THEN EXISTS(SELECT 1 FROM json_each(j.value,'$.result.findings') f
 WHERE CASE WHEN f.type='object' THEN json_extract(f.value,'$.severity')='blocking' ELSE 0 END) ELSE 0 END,
 coalesce(CASE WHEN j.type='object' THEN CASE json_extract(j.value,'$.result.verdict')
  WHEN 'approve' THEN json_type(j.value,'$.result.reason') IS NULL AND json_type(j.value,'$.result.findings') IS NULL
  WHEN 'cannot-assess' THEN json_type(j.value,'$.result.reason')='text' AND length(trim(json_extract(j.value,'$.result.reason')))>0 AND json_type(j.value,'$.result.findings') IS NULL
  WHEN 'changes-requested' THEN json_type(j.value,'$.result.findings')='array' AND json_array_length(j.value,'$.result.findings') BETWEEN 1 AND 16
   AND NOT EXISTS(SELECT 1 FROM json_each(j.value,'$.result.findings') f
    WHERE CASE WHEN f.type='object' THEN coalesce(json_extract(f.value,'$.severity') IN ('minor','major','blocking'),0)=0 ELSE 1 END)
  ELSE 0 END ELSE 0 END,0)
FROM snap,json_each(d,'$.rounds[#-1].reviewers') j ORDER BY j.key`, id, task, rev)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	states := [...]string{"", "waiting", "claimed", "uncertain", "not-sent", "reported"}
	verdicts := [...]string{"", Approve, Changes, Unable}
	for rows.Next() {
		var s, v int
		var run, proof, blocking, validTerminal bool
		if e := rows.Scan(&s, &v, &run, &proof, &blocking, &validTerminal); e != nil {
			return "", e
		}
		if s == 0 || (s != 1 && !run) || (s == 5 && (!proof || v == 0 || !validTerminal)) || (s != 5 && (v != 0 || proof || blocking)) || (blocking && v != 2) {
			return "", ErrEvidence
		}
		x := Slot{State: states[s]}
		if s == 5 {
			x.Result = &Report{Verdict: verdicts[v]}
			if blocking {
				x.Result.Findings = []Finding{{Severity: "blocking"}}
			}
		}
		c.Rounds[0].Slots = append(c.Rounds[0].Slots, x)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(c.Rounds[0].Slots) != slots {
		return "", ErrEvidence
	}
	return c.Summary().State, nil
}
