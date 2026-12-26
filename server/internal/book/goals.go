package book

import (
	"rokad/internal/cal"
	"rokad/internal/money"
)

const (
	paceMonths = 3
	farMonths  = 600
)

type GoalLine struct {
	Goal
	Balance money.Paise `json:"balance"`
	Pace    money.Paise `json:"pace"`
	Reached bool        `json:"reached"`
	Eta     *cal.Month  `json:"eta"`
	Needed  money.Paise `json:"needed"`
}

type Provident struct {
	Total   money.Paise `json:"total"`
	Monthly money.Paise `json:"monthly"`
	Since   *cal.Month  `json:"since"`
}

type GoalsSummary struct {
	Goals   []GoalLine  `json:"goals"`
	PutAway money.Paise `json:"put_away"`
	PF      Provident   `json:"pf"`
}

type GoalsInput struct {
	Goals  []Goal
	Totals []DayTotal
	Slips  []Slip
	Payday int
	Today  cal.Date
}

func Goals(in GoalsInput) GoalsSummary {
	now := cal.MonthOf(in.Today, in.Payday)
	net := map[string]map[cal.Month]money.Paise{}
	for _, t := range in.Totals {
		if t.GoalID == nil || !t.Kind.NeedsGoal() {
			continue
		}
		m := cal.MonthOf(t.Date, in.Payday)
		if net[*t.GoalID] == nil {
			net[*t.GoalID] = map[cal.Month]money.Paise{}
		}
		if t.Kind == Save {
			net[*t.GoalID][m] += t.Amount
		} else {
			net[*t.GoalID][m] -= t.Amount
		}
	}
	out := GoalsSummary{Goals: make([]GoalLine, 0, len(in.Goals)), PF: provident(in.Slips, now)}
	for _, g := range in.Goals {
		l := goalLine(g, net[g.ID], now)
		out.PutAway += l.Balance
		out.Goals = append(out.Goals, l)
	}
	return out
}

func goalLine(g Goal, months map[cal.Month]money.Paise, now cal.Month) GoalLine {
	l := GoalLine{Goal: g, Balance: g.Opening}
	first := now
	for m, amount := range months {
		l.Balance += amount
		if m.Before(first) {
			first = m
		}
	}
	if n := min(paceMonths, now.Since(first)); n > 0 {
		var sum money.Paise
		for i := 1; i <= n; i++ {
			sum += months[now.Add(-i)]
		}
		l.Pace = max(0, sum/money.Paise(n))
	} else {
		l.Pace = max(0, months[now])
	}
	short := g.Target - l.Balance
	if short <= 0 {
		l.Reached = true
		return l
	}
	if l.Pace > 0 {
		if n := (short + l.Pace - 1) / l.Pace; n <= farMonths {
			eta := now.Add(int(n))
			l.Eta = &eta
		}
	}
	if g.By != nil {
		n := money.Paise(max(1, g.By.Since(now)))
		l.Needed = (short + n - 1) / n
	}
	return l
}

func provident(slips []Slip, now cal.Month) Provident {
	var p Provident
	var first *cal.Month
	for _, s := range slips {
		if !s.Month.After(now) && (first == nil || s.Month.Before(*first)) {
			m := s.Month
			first = &m
		}
	}
	if first == nil {
		return p
	}
	p.Since = first
	for m := *first; !m.After(now); m = m.Add(1) {
		s := SalaryIn(slips, m)
		p.Monthly = s.PF + s.EmployerPF
		p.Total += p.Monthly
	}
	return p
}
