package sample

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"rokad/internal/book"
	"rokad/internal/cal"
	"rokad/internal/money"
)

const months = 6

type maker struct {
	r       *rand.Rand
	b       book.Backup
	today   cal.Date
	entries int
}

func rupees(n int) money.Paise { return money.Paise(n) * 100 }

func Book(today cal.Date) book.Backup {
	now := cal.MonthOf(today, 1)
	m := &maker{r: rand.New(rand.NewPCG(2026, 12)), today: today}
	m.b = book.Backup{Format: book.BackupFormat, Name: "Sample book", Payday: 1}
	limits := []int{9800, 7500, 3200, 5000, 900, 2000, 1000, 2500}
	for i, c := range book.Defaults {
		c.ID, c.Limit = fmt.Sprintf("c%d", c.Slot), rupees(limits[i])
		m.b.Categories = append(m.b.Categories, c)
	}
	first := now.Add(1 - months)
	m.b.Slips = []book.Slip{
		{Month: first, Gross: rupees(36000), PF: rupees(1800), Tax: rupees(200), TaxFeb: rupees(300), EmployerPF: rupees(1800)},
		{Month: now.Add(-1), Gross: rupees(40000), PF: rupees(1800), Tax: rupees(200), TaxFeb: rupees(300), EmployerPF: rupees(1800)},
	}
	by := now.Add(7)
	m.b.Goals = []book.Goal{
		{ID: "g1", Name: "Emergency fund", Target: rupees(100000), Opening: rupees(12000)},
		{ID: "g2", Name: "New laptop", Target: rupees(62000), By: &by},
	}
	m.bill("b1", "Room rent", 8500, 1, "c1", "", "bank", true, first)
	m.bill("b2", "Emergency fund", 3000, 5, "", "g1", "bank", true, first)
	m.bill("b3", "Broadband", 499, 7, "c5", "", "upi", true, first)
	m.bill("b4", "Electricity", 640, 18, "c1", "", "upi", false, first)
	m.bill("b5", "Phone recharge", 299, 27, "c5", "", "upi", false, first)
	for i := range months {
		m.month(first.Add(i), i)
	}
	slices.SortStableFunc(m.b.Entries, func(a, b book.Entry) int { return a.Date.Since(b.Date) })
	return m.b
}

func (m *maker) bill(id, name string, amount, day int, category, goal, paid string, auto bool, from cal.Month) {
	m.b.Bills = append(m.b.Bills, book.Bill{ID: id, Name: name, Amount: rupees(amount), Day: day, CategoryID: ref(category), GoalID: ref(goal), PaidBy: book.PaidBy(paid), Auto: auto, From: from})
}

func ref(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (m *maker) add(date cal.Date, kind book.Kind, note string, amount int, category, goal, paid string) *book.Entry {
	if date.After(m.today) {
		return nil
	}
	m.entries++
	m.b.Entries = append(m.b.Entries, book.Entry{
		ID: fmt.Sprintf("e%d", m.entries), Kind: kind, Amount: rupees(amount), Date: date, Note: note,
		CategoryID: ref(category), GoalID: ref(goal), PaidBy: book.PaidBy(paid),
	})
	return &m.b.Entries[len(m.b.Entries)-1]
}

func (m *maker) between(low, high int) int {
	step := 5
	if high > 500 {
		step = 10
	}
	return low + m.r.IntN((high-low)/step+1)*step
}

func (m *maker) month(at cal.Month, index int) {
	start := at.Start(1)
	for _, b := range m.b.Bills {
		due := at.Day(1, b.Day)
		amount := int(b.Amount / 100)
		if b.Name == "Electricity" {
			amount = m.between(520, 780)
		}
		if !b.Auto && due.Since(m.today) > -2 {
			continue
		}
		e := m.add(due, b.Kind(), b.Name, amount, deref(b.CategoryID), deref(b.GoalID), string(b.PaidBy))
		if e == nil {
			continue
		}
		id, bill, month := e.ID, b.ID, at
		e.BillID, e.BillMonth = &bill, &month
		m.b.Marks = append(m.b.Marks, book.BackupMark{BillID: b.ID, Month: at, Paid: true, EntryID: &id})
	}
	m.add(start.Add(1), book.Spend, "Mess for the month", 2900, "c2", "", "upi")
	m.add(start.Add(2), book.Spend, "Money sent home", 5000, "c4", "", "upi")
	if index > 0 {
		m.add(start.Add(9), book.Save, "Laptop money", 1500+500*(index%3), "", "g2", "upi")
	}
	if index == 2 || index == 4 {
		m.add(start.Add(13), book.Income, "Exam duty", 1200, "", "", "bank")
	}
	trip := 8 + m.r.IntN(8)
	m.add(start.Add(trip), book.Spend, "Bus to Pune", 380, "c3", "", "cash")
	m.add(start.Add(trip+2), book.Spend, "Bus back from Pune", 380, "c3", "", "cash")
	m.add(start.Add(4+m.r.IntN(12)), book.Spend, "Medicines", m.between(120, 480), "c7", "", "upi")
	m.add(start.Add(19+m.r.IntN(6)), book.Spend, "Haircut", 150, "c7", "", "cash")
	buys := []string{"Sweater", "Notebooks and pens", "Running shoes", "Office shirt", "Headphones", "Backpack"}
	m.add(start.Add(6+m.r.IntN(15)), book.Spend, buys[index%len(buys)], m.between(450, 1900), "c8", "", "card")
	for day := range at.Days(1) {
		m.day(start.Add(day))
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (m *maker) day(d cal.Date) {
	weekend := d.Time().Weekday() == 0 || d.Time().Weekday() == 6
	if m.r.IntN(10) < 5 {
		m.add(d, book.Spend, []string{"Chai and samosa", "Chai", "Coffee with Ravi", "Vada pav"}[m.r.IntN(4)], m.between(15, 70), "c2", "", []string{"upi", "cash"}[m.r.IntN(2)])
	}
	if !weekend && m.r.IntN(10) < 3 {
		m.add(d, book.Spend, "Auto to college", m.between(30, 60), "c3", "", "cash")
	}
	if d.D%9 == 4 {
		m.add(d, book.Spend, "Petrol", m.between(300, 500), "c3", "", "upi")
	}
	if d.Time().Weekday() == 6 {
		m.add(d, book.Spend, "Groceries", m.between(260, 720), "c2", "", "upi")
	}
	if weekend && m.r.IntN(10) < 3 {
		m.add(d, book.Spend, []string{"Film ticket", "Cricket turf share", "Dinner with friends"}[m.r.IntN(3)], m.between(180, 620), "c6", "", "upi")
	}
}
