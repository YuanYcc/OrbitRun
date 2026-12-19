package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// HistoryPoint is one stored quota observation. Utilization is the raw value
// from the snapshot table. This reader does not convert percent to a fraction
// and does not invent a limit.
type HistoryPoint struct {
	At          time.Time
	AccountID   int64
	Utilization float64
	ResetsAt    time.Time
	ResetKnown  bool
}

// ErrHistoryUnsupported means this build does not know how to read that
// provider's snapshot tables. The caller must say the history is unavailable.
var ErrHistoryUnsupported = fmt.Errorf("history is not mapped for this provider")

// QuotaHistory reads local snapshot rows for provider and quotaName.
// accountID < 0 returns every account. limitN caps the newest rows, then
// this function returns them oldest first. Break equal timestamps by ID.
func (s *Store) QuotaHistory(provider, quotaName string, accountID int64, limitN int) ([]HistoryPoint, error) {
	return s.QuotaHistoryContext(context.Background(), provider, quotaName, accountID, limitN)
}

// QuotaHistoryContext releases database work if a dashboard client disconnects.
func (s *Store) QuotaHistoryContext(ctx context.Context, provider, quotaName string, accountID int64, limitN int) ([]HistoryPoint, error) {
	if quotaName == "" {
		return nil, fmt.Errorf("quota name is required")
	}
	if limitN <= 0 || limitN > 500 {
		limitN = 500
	}
	var recent, values string
	var query string
	switch provider {
	case "anthropic":
		recent = "SELECT id, account_id, captured_at FROM anthropic_snapshots"
		values = "anthropic_quota_values q INDEXED BY idx_anthropic_quota_values_snapshot"
		query = `
			SELECT s.captured_at, s.account_id, q.utilization, q.resets_at
			FROM anthropic_quota_values q
			JOIN anthropic_snapshots s ON s.id = q.snapshot_id
			WHERE q.quota_name = ?`
	case "codex":
		recent = "SELECT id, account_id, captured_at FROM codex_snapshots"
		values = "codex_quota_values q INDEXED BY idx_codex_quota_values_snapshot"
		query = `
			SELECT s.captured_at, s.account_id, q.utilization, q.resets_at
			FROM codex_quota_values q
			JOIN codex_snapshots s ON s.id = q.snapshot_id
			WHERE q.quota_name = ?`
	case "grok":
		query = `
			SELECT s.captured_at, s.account_id, q.utilization, q.resets_at
			FROM grok_quota_values q
			JOIN grok_snapshots s ON s.id = q.snapshot_id
			WHERE q.quota_name = ?`
	case "kimi":
		query = `
			SELECT s.captured_at, s.account_id, q.utilization, q.resets_at
			FROM kimi_quota_values q
			JOIN kimi_snapshots s ON s.id = q.snapshot_id
			WHERE q.quota_name = ?`
	case "gemini":
		query = `
			SELECT s.captured_at, 0, q.usage_percent, q.reset_time
			FROM gemini_quota_values q
			JOIN gemini_snapshots s ON s.id = q.snapshot_id
			WHERE q.model_id = ?`
	case "minimax":
		query = `
			SELECT s.captured_at, 0, q.used_percent, q.reset_at
			FROM minimax_model_values q
			JOIN minimax_snapshots s ON s.id = q.snapshot_id
			WHERE q.model_name = ?`
	case "copilot":
		query = `
			SELECT s.captured_at, 0, (100.0 - q.percent_remaining), COALESCE(s.reset_date, '')
			FROM copilot_quota_values q
			JOIN copilot_snapshots s ON s.id = q.snapshot_id
			WHERE q.quota_name = ? AND q.unlimited = 0`
	default:
		return nil, fmt.Errorf("%w: %s", ErrHistoryUnsupported, provider)
	}
	// On every refresh the common windows only need a handful of observations.
	// Probe the newest snapshots in captured_at index order, then look up each
	// snapshot's own quotas. Driving the join by quota_name instead would sort
	// the entire account history for every poll. For sparse or missing windows
	// use the complete query below so no older observations are silently lost.
	if recent != "" {
		var args []any
		if accountID >= 0 {
			recent += " WHERE account_id = ?"
			args = append(args, accountID)
		}
		recent += " ORDER BY captured_at DESC, id DESC LIMIT ?"
		probe := `SELECT s.captured_at, s.account_id, q.utilization, q.resets_at
            FROM (` + recent + `) s
            CROSS JOIN ` + values + ` ON q.snapshot_id = s.id
            WHERE q.quota_name = ?
            ORDER BY s.captured_at DESC, s.id DESC LIMIT ?`
		points, err := s.historyRows(ctx, probe, append(args, 2*limitN, quotaName, limitN)...)
		if err != nil || len(points) == limitN {
			return points, err
		}
	}

	args := []any{quotaName}
	if accountID >= 0 && (provider == "anthropic" || provider == "codex" || provider == "grok" || provider == "kimi") {
		query += " AND s.account_id = ?"
		args = append(args, accountID)
	}
	query += " ORDER BY s.captured_at DESC, s.id DESC LIMIT ?"
	args = append(args, limitN)

	return s.historyRows(ctx, query, args...)
}

func (s *Store) historyRows(ctx context.Context, query string, args ...any) ([]HistoryPoint, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []HistoryPoint
	for rows.Next() {
		var captured string
		var account int64
		var util float64
		var resets sql.NullString
		if err := rows.Scan(&captured, &account, &util, &resets); err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, captured)
		if err != nil {
			at, err = time.Parse(time.RFC3339, captured)
			if err != nil {
				continue
			}
		}
		point := HistoryPoint{At: at, AccountID: account, Utilization: util}
		if resets.Valid && resets.String != "" {
			if ts, err := time.Parse(time.RFC3339Nano, resets.String); err == nil {
				point.ResetsAt = ts
				point.ResetKnown = true
			} else if ts, err := time.Parse(time.RFC3339, resets.String); err == nil {
				point.ResetsAt = ts
				point.ResetKnown = true
			}
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(points)-1; i < j; i, j = i+1, j-1 {
		points[i], points[j] = points[j], points[i]
	}
	return points, nil
}

// QuotaNames lists the distinct quota names stored for a mapped provider.
func (s *Store) QuotaNames(provider string) ([]string, error) {
	return s.QuotaNamesContext(context.Background(), provider)
}

// QuotaNamesContext is the cancellable form of QuotaNames.
func (s *Store) QuotaNamesContext(ctx context.Context, provider string) ([]string, error) {
	var query string
	switch provider {
	case "anthropic":
		query = `SELECT DISTINCT quota_name FROM anthropic_quota_values ORDER BY quota_name`
	case "codex":
		query = `SELECT DISTINCT quota_name FROM codex_quota_values ORDER BY quota_name`
	case "grok":
		query = `SELECT DISTINCT quota_name FROM grok_quota_values ORDER BY quota_name`
	case "kimi":
		query = `SELECT DISTINCT quota_name FROM kimi_quota_values ORDER BY quota_name`
	case "gemini":
		query = `SELECT DISTINCT model_id FROM gemini_quota_values ORDER BY model_id`
	case "minimax":
		query = `SELECT DISTINCT model_name FROM minimax_model_values ORDER BY model_name`
	case "copilot":
		query = `SELECT DISTINCT quota_name FROM copilot_quota_values WHERE unlimited = 0 ORDER BY quota_name`
	default:
		return nil, fmt.Errorf("%w: %s", ErrHistoryUnsupported, provider)
	}
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
