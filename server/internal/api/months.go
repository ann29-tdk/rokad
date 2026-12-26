package api

import (
	"fmt"
	"unicode/utf8"

	"rokad/internal/book"
	"rokad/internal/cal"
	"rokad/internal/money"
)

func (s *Server) catchUp(c *call) error {
	today := c.today.String()
	if done, ok := s.posted.Load(c.user.ID); ok && done == today {
		return nil
	}
	n, err := s.store.PostAutoBills(c.r.Context(), c.user.ID, c.user.Payday, c.today)
	if err != nil {
		return err
	}
	if n > 0 {
		s.log.Info("posted automatic bills", "count", n)
	}
	s.posted.Store(c.user.ID, today)
	return nil
}

func (s *Server) forget(c *call) { s.posted.Delete(c.user.ID) }

func readMonth(s *Server, c *call, in monthPath) (out book.MonthSummary, err error) {
	if err = s.catchUp(c); err != nil {
		return out, err
	}
	ctx, id := c.r.Context(), c.user.ID
	view := book.MonthInput{Month: in.Month, Payday: c.user.Payday, Today: c.today}
	if view.Slips, err = s.store.Slips(ctx, id); err != nil {
		return out, err
	}
	if view.Categories, err = s.store.Categories(ctx, id); err != nil {
		return out, err
	}
	if view.Bills, err = s.store.Bills(ctx, id); err != nil {
		return out, err
	}
	if view.Marks, err = s.store.Marks(ctx, id, in.Month); err != nil {
		return out, err
	}
	totals, err := s.store.Totals(ctx, id, in.Month.Add(-1).Start(c.user.Payday), in.Month.End(c.user.Payday))
	if err != nil {
		return out, err
	}
	start := in.Month.Start(c.user.Payday)
	for _, t := range totals {
		if t.Date.Before(start) {
			view.Before = append(view.Before, t)
		} else {
			view.Totals = append(view.Totals, t)
		}
	}
	return book.Month(view), nil
}

type yearPath struct {
	Year int `path:"year"`
}

func readYear(s *Server, c *call, in yearPath) (out book.YearSummary, err error) {
	if in.Year < 1970 || in.Year > 2199 {
		return out, errNotFound
	}
	if err = s.catchUp(c); err != nil {
		return out, err
	}
	ctx, id := c.r.Context(), c.user.ID
	first := cal.Month{Y: in.Year, M: book.FirstMonth}
	view := book.YearInput{Year: in.Year, Payday: c.user.Payday, Today: c.today}
	if view.Slips, err = s.store.Slips(ctx, id); err != nil {
		return out, err
	}
	if view.Categories, err = s.store.Categories(ctx, id); err != nil {
		return out, err
	}
	if view.Totals, err = s.store.Totals(ctx, id, first.Start(c.user.Payday), first.Add(11).End(c.user.Payday)); err != nil {
		return out, err
	}
	return book.Year(view), nil
}

func saveBook(s *Server, c *call, _ none) (book.Backup, error) {
	c.w.Header().Set("Content-Disposition", `attachment; filename="rokad-book.json"`)
	return s.store.Backup(c.r.Context(), c.user)
}

const (
	bookEntries = 20000
	bookLines   = 500
)

type bookIn book.Backup

func (in *bookIn) check(p *problems) {
	if in.Format != book.BackupFormat {
		p.add("format", "This file is not a book saved from Rokad.")
		return
	}
	if in.Payday < 1 || in.Payday > 28 {
		p.add("payday", "Choose a day from 1 to 28.")
	}
	if len(in.Entries) > bookEntries || max(len(in.Categories), len(in.Slips), len(in.Goals), len(in.Bills)) > bookLines || len(in.Marks) > bookEntries {
		p.add("entries", "This book is too large to open here.")
		return
	}
	in.checkPlan(p)
	for i := range in.Entries {
		e := &in.Entries[i]
		var each problems
		if e.Kind.NeedsGoal() && e.GoalID == nil {
			e.GoalID = new(string)
		}
		checkEntry(e, &each)
		if e.Date.Before(firstDay) || e.Date.Y > 2200 {
			each.add("date", "Choose a later date.")
		}
		for field, message := range each.fields {
			p.add(fmt.Sprintf("entries.%d.%s", i, field), message)
			return
		}
	}
}

func (in *bookIn) checkPlan(p *problems) {
	active, slots, names := 0, map[int]bool{}, map[string]bool{}
	for i := range in.Categories {
		k := &in.Categories[i]
		at := fmt.Sprintf("categories.%d", i)
		k.Name = tidyName(at, k.Name, p)
		allowance(p, at, k.Limit)
		if k.Slot < 1 || k.Slot > book.Slots {
			p.add(at, "This category has no colour.")
		}
		if k.Archived {
			continue
		}
		if active++; slots[k.Slot] || names[k.Name] {
			p.add(at, "Two categories share a name or colour.")
		}
		slots[k.Slot], names[k.Name] = true, true
	}
	if active == 0 {
		p.add("categories", "This book has no categories.")
	}
	for i := range in.Slips {
		v := in.Slips[i]
		at := fmt.Sprintf("slips.%d", i)
		for _, n := range []money.Paise{v.Gross, v.PF, v.Tax, v.TaxFeb, v.Other, v.EmployerPF} {
			allowance(p, at, n)
		}
		if v.Month.Zero() {
			p.add(at, "This salary slip has no month.")
		}
	}
	for i := range in.Goals {
		g := &in.Goals[i]
		at := fmt.Sprintf("goals.%d", i)
		g.Name = tidyName(at, g.Name, p)
		amount(p, at, g.Target)
		allowance(p, at, g.Opening)
	}
	for i := range in.Bills {
		var each problems
		checkBill(&in.Bills[i], true, &each)
		if in.Bills[i].From.Zero() || each.fields != nil {
			p.add(fmt.Sprintf("bills.%d", i), "This bill is not complete.")
		}
	}
	if utf8.RuneCountInString(in.Name) > 60 {
		p.add("name", "Keep the name under 60 letters.")
	}
}

func openBook(s *Server, c *call, in bookIn) (none, error) {
	defer s.forget(c)
	return none{}, s.store.Load(c.r.Context(), c.user.ID, book.Backup(in))
}
