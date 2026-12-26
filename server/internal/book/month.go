package book

import (
	"slices"
	"strings"

	"rokad/internal/cal"
	"rokad/internal/money"
)

const (
	Past    = "past"
	Current = "current"
	Future  = "future"
)

type MonthInput struct {
	Month      cal.Month
	Payday     int
	Today      cal.Date
	Slips      []Slip
	Categories []Category
	Bills      []Bill
	Marks      []Mark
	Totals     []DayTotal
	Before     []DayTotal
}

type CategoryLine struct {
	ID       *string     `json:"id"`
	Name     string      `json:"name"`
	Slot     int         `json:"slot"`
	Limit    money.Paise `json:"limit"`
	Spent    money.Paise `json:"spent"`
	Count    int         `json:"count"`
	Archived bool        `json:"archived"`
}

type BillLine struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Amount     money.Paise `json:"amount"`
	Date       cal.Date    `json:"date"`
	State      string      `json:"state"`
	Kind       Kind        `json:"kind"`
	CategoryID *string     `json:"category_id"`
	GoalID     *string     `json:"goal_id"`
	EntryID    *string     `json:"entry_id"`
	Auto       bool        `json:"auto"`
}

type DayLine struct {
	Date       cal.Date    `json:"date"`
	Kind       Kind        `json:"kind"`
	CategoryID *string     `json:"category_id"`
	Amount     money.Paise `json:"amount"`
}

type Earlier struct {
	Month     cal.Month   `json:"month"`
	Spent     money.Paise `json:"spent"`
	SpentThen money.Paise `json:"spent_then"`
}

type MonthSummary struct {
	Month      cal.Month      `json:"month"`
	Start      cal.Date       `json:"start"`
	End        cal.Date       `json:"end"`
	Today      cal.Date       `json:"today"`
	Phase      string         `json:"phase"`
	Days       int            `json:"days"`
	Day        int            `json:"day"`
	DaysLeft   int            `json:"days_left"`
	Salary     Salary         `json:"salary"`
	Income     money.Paise    `json:"income"`
	Withdrawn  money.Paise    `json:"withdrawn"`
	Available  money.Paise    `json:"available"`
	Spent      money.Paise    `json:"spent"`
	Saved      money.Paise    `json:"saved"`
	Due        money.Paise    `json:"due"`
	Left       money.Paise    `json:"left"`
	PerDay     money.Paise    `json:"per_day"`
	Count      int            `json:"count"`
	Categories []CategoryLine `json:"categories"`
	Bills      []BillLine     `json:"bills"`
	Daily      []DayLine      `json:"daily"`
	Earlier    *Earlier       `json:"earlier"`
}

func Month(in MonthInput) MonthSummary {
	s := MonthSummary{
		Month: in.Month, Start: in.Month.Start(in.Payday), End: in.Month.End(in.Payday), Today: in.Today,
		Days: in.Month.Days(in.Payday), Salary: SalaryIn(in.Slips, in.Month), Bills: []BillLine{}, Daily: []DayLine{},
	}
	switch {
	case in.Today.After(s.End):
		s.Phase, s.Day = Past, s.Days
	case in.Today.Before(s.Start):
		s.Phase, s.DaysLeft = Future, s.Days
	default:
		s.Phase = Current
		s.Day = in.Today.Since(s.Start) + 1
		s.DaysLeft = s.End.Since(in.Today) + 1
	}
	lines, loose := categoryLines(in.Categories)
	type part struct {
		date     cal.Date
		kind     Kind
		category string
	}
	daily := map[part]money.Paise{}
	for _, t := range in.Totals {
		s.Count += t.Count
		if !t.Kind.Adds() {
			daily[part{t.Date, t.Kind, value(t.CategoryID)}] += t.Amount
		}
		switch t.Kind {
		case Income:
			s.Income += t.Amount
		case Withdraw:
			s.Withdrawn += t.Amount
		case Save:
			s.Saved += t.Amount
		case Spend:
			s.Spent += t.Amount
			line := &loose
			if t.CategoryID != nil {
				if l, ok := lines[*t.CategoryID]; ok {
					line = l
				}
			}
			line.Spent += t.Amount
			line.Count += t.Count
		}
	}
	back := min(s.Saved, s.Withdrawn)
	s.Saved, s.Withdrawn = s.Saved-back, s.Withdrawn-back
	s.Categories = visible(in.Categories, lines, loose)
	for at, amount := range daily {
		line := DayLine{Date: at.date, Kind: at.kind, Amount: amount}
		if at.category != "" {
			id := at.category
			line.CategoryID = &id
		}
		s.Daily = append(s.Daily, line)
	}
	slices.SortFunc(s.Daily, func(a, b DayLine) int {
		if d := a.Date.Since(b.Date); d != 0 {
			return d
		}
		if a.Kind != b.Kind {
			return strings.Compare(string(a.Kind), string(b.Kind))
		}
		return slotOf(lines, a.CategoryID) - slotOf(lines, b.CategoryID)
	})
	s.Bills = billLines(in, s.Phase)
	for _, b := range s.Bills {
		if s.Phase != Past && (b.State == "due" || b.State == "late") {
			s.Due += b.Amount
		}
	}
	s.Available = s.Salary.InHand + s.Income + s.Withdrawn
	s.Left = s.Available - s.Spent - s.Saved - s.Due
	if s.Left > 0 && s.DaysLeft > 0 {
		s.PerDay = s.Left / money.Paise(s.DaysLeft)
	}
	s.Earlier = earlier(in, s)
	return s
}

func slotOf(lines map[string]*CategoryLine, id *string) int {
	if l, ok := lines[value(id)]; ok {
		return l.Slot
	}
	return Slots + 1
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func categoryLines(all []Category) (map[string]*CategoryLine, CategoryLine) {
	lines := make(map[string]*CategoryLine, len(all))
	for _, c := range all {
		id := c.ID
		lines[c.ID] = &CategoryLine{ID: &id, Name: c.Name, Slot: c.Slot, Limit: c.Limit, Archived: c.Archived}
	}
	return lines, CategoryLine{Name: "Unsorted"}
}

func visible(all []Category, lines map[string]*CategoryLine, loose CategoryLine) []CategoryLine {
	out := make([]CategoryLine, 0, len(all)+1)
	for _, c := range all {
		if l := lines[c.ID]; !c.Archived || l.Spent > 0 {
			out = append(out, *l)
		}
	}
	if loose.Count > 0 {
		out = append(out, loose)
	}
	return out
}

func billLines(in MonthInput, phase string) []BillLine {
	marks := map[string]Mark{}
	for _, m := range in.Marks {
		if m.Month == in.Month {
			marks[m.BillID] = m
		}
	}
	out := []BillLine{}
	for _, b := range in.Bills {
		mark, marked := marks[b.ID]
		if !b.In(in.Month) && !marked {
			continue
		}
		l := BillLine{
			ID: b.ID, Name: b.Name, Amount: b.Amount, Date: in.Month.Day(in.Payday, b.Day),
			Kind: b.Kind(), CategoryID: b.CategoryID, GoalID: b.GoalID, Auto: b.Auto,
		}
		switch {
		case marked && mark.Paid:
			l.State, l.EntryID, l.Amount = "paid", mark.EntryID, mark.Amount
		case marked:
			l.State = "skipped"
		case phase == Past || l.Date.Before(in.Today):
			l.State = "late"
		default:
			l.State = "due"
		}
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b BillLine) int {
		if d := a.Date.Since(b.Date); d != 0 {
			return d
		}
		return strings.Compare(a.Name+a.ID, b.Name+b.ID)
	})
	return out
}

func earlier(in MonthInput, s MonthSummary) *Earlier {
	if len(in.Before) == 0 || s.Phase == Future {
		return nil
	}
	month := in.Month.Add(-1)
	e := &Earlier{Month: month}
	cut := month.Start(in.Payday).Add(s.Day - 1)
	for _, t := range in.Before {
		if t.Kind != Spend {
			continue
		}
		e.Spent += t.Amount
		if s.Phase == Past || !t.Date.After(cut) {
			e.SpentThen += t.Amount
		}
	}
	if e.Spent == 0 {
		return nil
	}
	return e
}
