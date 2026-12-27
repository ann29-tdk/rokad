package store

import (
	"context"
	"database/sql"

	"rokad/internal/mail"
)

func (s *Store) TurnOnSecond(ctx context.Context, user, secret string, step int64, spares []string, letters ...mail.Message) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, "UPDATE users SET secret = $1, secret_step = $2 WHERE id = $3 AND secret = ''", secret, step, user)
		if err := touch(done, err); err != nil {
			return clash(err, ErrOn)
		}
		if err := swapSpares(ctx, tx, user, spares); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func (s *Store) TurnOffSecond(ctx context.Context, user string, letters ...mail.Message) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		done, err := tx.ExecContext(ctx, "UPDATE users SET secret = '', secret_step = 0 WHERE id = $1 AND secret <> ''", user)
		if err := touch(done, err); err != nil {
			return clash(err, ErrOff)
		}
		if err := swapSpares(ctx, tx, user, nil); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func (s *Store) ReplaceSpares(ctx context.Context, user string, spares []string, letters ...mail.Message) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if err := swapSpares(ctx, tx, user, spares); err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func swapSpares(ctx context.Context, tx *sql.Tx, user string, spares []string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM spares WHERE user_id = $1", user); err != nil {
		return err
	}
	rows := make([][]any, len(spares))
	for i, digest := range spares {
		rows[i] = []any{user, digest}
	}
	return insertMany(ctx, tx, "spares", "user_id, digest", rows)
}

func (s *Store) UseStep(ctx context.Context, user string, step int64) error {
	return touch(s.db.ExecContext(ctx, "UPDATE users SET secret_step = $1 WHERE id = $2 AND secret_step < $1", step, user))
}

func (s *Store) UseSpare(ctx context.Context, user, digest string) error {
	return touch(s.db.ExecContext(ctx, "DELETE FROM spares WHERE user_id = $1 AND digest = $2", user, digest))
}

func (s *Store) SparesLeft(ctx context.Context, user string) (n int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM spares WHERE user_id = $1", user).Scan(&n)
	return n, err
}

type Passkey struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Synced     bool   `json:"synced"`
	CreatedAt  int64  `json:"created_at"`
	UsedAt     *int64 `json:"used_at"`
	Credential string `json:"-"`
	Public     string `json:"-"`
	Counter    int64  `json:"-"`
}

const passkeyColumns = "k.id, k.name, k.synced, k.created_at, k.used_at, k.credential, k.public_key, k.counter"

func (k *Passkey) into() []any {
	return []any{&k.ID, &k.Name, &k.Synced, &k.CreatedAt, &k.UsedAt, &k.Credential, &k.Public, &k.Counter}
}

func scanPasskey(r scanner) (k Passkey, err error) {
	err = r.Scan(k.into()...)
	return k, err
}

func (s *Store) Passkeys(ctx context.Context, user string) ([]Passkey, error) {
	return list(ctx, s.db, scanPasskey, "SELECT "+passkeyColumns+" FROM passkeys k WHERE k.user_id = $1 ORDER BY k.created_at, k.id", user)
}

func (s *Store) AddPasskey(ctx context.Context, user string, k Passkey, most int, letters ...mail.Message) (Passkey, error) {
	k.ID, k.CreatedAt = NewID(), s.stamp()
	return k, s.write(ctx, user, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM passkeys WHERE user_id = $1", user).Scan(&n); err != nil {
			return err
		}
		if n >= most {
			return ErrPasskeys
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO passkeys (id, user_id, credential, public_key, counter, synced, name, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
			k.ID, user, k.Credential, k.Public, k.Counter, k.Synced, k.Name, k.CreatedAt)
		if duplicate(err) {
			return ErrKnownPasskey
		}
		if err != nil {
			return err
		}
		return s.post(ctx, tx, letters)
	})
}

func (s *Store) PasskeyOwner(ctx context.Context, credential string) (u User, k Passkey, err error) {
	err = missing(s.db.QueryRowContext(ctx, "SELECT "+userColumns+", "+passkeyColumns+" FROM passkeys k JOIN users u ON u.id = k.user_id WHERE k.credential = $1", credential).Scan(append(u.into(), k.into()...)...))
	return u, k, err
}

func (s *Store) UsePasskey(ctx context.Context, id string, was, counter int64, synced bool) error {
	return touch(s.db.ExecContext(ctx, "UPDATE passkeys SET counter = $1, synced = $2, used_at = $3 WHERE id = $4 AND counter = $5", counter, synced, s.stamp(), id, was))
}

func (s *Store) RemovePasskey(ctx context.Context, user, id string, tell func(k Passkey) []mail.Message) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		k, err := one(ctx, tx, scanPasskey, "DELETE FROM passkeys WHERE user_id = $1 AND id = $2 RETURNING id, name, synced, created_at, used_at, credential, public_key, counter", user, id)
		if err != nil {
			return err
		}
		return s.post(ctx, tx, tell(k))
	})
}
