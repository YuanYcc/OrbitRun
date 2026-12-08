// Package pricing estimates API list price from token counts. Every figure is
// a list-price estimate in USD, dated and sourced. It is not an invoice.
// Unknown models stay unknown instead of being priced as zero.
package pricing

import (
	"math"
	"strings"
)

const (
	// AsOf is the date these list prices were recorded.
	AsOf = "2026-12-08"
	// Currency is the only currency this table uses.
	Currency = "USD"
)

// Kind distinguishes a number the integration reported from one this table computed.
const (
	KindReported = "reported"
	KindEstimate = "list_price_estimate"
	KindUnknown  = "unknown"
)

// Line is one published rate, USD per million tokens.
type Line struct {
	Model      string
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
	Source     string
}

// Table is the recorded list. Cache read is cheaper than input. Cache write
// is priced on its own, not as another input token. Sources are the public
// pricing pages; the numbers are the rates recorded on AsOf.
var Table = []Line{
	{Model: "claude-sonnet", Input: 3, Output: 15, CacheRead: 0.30, CacheWrite: 3.75, Source: "https://www.anthropic.com/pricing"},
	{Model: "claude-haiku", Input: 1, Output: 5, CacheRead: 0.10, CacheWrite: 1.25, Source: "https://www.anthropic.com/pricing"},
	{Model: "claude-opus", Input: 15, Output: 75, CacheRead: 1.50, CacheWrite: 18.75, Source: "https://www.anthropic.com/pricing"},
	{Model: "gpt-4.1", Input: 2, Output: 8, CacheRead: 0.50, CacheWrite: 0, Source: "https://openai.com/api/pricing"},
	{Model: "gpt-4.1-mini", Input: 0.40, Output: 1.60, CacheRead: 0.10, CacheWrite: 0, Source: "https://openai.com/api/pricing"},
	{Model: "gpt-4o", Input: 2.50, Output: 10, CacheRead: 1.25, CacheWrite: 0, Source: "https://openai.com/api/pricing"},
	{Model: "gpt-4o-mini", Input: 0.15, Output: 0.60, CacheRead: 0.075, CacheWrite: 0, Source: "https://openai.com/api/pricing"},
}

// Usage is a token split. Prompt tokens are uncached input. Cache read and
// cache write are separate so a cached token is not billed as a full input token.
type Usage struct {
	Model               string
	UncachedInputTokens int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheWriteTokens    int64
}

// Estimate is the result. Known is false when the model is not in the table.
type Estimate struct {
	USD      float64 `json:"usd"`
	Currency string  `json:"currency"`
	Kind     string  `json:"kind"`
	Known    bool    `json:"known"`
	AsOf     string  `json:"as_of,omitempty"`
	Source   string  `json:"source,omitempty"`
	Model    string  `json:"model,omitempty"`
	Note     string  `json:"note"`
}

// Quote prices one call. An unknown model returns KindUnknown and a zero that
// must not be displayed as a cost.
func Quote(u Usage) Estimate {
	line, ok := lookup(u.Model)
	if !ok {
		return Estimate{
			Currency: Currency,
			Kind:     KindUnknown,
			Model:    u.Model,
			Note:     "No list price is recorded for this model. This is not a bill and not a zero-cost call.",
		}
	}
	usd := perMillion(u.UncachedInputTokens, line.Input) +
		perMillion(u.OutputTokens, line.Output) +
		perMillion(u.CacheReadTokens, line.CacheRead) +
		perMillion(u.CacheWriteTokens, line.CacheWrite)
	usd = math.Round(usd*1e6) / 1e6
	note := "API list-price estimate in USD as of " + AsOf + ". Cached tokens use the cache rate, not the input rate. This is not an invoice."
	if line.CacheWrite == 0 && u.CacheWriteTokens > 0 {
		note = "API list-price estimate in USD as of " + AsOf + ". This table has no cache-write rate for the model, so those tokens are not priced. This is not an invoice."
	}
	return Estimate{
		USD:      usd,
		Currency: Currency,
		Kind:     KindEstimate,
		Known:    true,
		AsOf:     AsOf,
		Source:   line.Source,
		Model:    line.Model,
		Note:     note,
	}
}

// Reported labels a cost that arrived with the event. It is not re-priced and
// it is not called a bill.
func Reported(usd float64) Estimate {
	return Estimate{
		USD:      usd,
		Currency: Currency,
		Kind:     KindReported,
		Known:    true,
		Note:     "Cost figure supplied with the event. It is not verified against an invoice.",
	}
}

func lookup(model string) (Line, bool) {
	name := strings.ToLower(strings.TrimSpace(model))
	var best Line
	found := false
	for _, line := range Table {
		if strings.Contains(name, line.Model) && len(line.Model) >= len(best.Model) {
			best = line
			found = true
		}
	}
	return best, found
}

func perMillion(tokens int64, usdPerMillion float64) float64 {
	if tokens <= 0 || usdPerMillion <= 0 {
		return 0
	}
	return float64(tokens) / 1_000_000 * usdPerMillion
}
