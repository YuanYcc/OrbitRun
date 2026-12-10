// SPDX-License-Identifier: AGPL-3.0-only
package dispatchadapter

import (
	"encoding/json"
	"errors"
	"sort"
	"time"
)

// CodexUsage reads the RESULT of one account/rateLimits/read request from a trusted
// account-bound app-server session, never a transcript or browser-supplied payload.
// No credentials, prompt, email, provider call, reset-credit consumption or billing
// assumption. A schema without identity or ordinaryUsageAllowed cannot unblock a run.
type CodexUsage struct {
	OrdinaryIncludedUsage bool
	RelatedQuotaAlias     bool
	Windows               []CodexObservedWindow
}
type CodexObservedWindow struct {
	ScopeID, DisplayModel string
	DurationMins          int
	RemainingBPS          int
	Resets                time.Time
	BlockedByProvider     bool
}
type wireWindow struct {
	Used     *int   `json:"usedPercent"`
	Duration *int   `json:"windowDurationMins"`
	Reset    *int64 `json:"resetsAt"`
}
type wireBucket struct {
	ID           *string     `json:"limitId"`
	Model        *string     `json:"normalModelSlug"`
	Primary      *wireWindow `json:"primary"`
	Secondary    *wireWindow `json:"secondary"`
	Reached      *string     `json:"rateLimitReachedType"`
	SpendReached *bool       `json:"spendControlReached"`
}

var ErrUsageScope = errors.New("codex usage scope or required evidence unavailable")

func ReadCodexUsage(data []byte, backendAccount, exactModel string) (CodexUsage, error) {
	var out CodexUsage
	var raw struct {
		Account *string               `json:"accountId"`
		Allowed *bool                 `json:"ordinaryUsageAllowed"`
		General *wireBucket           `json:"rateLimits"`
		Buckets map[string]wireBucket `json:"rateLimitsByLimitId"`
	}
	if !knownModel(exactModel) || backendAccount == "" || !UnambiguousObject(data, 512<<10) || json.Unmarshal(data, &raw) != nil || raw.Account == nil || *raw.Account != backendAccount || raw.Allowed == nil || raw.General == nil {
		return out, ErrUsageScope
	}
	out.OrdinaryIncludedUsage = *raw.Allowed
	appendBucket := func(id string, b wireBucket, model string) error {
		// Per-bucket controls must not be attributed to account-wide ordinaryUsageAllowed.
		blocked := b.Reached != nil || (b.SpendReached != nil && *b.SpendReached)
		if b.Primary == nil {
			return ErrUsageScope
		}
		seen := map[int]bool{}
		for _, w := range []*wireWindow{b.Primary, b.Secondary} {
			if w == nil {
				continue
			}
			if w.Duration == nil || *w.Duration <= 0 || seen[*w.Duration] || w.Used == nil || *w.Used < 0 || *w.Used > 100 || w.Reset == nil || *w.Reset <= 0 {
				return ErrUsageScope
			}
			seen[*w.Duration] = true
			out.Windows = append(out.Windows, CodexObservedWindow{id, model, *w.Duration, (100 - *w.Used) * 100, time.Unix(*w.Reset, 0).UTC(), blocked})
		}
		return nil
	}
	// The documented normalModelSlug supplies DISPLAY/REASONING defaults for a
	// quota alias. It does not bind the selected ordinary model to the same
	// metering bucket. Never promote this display relationship to entitlement.
	general := "general"
	if raw.General.ID != nil {
		if !stable.MatchString(*raw.General.ID) {
			return CodexUsage{}, ErrUsageScope
		}
		general = *raw.General.ID
	}
	model := ""
	if raw.General.Model != nil {
		model = *raw.General.Model
	}
	if model == "" || model == exactModel {
		if e := appendBucket(general, *raw.General, model); e != nil {
			return CodexUsage{}, e
		}
	}
	out.RelatedQuotaAlias = model == exactModel
	ids := make([]string, 0, len(raw.Buckets))
	for id := range raw.Buckets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		b := raw.Buckets[id]
		if !stable.MatchString(id) || b.ID == nil || *b.ID != id {
			return CodexUsage{}, ErrUsageScope
		}
		if b.Model == nil || *b.Model != exactModel {
			continue
		}
		out.RelatedQuotaAlias = true
		if e := appendBucket("scoped:"+id, b, exactModel); e != nil {
			return CodexUsage{}, e
		}
	}
	if len(out.Windows) == 0 {
		return CodexUsage{}, ErrUsageScope
	}
	return out, nil
}
