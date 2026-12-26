package api

import (
	"unicode/utf8"

	"rokad/internal/book"
	"rokad/internal/cal"
	"rokad/internal/money"
)

func amount(p *problems, field string, n money.Paise) {
	switch {
	case n <= 0:
		p.add(field, "Enter an amount above zero.")
	case n > money.Max:
		p.add(field, "This amount is too large.")
	}
}

func allowance(p *problems, field string, n money.Paise) {
	switch {
	case n < 0:
		p.add(field, "This cannot be below zero.")
	case n > money.Max:
		p.add(field, "This amount is too large.")
	}
}

type monthPath struct {
	Month cal.Month `path:"month"`
}

type idPath struct {
	ID string `path:"id"`
}

type slipsOut struct {
	Slips []book.Slip `json:"slips"`
}

func listSlips(s *Server, c *call, _ none) (slipsOut, error) {
	all, err := s.store.Slips(c.r.Context(), c.user.ID)
	return slipsOut{all}, err
}

type slipIn struct {
	Month      cal.Month   `path:"month" json:"-"`
	Once       bool        `json:"once"`
	Gross      money.Paise `json:"gross"`
	PF         money.Paise `json:"pf"`
	Tax        money.Paise `json:"tax"`
	TaxFeb     money.Paise `json:"tax_feb"`
	Other      money.Paise `json:"other"`
	EmployerPF money.Paise `json:"employer_pf"`
}

func (in *slipIn) check(p *problems) {
	if !in.Once {
		amount(p, "gross", in.Gross)
	}
	allowance(p, "gross", in.Gross)
	allowance(p, "pf", in.PF)
	allowance(p, "tax", in.Tax)
	allowance(p, "tax_feb", in.TaxFeb)
	allowance(p, "other", in.Other)
	allowance(p, "employer_pf", in.EmployerPF)
	if p.fields == nil && in.PF+max(in.Tax, in.TaxFeb)+in.Other > in.Gross {
		p.add("gross", "The cuts add up to more than the salary.")
	}
}

func putSlip(s *Server, c *call, in slipIn) (book.Slip, error) {
	slip := book.Slip{Month: in.Month, Once: in.Once, Gross: in.Gross, PF: in.PF, Tax: in.Tax, TaxFeb: in.TaxFeb, Other: in.Other, EmployerPF: in.EmployerPF}
	return slip, s.store.PutSlip(c.r.Context(), c.user.ID, slip)
}

type slipDrop struct {
	Month cal.Month `path:"month"`
	Once  bool      `query:"once"`
}

func deleteSlip(s *Server, c *call, in slipDrop) (none, error) {
	return none{}, s.store.DeleteSlip(c.r.Context(), c.user.ID, in.Month, in.Once)
}

type categoriesOut struct {
	Categories []book.Category `json:"categories"`
}

func listCategories(s *Server, c *call, _ none) (categoriesOut, error) {
	all, err := s.store.Categories(c.r.Context(), c.user.ID)
	return categoriesOut{all}, err
}

type categoryIn struct {
	Name  string      `json:"name"`
	Limit money.Paise `json:"limit"`
}

func (in *categoryIn) check(p *problems) {
	in.Name = tidyName("name", in.Name, p)
	allowance(p, "limit", in.Limit)
}

func addCategory(s *Server, c *call, in categoryIn) (book.Category, error) {
	return s.store.AddCategory(c.r.Context(), c.user.ID, book.Category{Name: in.Name, Limit: in.Limit})
}

type categoryEdit struct {
	ID    string       `path:"id" json:"-"`
	Name  *string      `json:"name"`
	Limit *money.Paise `json:"limit"`
}

func (in *categoryEdit) check(p *problems) {
	if in.Name != nil {
		*in.Name = tidyName("name", *in.Name, p)
	}
	if in.Limit != nil {
		allowance(p, "limit", *in.Limit)
	}
}

func editCategory(s *Server, c *call, in categoryEdit) (book.Category, error) {
	return s.store.EditCategory(c.r.Context(), c.user.ID, in.ID, func(old *book.Category) {
		into(in.Name, &old.Name)
		into(in.Limit, &old.Limit)
	})
}

func deleteCategory(s *Server, c *call, in idPath) (none, error) {
	return none{}, s.store.DeleteCategory(c.r.Context(), c.user.ID, in.ID)
}

func listGoals(s *Server, c *call, _ none) (book.GoalsSummary, error) {
	ctx := c.r.Context()
	if err := s.catchUp(c); err != nil {
		return book.GoalsSummary{}, err
	}
	goals, err := s.store.Goals(ctx, c.user.ID)
	if err != nil {
		return book.GoalsSummary{}, err
	}
	totals, err := s.store.GoalTotals(ctx, c.user.ID)
	if err != nil {
		return book.GoalsSummary{}, err
	}
	slips, err := s.store.Slips(ctx, c.user.ID)
	return book.Goals(book.GoalsInput{Goals: goals, Totals: totals, Slips: slips, Payday: c.user.Payday, Today: c.today}), err
}

type goalIn struct {
	Name    string      `json:"name"`
	Target  money.Paise `json:"target"`
	Opening money.Paise `json:"opening"`
	By      *cal.Month  `json:"by"`
}

func (in *goalIn) check(p *problems) {
	in.Name = tidyName("name", in.Name, p)
	amount(p, "target", in.Target)
	allowance(p, "opening", in.Opening)
}

func addGoal(s *Server, c *call, in goalIn) (book.Goal, error) {
	return s.store.AddGoal(c.r.Context(), c.user.ID, book.Goal{Name: in.Name, Target: in.Target, Opening: in.Opening, By: in.By})
}

type goalEdit struct {
	ID      string         `path:"id" json:"-"`
	Name    *string        `json:"name"`
	Target  *money.Paise   `json:"target"`
	Opening *money.Paise   `json:"opening"`
	By      opt[cal.Month] `json:"by"`
}

func (in *goalEdit) check(p *problems) {
	if in.Name != nil {
		*in.Name = tidyName("name", *in.Name, p)
	}
	if in.Target != nil {
		amount(p, "target", *in.Target)
	}
	if in.Opening != nil {
		allowance(p, "opening", *in.Opening)
	}
}

func editGoal(s *Server, c *call, in goalEdit) (book.Goal, error) {
	return s.store.EditGoal(c.r.Context(), c.user.ID, in.ID, func(old *book.Goal) {
		into(in.Name, &old.Name)
		into(in.Target, &old.Target)
		into(in.Opening, &old.Opening)
		in.By.into(&old.By)
	})
}

func deleteGoal(s *Server, c *call, in idPath) (none, error) {
	return none{}, s.store.DeleteGoal(c.r.Context(), c.user.ID, in.ID)
}

type billsOut struct {
	Bills []book.Bill `json:"bills"`
}

func listBills(s *Server, c *call, _ none) (billsOut, error) {
	all, err := s.store.Bills(c.r.Context(), c.user.ID)
	return billsOut{all}, err
}

type billIn struct {
	Name       string      `json:"name"`
	Amount     money.Paise `json:"amount"`
	Day        int         `json:"day"`
	CategoryID *string     `json:"category_id"`
	GoalID     *string     `json:"goal_id"`
	PaidBy     book.PaidBy `json:"paid_by"`
	Auto       bool        `json:"auto"`
	From       *cal.Month  `json:"from"`
	Until      *cal.Month  `json:"until"`
}

func (in *billIn) check(p *problems) {
	if in.PaidBy == "" {
		in.PaidBy = "upi"
	}
	b := book.Bill{Name: in.Name, Amount: in.Amount, Day: in.Day, CategoryID: in.CategoryID, GoalID: in.GoalID, PaidBy: in.PaidBy, Until: in.Until}
	if in.From != nil {
		b.From = *in.From
	}
	checkBill(&b, in.From != nil, p)
	in.Name = b.Name
}

func checkBill(b *book.Bill, dated bool, p *problems) {
	b.Name = tidyName("name", b.Name, p)
	amount(p, "amount", b.Amount)
	if b.Day < 1 || b.Day > 31 {
		p.add("day", "Choose a day from 1 to 31.")
	}
	if !b.PaidBy.Valid() {
		p.add("paid_by", "Choose UPI, cash, card or bank.")
	}
	if b.CategoryID != nil && b.GoalID != nil {
		p.add("goal_id", "A bill goes to a category or a goal, not both.")
	}
	if dated && b.Until != nil && b.Until.Before(b.From) {
		p.add("until", "The last month cannot be before the first.")
	}
}

func addBill(s *Server, c *call, in billIn) (book.Bill, error) {
	b := book.Bill{Name: in.Name, Amount: in.Amount, Day: in.Day, CategoryID: in.CategoryID, GoalID: in.GoalID, PaidBy: in.PaidBy, Auto: in.Auto, From: cal.MonthOf(c.today, c.user.Payday), Until: in.Until}
	into(in.From, &b.From)
	defer s.forget(c)
	return s.store.AddBill(c.r.Context(), c.user.ID, b)
}

type billEdit struct {
	ID         string         `path:"id" json:"-"`
	Name       *string        `json:"name"`
	Amount     *money.Paise   `json:"amount"`
	Day        *int           `json:"day"`
	CategoryID opt[string]    `json:"category_id"`
	GoalID     opt[string]    `json:"goal_id"`
	PaidBy     *book.PaidBy   `json:"paid_by"`
	Auto       *bool          `json:"auto"`
	From       *cal.Month     `json:"from"`
	Until      opt[cal.Month] `json:"until"`
}

func editBill(s *Server, c *call, in billEdit) (book.Bill, error) {
	defer s.forget(c)
	return s.store.EditBill(c.r.Context(), c.user.ID, in.ID, func(old *book.Bill) error {
		into(in.Name, &old.Name)
		into(in.Amount, &old.Amount)
		into(in.Day, &old.Day)
		into(in.PaidBy, &old.PaidBy)
		into(in.Auto, &old.Auto)
		into(in.From, &old.From)
		in.CategoryID.into(&old.CategoryID)
		in.GoalID.into(&old.GoalID)
		in.Until.into(&old.Until)
		var p problems
		checkBill(old, true, &p)
		if p.fields != nil {
			return invalid(p.fields)
		}
		return nil
	})
}

func deleteBill(s *Server, c *call, in idPath) (none, error) {
	return none{}, s.store.DeleteBill(c.r.Context(), c.user.ID, in.ID)
}

type payIn struct {
	ID     string       `path:"id" json:"-"`
	Month  cal.Month    `json:"month"`
	Amount *money.Paise `json:"amount"`
	Date   *cal.Date    `json:"date"`
}

func (in *payIn) check(p *problems) {
	if in.Month.Zero() {
		p.add("month", "Choose the month this bill is for.")
	}
	if in.Amount != nil {
		amount(p, "amount", *in.Amount)
	}
}

func payBill(s *Server, c *call, in payIn) (book.Entry, error) {
	date := c.today
	if m := cal.MonthOf(c.today, c.user.Payday); m != in.Month {
		date = in.Month.End(c.user.Payday)
		if in.Month.After(m) {
			date = in.Month.Start(c.user.Payday)
		}
	}
	into(in.Date, &date)
	if err := near(date, c.today); err != nil {
		return book.Entry{}, err
	}
	return s.store.PayBill(c.r.Context(), c.user.ID, in.ID, in.Month, in.Amount, date)
}

type skipIn struct {
	ID    string    `path:"id" json:"-"`
	Month cal.Month `json:"month"`
}

func (in *skipIn) check(p *problems) {
	if in.Month.Zero() {
		p.add("month", "Choose the month this bill is for.")
	}
}

func skipBill(s *Server, c *call, in skipIn) (none, error) {
	return none{}, s.store.SkipBill(c.r.Context(), c.user.ID, in.ID, in.Month)
}

type unmarkIn struct {
	ID    string    `path:"id"`
	Month cal.Month `path:"month"`
}

func unmarkBill(s *Server, c *call, in unmarkIn) (none, error) {
	return none{}, s.store.UnmarkBill(c.r.Context(), c.user.ID, in.ID, in.Month)
}

func tidyNote(note string, p *problems) string {
	note = clean(note)
	if utf8.RuneCountInString(note) > 120 {
		p.add("note", "Keep this under 120 letters.")
	}
	return note
}
