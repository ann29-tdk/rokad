package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrTaken      = errors.New("already taken")
	ErrFull       = errors.New("no free slot")
	ErrGoalShort  = errors.New("goal has less money than that")
	ErrGoalMoney  = errors.New("goal still has money")
	ErrMarked     = errors.New("bill already settled for this month")
	ErrOutside    = errors.New("bill does not apply to this month")
	ErrNotEmpty   = errors.New("account already has records")
	ErrNoCategory = errors.New("no such category")
	ErrNoGoal     = errors.New("no such goal")

	ErrOn           = errors.New("the second step is already on")
	ErrOff          = errors.New("the second step is off")
	ErrPasskeys     = errors.New("no room for another passkey")
	ErrKnownPasskey = errors.New("this passkey is already saved")
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db       *sql.DB
	postgres bool
	Now      func() time.Time
	mu       sync.Mutex
	last     int64
}

func New(db *sql.DB, postgres bool) *Store {
	return &Store{db: db, postgres: postgres, Now: time.Now}
}

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) stamp() int64 { return s.Now().UnixMilli() }

const drift = 5000

func (s *Store) next(n int) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.stamp()
	if now <= s.last && s.last-now < drift {
		now = s.last + 1
	}
	s.last = now + int64(n) - 1
	return now
}

func NewID() string { return strings.ToLower(rand.Text()) }

const migrationLock = 7_306_524

func (s *Store) Migrate(ctx context.Context) error {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	slices.Sort(files)
	return s.tx(ctx, func(tx *sql.Tx) error {
		if s.postgres {
			if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS migrations (name TEXT PRIMARY KEY, applied_at BIGINT NOT NULL)"); err != nil {
			return err
		}
		for _, file := range files {
			if err := s.apply(ctx, tx, file); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		return nil
	})
}

func (s *Store) apply(ctx context.Context, tx *sql.Tx, file string) error {
	body, err := migrations.ReadFile(file)
	if err != nil {
		return err
	}
	done, err := tx.ExecContext(ctx, "INSERT INTO migrations (name, applied_at) VALUES ($1, $2) ON CONFLICT DO NOTHING", file, s.stamp())
	if err != nil {
		return err
	}
	if n, _ := done.RowsAffected(); n == 0 {
		return nil
	}
	for statement := range strings.SplitSeq(string(body), ";\n") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) tx(ctx context.Context, do func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) write(ctx context.Context, user string, do func(tx *sql.Tx) error) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		lock := "SELECT id FROM users WHERE id = $1"
		if s.postgres {
			lock += " FOR UPDATE"
		}
		var id string
		if err := tx.QueryRowContext(ctx, lock, user).Scan(&id); err != nil {
			return missing(err)
		}
		return do(tx)
	})
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type scanner interface{ Scan(dest ...any) error }

func list[T any](ctx context.Context, q querier, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func one[T any](ctx context.Context, q querier, scan func(scanner) (T, error), query string, args ...any) (T, error) {
	v, err := scan(q.QueryRowContext(ctx, query, args...))
	return v, missing(err)
}

const rowsAtOnce = 200

func insertMany(ctx context.Context, tx *sql.Tx, table, columns string, rows [][]any) error {
	for chunk := range slices.Chunk(rows, rowsAtOnce) {
		var b strings.Builder
		args := make([]any, 0, len(chunk)*len(chunk[0]))
		fmt.Fprintf(&b, "INSERT INTO %s (%s) VALUES ", table, columns)
		for i, row := range chunk {
			if i > 0 {
				b.WriteString(", ")
			}
			for j, v := range row {
				args = append(args, v)
				b.WriteString([]string{"(", ", "}[min(j, 1)])
				fmt.Fprintf(&b, "$%d", len(args))
			}
			b.WriteByte(')')
		}
		if _, err := tx.ExecContext(ctx, b.String(), args...); err != nil {
			return err
		}
	}
	return nil
}

func touch(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func clash(err, instead error) error {
	if errors.Is(err, ErrNotFound) {
		return instead
	}
	return err
}

func duplicate(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "unique constraint") || strings.Contains(text, "duplicate key")
}

type clause struct {
	parts []string
	args  []any
}

func (c *clause) add(text string, args ...any) {
	for _, a := range args {
		c.args = append(c.args, a)
		text = strings.Replace(text, "?", fmt.Sprintf("$%d", len(c.args)), 1)
	}
	c.parts = append(c.parts, text)
}

func (c *clause) String() string { return strings.Join(c.parts, " AND ") }
