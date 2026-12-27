package store

import (
	"context"
	"database/sql"
	"time"

	"rokad/internal/mail"
)

type Session struct {
	ID     string `json:"id"`
	Device string `json:"device"`
	Place  string `json:"place"`
	Since  int64  `json:"since"`
	Seen   int64  `json:"seen"`
	Here   bool   `json:"here"`
	digest string
}

const sessionColumns = "s.id, s.device, s.place, s.created_at, s.seen_at, s.digest"

func (n *Session) into() []any {
	return []any{&n.ID, &n.Device, &n.Place, &n.Since, &n.Seen, &n.digest}
}

func scanSession(r scanner) (n Session, err error) {
	err = r.Scan(n.into()...)
	return n, err
}

func (s *Store) StartSession(ctx context.Context, digest, user, device, place string, life time.Duration, replaces string, letters ...mail.Message) error {
	now := s.stamp()
	return s.tx(ctx, func(tx *sql.Tx) error {
		if replaces != "" {
			if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE digest = $1", replaces); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO sessions (digest, id, user_id, device, place, created_at, seen_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $6, $7)",
			digest, NewID(), user, device, place, now, now+life.Milliseconds()); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func (s *Store) SessionUser(ctx context.Context, digest, device, place string, life, refresh time.Duration) (User, bool, error) {
	now := s.stamp()
	var n Session
	u, err := one(ctx, s.db, func(r scanner) (u User, err error) {
		err = r.Scan(append(u.into(), n.into()...)...)
		return u, err
	}, "SELECT "+userColumns+", "+sessionColumns+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.digest = $1 AND s.expires_at > $2 AND (u.expires_at IS NULL OR u.expires_at > $2)`, digest, now)
	if err != nil {
		return User{}, false, err
	}
	if now-n.Seen < refresh.Milliseconds() && n.Device != "" {
		return u, false, nil
	}
	if n.ID == "" {
		n.ID = NewID()
	}
	_, err = s.db.ExecContext(ctx, "UPDATE sessions SET id = $1, device = $2, place = $3, seen_at = $4, expires_at = $5 WHERE digest = $6",
		n.ID, device, place, now, now+life.Milliseconds(), digest)
	return u, true, err
}

func (s *Store) Sessions(ctx context.Context, user, here string) ([]Session, error) {
	out, err := list(ctx, s.db, scanSession, "SELECT "+sessionColumns+" FROM sessions s WHERE s.user_id = $1 AND s.expires_at > $2 ORDER BY s.seen_at DESC, s.id", user, s.stamp())
	for i := range out {
		out[i].Here = out[i].digest == here
	}
	return out, err
}

func (s *Store) EndSession(ctx context.Context, digest string, letters ...mail.Message) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE digest = $1", digest); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

type Farewell func(ended []Session) []mail.Message

const returnSession = " RETURNING id, device, place, created_at, seen_at, digest"

func (s *Store) EndDevice(ctx context.Context, user, id, here string, tell Farewell) (ended Session, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if ended, err = one(ctx, tx, scanSession, "DELETE FROM sessions WHERE user_id = $1 AND id = $2 AND id <> ''"+returnSession, user, id); err != nil {
			return err
		}
		ended.Here = ended.digest == here
		return s.post(ctx, tx, tell([]Session{ended}))
	})
	return ended, err
}

func (s *Store) EndOtherSessions(ctx context.Context, user, keep string, tell Farewell) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		ended, err := list(ctx, tx, scanSession, "DELETE FROM sessions WHERE user_id = $1 AND digest <> $2"+returnSession, user, keep)
		if err != nil || len(ended) == 0 {
			return err
		}
		return s.post(ctx, tx, tell(ended))
	})
}
