package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"rokad/internal/book"
	"rokad/internal/cal"
	"rokad/internal/money"
	"rokad/internal/statement"
)

const entryColumns = "id, kind, amount, date, note, category_id, goal_id, bill_id, bill_month, paid_by, created_at"

func scanEntry(r scanner) (e book.Entry, err error) {
	err = r.Scan(&e.ID, &e.Kind, &e.Amount, &e.Date, &e.Note, &e.CategoryID, &e.GoalID, &e.BillID, &e.BillMonth, &e.PaidBy, &e.CreatedAt)
	return e, err
}

func entryOf(ctx context.Context, q querier, user, id, extra string) (book.Entry, error) {
	return one(ctx, q, scanEntry, "SELECT "+entryColumns+" FROM entries WHERE id = $1 AND user_id = $2"+extra, id, user)
}

func (s *Store) Entry(ctx context.Context, user, id string) (book.Entry, error) {
	return entryOf(ctx, s.db, user, id, " AND deleted_at IS NULL")
}

func (s *Store) AddEntry(ctx context.Context, user string, e book.Entry, key *string) (book.Entry, bool, error) {
	fresh := true
	err := s.write(ctx, user, func(tx *sql.Tx) error {
		if key != nil {
			old, err := one(ctx, tx, scanEntry, "SELECT "+entryColumns+" FROM entries WHERE user_id = $1 AND request_key = $2", user, *key)
			if err == nil {
				e, fresh = old, false
				return nil
			}
			if !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		if err := links(ctx, tx, user, e.CategoryID, e.GoalID); err != nil {
			return err
		}
		if err := s.insertEntry(ctx, tx, user, &e, key); err != nil {
			return err
		}
		return covered(ctx, tx, e.GoalID)
	})
	return e, fresh, err
}

func (s *Store) insertEntry(ctx context.Context, tx *sql.Tx, user string, e *book.Entry, key *string) error {
	e.ID = NewID()
	if e.CreatedAt == 0 {
		e.CreatedAt = s.next(1)
	}
	return insertMany(ctx, tx, "entries", entryFields, [][]any{entryRow(user, *e, key)})
}

const entryFields = "id, user_id, kind, amount, date, note, category_id, goal_id, bill_id, bill_month, paid_by, request_key, created_at, updated_at"

func entryRow(user string, e book.Entry, key *string) []any {
	return []any{e.ID, user, e.Kind, e.Amount, e.Date, e.Note, e.CategoryID, e.GoalID, e.BillID, e.BillMonth, e.PaidBy, key, e.CreatedAt, e.CreatedAt}
}

func (s *Store) AddEntries(ctx context.Context, user string, all []book.Entry) (int, error) {
	err := s.write(ctx, user, func(tx *sql.Tx) error {
		base := s.next(len(all))
		known := map[string]bool{}
		rows := make([][]any, len(all))
		for i := range all {
			e := &all[i]
			if e.CategoryID != nil && !known[*e.CategoryID] {
				if err := links(ctx, tx, user, e.CategoryID, nil); err != nil {
					return err
				}
				known[*e.CategoryID] = true
			}
			e.ID, e.CreatedAt = NewID(), base+int64(i)
			rows[i] = entryRow(user, *e, nil)
		}
		return insertMany(ctx, tx, "entries", entryFields, rows)
	})
	return len(all), err
}

func (s *Store) EditEntry(ctx context.Context, user, id string, edit func(*book.Entry) error) (book.Entry, error) {
	var e book.Entry
	err := s.write(ctx, user, func(tx *sql.Tx) (err error) {
		if e, err = entryOf(ctx, tx, user, id, " AND deleted_at IS NULL"); err != nil {
			return err
		}
		before := e
		if err = edit(&e); err != nil {
			return err
		}
		category, goal := e.CategoryID, e.GoalID
		if same(category, before.CategoryID) {
			category = nil
		}
		if same(goal, before.GoalID) {
			goal = nil
		}
		if err = links(ctx, tx, user, category, goal); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE entries SET amount = $1, date = $2, note = $3, category_id = $4, goal_id = $5, paid_by = $6, updated_at = $7 WHERE id = $8",
			e.Amount, e.Date, e.Note, e.CategoryID, e.GoalID, e.PaidBy, s.stamp(), id); err != nil {
			return err
		}
		return covered(ctx, tx, before.GoalID, e.GoalID)
	})
	return e, err
}

func same(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func (s *Store) DeleteEntry(ctx context.Context, user, id string) error {
	return s.write(ctx, user, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM marks WHERE entry_id = $1 AND bill_id IN (SELECT id FROM bills WHERE user_id = $2)", id, user); err != nil {
			return err
		}
		return s.removeEntry(ctx, tx, user, id)
	})
}

func (s *Store) removeEntry(ctx context.Context, tx *sql.Tx, user, id string) error {
	e, err := entryOf(ctx, tx, user, id, " AND deleted_at IS NULL")
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE entries SET deleted_at = $1 WHERE id = $2", s.stamp(), id); err != nil {
		return err
	}
	return covered(ctx, tx, e.GoalID)
}

func (s *Store) RestoreEntry(ctx context.Context, user, id string) (book.Entry, error) {
	var e book.Entry
	err := s.write(ctx, user, func(tx *sql.Tx) (err error) {
		if e, err = entryOf(ctx, tx, user, id, " AND deleted_at IS NOT NULL"); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE entries SET deleted_at = NULL, updated_at = $1 WHERE id = $2", s.stamp(), id); err != nil {
			return err
		}
		if e.BillID != nil && e.BillMonth != nil {
			res, err := tx.ExecContext(ctx, "INSERT INTO marks (bill_id, month, paid, entry_id) VALUES ($1, $2, TRUE, $3) ON CONFLICT DO NOTHING", *e.BillID, *e.BillMonth, id)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil || n == 0 {
				return errors.Join(err, ErrMarked)
			}
		}
		return covered(ctx, tx, e.GoalID)
	})
	return e, err
}

type Filter struct {
	From, To cal.Date
	Kind     book.Kind
	Category string
	Unsorted bool
	Goal     string
	PaidBy   book.PaidBy
	Text     string
	Least    money.Paise
	Most     money.Paise
	After    string
	Size     int
	Running  bool
	Opening  money.Paise
}

type Page struct {
	Entries []book.Entry `json:"entries"`
	Next    *string      `json:"next"`
	Count   int          `json:"count"`
	Out     money.Paise  `json:"out"`
	In      money.Paise  `json:"in"`
	Saved   money.Paise  `json:"saved"`
}

var ErrCursor = errors.New("bad cursor")

var likeSafe = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (f Filter) where(user string) *clause {
	c := &clause{}
	c.add("user_id = ?", user)
	c.add("deleted_at IS NULL")
	if !f.From.Zero() {
		c.add("date >= ?", f.From)
	}
	if !f.To.Zero() {
		c.add("date <= ?", f.To)
	}
	return c
}

func (f Filter) narrow(c *clause) {
	if f.Kind != "" {
		c.add("kind = ?", f.Kind)
	}
	if f.Category != "" {
		c.add("category_id = ?", f.Category)
	}
	if f.Unsorted {
		c.add("kind = 'spend' AND category_id IS NULL")
	}
	if f.Goal != "" {
		c.add("goal_id = ?", f.Goal)
	}
	if f.PaidBy != "" {
		c.add("paid_by = ?", f.PaidBy)
	}
	if f.Text != "" {
		c.add(`lower(note) LIKE ? ESCAPE '\'`, "%"+likeSafe.Replace(strings.ToLower(f.Text))+"%")
	}
	if f.Least > 0 {
		c.add("amount >= ?", f.Least)
	}
	if f.Most > 0 {
		c.add("amount <= ?", f.Most)
	}
}

func (s *Store) Entries(ctx context.Context, user string, f Filter) (Page, error) {
	page := Page{Entries: []book.Entry{}}
	c := f.where(user)
	source := "SELECT * FROM entries WHERE " + c.String()
	if f.Running {
		source = "SELECT entries.*, CAST(SUM(CASE WHEN kind IN ('income', 'withdraw') THEN amount ELSE -amount END) OVER (ORDER BY date, created_at, id) AS BIGINT) AS running FROM entries WHERE " + c.String()
	}
	outer := &clause{args: c.args}
	f.narrow(outer)
	match := ""
	if len(outer.parts) > 0 {
		match = " WHERE " + outer.String()
	}
	err := s.db.QueryRowContext(ctx, "WITH book AS ("+source+`) SELECT COUNT(*),
		CAST(COALESCE(SUM(CASE WHEN kind = 'spend' THEN amount ELSE 0 END), 0) AS BIGINT),
		CAST(COALESCE(SUM(CASE WHEN kind = 'income' THEN amount ELSE 0 END), 0) AS BIGINT),
		CAST(COALESCE(SUM(CASE WHEN kind = 'save' THEN amount WHEN kind = 'withdraw' THEN -amount ELSE 0 END), 0) AS BIGINT)
		FROM book`+match, outer.args...).Scan(&page.Count, &page.Out, &page.In, &page.Saved)
	if err != nil || page.Count == 0 {
		return page, err
	}
	if f.After != "" {
		date, created, id, err := openCursor(f.After)
		if err != nil {
			return page, err
		}
		outer.add("(date, created_at, id) < (?, ?, ?)", date, created, id)
		match = " WHERE " + outer.String()
	}
	columns := entryColumns
	scan := scanEntry
	if f.Running {
		columns += ", running"
		scan = func(r scanner) (e book.Entry, err error) {
			var running money.Paise
			err = r.Scan(&e.ID, &e.Kind, &e.Amount, &e.Date, &e.Note, &e.CategoryID, &e.GoalID, &e.BillID, &e.BillMonth, &e.PaidBy, &e.CreatedAt, &running)
			running += f.Opening
			e.LeftAfter = &running
			return e, err
		}
	}
	page.Entries, err = list(ctx, s.db, scan, fmt.Sprintf("WITH book AS (%s) SELECT %s FROM book%s ORDER BY date DESC, created_at DESC, id DESC LIMIT %d", source, columns, match, f.Size+1), outer.args...)
	if err != nil {
		return page, err
	}
	if len(page.Entries) > f.Size {
		page.Entries = page.Entries[:f.Size]
		next := cursor(page.Entries[f.Size-1])
		page.Next = &next
	}
	return page, nil
}

func cursor(e book.Entry) string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%s|%d|%s", e.Date, e.CreatedAt, e.ID))
}

func openCursor(s string) (date cal.Date, created int64, id string, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	parts := strings.SplitN(string(raw), "|", 3)
	if err != nil || len(parts) != 3 {
		return date, 0, "", ErrCursor
	}
	date, errDate := cal.ParseDate(parts[0])
	created, errStamp := strconv.ParseInt(parts[1], 10, 64)
	if errDate != nil || errStamp != nil {
		return date, 0, "", ErrCursor
	}
	return date, created, parts[2], nil
}

func scanTotal(r scanner) (t book.DayTotal, err error) {
	err = r.Scan(&t.Date, &t.Kind, &t.CategoryID, &t.GoalID, &t.Amount, &t.Count)
	return t, err
}

func (s *Store) Totals(ctx context.Context, user string, from, to cal.Date) ([]book.DayTotal, error) {
	return list(ctx, s.db, scanTotal, `SELECT date, kind, category_id, goal_id, CAST(SUM(amount) AS BIGINT), COUNT(*) FROM entries
		WHERE user_id = $1 AND deleted_at IS NULL AND date BETWEEN $2 AND $3 GROUP BY date, kind, category_id, goal_id`, user, from, to)
}

func (s *Store) GoalTotals(ctx context.Context, user string) ([]book.DayTotal, error) {
	return list(ctx, s.db, scanTotal, `SELECT date, kind, NULL, goal_id, CAST(SUM(amount) AS BIGINT), COUNT(*) FROM entries
		WHERE user_id = $1 AND deleted_at IS NULL AND goal_id IS NOT NULL GROUP BY date, kind, goal_id`, user)
}

type Learned struct {
	Text       string `json:"text"`
	CategoryID string `json:"category_id"`
}

func (s *Store) Learned(ctx context.Context, user string) ([]Learned, error) {
	type habit struct {
		Learned
		n int
	}
	rows, err := list(ctx, s.db, func(r scanner) (h habit, err error) {
		err = r.Scan(&h.Text, &h.CategoryID, &h.n)
		return h, err
	}, `SELECT e.note, e.category_id, COUNT(*) FROM entries e JOIN categories c ON c.id = e.category_id AND c.archived = FALSE
		WHERE e.user_id = $1 AND e.deleted_at IS NULL AND e.kind = 'spend' AND e.note <> ''
		GROUP BY e.note, e.category_id ORDER BY MAX(e.created_at) DESC LIMIT 600`, user)
	if err != nil {
		return nil, err
	}
	votes := map[string]map[string]int{}
	var order []string
	for _, h := range rows {
		text := statement.Normal(h.Text)
		if text == "" {
			continue
		}
		if votes[text] == nil {
			votes[text] = map[string]int{}
			order = append(order, text)
		}
		votes[text][h.CategoryID] += h.n
	}
	out := make([]Learned, 0, len(order))
	for _, text := range order {
		best, most := "", 0
		for id, n := range votes[text] {
			if n > most || n == most && id < best {
				best, most = id, n
			}
		}
		out = append(out, Learned{text, best})
	}
	return out, nil
}

type Seen struct {
	Date   cal.Date
	Amount money.Paise
	In     bool
}

func (s *Store) SeenBetween(ctx context.Context, user string, from, to cal.Date) (map[Seen]int, error) {
	out := map[Seen]int{}
	_, err := list(ctx, s.db, func(r scanner) (struct{}, error) {
		var v Seen
		var kind book.Kind
		var n int
		err := r.Scan(&v.Date, &v.Amount, &kind, &n)
		v.In = kind.Adds()
		out[v] += n
		return struct{}{}, err
	}, "SELECT date, amount, kind, COUNT(*) FROM entries WHERE user_id = $1 AND deleted_at IS NULL AND date BETWEEN $2 AND $3 GROUP BY date, amount, kind", user, from, to)
	return out, err
}
