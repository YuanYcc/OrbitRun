package web

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/onllm-dev/onwatch/v2/internal/api"
	"github.com/onllm-dev/onwatch/v2/internal/store"
)

// insightsAnthropic returns Anthropic deep analytics.
func (h *Handler) insightsAnthropic(w http.ResponseWriter, r *http.Request, rangeDur time.Duration) {
	hidden := h.getHiddenInsightKeys()
	respondInsights(w, h.buildAnthropicInsightsForAccount(hidden, rangeDur, h.anthropicRequestAccount(r)))
}

// buildAnthropicInsights builds the System default account's insights.
func (h *Handler) buildAnthropicInsights(hidden map[string]bool, rangeDur time.Duration) insightsResponse {
	return h.buildAnthropicInsightsForAccount(hidden, rangeDur, 0)
}

// buildAnthropicInsightsForAccount builds one account's insights with
// per-quota analytics.
func (h *Handler) buildAnthropicInsightsForAccount(hidden map[string]bool, rangeDur time.Duration, account int64) insightsResponse {
	account = h.anthropicResolveAccount(account)
	resp := insightsResponse{Stats: []insightStat{}, Insights: []insightItem{}}
	if h.store == nil {
		return resp
	}
	// The newest value of each quota, merged across statusline samples (5-hour
	// and weekly only) and API polls, like the quota cards: a per-model card
	// must not come and go with whichever sample arrived last.
	latest, err := h.store.QueryAnthropicLatestPerQuotaForAccount(account)
	markPartial(&resp.partial, err)
	if err != nil || len(latest) == 0 {
		resp.Insights = append(resp.Insights, insightItem{
			Type: "info", Severity: "info",
			Title: "Getting Started",
			Desc:  "Keep OrbitRun running to collect Anthropic usage data. Insights will appear after a few snapshots.",
		})
		return resp
	}

	// Completed windows of the 5-hour and weekly limits, for the tiles:
	// grouped by reset time like the windows-this-week card, and only those
	// that were used.
	quotaBillingCount := map[string]int{}
	quotaBillingAvg := map[string]float64{}
	// The last 30 days, read from at most 200 cycles: one window can be
	// recorded many times, so 50 records could hold only a day or two.
	since := time.Now().Add(-30 * 24 * time.Hour)
	for _, name := range []string{"five_hour", "seven_day"} {
		cycles, err := h.store.QueryAnthropicCycleHistoryForAccount(account, name, 200)
		if err != nil {
			continue
		}
		var sum float64
		for _, w := range anthropicWindows(cycles, anthropicWindowLength(name)) {
			if w.peak > 0 && !w.start.Before(since) {
				quotaBillingCount[name]++
				sum += w.peak
			}
		}
		if n := quotaBillingCount[name]; n > 0 {
			quotaBillingAvg[name] = sum / float64(n)
		}
	}

	idle := h.anthropicIdleQuotas(account)
	byName := map[string]api.AnthropicQuota{}
	for _, q := range latest {
		if !idle[q.Name] {
			byName[q.Name] = api.AnthropicQuota{Name: q.Name, Utilization: q.Utilization, ResetsAt: q.ResetsAt}
		}
	}

	// ═══ Tiles: what a typical window and week look like ═══
	for _, tile := range []struct{ name, typical, now, unit string }{
		{"five_hour", "Typical 5-hour window", "5-hour window now", "window"},
		{"seven_day", "Typical week", "This week so far", "week"},
	} {
		q, ok := byName[tile.name]
		if !ok {
			continue
		}
		if count := quotaBillingCount[tile.name]; count > 0 {
			unit := tile.unit
			if count > 1 {
				unit += "s"
			}
			resp.Stats = append(resp.Stats, insightStat{
				Value:    fmt.Sprintf("%.0f%%", quotaBillingAvg[tile.name]),
				Label:    tile.typical,
				Sublabel: fmt.Sprintf("avg of %d %s", count, unit),
			})
		} else {
			resp.Stats = append(resp.Stats, insightStat{Value: fmt.Sprintf("%.0f%%", q.Utilization), Label: tile.now})
		}
	}

	// ═══ Cards, always in this order ═══
	// 1-2. Where the 5-hour window and the week are heading.
	for _, name := range []string{"five_hour", "seven_day"} {
		if q, ok := byName[name]; ok && !hidden["forecast_"+name] {
			resp.Insights = append(resp.Insights, h.anthropicPaceInsight(account, q))
		}
	}
	// 3. How the 5-hour limit has been used this week.
	if !hidden["windows_this_week"] {
		if item, ok := h.anthropicWindowsThisWeek(account, byName); ok {
			resp.Insights = append(resp.Insights, item)
		}
	}
	// 4. Per-model weekly limits in use.
	others := make([]api.AnthropicQuota, 0, len(byName))
	for name, q := range byName {
		if name != "five_hour" && name != "seven_day" && !hidden["forecast_"+name] {
			others = append(others, q)
		}
	}
	sort.Slice(others, func(i, j int) bool {
		left, right := anthropicQuotaDisplayOrder(others[i].Name), anthropicQuotaDisplayOrder(others[j].Name)
		if left != right {
			return left < right
		}
		return others[i].Name < others[j].Name
	})
	for _, q := range others {
		resp.Insights = append(resp.Insights, h.anthropicPaceInsight(account, q))
	}

	// If no insights at all, add a getting-started message
	if len(resp.Insights) == 0 {
		resp.Insights = append(resp.Insights, insightItem{
			Type: "info", Severity: "info",
			Title: "Getting Started",
			Desc:  "Keep OrbitRun running to build up usage data. Deep insights will appear after a few cycles.",
		})
	}

	return resp
}

// anthropicIdleFor is how long a per-model quota must stay at 0% before it is
// hidden. It shows again on first use.
const anthropicIdleFor = 21 * 24 * time.Hour

// anthropicIdleQuotas lists the account's per-model quotas that have been at
// 0% for anthropicIdleFor. The 5-hour and weekly limits always show.
func (h *Handler) anthropicIdleQuotas(account int64) map[string]bool {
	if h.store == nil {
		return nil
	}
	idle, err := h.store.QueryAnthropicIdleQuotasForAccount(account, anthropicIdleFor)
	if err != nil {
		h.logger.Warn("failed to query idle Anthropic quotas", "error", err)
		return nil
	}
	delete(idle, "five_hour")
	delete(idle, "seven_day")
	return idle
}

// anthropicWindowLength is how long one window of a quota lasts, 0 if unknown.
func anthropicWindowLength(name string) time.Duration {
	switch {
	case name == "five_hour":
		return 5 * time.Hour
	case strings.HasPrefix(name, "seven_day"):
		return 7 * 24 * time.Hour
	}
	return 0
}

// anthropicInsightTitle names a quota on its insight card.
func anthropicInsightTitle(name string) string {
	switch name {
	case "five_hour":
		return "5-hour window"
	case "seven_day":
		return "Weekly limit"
	}
	return api.AnthropicDisplayName(name)
}

// anthropicPaceInsight answers "will I hit this limit before it resets?".
// For the 5-hour window the pace is the current one, from the last 30 minutes
// of readings: a window is used in bursts, and one that has stopped ends
// where it is. For a weekly limit it is the pace so far, the use divided by
// the time the week has run. Each falls back to the other. The card gives
// one outcome: when the limit is reached, or the share used at the reset.
func (h *Handler) anthropicPaceInsight(account int64, q api.AnthropicQuota) insightItem {
	item := insightItem{Key: "forecast_" + q.Name, Type: "factual", Severity: "info", Title: anthropicInsightTitle(q.Name)}
	util := q.Utilization
	var resetIn time.Duration
	if q.ResetsAt != nil {
		resetIn = time.Until(*q.ResetsAt)
	}
	if resetIn > 0 {
		item.Sublabel = "resets in " + formatDuration(resetIn)
	}

	if util < 0.5 {
		item.Metric = "Not in use"
		item.Desc = "Nothing used in this window yet."
		return item
	}
	if util >= 100 {
		item.Type = "recommendation"
		item.Severity = "negative"
		item.Metric = "Limit reached"
		item.Desc = "This limit is used up."
		if resetIn > 0 {
			item.Desc = fmt.Sprintf("This limit is used up. It resets in %s.", formatDuration(resetIn))
		}
		return item
	}

	perHour, known, current := 0.0, false, false
	window := anthropicWindowLength(q.Name)
	timed := window > 0 && resetIn > 0 && resetIn < window
	soFar := func() {
		if elapsed := window - resetIn; timed && elapsed >= window/20 {
			perHour, known = util/elapsed.Hours(), true
		}
	}
	recent := func() {
		since := time.Now().Add(-30 * time.Minute)
		if timed {
			if start := q.ResetsAt.Add(-window); start.After(since) {
				since = start // readings from the previous window say nothing about this one
			}
		}
		if rate, ok := h.recentAnthropicRate(account, q.Name, since); ok {
			perHour, known, current = rate, true, true
		}
	}
	if q.Name == "five_hour" {
		recent()
		if !known {
			soFar()
		}
	} else {
		// Early in the window the pace so far is not meaningful yet, and a
		// recent burst would be worse: the card shows the use so far.
		soFar()
		if !known && !timed {
			recent()
		}
	}
	if !known || resetIn <= 0 {
		item.Metric = fmt.Sprintf("%.0f%% used", util)
		item.Desc = "The pace shows once a little more of this window has passed."
		if resetIn <= 0 {
			item.Desc = "No reset time is reported for this limit, so there is no forecast."
		}
		if util >= 80 {
			item.Severity = "warning"
		}
		if util >= 95 {
			item.Severity = "negative"
		}
		return item
	}

	if perHour <= 0 {
		item.Metric = fmt.Sprintf("~%.0f%% at reset", util)
		item.Desc = fmt.Sprintf("Nothing used in the last 30 minutes. If that holds, you end this window at %.0f%%.", util)
		if util >= 80 {
			item.Severity = "warning"
		}
		return item
	}
	pace := fmt.Sprintf("%.1f%%/hr", perHour)
	if resetIn > 24*time.Hour {
		pace = fmt.Sprintf("%.0f%%/day", perHour*24)
	}
	paceWords := "your pace so far"
	if current {
		paceWords = "your current pace"
	}
	// Compared in hours first: a tiny pace puts the limit centuries away,
	// past what a time.Duration can hold.
	if hoursToLimit := (100 - util) / perHour; hoursToLimit < resetIn.Hours() {
		toLimit := time.Duration(hoursToLimit * float64(time.Hour))
		item.Type = "recommendation"
		item.Severity = "negative"
		item.Metric = "Limit in " + formatDuration(toLimit)
		item.Desc = fmt.Sprintf("At %s (%s) you reach the limit in %s, %s before it resets.",
			paceWords, pace, formatDuration(toLimit), formatDuration(resetIn-toLimit))
		return item
	}
	atReset := util + perHour*resetIn.Hours()
	if atReset > 80 {
		item.Severity = "warning"
	}
	item.Metric = fmt.Sprintf("~%.0f%% at reset", atReset)
	item.Desc = fmt.Sprintf("At %s (%s) you'll have used about %.0f%% when it resets.", paceWords, pace, atReset)
	return item
}

// recentAnthropicRate is the use per hour over the readings since since: at
// least two, five minutes apart. Readings that fall, as across a reset, give
// no rate rather than a false "nothing used".
func (h *Handler) recentAnthropicRate(account int64, name string, since time.Time) (float64, bool) {
	points, err := h.store.QueryAnthropicUtilizationSeriesForAccount(account, name, since)
	if err != nil || len(points) < 2 {
		return 0, false
	}
	first, last := points[0], points[len(points)-1]
	elapsed := last.CapturedAt.Sub(first.CapturedAt)
	if elapsed < 5*time.Minute {
		return 0, false
	}
	delta := last.Utilization - first.Utilization
	if delta < 0 {
		return 0, false
	}
	return delta / elapsed.Hours(), true
}

// anthropicWindow is one window of a limit, however many cycles recorded it.
type anthropicWindow struct {
	resetsAt *time.Time
	start    time.Time
	peak     float64
}

// anthropicWindows groups reset cycles into the windows they belong to. A
// window is a reset time: cycles whose reset times lie within half a window
// of each other are one window recorded more than once, in whatever order
// (the reported reset time can shift by minutes, and history merged from two
// logins before they were kept apart alternates between two reset times).
// A cycle with no reset time (older history) joins the previous such window
// when it starts within one window length of it. Windows come out in time
// order with the highest peak seen.
func anthropicWindows(cycles []*store.AnthropicResetCycle, length time.Duration) []anthropicWindow {
	sorted := append([]*store.AnthropicResetCycle(nil), cycles...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].CycleStart.Before(sorted[j].CycleStart) })
	var windows []anthropicWindow
	lastNoReset := -1
next:
	for _, c := range sorted {
		if c.ResetsAt != nil {
			for i := range windows {
				w := &windows[i]
				if w.resetsAt == nil {
					continue
				}
				if gap := c.ResetsAt.Sub(*w.resetsAt); gap < length/2 && gap > -length/2 {
					if c.PeakUtilization > w.peak {
						w.peak = c.PeakUtilization
					}
					continue next
				}
			}
			windows = append(windows, anthropicWindow{resetsAt: c.ResetsAt, start: c.CycleStart, peak: c.PeakUtilization})
			continue
		}
		if lastNoReset >= 0 && c.CycleStart.Sub(windows[lastNoReset].start) < length {
			if c.PeakUtilization > windows[lastNoReset].peak {
				windows[lastNoReset].peak = c.PeakUtilization
			}
			continue
		}
		windows = append(windows, anthropicWindow{start: c.CycleStart, peak: c.PeakUtilization})
		lastNoReset = len(windows) - 1
	}
	return windows
}

// anthropicWindowsThisWeek counts the 5-hour windows used since the weekly
// limit last reset, with their average and busiest use. A window is a reset
// time: cycles whose reset times lie within half a window of each other are
// one window recorded more than once, in whatever order (the reported reset
// time can shift by minutes, and history merged from two logins before they
// were kept apart alternates between two reset times).
func (h *Handler) anthropicWindowsThisWeek(account int64, quotas map[string]api.AnthropicQuota) (insightItem, bool) {
	week, ok := quotas["seven_day"]
	if _, has5h := quotas["five_hour"]; !has5h || !ok || week.ResetsAt == nil {
		return insightItem{}, false
	}
	weekStart := week.ResetsAt.Add(-7 * 24 * time.Hour)
	cycles, err := h.store.QueryAnthropicCyclesSinceForAccount(account, "five_hour", weekStart)
	if err != nil {
		return insightItem{}, false
	}
	if active, err := h.store.QueryActiveAnthropicCycleForAccount(account, "five_hour"); err == nil && active != nil && !active.CycleStart.Before(weekStart) {
		cycles = append(cycles, active)
	}
	windows := anthropicWindows(cycles, 5*time.Hour)
	var used int
	var sum, busiest float64
	for _, w := range windows {
		if w.peak <= 0 {
			continue
		}
		used++
		sum += w.peak
		if w.peak > busiest {
			busiest = w.peak
		}
	}

	item := insightItem{Key: "windows_this_week", Type: "factual", Severity: "info", Title: "5-hour windows this week"}
	since := formatDuration(time.Since(weekStart))
	if used == 0 {
		item.Metric = "None yet"
		item.Sublabel = "this week"
		item.Desc = fmt.Sprintf("No 5-hour window used since your weekly limit reset %s ago.", since)
		return item, true
	}
	avg := sum / float64(used)
	item.Metric = fmt.Sprintf("%d used", used)
	item.Sublabel = fmt.Sprintf("avg %.0f%%, busiest %.0f%%", avg, busiest)
	item.Desc = fmt.Sprintf("Since your weekly limit reset %s ago you've used %d 5-hour windows, %.0f%% on average; the busiest reached %.0f%%.",
		since, used, avg, busiest)
	return item, true
}
