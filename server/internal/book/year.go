package book

import (
	"time"

	"rokad/internal/cal"
	"rokad/internal/money"
)

const FirstMonth = time.April

type YearInput struct {
	Year       int
	Payday     int
	Today      cal.Date
	Slips      []Slip
	Categories []Category
	Totals     []DayTotal
}

type YearMonth struct {
	Month      cal.Month      `json:"month"`
	Phase      string         `json:"phase"`
	InHand     money.Paise    `json:"in_hand"`
	Extra      money.Paise    `json:"extra"`
	Spent      money.Paise    `json:"spent"`
	Saved      money.Paise    `json:"saved"`
	Left       money.Paise    `json:"left"`
	Categories []CategoryLine `json:"categories"`
}

type YearSummary struct {
	Year       int            `json:"year"`
	Start      cal.Date       `json:"start"`
	End        cal.Date       `json:"end"`
	Months     []YearMonth    `json:"months"`
	InHand     money.Paise    `json:"in_hand"`
	Extra      money.Paise    `json:"extra"`
	Spent      money.Paise    `json:"spent"`
	Saved      money.Paise    `json:"saved"`
	Left       money.Paise    `json:"left"`
	Gross      money.Paise    `json:"gross"`
	PF         money.Paise    `json:"pf"`
	EmployerPF money.Paise    `json:"employer_pf"`
	Tax        money.Paise    `json:"tax"`
	Categories []CategoryLine `json:"categories"`
}

func YearOf(m cal.Month) int {
	if m.M < FirstMonth {
		return m.Y - 1
	}
	return m.Y
}

func Year(in YearInput) YearSummary {
	first := cal.Month{Y: in.Year, M: FirstMonth}
	now := cal.MonthOf(in.Today, in.Payday)
	y := YearSummary{Year: in.Year, Start: first.Start(in.Payday), End: first.Add(11).End(in.Payday), Months: make([]YearMonth, 12)}
	buckets := make([][]DayTotal, 12)
	for _, t := range in.Totals {
		if i := cal.MonthOf(t.Date, in.Payday).Since(first); i >= 0 && i < 12 {
			buckets[i] = append(buckets[i], t)
		}
	}
	whole, loose := categoryLines(in.Categories)
	for i := range y.Months {
		m := first.Add(i)
		row := &y.Months[i]
		row.Month = m
		switch {
		case m.Before(now):
			row.Phase = Past
		case m == now:
			row.Phase = Current
		default:
			row.Phase = Future
		}
		if salary := SalaryIn(in.Slips, m); row.Phase != Future {
			row.InHand = salary.InHand
			y.Gross += salary.Gross
			y.PF += salary.PF
			y.EmployerPF += salary.EmployerPF
			y.Tax += salary.Tax
		}
		lines, rest := categoryLines(in.Categories)
		for _, t := range buckets[i] {
			switch t.Kind {
			case Income:
				row.Extra += t.Amount
			case Save:
				row.Saved += t.Amount
			case Withdraw:
				row.Saved -= t.Amount
			case Spend:
				row.Spent += t.Amount
				line, total := &rest, &loose
				if t.CategoryID != nil {
					if l, ok := lines[*t.CategoryID]; ok {
						line, total = l, whole[*t.CategoryID]
					}
				}
				line.Spent += t.Amount
				line.Count += t.Count
				total.Spent += t.Amount
				total.Count += t.Count
			}
		}
		row.Categories = spentOnly(visible(in.Categories, lines, rest))
		row.Left = row.InHand + row.Extra - row.Spent - row.Saved
		y.InHand += row.InHand
		y.Extra += row.Extra
		y.Spent += row.Spent
		y.Saved += row.Saved
		y.Left += row.Left
	}
	y.Categories = spentOnly(visible(in.Categories, whole, loose))
	return y
}

func spentOnly(lines []CategoryLine) []CategoryLine {
	out := []CategoryLine{}
	for _, l := range lines {
		if l.Spent > 0 {
			out = append(out, l)
		}
	}
	return out
}
