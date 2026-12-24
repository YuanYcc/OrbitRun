package web

import (
	"testing"
	"time"
)

func TestMinimaxSessionTimeChangedCoverage(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	almostSame := now.Add(500 * time.Millisecond)
	changed := now.Add(2 * time.Second)

	tests := []struct {
		name string
		a    *time.Time
		b    *time.Time
		want bool
	}{
		{name: "both nil", a: nil, b: nil, want: false},
		{name: "only a nil", a: nil, b: &now, want: true},
		{name: "only b nil", a: &now, b: nil, want: true},
		{name: "within one second", a: &now, b: &almostSame, want: false},
		{name: "greater than one second", a: &now, b: &changed, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := minimaxSessionTimeChanged(tt.a, tt.b); got != tt.want {
				t.Fatalf("minimaxSessionTimeChanged() = %v, want %v", got, tt.want)
			}
		})
	}
}
