package store

import (
	"fmt"
	"testing"
)

func TestPrivateMemorySchemaIsolation(t *testing.T) {
	for i := 0; i < 5; i++ {
		t.Run(fmt.Sprintf("instance-%d", i), func(t *testing.T) {
			t.Parallel()
			db, err := New(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if got, err := db.GetSetting("private"); err != nil || got != "" {
				t.Fatal("unexpected shared setting", got, err)
			}
			if err := db.SetSetting("private", t.Name()); err != nil {
				t.Fatal(err)
			}
			if _, err := db.db.Exec("CREATE TABLE local_only (id INTEGER PRIMARY KEY)"); err != nil {
				t.Fatal(err)
			}
			if got, err := db.GetSetting("private"); err != nil || got != t.Name() {
				t.Fatal("lost private setting", got, err)
			}
			if db.anthropicDefaultAccountID.Load() == 0 {
				t.Fatal("missing migration state")
			}
			for _, p := range []struct {
				name string
				want int
			}{{"foreign_keys", 1}, {"busy_timeout", 5000}, {"cache_size", -500}, {"synchronous", 1}} {
				var value int
				if err := db.db.QueryRow("PRAGMA " + p.name).Scan(&value); err != nil || value != p.want {
					t.Errorf("%s=%d, want %d: %v", p.name, value, p.want, err)
				}
			}
		})
	}
}
