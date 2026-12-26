package store

import (
	"context"
	"database/sql"

	"rokad/internal/book"
)

func (s *Store) Backup(ctx context.Context, u User) (book.Backup, error) {
	b := book.Backup{Format: book.BackupFormat, Name: u.Name, Payday: u.Payday}
	err := s.tx(ctx, func(tx *sql.Tx) (err error) {
		if b.Categories, err = list(ctx, tx, scanCategory, "SELECT "+categoryColumns+" FROM categories WHERE user_id = $1 ORDER BY archived, slot, created_at, id", u.ID); err != nil {
			return err
		}
		if b.Slips, err = list(ctx, tx, scanSlip, "SELECT "+slipColumns+" FROM slips WHERE user_id = $1 ORDER BY month, once", u.ID); err != nil {
			return err
		}
		if b.Goals, err = list(ctx, tx, scanGoal, "SELECT "+goalColumns+" FROM goals WHERE user_id = $1 ORDER BY created_at, id", u.ID); err != nil {
			return err
		}
		if b.Bills, err = bills(ctx, tx, u.ID); err != nil {
			return err
		}
		if b.Marks, err = list(ctx, tx, func(r scanner) (m book.BackupMark, err error) {
			err = r.Scan(&m.BillID, &m.Month, &m.Paid, &m.EntryID)
			return m, err
		}, "SELECT m.bill_id, m.month, m.paid, m.entry_id FROM marks m JOIN bills b ON b.id = m.bill_id WHERE b.user_id = $1 ORDER BY m.month, m.bill_id", u.ID); err != nil {
			return err
		}
		b.Entries, err = list(ctx, tx, scanEntry, "SELECT "+entryColumns+" FROM entries WHERE user_id = $1 AND deleted_at IS NULL ORDER BY date, created_at, id", u.ID)
		return err
	})
	return b, err
}

func (s *Store) Load(ctx context.Context, user string, b book.Backup) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		var records int
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM entries WHERE user_id = $1 AND deleted_at IS NULL) + (SELECT COUNT(*) FROM slips WHERE user_id = $1)
			+ (SELECT COUNT(*) FROM goals WHERE user_id = $1) + (SELECT COUNT(*) FROM bills WHERE user_id = $1)`, user).Scan(&records); err != nil {
			return err
		}
		if records > 0 {
			return ErrNotEmpty
		}
		for _, table := range []string{"entries", "categories"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE user_id = $1", user); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET payday = $1 WHERE id = $2", b.Payday, user); err != nil {
			return err
		}
		return s.fill(ctx, tx, user, b)
	})
}

type renames map[string]string

func (m renames) fresh(old string) string {
	m[old] = NewID()
	return m[old]
}

func (m renames) of(old *string) *string {
	if old == nil {
		return nil
	}
	if id, ok := m[*old]; ok {
		return &id
	}
	return nil
}

func (s *Store) fill(ctx context.Context, tx *sql.Tx, user string, b book.Backup) error {
	categories, goals, billIDs, entries := renames{}, renames{}, renames{}, renames{}
	for _, c := range b.Categories {
		c.ID = categories.fresh(c.ID)
		if err := s.insertCategory(ctx, tx, user, c); err != nil {
			return err
		}
	}
	for _, p := range b.Slips {
		if err := putSlip(ctx, tx, user, p); err != nil {
			return err
		}
	}
	for _, g := range b.Goals {
		g.ID = goals.fresh(g.ID)
		if err := s.insertGoal(ctx, tx, user, g); err != nil {
			return err
		}
	}
	for _, v := range b.Bills {
		v.ID, v.CategoryID, v.GoalID = billIDs.fresh(v.ID), categories.of(v.CategoryID), goals.of(v.GoalID)
		if err := s.insertBill(ctx, tx, user, v); err != nil {
			return err
		}
	}
	rows := make([][]any, len(b.Entries))
	base := s.next(len(b.Entries))
	for i, e := range b.Entries {
		e.ID, e.CategoryID, e.GoalID, e.BillID = entries.fresh(e.ID), categories.of(e.CategoryID), goals.of(e.GoalID), billIDs.of(e.BillID)
		e.CreatedAt = base + int64(i)
		rows[i] = entryRow(user, e, nil)
	}
	if err := insertMany(ctx, tx, "entries", entryFields, rows); err != nil {
		return err
	}
	marks := make([][]any, 0, len(b.Marks))
	for _, m := range b.Marks {
		if bill := billIDs.of(&m.BillID); bill != nil {
			marks = append(marks, []any{*bill, m.Month, m.Paid, entries.of(m.EntryID)})
		}
	}
	return insertMany(ctx, tx, "marks", "bill_id, month, paid, entry_id", marks)
}

func (s *Store) CreateSample(ctx context.Context, u User, b book.Backup) (User, error) {
	u.ID, u.Sample, u.Theme, u.Payday, u.Name = NewID(), true, "system", b.Payday, b.Name
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := s.insertUser(ctx, tx, u); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM categories WHERE user_id = $1", u.ID); err != nil {
			return err
		}
		return s.fill(ctx, tx, u.ID, b)
	})
	return u, err
}
