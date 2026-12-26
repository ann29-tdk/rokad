package store

import (
	"context"
	"database/sql"
	"errors"

	"rokad/internal/book"
	"rokad/internal/cal"
	"rokad/internal/money"
)

const slipColumns = "month, once, gross, pf, tax, tax_feb, other, employer_pf"

func scanSlip(r scanner) (p book.Slip, err error) {
	err = r.Scan(&p.Month, &p.Once, &p.Gross, &p.PF, &p.Tax, &p.TaxFeb, &p.Other, &p.EmployerPF)
	return p, err
}

func (s *Store) Slips(ctx context.Context, user string) ([]book.Slip, error) {
	return list(ctx, s.db, scanSlip, "SELECT "+slipColumns+" FROM slips WHERE user_id = $1 ORDER BY month, once", user)
}

func (s *Store) PutSlip(ctx context.Context, user string, p book.Slip) error {
	return s.write(ctx, user, func(tx *sql.Tx) error { return putSlip(ctx, tx, user, p) })
}

func putSlip(ctx context.Context, tx *sql.Tx, user string, p book.Slip) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO slips (user_id, "+slipColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (user_id, month, once) DO UPDATE SET gross = excluded.gross, pf = excluded.pf, tax = excluded.tax,
		tax_feb = excluded.tax_feb, other = excluded.other, employer_pf = excluded.employer_pf`,
		user, p.Month, p.Once, p.Gross, p.PF, p.Tax, p.TaxFeb, p.Other, p.EmployerPF)
	return err
}

func (s *Store) DeleteSlip(ctx context.Context, user string, month cal.Month, once bool) error {
	return touch(s.db.ExecContext(ctx, "DELETE FROM slips WHERE user_id = $1 AND month = $2 AND once = $3", user, month, once))
}

func scanCategory(r scanner) (c book.Category, err error) {
	err = r.Scan(&c.ID, &c.Name, &c.Slot, &c.Limit, &c.Archived)
	return c, err
}

const categoryColumns = "id, name, slot, cap, archived"

func (s *Store) Categories(ctx context.Context, user string) ([]book.Category, error) {
	return list(ctx, s.db, scanCategory, "SELECT "+categoryColumns+" FROM categories WHERE user_id = $1 ORDER BY archived, slot, created_at, id", user)
}

func (s *Store) insertCategory(ctx context.Context, tx *sql.Tx, user string, c book.Category) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO categories (id, user_id, name, slot, cap, archived, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)",
		c.ID, user, c.Name, c.Slot, c.Limit, c.Archived, s.next(1))
	if duplicate(err) {
		return ErrTaken
	}
	return err
}

func (s *Store) AddCategory(ctx context.Context, user string, c book.Category) (book.Category, error) {
	c.ID = NewID()
	err := s.write(ctx, user, func(tx *sql.Tx) error {
		used, err := list(ctx, tx, func(r scanner) (n int, err error) { return n, r.Scan(&n) }, "SELECT slot FROM categories WHERE user_id = $1 AND archived = FALSE", user)
		if err != nil {
			return err
		}
		busy := map[int]bool{}
		for _, n := range used {
			busy[n] = true
		}
		for n := 1; n <= book.Slots && c.Slot == 0; n++ {
			if !busy[n] {
				c.Slot = n
			}
		}
		if c.Slot == 0 {
			return ErrFull
		}
		return s.insertCategory(ctx, tx, user, c)
	})
	return c, err
}

func (s *Store) EditCategory(ctx context.Context, user, id string, edit func(*book.Category)) (book.Category, error) {
	var c book.Category
	err := s.write(ctx, user, func(tx *sql.Tx) (err error) {
		c, err = one(ctx, tx, scanCategory, "SELECT "+categoryColumns+" FROM categories WHERE id = $1 AND user_id = $2 AND archived = FALSE", id, user)
		if err != nil {
			return err
		}
		edit(&c)
		_, err = tx.ExecContext(ctx, "UPDATE categories SET name = $1, cap = $2 WHERE id = $3", c.Name, c.Limit, id)
		if duplicate(err) {
			return ErrTaken
		}
		return err
	})
	return c, err
}

func (s *Store) DeleteCategory(ctx context.Context, user, id string) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if err := owns(ctx, tx, "categories", user, id, " AND archived = FALSE"); err != nil {
			return err
		}
		var used int
		if err := tx.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM entries WHERE category_id = $1) + (SELECT COUNT(*) FROM bills WHERE category_id = $1)", id).Scan(&used); err != nil {
			return err
		}
		query := "DELETE FROM categories WHERE id = $1"
		if used > 0 {
			query = "UPDATE categories SET archived = TRUE, cap = 0 WHERE id = $1"
		}
		_, err := tx.ExecContext(ctx, query, id)
		return err
	})
}

func owns(ctx context.Context, q querier, table, user, id, extra string) error {
	var found string
	return missing(q.QueryRowContext(ctx, "SELECT id FROM "+table+" WHERE id = $1 AND user_id = $2"+extra, id, user).Scan(&found))
}

func links(ctx context.Context, q querier, user string, category, goal *string) error {
	if category != nil {
		if err := owns(ctx, q, "categories", user, *category, ""); err != nil {
			if errors.Is(err, ErrNotFound) {
				return ErrNoCategory
			}
			return err
		}
	}
	if goal != nil {
		if err := owns(ctx, q, "goals", user, *goal, " AND closed = FALSE"); err != nil {
			if errors.Is(err, ErrNotFound) {
				return ErrNoGoal
			}
			return err
		}
	}
	return nil
}

const goalColumns = "id, name, target, opening, by_month, closed"

func scanGoal(r scanner) (g book.Goal, err error) {
	err = r.Scan(&g.ID, &g.Name, &g.Target, &g.Opening, &g.By, &g.Closed)
	return g, err
}

func (s *Store) Goals(ctx context.Context, user string) ([]book.Goal, error) {
	return list(ctx, s.db, scanGoal, "SELECT "+goalColumns+" FROM goals WHERE user_id = $1 AND closed = FALSE ORDER BY created_at, id", user)
}

func (s *Store) AddGoal(ctx context.Context, user string, g book.Goal) (book.Goal, error) {
	g.ID = NewID()
	err := s.write(ctx, user, func(tx *sql.Tx) error { return s.insertGoal(ctx, tx, user, g) })
	return g, err
}

func (s *Store) insertGoal(ctx context.Context, tx *sql.Tx, user string, g book.Goal) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO goals (id, user_id, name, target, opening, by_month, closed, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)",
		g.ID, user, g.Name, g.Target, g.Opening, g.By, g.Closed, s.next(1))
	return err
}

func (s *Store) EditGoal(ctx context.Context, user, id string, edit func(*book.Goal)) (book.Goal, error) {
	var g book.Goal
	err := s.write(ctx, user, func(tx *sql.Tx) (err error) {
		g, err = one(ctx, tx, scanGoal, "SELECT "+goalColumns+" FROM goals WHERE id = $1 AND user_id = $2 AND closed = FALSE", id, user)
		if err != nil {
			return err
		}
		edit(&g)
		if _, err = tx.ExecContext(ctx, "UPDATE goals SET name = $1, target = $2, opening = $3, by_month = $4 WHERE id = $5", g.Name, g.Target, g.Opening, g.By, id); err != nil {
			return err
		}
		return covered(ctx, tx, &id)
	})
	return g, err
}

func goalBalance(ctx context.Context, q querier, id string) (n money.Paise, err error) {
	err = q.QueryRowContext(ctx, `SELECT CAST(opening + COALESCE((SELECT SUM(CASE WHEN kind = 'save' THEN amount ELSE -amount END)
		FROM entries WHERE goal_id = $1 AND deleted_at IS NULL), 0) AS BIGINT) FROM goals WHERE id = $1`, id).Scan(&n)
	return n, missing(err)
}

func covered(ctx context.Context, q querier, goals ...*string) error {
	for _, id := range goals {
		if id == nil {
			continue
		}
		n, err := goalBalance(ctx, q, *id)
		if err != nil {
			return err
		}
		if n < 0 {
			return ErrGoalShort
		}
	}
	return nil
}

func (s *Store) DeleteGoal(ctx context.Context, user, id string) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if err := owns(ctx, tx, "goals", user, id, " AND closed = FALSE"); err != nil {
			return err
		}
		n, err := goalBalance(ctx, tx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrGoalMoney
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM bills WHERE goal_id = $1", id); err != nil {
			return err
		}
		var used int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM entries WHERE goal_id = $1", id).Scan(&used); err != nil {
			return err
		}
		query := "DELETE FROM goals WHERE id = $1"
		if used > 0 {
			query = "UPDATE goals SET closed = TRUE WHERE id = $1"
		}
		_, err = tx.ExecContext(ctx, query, id)
		return err
	})
}

const billColumns = "id, name, amount, day, category_id, goal_id, paid_by, auto, from_month, until_month"

func scanBill(r scanner) (b book.Bill, err error) {
	err = r.Scan(&b.ID, &b.Name, &b.Amount, &b.Day, &b.CategoryID, &b.GoalID, &b.PaidBy, &b.Auto, &b.From, &b.Until)
	return b, err
}

func (s *Store) Bills(ctx context.Context, user string) ([]book.Bill, error) {
	return bills(ctx, s.db, user)
}

func bills(ctx context.Context, q querier, user string) ([]book.Bill, error) {
	return list(ctx, q, scanBill, "SELECT "+billColumns+" FROM bills WHERE user_id = $1 ORDER BY day, created_at, id", user)
}

func (s *Store) AddBill(ctx context.Context, user string, b book.Bill) (book.Bill, error) {
	b.ID = NewID()
	err := s.write(ctx, user, func(tx *sql.Tx) error {
		if err := links(ctx, tx, user, b.CategoryID, b.GoalID); err != nil {
			return err
		}
		return s.insertBill(ctx, tx, user, b)
	})
	return b, err
}

func (s *Store) insertBill(ctx context.Context, tx *sql.Tx, user string, b book.Bill) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO bills (id, user_id, name, amount, day, category_id, goal_id, paid_by, auto, from_month, until_month, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)",
		b.ID, user, b.Name, b.Amount, b.Day, b.CategoryID, b.GoalID, b.PaidBy, b.Auto, b.From, b.Until, s.next(1))
	return err
}

func (s *Store) EditBill(ctx context.Context, user, id string, edit func(*book.Bill) error) (book.Bill, error) {
	var b book.Bill
	err := s.write(ctx, user, func(tx *sql.Tx) (err error) {
		if b, err = billOf(ctx, tx, user, id); err != nil {
			return err
		}
		if err = edit(&b); err != nil {
			return err
		}
		if err = links(ctx, tx, user, b.CategoryID, b.GoalID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE bills SET name = $1, amount = $2, day = $3, category_id = $4, goal_id = $5, paid_by = $6, auto = $7, from_month = $8, until_month = $9 WHERE id = $10",
			b.Name, b.Amount, b.Day, b.CategoryID, b.GoalID, b.PaidBy, b.Auto, b.From, b.Until, id)
		return err
	})
	return b, err
}

func billOf(ctx context.Context, q querier, user, id string) (book.Bill, error) {
	return one(ctx, q, scanBill, "SELECT "+billColumns+" FROM bills WHERE id = $1 AND user_id = $2", id, user)
}

func (s *Store) DeleteBill(ctx context.Context, user, id string) error {
	return touch(s.db.ExecContext(ctx, "DELETE FROM bills WHERE id = $1 AND user_id = $2", id, user))
}

func (s *Store) Marks(ctx context.Context, user string, month cal.Month) ([]book.Mark, error) {
	return list(ctx, s.db, func(r scanner) (m book.Mark, err error) {
		err = r.Scan(&m.BillID, &m.Month, &m.Paid, &m.EntryID, &m.Amount)
		return m, err
	}, `SELECT m.bill_id, m.month, m.paid, m.entry_id, COALESCE(e.amount, b.amount) FROM marks m
		JOIN bills b ON b.id = m.bill_id LEFT JOIN entries e ON e.id = m.entry_id
		WHERE b.user_id = $1 AND m.month = $2`, user, month)
}

func (s *Store) PayBill(ctx context.Context, user, id string, month cal.Month, amount *money.Paise, date cal.Date) (book.Entry, error) {
	var e book.Entry
	err := s.write(ctx, user, func(tx *sql.Tx) error {
		b, err := billOf(ctx, tx, user, id)
		if err != nil {
			return err
		}
		if !b.In(month) {
			return ErrOutside
		}
		e = fromBill(b, month, date)
		if amount != nil {
			e.Amount = *amount
		}
		return s.settle(ctx, tx, user, b, month, &e)
	})
	return e, err
}

func fromBill(b book.Bill, month cal.Month, date cal.Date) book.Entry {
	id := b.ID
	return book.Entry{Kind: b.Kind(), Amount: b.Amount, Date: date, Note: b.Name, CategoryID: b.CategoryID, GoalID: b.GoalID, BillID: &id, BillMonth: &month, PaidBy: b.PaidBy}
}

func (s *Store) settle(ctx context.Context, tx *sql.Tx, user string, b book.Bill, month cal.Month, e *book.Entry) error {
	var entry *string
	if e != nil {
		if err := s.insertEntry(ctx, tx, user, e, nil); err != nil {
			return err
		}
		entry = &e.ID
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO marks (bill_id, month, paid, entry_id) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING", b.ID, month, e != nil, entry)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrMarked)
	}
	return nil
}

func (s *Store) SkipBill(ctx context.Context, user, id string, month cal.Month) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		b, err := billOf(ctx, tx, user, id)
		if err != nil {
			return err
		}
		if !b.In(month) {
			return ErrOutside
		}
		return s.settle(ctx, tx, user, b, month, nil)
	})
}

func (s *Store) UnmarkBill(ctx context.Context, user, id string, month cal.Month) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if err := owns(ctx, tx, "bills", user, id, ""); err != nil {
			return err
		}
		var entry *string
		if err := tx.QueryRowContext(ctx, "DELETE FROM marks WHERE bill_id = $1 AND month = $2 RETURNING entry_id", id, month).Scan(&entry); err != nil {
			return missing(err)
		}
		if entry == nil {
			return nil
		}
		return s.removeEntry(ctx, tx, user, *entry)
	})
}

func (s *Store) PostAutoBills(ctx context.Context, user string, payday int, today cal.Date) (int, error) {
	posted := 0
	now := cal.MonthOf(today, payday)
	err := s.write(ctx, user, func(tx *sql.Tx) error {
		all, err := bills(ctx, tx, user)
		if err != nil {
			return err
		}
		for _, b := range all {
			if !b.Auto {
				continue
			}
			from := b.From
			if oldest := now.Add(-11); from.Before(oldest) {
				from = oldest
			}
			for m := from; !m.After(now); m = m.Add(1) {
				due := m.Day(payday, b.Day)
				if !b.In(m) || due.After(today) {
					continue
				}
				var marked int
				if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM marks WHERE bill_id = $1 AND month = $2", b.ID, m).Scan(&marked); err != nil {
					return err
				}
				if marked > 0 {
					continue
				}
				e := fromBill(b, m, due)
				if err := s.settle(ctx, tx, user, b, m, &e); err != nil {
					return err
				}
				posted++
			}
		}
		return nil
	})
	return posted, err
}
