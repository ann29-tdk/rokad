package book

import (
	"fmt"
	"testing"

	"rokad/internal/cal"
	"rokad/internal/money"
)

func on(s string) cal.Date {
	d, err := cal.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

func in(s string) cal.Month {
	m, err := cal.ParseMonth(s)
	if err != nil {
		panic(err)
	}
	return m
}

func p(s string) *string { return &s }

func rs(n int) money.Paise { return money.Paise(n) * 100 }

var usual = Slip{Month: in("2026-12"), Gross: rs(36000), PF: rs(1800), Tax: rs(200), TaxFeb: rs(300), EmployerPF: rs(1800)}

func TestSalary(t *testing.T) {
	raise := Slip{Month: in("2027-06"), Gross: rs(40000), PF: rs(1800), Tax: rs(200), TaxFeb: rs(300)}
	short := Slip{Month: in("2027-04"), Once: true, Gross: rs(26000), PF: rs(1500), Tax: rs(200)}
	slips := []Slip{raise, short, usual}
	for month, want := range map[string]string{
		"2026-11": "none 0", "2026-12": "slip 34000", "2027-01": "slip 34000", "2027-02": "slip 33900", "2027-03": "slip 34000",
		"2027-04": "once 24300", "2027-05": "slip 34000", "2027-06": "slip 38000", "2028-02": "slip 37900",
	} {
		s := SalaryIn(slips, in(month))
		if got := fmt.Sprintf("%s %d", s.Source, s.InHand/100); got != want {
			t.Errorf("%s: got %s, want %s", month, got, want)
		}
	}
	if s := SalaryIn([]Slip{{Month: in("2026-12"), Gross: rs(100), PF: rs(90), Tax: rs(5), TaxFeb: rs(50)}}, in("2027-02")); s.InHand != 0 {
		t.Errorf("cuts above the salary give %d", s.InHand)
	}
}

func TestFullYear(t *testing.T) {
	y := Year(YearInput{Year: 2027, Payday: 1, Today: on("2028-03-31"), Slips: []Slip{usual}})
	if y.Gross != rs(432000) || y.PF != rs(21600) || y.EmployerPF != rs(21600) || y.Tax != rs(2500) || y.InHand != rs(407900) {
		t.Errorf("a full year gives gross %d, pf %d, tax %d, in hand %d", y.Gross/100, y.PF/100, y.Tax/100, y.InHand/100)
	}
}

func view(today string) MonthInput {
	return MonthInput{
		Month: in("2026-12"), Payday: 1, Today: on(today), Slips: []Slip{usual},
		Categories: []Category{{ID: "home", Name: "Home", Slot: 1, Limit: rs(9500)}, {ID: "food", Name: "Food", Slot: 2}, {ID: "old", Name: "Old", Slot: 3, Archived: true}},
		Bills: []Bill{
			{ID: "rent", Name: "Rent", Amount: rs(8500), Day: 1, CategoryID: p("home"), From: in("2026-12")},
			{ID: "power", Name: "Electricity", Amount: rs(640), Day: 18, CategoryID: p("home"), From: in("2026-12")},
			{ID: "phone", Name: "Phone", Amount: rs(299), Day: 9, From: in("2026-12")},
			{ID: "sip", Name: "Fund", Amount: rs(1000), Day: 20, GoalID: p("fund"), From: in("2026-12")},
			{ID: "later", Name: "Later", Amount: rs(5), Day: 20, From: in("2027-01")},
			{ID: "ended", Name: "Ended", Amount: rs(5), Day: 20, From: in("2026-01"), Until: month("2026-11")},
		},
		Marks: []Mark{{BillID: "rent", Month: in("2026-12"), Paid: true, EntryID: p("e1"), Amount: rs(8600)}, {BillID: "sip", Month: in("2026-12")}, {BillID: "power", Month: in("2026-11"), Paid: true}},
		Totals: []DayTotal{
			{Date: on("2026-12-01"), Kind: Spend, CategoryID: p("home"), Amount: rs(8600), Count: 1},
			{Date: on("2026-12-03"), Kind: Spend, CategoryID: p("food"), Amount: rs(240), Count: 2},
			{Date: on("2026-12-03"), Kind: Spend, Amount: rs(60), Count: 1},
			{Date: on("2026-12-05"), Kind: Income, Amount: rs(1200), Count: 1},
			{Date: on("2026-12-06"), Kind: Save, GoalID: p("fund"), Amount: rs(2000), Count: 1},
			{Date: on("2026-12-07"), Kind: Withdraw, GoalID: p("fund"), Amount: rs(500), Count: 1},
		},
		Before: []DayTotal{
			{Date: on("2026-11-02"), Kind: Spend, Amount: rs(7000), Count: 1},
			{Date: on("2026-11-17"), Kind: Spend, Amount: rs(1000), Count: 1},
			{Date: on("2026-11-18"), Kind: Spend, Amount: rs(400), Count: 1},
			{Date: on("2026-11-19"), Kind: Income, Amount: rs(99), Count: 1},
		},
	}
}

func month(s string) *cal.Month {
	m := in(s)
	return &m
}

func TestMonthNow(t *testing.T) {
	s := Month(view("2026-12-17"))
	if s.Phase != Current || s.Day != 17 || s.DaysLeft != 15 || s.Days != 31 {
		t.Errorf("days are wrong: %+v", s)
	}
	if s.Available != rs(34000+1200) || s.Spent != rs(8900) || s.Saved != rs(1500) || s.Withdrawn != 0 || s.Due != rs(640+299) {
		t.Errorf("available %d, spent %d, saved %d, due %d", s.Available/100, s.Spent/100, s.Saved/100, s.Due/100)
	}
	if want := rs(35200 - 8900 - 1500 - 939); s.Left != want || s.PerDay != want/15 {
		t.Errorf("left %d, per day %d", s.Left, s.PerDay)
	}
	if s.Count != 7 || len(s.Daily) != 4 || s.Daily[0].Amount != rs(8600) || *s.Daily[1].CategoryID != "food" || s.Daily[2].Amount != rs(60) || s.Daily[3].Kind != Save {
		t.Errorf("count %d, daily %v", s.Count, s.Daily)
	}
	text := ""
	for _, b := range s.Bills {
		text += fmt.Sprintf("%s %s %d, ", b.Name, b.State, b.Amount/100)
	}
	if text != "Rent paid 8600, Phone late 299, Electricity due 640, Fund skipped 1000, " {
		t.Errorf("bills are %s", text)
	}
	text = ""
	for _, c := range s.Categories {
		text += fmt.Sprintf("%s %d, ", c.Name, c.Spent/100)
	}
	if text != "Home 8600, Food 240, Unsorted 60, " {
		t.Errorf("categories are %s", text)
	}
	if s.Earlier == nil || s.Earlier.Spent != rs(8400) || s.Earlier.SpentThen != rs(8000) {
		t.Errorf("earlier is %+v", s.Earlier)
	}
}

func TestMonthOver(t *testing.T) {
	v := view("2027-01-03")
	s := Month(v)
	if s.Phase != Past || s.DaysLeft != 0 || s.PerDay != 0 || s.Due != 0 || s.Left != rs(35200-8900-1500) {
		t.Errorf("a closed month gives %+v", s)
	}
	if s.Earlier.SpentThen != s.Earlier.Spent {
		t.Error("a closed month should compare with the whole month before")
	}
	v = view("2026-11-30")
	v.Totals, v.Marks = nil, nil
	if s := Month(v); s.Phase != Future || s.Day != 0 || s.DaysLeft != 31 || s.Due != rs(8500+640+299+1000) || s.Earlier != nil {
		t.Errorf("a coming month gives %+v", s)
	}
}

func TestOverspent(t *testing.T) {
	v := view("2026-12-31")
	v.Totals = append(v.Totals, DayTotal{Date: on("2026-12-30"), Kind: Spend, CategoryID: p("old"), Amount: rs(40000), Count: 1})
	s := Month(v)
	if s.Left >= 0 || s.PerDay != 0 || s.DaysLeft != 1 {
		t.Errorf("left %d, per day %d, days left %d", s.Left, s.PerDay, s.DaysLeft)
	}
	if last := s.Categories[2]; last.Name != "Old" || !last.Archived {
		t.Errorf("a removed category with spending should stay visible, got %+v", s.Categories)
	}
}

func TestMonthAddsUp(t *testing.T) {
	for _, today := range []string{"2026-11-20", "2026-12-01", "2026-12-17", "2026-12-31", "2027-02-01"} {
		s := Month(view(today))
		var spent money.Paise
		for _, c := range s.Categories {
			spent += c.Spent
		}
		if spent != s.Spent {
			t.Errorf("%s: categories give %d, total is %d", today, spent, s.Spent)
		}
		if s.Left+s.Spent+s.Saved+s.Due != s.Available {
			t.Errorf("%s: parts do not add up to %d", today, s.Available)
		}
	}
}

func TestYear(t *testing.T) {
	totals := append(view("2026-12-17").Totals, DayTotal{Date: on("2027-04-01"), Kind: Spend, Amount: rs(9), Count: 1}, DayTotal{Date: on("2026-03-31"), Kind: Spend, Amount: rs(9), Count: 1})
	y := Year(YearInput{Year: 2026, Payday: 1, Today: on("2026-12-17"), Slips: []Slip{usual}, Categories: view("2026-12-17").Categories, Totals: totals})
	if len(y.Months) != 12 || y.Months[0].Month != in("2026-04") || y.Months[8].Phase != Current || y.Months[9].Phase != Future || y.Months[9].InHand != 0 {
		t.Fatalf("months are wrong: %+v", y.Months)
	}
	if y.InHand != rs(34000) || y.Extra != rs(1200) || y.Spent != rs(8900) || y.Saved != rs(1500) || y.Left != rs(34000+1200-8900-1500) {
		t.Errorf("totals are wrong: %+v", y)
	}
	if y.Start.String() != "2026-04-01" || y.End.String() != "2027-03-31" {
		t.Errorf("the year runs %s to %s", y.Start, y.End)
	}
	if YearOf(in("2027-03")) != 2026 || YearOf(in("2027-04")) != 2027 {
		t.Error("the year should turn in April")
	}
}

func TestSavingsAreNetInAMonth(t *testing.T) {
	in := MonthInput{Month: in("2026-12"), Payday: 1, Today: on("2026-12-17"), Slips: []Slip{usual}}
	for _, c := range []struct{ put, took, saved, withdrawn int }{{0, 0, 0, 0}, {2000, 500, 1500, 0}, {500, 2000, 0, 1500}, {700, 700, 0, 0}} {
		in.Totals = []DayTotal{
			{Date: on("2026-12-06"), Kind: Save, GoalID: p("fund"), Amount: rs(c.put), Count: 1},
			{Date: on("2026-12-07"), Kind: Withdraw, GoalID: p("fund"), Amount: rs(c.took), Count: 1},
		}
		s := Month(in)
		if s.Saved != rs(c.saved) || s.Withdrawn != rs(c.withdrawn) || s.Available != rs(34000+c.withdrawn) || s.Left != rs(34000-c.put+c.took) {
			t.Errorf("put %d, took %d: saved %d, withdrawn %d, available %d, left %d", c.put, c.took, s.Saved/100, s.Withdrawn/100, s.Available/100, s.Left/100)
		}
	}
}

func TestYearWithLatePayday(t *testing.T) {
	y := Year(YearInput{Year: 2026, Payday: 7, Today: on("2027-05-01"), Totals: []DayTotal{
		{Date: on("2026-04-06"), Kind: Spend, Amount: 1, Count: 1}, {Date: on("2026-04-07"), Kind: Spend, Amount: 10, Count: 1},
		{Date: on("2027-04-06"), Kind: Spend, Amount: 100, Count: 1}, {Date: on("2027-04-07"), Kind: Spend, Amount: 1000, Count: 1},
	}})
	if y.Spent != 110 || y.Months[0].Spent != 10 || y.Months[11].Spent != 100 {
		t.Errorf("got %d, first %d, last %d", y.Spent, y.Months[0].Spent, y.Months[11].Spent)
	}
}

func TestGoals(t *testing.T) {
	saves := func(goal string, pairs ...any) (out []DayTotal) {
		for i := 0; i < len(pairs); i += 2 {
			kind, amount := Save, pairs[i+1].(int)
			if amount < 0 {
				kind, amount = Withdraw, -amount
			}
			out = append(out, DayTotal{Date: on(pairs[i].(string)), Kind: kind, GoalID: p(goal), Amount: rs(amount), Count: 1})
		}
		return out
	}
	var totals []DayTotal
	totals = append(totals, saves("fund", "2026-08-05", 9000, "2026-09-05", 3000, "2026-10-05", 3000, "2026-11-05", 3000, "2026-12-05", 5000)...)
	totals = append(totals, saves("new", "2026-12-02", 2000)...)
	totals = append(totals, saves("done", "2026-11-02", 500)...)
	totals = append(totals, saves("drained", "2026-11-02", 1000, "2026-11-20", -1000)...)
	s := Goals(GoalsInput{
		Goals: []Goal{
			{ID: "fund", Name: "Fund", Target: rs(50000), Opening: rs(1000)}, {ID: "new", Name: "New", Target: rs(12000), By: month("2027-04")},
			{ID: "done", Name: "Done", Target: rs(500)}, {ID: "drained", Name: "Drained", Target: rs(5000)}, {ID: "idle", Name: "Idle", Target: rs(100), By: month("2026-10")},
		},
		Totals: totals, Slips: []Slip{usual}, Payday: 1, Today: on("2026-12-17"),
	})
	want := []string{
		"Fund 24000 pace 3000 reached false eta 2027-09 needed 0",
		"New 2000 pace 2000 reached false eta 2027-05 needed 2500",
		"Done 500 pace 500 reached true eta none needed 0",
		"Drained 0 pace 0 reached false eta none needed 0",
		"Idle 0 pace 0 reached false eta none needed 100",
	}
	for i, g := range s.Goals {
		eta := "none"
		if g.Eta != nil {
			eta = g.Eta.String()
		}
		if got := fmt.Sprintf("%s %d pace %d reached %v eta %s needed %d", g.Name, g.Balance/100, g.Pace/100, g.Reached, eta, g.Needed/100); got != want[i] {
			t.Errorf("got %s, want %s", got, want[i])
		}
	}
	if s.PutAway != rs(26500) || s.PF.Monthly != rs(3600) || s.PF.Total != rs(3600) || s.PF.Since.String() != "2026-12" {
		t.Errorf("put away %d, pf %+v", s.PutAway/100, s.PF)
	}
}

func TestProvidentGrows(t *testing.T) {
	if s := provident([]Slip{usual}, in("2027-11")); s.Total != rs(43200) {
		t.Errorf("a year of provident fund is %d", s.Total/100)
	}
	if s := provident(nil, in("2027-11")); s.Total != 0 || s.Since != nil {
		t.Errorf("no slip gives %+v", s)
	}
}
