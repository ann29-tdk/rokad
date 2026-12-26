package api

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"

	"rokad/internal/book"
	"rokad/internal/cal"
	"rokad/internal/money"
	"rokad/internal/statement"
	"rokad/internal/store"
)

const (
	pageSize    = 50
	pageMost    = 500
	farthestDay = 366
)

var firstDay = cal.NewDate(2000, 1, 1)

func near(date, today cal.Date) error {
	if date.Before(firstDay) || date.Since(today) > farthestDay {
		return invalid(map[string]string{"date": "Choose a date within a year from today."})
	}
	return nil
}

type listIn struct {
	Month    *cal.Month  `query:"month"`
	From     *cal.Date   `query:"from"`
	To       *cal.Date   `query:"to"`
	Kind     book.Kind   `query:"kind"`
	Category string      `query:"category"`
	Goal     string      `query:"goal"`
	PaidBy   book.PaidBy `query:"paid_by"`
	Text     string      `query:"q"`
	Least    money.Paise `query:"min"`
	Most     money.Paise `query:"max"`
	After    string      `query:"after"`
	Limit    int         `query:"limit"`
}

func (in *listIn) check(p *problems) {
	if in.Kind != "" && !in.Kind.Valid() {
		p.add("kind", "Choose spend, income, save or withdraw.")
	}
	if in.PaidBy != "" && !in.PaidBy.Valid() {
		p.add("paid_by", "Choose UPI, cash, card or bank.")
	}
	if in.Limit < 0 || in.Limit > pageMost {
		p.add("limit", "Ask for 1 to 500 entries.")
	}
	if in.Limit == 0 {
		in.Limit = pageSize
	}
	if in.Month != nil && (in.From != nil || in.To != nil) {
		p.add("month", "Use a month or dates, not both.")
	}
	if len(in.Text) > 200 {
		p.add("q", "Search for something shorter.")
	}
}

const unsorted = "none"

func (in listIn) filter(payday int) store.Filter {
	f := store.Filter{Kind: in.Kind, Category: in.Category, Goal: in.Goal, PaidBy: in.PaidBy, Text: clean(in.Text), Least: in.Least, Most: in.Most, After: in.After, Size: in.Limit}
	if in.Category == unsorted {
		f.Category, f.Unsorted = "", true
	}
	into(in.From, &f.From)
	into(in.To, &f.To)
	if in.Month != nil {
		f.From, f.To = in.Month.Start(payday), in.Month.End(payday)
	}
	return f
}

func listEntries(s *Server, c *call, in listIn) (store.Page, error) {
	if err := s.catchUp(c); err != nil {
		return store.Page{}, err
	}
	f := in.filter(c.user.Payday)
	if in.Month != nil {
		slips, err := s.store.Slips(c.r.Context(), c.user.ID)
		if err != nil {
			return store.Page{}, err
		}
		f.Running, f.Opening = true, book.SalaryIn(slips, *in.Month).InHand
	}
	return s.store.Entries(c.r.Context(), c.user.ID, f)
}

type entryIn struct {
	Kind       book.Kind   `json:"kind"`
	Amount     money.Paise `json:"amount"`
	Date       *cal.Date   `json:"date"`
	Note       string      `json:"note"`
	CategoryID *string     `json:"category_id"`
	GoalID     *string     `json:"goal_id"`
	PaidBy     book.PaidBy `json:"paid_by"`
}

func (in *entryIn) check(p *problems) {
	if in.PaidBy == "" {
		in.PaidBy = "upi"
	}
	e := book.Entry{Kind: in.Kind, Amount: in.Amount, Note: in.Note, CategoryID: in.CategoryID, GoalID: in.GoalID, PaidBy: in.PaidBy}
	checkEntry(&e, p)
	in.Note = e.Note
}

func checkEntry(e *book.Entry, p *problems) {
	if !e.Kind.Valid() {
		p.add("kind", "Choose spend, income, save or withdraw.")
	}
	amount(p, "amount", e.Amount)
	e.Note = tidyNote(e.Note, p)
	if !e.PaidBy.Valid() {
		p.add("paid_by", "Choose UPI, cash, card or bank.")
	}
	if e.CategoryID != nil && e.Kind != book.Spend {
		p.add("category_id", "Only spending goes in a category.")
	}
	if e.Kind.NeedsGoal() && e.GoalID == nil {
		p.add("goal_id", "Choose a savings goal.")
	}
	if !e.Kind.NeedsGoal() && e.GoalID != nil {
		p.add("goal_id", "Only savings go to a goal.")
	}
}

func addEntry(s *Server, c *call, in entryIn) (book.Entry, error) {
	e := book.Entry{Kind: in.Kind, Amount: in.Amount, Date: c.today, Note: in.Note, CategoryID: in.CategoryID, GoalID: in.GoalID, PaidBy: in.PaidBy}
	into(in.Date, &e.Date)
	if err := near(e.Date, c.today); err != nil {
		return e, err
	}
	var key *string
	if k := c.r.Header.Get("Idempotency-Key"); k != "" {
		if len(k) > 80 {
			return e, invalid(map[string]string{"idempotency_key": "Use a key under 80 characters."})
		}
		key = &k
	}
	e, fresh, err := s.store.AddEntry(c.r.Context(), c.user.ID, e, key)
	if err == nil && !fresh {
		c.w.Header().Set("Idempotency-Replayed", "true")
	}
	return e, err
}

func readEntry(s *Server, c *call, in idPath) (book.Entry, error) {
	return s.store.Entry(c.r.Context(), c.user.ID, in.ID)
}

type entryEdit struct {
	ID         string       `path:"id" json:"-"`
	Amount     *money.Paise `json:"amount"`
	Date       *cal.Date    `json:"date"`
	Note       *string      `json:"note"`
	CategoryID opt[string]  `json:"category_id"`
	GoalID     opt[string]  `json:"goal_id"`
	PaidBy     *book.PaidBy `json:"paid_by"`
}

func editEntry(s *Server, c *call, in entryEdit) (book.Entry, error) {
	return s.store.EditEntry(c.r.Context(), c.user.ID, in.ID, func(old *book.Entry) error {
		into(in.Amount, &old.Amount)
		into(in.Date, &old.Date)
		into(in.Note, &old.Note)
		into(in.PaidBy, &old.PaidBy)
		in.CategoryID.into(&old.CategoryID)
		in.GoalID.into(&old.GoalID)
		var p problems
		checkEntry(old, &p)
		if p.fields != nil {
			return invalid(p.fields)
		}
		if in.Date != nil {
			return near(old.Date, c.today)
		}
		return nil
	})
}

func deleteEntry(s *Server, c *call, in idPath) (none, error) {
	return none{}, s.store.DeleteEntry(c.r.Context(), c.user.ID, in.ID)
}

func restoreEntry(s *Server, c *call, in idPath) (book.Entry, error) {
	return s.store.RestoreEntry(c.r.Context(), c.user.ID, in.ID)
}

type exportIn struct {
	Month *cal.Month `query:"month"`
	From  *cal.Date  `query:"from"`
	To    *cal.Date  `query:"to"`
}

func (in *exportIn) check(p *problems) {
	if in.Month != nil && (in.From != nil || in.To != nil) {
		p.add("month", "Use a month or dates, not both.")
	}
}

func plainCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func exportEntries(s *Server, c *call, in exportIn) (file, error) {
	ctx := c.r.Context()
	categories, err := s.store.Categories(ctx, c.user.ID)
	if err != nil {
		return file{}, err
	}
	goals, err := s.store.Goals(ctx, c.user.ID)
	if err != nil {
		return file{}, err
	}
	names := map[string]string{}
	for _, k := range categories {
		names[k.ID] = k.Name
	}
	for _, g := range goals {
		names[g.ID] = g.Name
	}
	name := func(id *string) string {
		if id == nil {
			return ""
		}
		return plainCell(names[*id])
	}
	f := listIn{Month: in.Month, From: in.From, To: in.To, Limit: pageMost}.filter(c.user.Payday)
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	w.Write([]string{"Date", "Particulars", "Kind", "Category", "Goal", "Paid by", "Out", "In"})
	for {
		page, err := s.store.Entries(ctx, c.user.ID, f)
		if err != nil {
			return file{}, err
		}
		for _, e := range page.Entries {
			out, income := e.Amount.Plain(), ""
			if e.Kind.Adds() {
				out, income = "", e.Amount.Plain()
			}
			w.Write([]string{e.Date.String(), plainCell(e.Note), string(e.Kind), name(e.CategoryID), name(e.GoalID), string(e.PaidBy), out, income})
		}
		if page.Next == nil {
			break
		}
		f.After = *page.Next
	}
	w.Flush()
	title := "rokad"
	if in.Month != nil {
		title += "-" + in.Month.String()
	}
	return file{Type: "text/csv; charset=utf-8", Name: title + ".csv", Body: b.Bytes()}, w.Error()
}

type word struct {
	Text       string `json:"text"`
	CategoryID string `json:"category_id"`
}

type wordsOut struct {
	Learned []store.Learned `json:"learned"`
	Common  []word          `json:"common"`
}

func (s *Server) words(c *call) (out wordsOut, err error) {
	if out.Learned, err = s.store.Learned(c.r.Context(), c.user.ID); err != nil {
		return out, err
	}
	categories, err := s.store.Categories(c.r.Context(), c.user.ID)
	bySlot := map[int]string{}
	for _, k := range categories {
		if !k.Archived {
			bySlot[k.Slot] = k.ID
		}
	}
	out.Common = []word{}
	for _, w := range statement.Dictionary {
		if id, ok := bySlot[w.Slot]; ok {
			out.Common = append(out.Common, word{w.Text, id})
		}
	}
	return out, err
}

func listWords(s *Server, c *call, _ none) (wordsOut, error) { return s.words(c) }

func (w wordsOut) guess(note string) *string {
	if m, ok := statement.Match(note, w.Learned, func(l store.Learned) string { return l.Text }); ok {
		return &m.CategoryID
	}
	if m, ok := statement.Match(note, w.Common, func(l word) string { return l.Text }); ok {
		return &m.CategoryID
	}
	return nil
}

type previewRow struct {
	Line       int         `json:"line"`
	Date       cal.Date    `json:"date"`
	Note       string      `json:"note"`
	Raw        string      `json:"raw"`
	Kind       book.Kind   `json:"kind"`
	Amount     money.Paise `json:"amount"`
	CategoryID *string     `json:"category_id"`
	PaidBy     book.PaidBy `json:"paid_by"`
	Duplicate  bool        `json:"duplicate"`
}

type previewOut struct {
	Rows    []previewRow     `json:"rows"`
	Skipped []statement.Skip `json:"skipped"`
	Out     money.Paise      `json:"out"`
	In      money.Paise      `json:"in"`
}

const skipsShown = 50

func readStatement(s *Server, c *call, in raw) (previewOut, error) {
	sheet, err := statement.Read(in)
	if err != nil {
		text := err.Error()
		return previewOut{}, &apiError{Status: http.StatusUnprocessableEntity, Code: "unreadable", Message: strings.ToUpper(text[:1]) + text[1:] + "."}
	}
	words, err := s.words(c)
	if err != nil {
		return previewOut{}, err
	}
	first, last := sheet.Rows[0].Date, sheet.Rows[0].Date
	for _, r := range sheet.Rows {
		if r.Date.Before(first) {
			first = r.Date
		}
		if r.Date.After(last) {
			last = r.Date
		}
	}
	seen, err := s.store.SeenBetween(c.r.Context(), c.user.ID, first, last)
	if err != nil {
		return previewOut{}, err
	}
	out := previewOut{Rows: []previewRow{}, Skipped: append([]statement.Skip{}, sheet.Skips...)}
	for _, r := range sheet.Rows {
		if near(r.Date, c.today) != nil {
			out.Skipped = append(out.Skipped, statement.Skip{Line: r.Line, Reason: "date too far away"})
			continue
		}
		if k := book.Kind(r.Kind); k.NeedsGoal() {
			out.Skipped = append(out.Skipped, statement.Skip{Line: r.Line, Reason: "savings are added from the Savings page"})
			continue
		}
		row := previewRow{Line: r.Line, Date: r.Date, Note: r.Note, Raw: r.Raw, Kind: book.Spend, Amount: r.Amount, PaidBy: book.PaidBy(r.PaidBy)}
		if r.In {
			row.Kind = book.Income
			out.In += r.Amount
		} else {
			row.CategoryID = named(words, r)
			out.Out += r.Amount
		}
		key := store.Seen{Date: r.Date, Amount: r.Amount, In: r.In}
		if seen[key] > 0 {
			seen[key]--
			row.Duplicate = true
		}
		out.Rows = append(out.Rows, row)
	}
	if len(out.Skipped) > skipsShown {
		out.Skipped = out.Skipped[:skipsShown]
	}
	return out, nil
}

func named(words wordsOut, r statement.Row) *string {
	if id := words.guess(r.Note); id != nil {
		return id
	}
	return words.guess(r.Raw)
}

type keepRow struct {
	Date       cal.Date    `json:"date"`
	Note       string      `json:"note"`
	Kind       book.Kind   `json:"kind"`
	Amount     money.Paise `json:"amount"`
	CategoryID *string     `json:"category_id"`
	PaidBy     book.PaidBy `json:"paid_by"`
}

type keepIn struct {
	Rows []keepRow `json:"rows"`
}

func (in *keepIn) check(p *problems) {
	if len(in.Rows) == 0 {
		p.add("rows", "Choose at least one row.")
	}
	if len(in.Rows) > statement.MaxRows {
		p.add("rows", "Add up to 2,000 rows at a time.")
		return
	}
	for i := range in.Rows {
		r := &in.Rows[i]
		var each problems
		e := book.Entry{Kind: r.Kind, Amount: r.Amount, Note: r.Note, CategoryID: r.CategoryID, PaidBy: r.PaidBy}
		checkEntry(&e, &each)
		if r.Date.Zero() {
			each.add("date", "Add a date.")
		}
		r.Note = e.Note
		for field, message := range each.fields {
			p.add(fmt.Sprintf("rows.%d.%s", i, field), message)
			return
		}
	}
}

type keepOut struct {
	Added int `json:"added"`
}

func keepStatement(s *Server, c *call, in keepIn) (keepOut, error) {
	all := make([]book.Entry, len(in.Rows))
	for i, r := range in.Rows {
		if err := near(r.Date, c.today); err != nil {
			return keepOut{}, invalid(map[string]string{fmt.Sprintf("rows.%d.date", i): "Choose a date within a year from today."})
		}
		all[i] = book.Entry{Kind: r.Kind, Amount: r.Amount, Date: r.Date, Note: r.Note, CategoryID: r.CategoryID, PaidBy: r.PaidBy}
	}
	n, err := s.store.AddEntries(c.r.Context(), c.user.ID, all)
	return keepOut{n}, err
}
