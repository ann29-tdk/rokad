package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"rokad/internal/book"
)

type User struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Payday    int    `json:"payday"`
	Theme     string `json:"theme"`
	Sample    bool   `json:"sample"`
	ExpiresAt *int64 `json:"expires_at"`
	Password  string `json:"-"`
}

const userColumns = "id, COALESCE(email, ''), name, payday, theme, sample, expires_at, password"

func scanUser(r scanner) (u User, err error) {
	err = r.Scan(&u.ID, &u.Email, &u.Name, &u.Payday, &u.Theme, &u.Sample, &u.ExpiresAt, &u.Password)
	return u, err
}

func (s *Store) CreateUser(ctx context.Context, u User) (User, error) {
	u.ID = NewID()
	if u.Payday == 0 {
		u.Payday = 1
	}
	if u.Theme == "" {
		u.Theme = "system"
	}
	err := s.tx(ctx, func(tx *sql.Tx) error { return s.insertUser(ctx, tx, u) })
	return u, err
}

func (s *Store) insertUser(ctx context.Context, tx *sql.Tx, u User) error {
	email := sql.NullString{String: u.Email, Valid: u.Email != ""}
	_, err := tx.ExecContext(ctx, "INSERT INTO users (id, email, name, password, payday, theme, sample, created_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
		u.ID, email, u.Name, u.Password, u.Payday, u.Theme, u.Sample, s.stamp(), u.ExpiresAt)
	if duplicate(err) {
		return ErrTaken
	}
	if err != nil {
		return err
	}
	for _, c := range book.Defaults {
		c.ID = NewID()
		if err := s.insertCategory(ctx, tx, u.ID, c); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return one(ctx, s.db, scanUser, "SELECT "+userColumns+" FROM users WHERE email = $1", email)
}

func (s *Store) SaveProfile(ctx context.Context, u User) error {
	return touch(s.db.ExecContext(ctx, "UPDATE users SET name = $1, payday = $2, theme = $3 WHERE id = $4", u.Name, u.Payday, u.Theme, u.ID))
}

func (s *Store) SetPassword(ctx context.Context, user, hash, keep string) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE users SET password = $1 WHERE id = $2", hash, user); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = $1 AND digest <> $2", user, keep)
		return err
	})
}

func (s *Store) DeleteUser(ctx context.Context, user string) error {
	return touch(s.db.ExecContext(ctx, "DELETE FROM users WHERE id = $1", user))
}

func (s *Store) StartSession(ctx context.Context, digest, user string, life time.Duration) error {
	now := s.stamp()
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions (digest, user_id, created_at, seen_at, expires_at) VALUES ($1, $2, $3, $3, $4)", digest, user, now, now+life.Milliseconds())
	return err
}

func (s *Store) SessionUser(ctx context.Context, digest string, life, refresh time.Duration) (User, bool, error) {
	now := s.stamp()
	var seen int64
	u, err := one(ctx, s.db, func(r scanner) (u User, err error) {
		err = r.Scan(&u.ID, &u.Email, &u.Name, &u.Payday, &u.Theme, &u.Sample, &u.ExpiresAt, &u.Password, &seen)
		return u, err
	}, `SELECT u.id, COALESCE(u.email, ''), u.name, u.payday, u.theme, u.sample, u.expires_at, u.password, s.seen_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.digest = $1 AND s.expires_at > $2 AND (u.expires_at IS NULL OR u.expires_at > $2)`, digest, now)
	if err != nil {
		return User{}, false, err
	}
	if now-seen < refresh.Milliseconds() {
		return u, false, nil
	}
	_, err = s.db.ExecContext(ctx, "UPDATE sessions SET seen_at = $1, expires_at = $2 WHERE digest = $3", now, now+life.Milliseconds(), digest)
	return u, true, err
}

func (s *Store) EndSession(ctx context.Context, digest string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE digest = $1", digest)
	return err
}

func (s *Store) EndOtherSessions(ctx context.Context, user, keep string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = $1 AND digest <> $2", user, keep)
	return err
}

type Ticket struct {
	Digest    string
	Purpose   string
	Email     string
	Name      string
	Password  string
	Code      string
	Live      bool
	Attempts  int
	Sends     int
	SentAt    int64
	ExpiresAt int64
}

const ticketColumns = "digest, purpose, email, name, password, code, live, attempts, sends, sent_at, expires_at"

func scanTicket(r scanner) (t Ticket, err error) {
	err = r.Scan(&t.Digest, &t.Purpose, &t.Email, &t.Name, &t.Password, &t.Code, &t.Live, &t.Attempts, &t.Sends, &t.SentAt, &t.ExpiresAt)
	return t, err
}

func (s *Store) AddTicket(ctx context.Context, t Ticket) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO tickets ("+ticketColumns+", created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, 0, 1, $8, $9, $8)",
		t.Digest, t.Purpose, t.Email, t.Name, t.Password, t.Code, t.Live, s.stamp(), t.ExpiresAt)
	return err
}

func (s *Store) MailsSince(ctx context.Context, email string, since int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT CAST(COALESCE(SUM(sends), 0) AS BIGINT) FROM tickets WHERE email = $1 AND sent_at > $2", email, since).Scan(&n)
	return n, err
}

func (s *Store) Ticket(ctx context.Context, digest, purpose string) (Ticket, error) {
	return one(ctx, s.db, scanTicket, "SELECT "+ticketColumns+" FROM tickets WHERE digest = $1 AND purpose = $2", digest, purpose)
}

func (s *Store) TryTicket(ctx context.Context, digest, purpose string, most int) (Ticket, error) {
	return one(ctx, s.db, scanTicket, `UPDATE tickets SET attempts = attempts + 1
		WHERE digest = $1 AND purpose = $2 AND attempts < $3 AND expires_at > $4 RETURNING `+ticketColumns, digest, purpose, most, s.stamp())
}

func (s *Store) RenewTicket(ctx context.Context, digest, purpose, code string, expires, notAfter int64, most int) (Ticket, error) {
	return one(ctx, s.db, scanTicket, `UPDATE tickets SET code = $1, attempts = 0, sends = sends + 1, sent_at = $2, expires_at = $3
		WHERE digest = $4 AND purpose = $5 AND sent_at <= $6 AND sends < $7 RETURNING `+ticketColumns, code, s.stamp(), expires, digest, purpose, notAfter, most)
}

func (s *Store) DropTicket(ctx context.Context, digest string) error {
	return touch(s.db.ExecContext(ctx, "DELETE FROM tickets WHERE digest = $1", digest))
}

func (s *Store) Sweep(ctx context.Context) error {
	now := s.stamp()
	day := (24 * time.Hour).Milliseconds()
	return errors.Join(
		s.sweep(ctx, "DELETE FROM sessions WHERE expires_at <= $1", now),
		s.sweep(ctx, "DELETE FROM tickets WHERE sent_at <= $1", now-day),
		s.sweep(ctx, "DELETE FROM tallies WHERE started_at <= $1", now-day),
		s.sweep(ctx, "DELETE FROM users WHERE expires_at IS NOT NULL AND expires_at <= $1", now),
		s.sweep(ctx, "DELETE FROM entries WHERE deleted_at IS NOT NULL AND deleted_at <= $1", now-30*day),
	)
}

func (s *Store) sweep(ctx context.Context, query string, at int64) error {
	_, err := s.db.ExecContext(ctx, query, at)
	return err
}
