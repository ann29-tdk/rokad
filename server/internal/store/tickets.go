package store

import "context"

type Ticket struct {
	Digest    string
	Purpose   string
	User      string
	Email     string
	Name      string
	Password  string
	Secret    string
	Code      string
	Live      bool
	Attempts  int
	Sends     int
	SentAt    int64
	ExpiresAt int64
}

const ticketColumns = "digest, purpose, user_id, email, name, password, secret, code, live, attempts, sends, sent_at, expires_at"

func scanTicket(r scanner) (t Ticket, err error) {
	err = r.Scan(&t.Digest, &t.Purpose, &t.User, &t.Email, &t.Name, &t.Password, &t.Secret, &t.Code, &t.Live, &t.Attempts, &t.Sends, &t.SentAt, &t.ExpiresAt)
	return t, err
}

func (s *Store) AddTicket(ctx context.Context, t Ticket) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO tickets ("+ticketColumns+", created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 0, $10, $11, $12, $11)",
		t.Digest, t.Purpose, t.User, t.Email, t.Name, t.Password, t.Secret, t.Code, t.Live, t.Sends, s.stamp(), t.ExpiresAt)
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

func (s *Store) TakeTicket(ctx context.Context, digest, purpose string) (Ticket, error) {
	return one(ctx, s.db, scanTicket, "DELETE FROM tickets WHERE digest = $1 AND purpose = $2 AND expires_at > $3 RETURNING "+ticketColumns, digest, purpose, s.stamp())
}

func (s *Store) RenewTicket(ctx context.Context, digest, purpose, code string, expires, notAfter int64, most int) (Ticket, error) {
	return one(ctx, s.db, scanTicket, `UPDATE tickets SET code = $1, attempts = 0, sends = sends + 1, sent_at = $2, expires_at = $3
		WHERE digest = $4 AND purpose = $5 AND sent_at <= $6 AND sends < $7 RETURNING `+ticketColumns, code, s.stamp(), expires, digest, purpose, notAfter, most)
}

func (s *Store) DropTicket(ctx context.Context, digest string) error {
	return touch(s.db.ExecContext(ctx, "DELETE FROM tickets WHERE digest = $1", digest))
}
