// SPDX-License-Identifier: AGPL-3.0-only
package dispatchnotify

import (
	"context"
	"database/sql"
	"errors"
	cr "github.com/onllm-dev/onwatch/v2/internal/crossreview"
)

const reviewTables = `
CREATE TABLE IF NOT EXISTS dn_review_seen(case_id TEXT PRIMARY KEY NOT NULL,task TEXT NOT NULL,rev INTEGER NOT NULL,kind TEXT NOT NULL,invalid INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS dn_review_cursor(id INTEGER PRIMARY KEY CHECK(id=1),after_id TEXT NOT NULL);
INSERT OR IGNORE INTO dn_review_cursor VALUES(1,'');
CREATE TABLE IF NOT EXISTS dn_review_target(entry TEXT PRIMARY KEY NOT NULL,case_id TEXT NOT NULL);
`

// Keep out arbitrary text even if an unrelated/corrupt record is put in the
// private DB. Use the actual saved original task, not a synthetic task ID.
const pendingReviews = ` FROM crossreview_cases c JOIN dispatch_meta m ON m.id=c.source_task
 LEFT JOIN dn_review_seen z ON z.case_id=c.id
 WHERE typeof(c.id)='text' AND length(c.id)=32 AND c.id NOT GLOB '*[^a-f0-9]*'
 AND typeof(c.source_task)='text' AND length(c.source_task)=32 AND c.source_task NOT GLOB '*[^a-f0-9]*'
 AND typeof(c.version)='integer' AND c.version BETWEEN 0 AND 9007199254740990
 AND (z.case_id IS NULL OR z.rev<c.version)`

func reviewSourcePresent(ctx context.Context, tx *sql.Tx) (bool, error) {
	var n int
	e := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('crossreview_cases','dispatch_meta')").Scan(&n)
	return n == 2, e
}
func reviewBacklog(ctx context.Context, tx *sql.Tx) (bool, error) {
	ok, e := reviewSourcePresent(ctx, tx)
	if e != nil || !ok {
		return false, e
	}
	var more bool
	e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1"+pendingReviews+")").Scan(&more)
	return more, e
}

type ReviewSync struct {
	Processed int  `json:"processed"`
	Skipped   int  `json:"skipped"`
	More      bool `json:"more"`
}

func sourceReviewKind(state string) Kind {
	switch state {
	case cr.Ready:
		return ReviewDecision
	case cr.Held:
		return ReceiptUnknown
	case cr.Escalated:
		return ReviewEscalated
	}
	return ""
}

// SyncReviews is a bounded pull-only projection of CURRENT persisted state.
// This is not an all-transitions audit log. Source execution never calls this
// package; broken inboxes cannot change/retry a provider run or its result.
func (c *Center) SyncReviews(ctx context.Context, limit int) (ReviewSync, error) {
	if limit < 1 || limit > 64 {
		return ReviewSync{}, ErrInput
	}
	var out ReviewSync
	e := c.write(ctx, func(tx *sql.Tx) error {
		ok, e := reviewSourcePresent(ctx, tx)
		if e != nil || !ok {
			return e
		}
		var after string
		if e = tx.QueryRowContext(ctx, "SELECT after_id FROM dn_review_cursor WHERE id=1").Scan(&after); e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT c.id,c.source_task,c.version,coalesce(z.kind,''),coalesce(z.task,'')"+pendingReviews+" ORDER BY CASE WHEN c.id>? THEN 0 ELSE 1 END,c.id LIMIT ?", after, limit+1)
		if e != nil {
			return e
		}
		type row struct {
			id, task string
			rev      int64
			previous Kind
			prevTask string
		}
		var batch []row
		for rows.Next() {
			var r row
			if e = rows.Scan(&r.id, &r.task, &r.rev, &r.previous, &r.prevTask); e != nil {
				rows.Close()
				return e
			}
			batch = append(batch, r)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(batch) > limit {
			out.More = true
			batch = batch[:limit]
		}
		at := c.now().UTC().UnixMilli()
		for _, r := range batch {
			state, err := cr.NotificationState(ctx, tx, r.id, r.task, r.rev)
			invalid := errors.Is(err, cr.ErrEvidence) || (r.prevTask != "" && r.prevTask != r.task)
			if err != nil && !invalid {
				return err
			}
			next := sourceReviewKind(state)
			if invalid {
				// Unverifiable is not a release pass, escalation, resolved decision, or
				// permission. Withdraw any now-unsubstantiated *active derived* notice.
				if _, e = tx.ExecContext(ctx, "DELETE FROM dn_entries WHERE resolved=0 AND id IN (SELECT entry FROM dn_review_target WHERE case_id=?)", r.id); e != nil {
					return e
				}
				next = ""
				out.Skipped++
			} else if r.previous != next {
				// Identity is (case,condition), not task-global. Equal revisions in other
				// cases cannot consume, coalesce with, or close this case's occurrence.
				if r.previous != "" {
					old := itemID("case:"+r.id, ReviewSource, r.previous)
					if _, e = tx.ExecContext(ctx, "UPDATE dn_entries SET resolved=1,pending=0,version=version+1 WHERE id=? AND resolved=0", old); e != nil {
						return e
					}
				}
				if next != "" {
					id := itemID("case:"+r.id, ReviewSource, next)
					if e = c.upsertEntry(ctx, tx, Event{r.task, ReviewSource, next, r.rev}, id, at); e != nil {
						return e
					}
					// A previous derived row may have been withdrawn or pruned. Its
					// stale acknowledgement must not match a later reappearance.
					if _, e = tx.ExecContext(ctx, "UPDATE dn_entries SET version=max(version,?) WHERE id=?", r.rev+1, id); e != nil {
						return e
					}
					if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO dn_review_target(entry,case_id) VALUES(?,?)", id, r.id); e != nil {
						return e
					}
				}
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO dn_review_seen(case_id,task,rev,kind,invalid) VALUES(?,?,?,?,?) ON CONFLICT(case_id) DO UPDATE SET rev=excluded.rev,kind=excluded.kind,invalid=excluded.invalid`, r.id, r.task, r.rev, next, invalid)
			if e != nil {
				return e
			}
			after = r.id
			out.Processed++
		}
		if out.Processed > 0 {
			_, e = tx.ExecContext(ctx, "UPDATE dn_review_cursor SET after_id=? WHERE id=1", after)
		}
		return e
	})
	if e != nil {
		return ReviewSync{}, e
	}
	return out, nil
}
