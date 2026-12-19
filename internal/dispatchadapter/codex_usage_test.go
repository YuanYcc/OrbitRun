// SPDX-License-Identifier: AGPL-3.0-only
package dispatchadapter

import (
	"strings"
	"testing"
)

func TestCodexAppServerUsageNoCrossAccountOrModelInference(t *testing.T) {
	const raw = `{"accountId":"account-1","ordinaryUsageAllowed":true,"rateLimits":{"limitId":"codex","primary":{"usedPercent":4,"windowDurationMins":300,"resetsAt":1900000000},"secondary":{"usedPercent":100,"windowDurationMins":10080,"resetsAt":1900000001}},"rateLimitsByLimitId":{"special":{"limitId":"special","normalModelSlug":"gpt-fixture-1","primary":{"usedPercent":20,"windowDurationMins":300,"resetsAt":1900000000}}}}`
	a, e := ReadCodexUsage([]byte(raw), "account-1", "gpt-fixture-1")
	if e != nil || !a.OrdinaryIncludedUsage || !a.RelatedQuotaAlias || len(a.Windows) != 3 || a.Windows[1].RemainingBPS != 0 {
		t.Fatal(a, e)
	}
	a, e = ReadCodexUsage([]byte(raw), "account-1", "gpt-fixture-2")
	if e != nil || a.RelatedQuotaAlias || len(a.Windows) != 2 || a.Windows[0].DisplayModel != "" {
		t.Fatal(a, e)
	}
	a, e = ReadCodexUsage([]byte(strings.Replace(raw, `"ordinaryUsageAllowed":true`, `"ordinaryUsageAllowed":false`, 1)), "account-1", "gpt-fixture-1")
	if e != nil || a.OrdinaryIncludedUsage {
		t.Fatal(a, e)
	}
	bucketLimited := strings.Replace(raw, `"normalModelSlug":`, `"spendControlReached":true,"normalModelSlug":`, 1)
	a, e = ReadCodexUsage([]byte(bucketLimited), "account-1", "gpt-fixture-1")
	if e != nil || !a.OrdinaryIncludedUsage || !a.Windows[len(a.Windows)-1].BlockedByProvider {
		t.Fatalf("bucket controls must not rewrite authoritative account permission: %#v %v", a, e)
	}
	for _, v := range []string{strings.Replace(raw, "account-1", "other", 1), strings.Replace(raw, `"ordinaryUsageAllowed":true`, `"ordinaryUsageAllowed":null`, 1), strings.Replace(raw, `"usedPercent":4`, `"usedPercent":null`, 1), strings.Replace(raw, `"usedPercent":4`, `"usedPercent":4,"usedpercent":0`, 1), strings.Replace(raw, `"windowDurationMins":10080`, `"windowDurationMins":300`, 1)} {
		if _, e := ReadCodexUsage([]byte(v), "account-1", "gpt-fixture-1"); e == nil {
			t.Fatalf("accepted %v", v)
		}
	}
}
