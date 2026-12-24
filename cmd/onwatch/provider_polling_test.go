package main

import (
	"fmt"
	"testing"

	"github.com/onllm-dev/onwatch/v2/internal/store"
)

func TestProviderPollingLiveOverrides(t *testing.T) {
	db, err := store.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p := &providerRuntime{db: db}
	for _, provider := range []string{"codex", "minimax", "alibaba"} {
		check := p.accountPollingCheck(provider)
		for _, tc := range []struct {
			document                string
			provider, first, second bool
		}{
			{"", true, true, true},
			{"{", true, true, true},
			{`{"%[1]s":{"polling":false},"%[1]s:1":{"polling":true}}`, false, true, false},
			{`{"%[1]s:2":{"polling":false}}`, true, true, false},
			{`{"%[1]s":{"polling":false},"%[1]s:1":{"visible":true}}`, false, false, false},
		} {
			doc := tc.document
			if len(doc) > 1 {
				doc = fmt.Sprintf(doc, provider)
			}
			if err := db.SetSetting("provider_visibility", doc); err != nil {
				t.Fatal(err)
			}
			if p.pollingEnabled(provider) != tc.provider || check(1) != tc.first || check(2) != tc.second {
				t.Errorf("%s visibility %q: unexpected provider or account switch", provider, doc)
			}
		}
	}
}
