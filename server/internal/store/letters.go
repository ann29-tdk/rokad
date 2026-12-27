package store

import (
	"context"
	"time"

	"rokad/internal/mail"
)

type Letter struct {
	ID        string
	Tries     int
	CreatedAt int64
	mail.Message
}

func (s *Store) post(ctx context.Context, q querier, letters []mail.Message) error {
	for _, m := range letters {
		at := s.next(1)
		if _, err := q.ExecContext(ctx, "INSERT INTO letters (id, address, subject, plain, html, tries, next_at, created_at) VALUES ($1, $2, $3, $4, $5, 0, $6, $6)",
			NewID(), m.To, m.Subject, m.Text, m.HTML, at); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) TakeLetters(ctx context.Context, most int, hold time.Duration) ([]Letter, error) {
	now := s.stamp()
	skip := ""
	if s.postgres {
		skip = " FOR UPDATE SKIP LOCKED"
	}
	return list(ctx, s.db, func(r scanner) (l Letter, err error) {
		err = r.Scan(&l.ID, &l.To, &l.Subject, &l.Text, &l.HTML, &l.Tries, &l.CreatedAt)
		return l, err
	}, "UPDATE letters SET tries = tries + 1, next_at = $1 WHERE id IN (SELECT id FROM letters WHERE next_at <= $2 ORDER BY created_at LIMIT $3"+skip+") RETURNING id, address, subject, plain, html, tries, created_at",
		now+hold.Milliseconds(), now+drift, most)
}

func (s *Store) LetterGone(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM letters WHERE id = $1", id)
	return err
}

func (s *Store) LetterLater(ctx context.Context, id string, wait time.Duration) error {
	_, err := s.db.ExecContext(ctx, "UPDATE letters SET next_at = $1 WHERE id = $2", s.stamp()+wait.Milliseconds(), id)
	return err
}
