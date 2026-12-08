package pricing

import "testing"

func TestCacheReadIsNotPricedAsInput(t *testing.T) {
	input := Quote(Usage{Model: "claude-sonnet-4", UncachedInputTokens: 1_000_000})
	cached := Quote(Usage{Model: "claude-sonnet-4", CacheReadTokens: 1_000_000})
	if !input.Known || !cached.Known {
		t.Fatalf("known input %v cached %v", input.Known, cached.Known)
	}
	if cached.USD >= input.USD {
		t.Fatalf("cache read %v should be cheaper than input %v", cached.USD, input.USD)
	}
	if input.Kind != KindEstimate || input.Currency != "USD" {
		t.Fatalf("%+v", input)
	}
	if input.Note == "" || input.AsOf != AsOf {
		t.Fatalf("missing label %+v", input)
	}
}

func TestUnknownModelIsNotZeroCost(t *testing.T) {
	got := Quote(Usage{Model: "some-local-model", UncachedInputTokens: 5000, OutputTokens: 500})
	if got.Known || got.Kind != KindUnknown {
		t.Fatalf("%+v", got)
	}
	if got.USD != 0 {
		t.Fatalf("unknown model was priced %v", got.USD)
	}
}

func TestReportedIsNotRelabeledAsEstimate(t *testing.T) {
	got := Reported(1.25)
	if got.Kind != KindReported || got.USD != 1.25 {
		t.Fatalf("%+v", got)
	}
}

func TestCacheWriteIsSeparateFromInput(t *testing.T) {
	got := Quote(Usage{Model: "claude-opus-4", CacheWriteTokens: 1_000_000})
	if !got.Known {
		t.Fatal("opus should match")
	}
	if got.USD == Quote(Usage{Model: "claude-opus-4", UncachedInputTokens: 1_000_000}).USD {
		t.Fatal("cache write was priced as input")
	}
}
