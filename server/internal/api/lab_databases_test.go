package api

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"rokad/internal/postgres"
	"rokad/internal/sqlite"
	"rokad/internal/store"
)

func databases(t *testing.T) map[string]func(t *testing.T) *store.Store {
	out := map[string]func(t *testing.T) *store.Store{
		"sqlite": func(t *testing.T) *store.Store {
			db := sqlite.Open(filepath.Join(t.TempDir(), "book.db"))
			t.Cleanup(func() { db.Close() })
			return store.New(db, false)
		},
	}
	if address := os.Getenv("TEST_POSTGRES"); address != "" {
		out["postgres"] = func(t *testing.T) *store.Store {
			admin, err := postgres.Open(address)
			if err != nil {
				t.Fatal(err)
			}
			schema := "t" + store.NewID()
			if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(address)
			q := u.Query()
			q.Set("search_path", schema)
			u.RawQuery = q.Encode()
			db, err := postgres.Open(u.String())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				db.Close()
				admin.Exec("DROP SCHEMA " + schema + " CASCADE")
				admin.Close()
			})
			return store.New(db, true)
		}
	}
	return out
}
