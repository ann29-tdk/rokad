package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"rokad/internal/book"
	"rokad/internal/mail"
)

type User struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Payday    int    `json:"payday"`
	Theme     string `json:"theme"`
	Notices   bool   `json:"notices"`
	Sample    bool   `json:"sample"`
	ExpiresAt *int64 `json:"expires_at"`
	Password  string `json:"-"`
	Secret    string `json:"-"`
}

const userColumns = "u.id, COALESCE(u.email, ''), u.name, u.payday, u.theme, u.notices, u.sample, u.expires_at, u.password, u.secret"

func (u *User) into() []any {
	return []any{&u.ID, &u.Email, &u.Name, &u.Payday, &u.Theme, &u.Notices, &u.Sample, &u.ExpiresAt, &u.Password, &u.Secret}
}

func scanUser(r scanner) (u User, err error) {
	err = r.Scan(u.into()...)
	return u, err
}

func (s *Store) CreateUser(ctx context.Context, u User) (User, error) {
	u.ID, u.Notices = NewID(), true
	if u.Payday == 0 {
		u.Payday = 1
	}
	if u.Theme == "" {
		u.Theme = "system"
	}
	return u, s.tx(ctx, func(tx *sql.Tx) error { return s.insertUser(ctx, tx, u) })
}

func (s *Store) insertUser(ctx context.Context, tx *sql.Tx, u User) error {
	email := sql.NullString{String: u.Email, Valid: u.Email != ""}
	_, err := tx.ExecContext(ctx, "INSERT INTO users (id, email, name, password, payday, theme, notices, sample, created_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)",
		u.ID, email, u.Name, u.Password, u.Payday, u.Theme, u.Notices, u.Sample, s.stamp(), u.ExpiresAt)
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

func (s *Store) User(ctx context.Context, id string) (User, error) {
	return one(ctx, s.db, scanUser, "SELECT "+userColumns+" FROM users u WHERE u.id = $1", id)
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return one(ctx, s.db, scanUser, "SELECT "+userColumns+" FROM users u WHERE u.email = $1", email)
}

func (s *Store) SaveProfile(ctx context.Context, u User) error {
	return touch(s.db.ExecContext(ctx, "UPDATE users SET name = $1, payday = $2, theme = $3, notices = $4 WHERE id = $5", u.Name, u.Payday, u.Theme, u.Notices, u.ID))
}

func (s *Store) SetPassword(ctx context.Context, user, hash, keep string, letters ...mail.Message) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE users SET password = $1 WHERE id = $2", hash, user); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = $1 AND digest <> $2", user, keep); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM tickets WHERE user_id = $1", user); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func (s *Store) DeleteUser(ctx context.Context, user string, letters ...mail.Message) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM users WHERE id = $1", user); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM tickets WHERE user_id = $1", user); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func (s *Store) Sweep(ctx context.Context) error {
	now := s.stamp()
	hour := time.Hour.Milliseconds()
	day := 24 * hour
	return errors.Join(
		s.sweep(ctx, "DELETE FROM sessions WHERE expires_at <= $1", now),
		s.sweep(ctx, "DELETE FROM tickets WHERE sent_at <= $1", now-day),
		s.sweep(ctx, "DELETE FROM scans WHERE expires_at <= $1", now-hour),
		s.sweep(ctx, "DELETE FROM letters WHERE created_at <= $1", now-3*day),
		s.sweep(ctx, "DELETE FROM tallies WHERE started_at <= $1", now-day),
		s.sweep(ctx, "DELETE FROM users WHERE expires_at IS NOT NULL AND expires_at <= $1", now),
		s.sweep(ctx, "DELETE FROM entries WHERE deleted_at IS NOT NULL AND deleted_at <= $1", now-30*day),
	)
}

func (s *Store) sweep(ctx context.Context, query string, at int64) error {
	_, err := s.db.ExecContext(ctx, query, at)
	return err
}
