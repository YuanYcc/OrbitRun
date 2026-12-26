package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// codexSnapshotStaleAfter is how old a Codex snapshot may be before the
// dashboard marks it stale. The poll interval is one minute, so anything much
// older means the account is not being polled (paused, orphaned, or offline).
const codexSnapshotStaleAfter = 15 * time.Minute

// snapshotStale reports whether a snapshot captured at capturedAt is too old to
// present as live data. A zero capturedAt is treated as not stale.
func snapshotStale(now, capturedAt time.Time) bool {
	if capturedAt.IsZero() {
		return false
	}
	return now.Sub(capturedAt) > codexSnapshotStaleAfter
}

// respondJSON sends a JSON response
func respondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	// Every API response is live quota data; a stale browser cache served as
	// "now" is indistinguishable from fresh data and defeats the age labels
	// (macOS WKWebView was observed serving a day-old menubar summary). This is
	// applied at respondJSON rather than per menubar endpoint because the
	// dashboard has the same problem and no API response here is cacheable;
	// the service worker does not cache /api/ paths, so no other client relied
	// on revalidation.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// respondError sends an error response
func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, map[string]string{"error": message})
}

// isMaxBytesError checks if an error is from http.MaxBytesReader
func isMaxBytesError(err error) bool {
	if err == nil {
		return false
	}
	// MaxBytesReader returns an error with a specific message
	return strings.Contains(err.Error(), "http: request body too large")
}

// parseTimeRange parses a time range string (1h, 6h, 24h, 1d, 7d, 30d)
func parseTimeRange(rangeStr string) (time.Duration, error) {
	if rangeStr == "" {
		return 6 * time.Hour, nil
	}

	switch rangeStr {
	case "1h":
		return time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	case "24h", "1d":
		return 24 * time.Hour, nil
	case "7d":
		return 7 * 24 * time.Hour, nil
	case "30d":
		return 30 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("invalid range: %s", rangeStr)
	}
}

// maxChartPoints is the target number of data points for chart responses.
// Charts beyond this density add no visual value on typical displays (~1000px wide)
// but increase JSON size and browser rendering time.
const maxChartPoints = 500

// downsampleStep returns the step size to reduce n items to at most max items.
// Returns 1 if no downsampling is needed.
func downsampleStep(n, max int) int {
	if n <= max || max <= 0 {
		return 1
	}
	return (n + max - 1) / max // ceil division
}

// parseInsightsRange parses the insights range param, defaulting to 7d.
func parseInsightsRange(rangeStr string) time.Duration {
	switch rangeStr {
	case "1d":
		return 24 * time.Hour
	case "30d":
		return 30 * 24 * time.Hour
	default:
		return 7 * 24 * time.Hour // default "7d"
	}
}

// formatDuration formats a duration as a human-readable string (e.g., "4d 11h" or "3h 16m")
func formatDuration(d time.Duration) string {
	if d < 0 {
		return "Resetting..."
	}

	totalHours := int(d.Hours())
	days := totalHours / 24
	hours := totalHours % 24
	minutes := int(d.Minutes()) % 60

	if days > 0 && hours > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	} else if days > 0 {
		return fmt.Sprintf("%dd %dm", days, minutes)
	} else if hours > 0 && minutes > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	} else if hours > 0 {
		return fmt.Sprintf("%dh", hours)
	} else {
		return fmt.Sprintf("%dm", minutes)
	}
}

// putResetCountdown sets timeUntilReset and timeUntilResetSeconds for a reset
// that is until away. A reset already in the past, from a snapshot taken
// before it, reads as "reset due" with resetElapsed set, not as a negative
// countdown that says "Resetting..." until the next poll (#147).
func putResetCountdown(m map[string]interface{}, until time.Duration) {
	if until <= 0 {
		m["timeUntilReset"] = "reset due"
		m["timeUntilResetSeconds"] = int64(0)
		m["resetElapsed"] = true
		return
	}
	m["timeUntilReset"] = formatDuration(until)
	m["timeUntilResetSeconds"] = int64(until.Seconds())
}

// truncateName truncates a name to maxLen characters with ellipsis.
func truncateName(name string, maxLen int) string {
	if len(name) <= maxLen {
		return name
	}
	return name[:maxLen-1] + "..."
}
