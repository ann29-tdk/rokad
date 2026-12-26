package store

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) Tally(ctx context.Context, name string, now, stale int64) (times, started int64, err error) {
	err = s.db.QueryRowContext(ctx, `INSERT INTO tallies (name, times, started_at) VALUES ($1, 1, $2)
ON CONFLICT (name) DO UPDATE SET
  times = CASE WHEN tallies.started_at <= $3 THEN 1 ELSE tallies.times + 1 END,
  started_at = CASE WHEN tallies.started_at <= $3 THEN $2 ELSE tallies.started_at END
RETURNING times, started_at`, name, now, stale).Scan(&times, &started)
	return times, started, err
}

func (s *Store) TallySoFar(ctx context.Context, name string, stale int64) (times, started int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT times, started_at FROM tallies WHERE name = $1 AND started_at > $2", name, stale).Scan(&times, &started)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return times, started, err
}

func (s *Store) ClearTally(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM tallies WHERE name = $1", name)
	return err
}
