package web

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// menubarAccountUsage pairs one account's current payload with the outcome of
// the storage read that built it, so the menubar can serve its last good card
// instead of an empty payload when that read failed.
type menubarAccountUsage struct {
	Usage   map[string]interface{}
	ReadOK  bool
	HasData bool
}

// Sessions returns session data (API endpoint)
func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	provider, err := h.getProviderFromRequest(r)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	if h.store == nil {
		respondJSON(w, http.StatusOK, []interface{}{})
		return
	}

	if provider == "both" {
		h.sessionsBoth(w, r)
		return
	}

	var (
		sessions []*store.Session
		queryErr error
	)
	if provider == "codex" {
		accountID := parseCodexAccountID(r)
		sessions, queryErr = h.queryCodexSessionsByAccount(accountID)
	} else if provider == "minimax" {
		sessions, queryErr = h.queryMiniMaxSessions(h.parseMiniMaxAccountID(r))
	} else {
		sessions, queryErr = h.store.QuerySessionHistory(h.mistralSessionProvider(provider))
	}
	if queryErr != nil {
		h.logger.Error("failed to query sessions", "error", queryErr)
		respondError(w, http.StatusInternalServerError, "failed to query sessions")
		return
	}

	response := []map[string]interface{}{}
	for _, session := range sessions {
		sessionMap := map[string]interface{}{
			"id":                  session.ID,
			"startedAt":           session.StartedAt.Format(time.RFC3339),
			"endedAt":             nil,
			"pollInterval":        session.PollInterval,
			"maxSubRequests":      session.MaxSubRequests,
			"maxSearchRequests":   session.MaxSearchRequests,
			"maxToolRequests":     session.MaxToolRequests,
			"startSubRequests":    session.StartSubRequests,
			"startSearchRequests": session.StartSearchRequests,
			"startToolRequests":   session.StartToolRequests,
			"snapshotCount":       session.SnapshotCount,
		}

		if session.EndedAt != nil {
			sessionMap["endedAt"] = session.EndedAt.Format(time.RFC3339)
		}

		response = append(response, sessionMap)
	}

	respondJSON(w, http.StatusOK, response)
}

func minimaxSessionTimeChanged(a, b *time.Time) bool {
	switch {
	case a == nil && b == nil:
		return false
	case a == nil || b == nil:
		return true
	default:
		return a.Sub(*b).Abs() > time.Second
	}
}

func (h *Handler) queryMiniMaxSessions(accountID int64) ([]*store.Session, error) {
	if h.store == nil {
		return []*store.Session{}, nil
	}

	now := time.Now().UTC()
	minimaxAccID := accountID
	if minimaxAccID == 0 {
		minimaxAccID = h.defaultMiniMaxAccountID()
	}
	snapshots, err := h.store.QueryMiniMaxRange(now.Add(-30*24*time.Hour), now, minimaxAccID, minimaxInsightSampleLimit)
	if err != nil {
		return nil, err
	}
	if len(snapshots) == 0 {
		return []*store.Session{}, nil
	}

	latest := snapshots[len(snapshots)-1]
	if latest == nil || !latest.IsSharedQuota() {
		return h.store.QuerySessionHistory("minimax")
	}

	samples := minimaxMergedSamplesFromSnapshots(snapshots)
	if len(samples) == 0 {
		return []*store.Session{}, nil
	}

	pollInterval := 5 * time.Minute
	if h.config != nil && h.config.PollInterval > 0 {
		pollInterval = h.config.PollInterval
	}
	idleGap := 2 * pollInterval
	if idleGap < 10*time.Minute {
		idleGap = 10 * time.Minute
	}

	buildSession := func(group []minimaxMergedSample, active bool) *store.Session {
		first := group[0]
		last := group[len(group)-1]
		peakUsed := first.Used
		peakWeeklyUsed := first.WeeklyUsed
		for _, sample := range group[1:] {
			if sample.Used > peakUsed {
				peakUsed = sample.Used
			}
			if sample.WeeklyUsed > peakWeeklyUsed {
				peakWeeklyUsed = sample.WeeklyUsed
			}
		}

		session := &store.Session{
			ID:                  fmt.Sprintf("minimax-%d", first.CapturedAt.UnixNano()),
			StartedAt:           first.CapturedAt,
			PollInterval:        int(pollInterval / time.Millisecond),
			MaxSubRequests:      float64(peakUsed),
			StartSubRequests:    float64(first.Used),
			MaxSearchRequests:   float64(peakWeeklyUsed),
			StartSearchRequests: float64(first.WeeklyUsed),
			MaxToolRequests:     float64(first.WeeklyTotal),
			SnapshotCount:       len(group),
		}
		if !active {
			endedAt := last.CapturedAt
			session.EndedAt = &endedAt
		}
		return session
	}

	shouldSplit := func(prev, curr minimaxMergedSample) bool {
		if curr.CapturedAt.Sub(prev.CapturedAt) > idleGap {
			return true
		}
		if curr.Used < prev.Used {
			return true
		}
		if minimaxSessionTimeChanged(prev.ResetAt, curr.ResetAt) {
			return true
		}
		if minimaxSessionTimeChanged(prev.WindowStart, curr.WindowStart) {
			return true
		}
		if minimaxSessionTimeChanged(prev.WindowEnd, curr.WindowEnd) {
			return true
		}
		return false
	}

	groups := make([][]minimaxMergedSample, 0, 4)
	currentGroup := []minimaxMergedSample{samples[0]}
	for i := 1; i < len(samples); i++ {
		prev := samples[i-1]
		curr := samples[i]
		if shouldSplit(prev, curr) {
			groups = append(groups, currentGroup)
			currentGroup = []minimaxMergedSample{curr}
			continue
		}
		currentGroup = append(currentGroup, curr)
	}
	groups = append(groups, currentGroup)

	sessions := make([]*store.Session, 0, len(groups))
	for _, group := range groups {
		if len(group) == 0 {
			continue
		}
		active := now.Sub(group[len(group)-1].CapturedAt) <= idleGap
		sessions = append(sessions, buildSession(group, active))
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartedAt.After(sessions[j].StartedAt)
	})

	return sessions, nil
}

// sessionsBoth returns sessions from both providers.
func (h *Handler) sessionsBoth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{}
	codexAccountID := parseCodexAccountID(r)

	buildSessionList := func(provider string) []map[string]interface{} {
		var (
			sessions []*store.Session
			err      error
		)
		if provider == "codex" {
			sessions, err = h.queryCodexSessionsByAccount(codexAccountID)
		} else if provider == "minimax" {
			sessions, err = h.queryMiniMaxSessions(h.parseMiniMaxAccountID(r))
		} else {
			sessions, err = h.store.QuerySessionHistory(h.mistralSessionProvider(provider))
		}
		if err != nil {
			return nil
		}
		var list []map[string]interface{}
		for _, s := range sessions {
			m := map[string]interface{}{
				"id":                  s.ID,
				"startedAt":           s.StartedAt.Format(time.RFC3339),
				"endedAt":             nil,
				"pollInterval":        s.PollInterval,
				"maxSubRequests":      s.MaxSubRequests,
				"maxSearchRequests":   s.MaxSearchRequests,
				"maxToolRequests":     s.MaxToolRequests,
				"startSubRequests":    s.StartSubRequests,
				"startSearchRequests": s.StartSearchRequests,
				"startToolRequests":   s.StartToolRequests,
				"snapshotCount":       s.SnapshotCount,
			}
			if s.EndedAt != nil {
				m["endedAt"] = s.EndedAt.Format(time.RFC3339)
			}
			list = append(list, m)
		}
		return list
	}

	if h.config.HasProvider("mistral") {
		response["mistral"] = buildSessionList("mistral")
	}
	if h.config.HasProvider("synthetic") {
		response["synthetic"] = buildSessionList("synthetic")
	}
	if h.config.HasProvider("zai") {
		response["zai"] = buildSessionList("zai")
	}
	if h.config.HasProvider("anthropic") {
		response["anthropic"] = buildSessionList("anthropic")
	}
	if h.config.HasProvider("copilot") {
		response["copilot"] = buildSessionList("copilot")
	}
	if h.config.HasProvider("codex") {
		response["codex"] = buildSessionList("codex")
	}
	if h.config.HasProvider("antigravity") {
		response["antigravity"] = buildSessionList("antigravity")
	}
	if h.config.HasProvider("minimax") {
		response["minimax"] = buildSessionList("minimax")
	}
	if h.config.HasProvider("openrouter") {
		quotaType := "credits"
		var orCycles []map[string]interface{}
		if active, err := h.store.QueryActiveOpenRouterCycle(quotaType); err == nil && active != nil {
			orCycles = append(orCycles, openrouterCycleToMap(active))
		}
		if history, err := h.store.QueryOpenRouterCycleHistory(quotaType, 50); err == nil {
			for _, c := range history {
				orCycles = append(orCycles, openrouterCycleToMap(c))
			}
		}
		response["openrouter"] = map[string]interface{}{
			"groupBy":    quotaType,
			"provider":   "openrouter",
			"quotaNames": []string{"credits"},
			"cycles":     orCycles,
		}
	}

	if h.config.HasProvider("gemini") {
		response["gemini"] = buildSessionList("gemini")
	}
	if h.config.HasProvider("openrouter") {
		response["openrouter"] = buildSessionList("openrouter")
	}
	if h.config.HasProvider("moonshot") {
		response["moonshot"] = buildSessionList("moonshot")
	}
	if h.config.HasProvider("deepseek") {
		response["deepseek"] = buildSessionList("deepseek")
	}

	respondJSON(w, http.StatusOK, response)
}

func (h *Handler) queryCodexSessionsByAccount(accountID int64) ([]*store.Session, error) {
	targetProvider := fmt.Sprintf("codex:%d", accountID)
	sessions, err := h.store.QuerySessionHistory(targetProvider)
	if err != nil {
		return nil, err
	}

	// Backward compatibility for older single-account sessions stored as plain "codex".
	if accountID == DefaultCodexAccountID {
		legacy, legacyErr := h.store.QuerySessionHistory("codex")
		if legacyErr != nil {
			return nil, legacyErr
		}
		sessions = append(sessions, legacy...)
	}

	if len(sessions) <= 1 {
		return sessions, nil
	}

	byID := make(map[string]*store.Session, len(sessions))
	for _, sess := range sessions {
		if _, exists := byID[sess.ID]; !exists {
			byID[sess.ID] = sess
		}
	}

	merged := make([]*store.Session, 0, len(byID))
	for _, sess := range byID {
		merged = append(merged, sess)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].StartedAt.After(merged[j].StartedAt)
	})

	return merged, nil
}
