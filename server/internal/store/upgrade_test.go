package store

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rokad/internal/postgres"
	"rokad/internal/sqlite"
)

func fresh(t *testing.T) map[string]*Store {
	out := map[string]*Store{"sqlite": New(sqlite.Open(filepath.Join(t.TempDir(), "book.db")), false)}
	if address := os.Getenv("TEST_POSTGRES"); address != "" {
		admin, err := postgres.Open(address)
		if err != nil {
			t.Fatal(err)
		}
		schema := "t" + NewID()
		if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			admin.Exec("DROP SCHEMA " + schema + " CASCADE")
			admin.Close()
		})
		u, _ := url.Parse(address)
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		db, err := postgres.Open(u.String())
		if err != nil {
			t.Fatal(err)
		}
		out["postgres"] = New(db, true)
	}
	return out
}

func TestAnOlderBookStaysOpen(t *testing.T) {
	for kind, s := range fresh(t) {
		t.Run(kind, func(t *testing.T) {
			defer s.Close()
			ctx := t.Context()
			err := s.tx(ctx, func(tx *sql.Tx) error {
				if _, err := tx.Exec("CREATE TABLE migrations (name TEXT PRIMARY KEY, applied_at BIGINT NOT NULL)"); err != nil {
					return err
				}
				for _, file := range []string{"migrations/001_start.sql", "migrations/002_tallies.sql"} {
					if err := s.apply(ctx, tx, file); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().UnixMilli()
			for _, q := range []struct {
				text string
				args []any
			}{
				{"INSERT INTO users (id, email, name, password, payday, theme, sample, created_at) VALUES ('u1', 'asha@example.com', 'Asha', 'hash', 7, 'dark', FALSE, $1)", []any{now}},
				{"INSERT INTO sessions (digest, user_id, created_at, seen_at, expires_at) VALUES ('0123456789abcdef0123456789abcdef', 'u1', $1, $1, $2)", []any{now, now + 1_000_000}},
				{"INSERT INTO sessions (digest, user_id, created_at, seen_at, expires_at) VALUES ('fedcba9876543210fedcba9876543210', 'u1', $1, $1, $2)", []any{now, now + 1_000_000}},
				{"INSERT INTO tickets (digest, purpose, email, name, password, code, live, created_at, sent_at, expires_at) VALUES ('d', 'reset', 'asha@example.com', 'Asha', '', 'code', TRUE, $1, $1, $2)", []any{now, now + 1_000_000}},
				{"INSERT INTO entries (id, user_id, kind, amount, date, note, paid_by, created_at, updated_at) VALUES ('e1', 'u1', 'spend', 100, '2026-12-01', 'Chai', 'upi', $1, $1)", []any{now}},
			} {
				if _, err := s.db.Exec(q.text, q.args...); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := s.Migrate(ctx); err != nil {
					t.Fatal(err)
				}
			}
			u, renewed, err := s.SessionUser(ctx, "0123456789abcdef0123456789abcdef", "Chrome on Mac", "Ranchi, India", time.Hour, time.Hour)
			if err != nil || !renewed || u.Name != "Asha" || u.Payday != 7 || u.Theme != "dark" || !u.Notices || u.Secret != "" || u.Password != "hash" {
				t.Fatalf("the session opens %+v, renewed %v, %v", u, renewed, err)
			}
			devices, err := s.Sessions(ctx, "u1", "0123456789abcdef0123456789abcdef")
			if err != nil || len(devices) != 2 || devices[0].ID != "0123456789abcdef0123456789" || devices[0].Device != "Chrome on Mac" || !devices[0].Here || devices[1].ID == "" || devices[1].Device != "" {
				t.Fatalf("the devices are %+v, %v", devices, err)
			}
			if ticket, err := s.TryTicket(ctx, "d", "reset", 5); err != nil || ticket.User != "" || ticket.Email != "asha@example.com" {
				t.Errorf("the open request became %+v, %v", ticket, err)
			}
			if _, err := s.db.Exec("INSERT INTO sessions (digest, user_id, created_at, seen_at, expires_at) VALUES ('old1', 'u1', $1, $1, $2), ('old2', 'u1', $1, $1, $2)", now, now+1_000_000); err != nil {
				t.Errorf("a server that is still on the older version cannot sign anyone in: %v", err)
			}
			var entries int
			if err := s.db.QueryRow("SELECT COUNT(*) FROM entries WHERE user_id = 'u1'").Scan(&entries); err != nil || entries != 1 {
				t.Errorf("%d entries are left, %v", entries, err)
			}
		})
	}
}
