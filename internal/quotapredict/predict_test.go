// SPDX-License-Identifier: AGPL-3.0-only
package quotapredict

import (
	"testing"
	"time"
)

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
var group = Key{Platform: "codex", Account: "account-a", Model: "model-1", TaskType: "tests", Window: "five_hour"}

func sample(key Key, i, cost int) Sample {
	start := epoch.Add(time.Duration(i) * 24 * time.Hour)
	return Sample{Key: key, StartedAt: start, FinishedAt: start.Add(time.Hour), BeforeResetAt: start.Add(5 * time.Hour), AfterResetAt: start.Add(5 * time.Hour), BeforeUsedBPS: intp(10), AfterUsedBPS: intp(10 + cost), Attribution: "isolated_task"}
}
func intp(n int) *int { return &n }

func TestForecastUsesExactEarlierCohort(t *testing.T) {
	var s []Sample
	for i := 0; i < 10; i++ {
		s = append(s, sample(group, i, 10*(i+1)))
	}
	other := group
	other.Model = "model-2"
	s = append(s, sample(other, -1, 1000), sample(group, 10, 9999))
	f, err := Forecast(s, group, epoch.Add(10*24*time.Hour))
	if err != nil || !f.Available || f.P90BPS == nil || *f.P90BPS != 90 || f.Samples != 10 || f.ValidationState != "unvalidated" {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestDropUnknownResetAndSharedOverlap(t *testing.T) {
	var s []Sample
	for i := 0; i < 10; i++ {
		s = append(s, sample(group, i, 30))
	}
	s[0].AfterUsedBPS = nil
	s[1].AfterResetAt = s[1].AfterResetAt.Add(time.Hour)
	s[2].Attribution = "shared"
	s[3].FinishedAt = s[3].BeforeResetAt
	s[4].AfterUsedBPS = intp(9)
	other := group
	other.TaskType = "audit"
	s = append(s, sample(other, 5, 99))
	f, err := Forecast(s, group, epoch.Add(12*24*time.Hour))
	if err != nil || f.Available || f.Samples != 4 || f.P90BPS != nil || f.ValidationState != "unavailable" {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestHoldoutNeverTrainsOnTarget(t *testing.T) {
	var s []Sample
	for i := 0; i < 10; i++ {
		s = append(s, sample(group, i, 20))
	}
	s = append(s, sample(group, 10, 90))
	f, err := Forecast(s, group, epoch.Add(12*24*time.Hour))
	if err != nil || f.Holdout.Scored != 1 || f.Holdout.Covered != 0 || f.ValidationState != "limited" || *f.Holdout.MedianMAEBPS != 70 || *f.Holdout.LastMAEBPS != 70 {
		t.Fatalf("%+v %v", f, err)
	}
}

func TestForecastValidationStateDescribesHoldout(t *testing.T) {
	for _, c := range []struct {
		name     string
		drifting bool
		want     string
	}{
		{"stable", false, "validated"},
		{"drifting", true, "degraded"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s []Sample
			for i := 0; i < 24; i++ {
				cost := 20
				if c.drifting && i >= 10 {
					cost += 100 * (i - 9)
				}
				s = append(s, sample(group, i, cost))
			}
			f, e := Forecast(s, group, epoch.Add(25*24*time.Hour))
			if e != nil || !f.Available || f.ValidationState != c.want || f.Holdout.Scored != 14 {
				t.Fatal(f, e)
			}
		})
	}
}
