package store

import "context"

const (
	ScanWaiting  = "waiting"
	ScanSeen     = "seen"
	ScanApproved = "approved"
	ScanRefused  = "refused"
)

type Scan struct {
	Digest    string
	Code      string
	State     string
	Device    string
	Place     string
	Number    int
	Choices   string
	User      *string
	CreatedAt int64
	ExpiresAt int64
}

const scanColumns = "digest, code, state, device, place, number, choices, user_id, created_at, expires_at"

func scanScan(r scanner) (n Scan, err error) {
	err = r.Scan(&n.Digest, &n.Code, &n.State, &n.Device, &n.Place, &n.Number, &n.Choices, &n.User, &n.CreatedAt, &n.ExpiresAt)
	return n, err
}

func (s *Store) AddScan(ctx context.Context, n Scan) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO scans ("+scanColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, NULL, $8, $9)",
		n.Digest, n.Code, ScanWaiting, n.Device, n.Place, n.Number, n.Choices, s.stamp(), n.ExpiresAt)
	return err
}

func (s *Store) Scan(ctx context.Context, digest string) (Scan, error) {
	return one(ctx, s.db, scanScan, "SELECT "+scanColumns+" FROM scans WHERE digest = $1 AND expires_at > $2", digest, s.stamp())
}

const openScan = " WHERE code = $2 AND state IN ('waiting', 'seen') AND expires_at > $3 RETURNING " + scanColumns

func (s *Store) SeeScan(ctx context.Context, code string) (Scan, error) {
	return one(ctx, s.db, scanScan, "UPDATE scans SET state = $1"+openScan, ScanSeen, code, s.stamp())
}

func (s *Store) AnswerScan(ctx context.Context, code, state, user string) (Scan, error) {
	return one(ctx, s.db, scanScan, "UPDATE scans SET state = $1, user_id = $4"+openScan, state, code, s.stamp(), user)
}

func (s *Store) TakeScan(ctx context.Context, digest string) (Scan, error) {
	return one(ctx, s.db, scanScan, "DELETE FROM scans WHERE digest = $1 AND state = $2 AND expires_at > $3 RETURNING "+scanColumns, digest, ScanApproved, s.stamp())
}
