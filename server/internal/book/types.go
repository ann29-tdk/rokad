package book

import (
	"rokad/internal/cal"
	"rokad/internal/money"
)

type Kind string

const (
	Spend    Kind = "spend"
	Income   Kind = "income"
	Save     Kind = "save"
	Withdraw Kind = "withdraw"
)

var Kinds = []Kind{Spend, Income, Save, Withdraw}

func (k Kind) Valid() bool { return k == Spend || k == Income || k == Save || k == Withdraw }

func (k Kind) Adds() bool { return k == Income || k == Withdraw }

func (k Kind) NeedsGoal() bool { return k == Save || k == Withdraw }

type PaidBy string

var Methods = []PaidBy{"upi", "cash", "card", "bank"}

func (p PaidBy) Valid() bool {
	for _, m := range Methods {
		if p == m {
			return true
		}
	}
	return false
}

const Slots = 8

type Category struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Slot     int         `json:"slot"`
	Limit    money.Paise `json:"limit"`
	Archived bool        `json:"archived"`
}

var Defaults = []Category{
	{Name: "Home", Slot: 1}, {Name: "Food", Slot: 2}, {Name: "Travel", Slot: 3}, {Name: "Family", Slot: 4},
	{Name: "Phone and bills", Slot: 5}, {Name: "Fun", Slot: 6}, {Name: "Health", Slot: 7}, {Name: "Shopping", Slot: 8},
}

type Slip struct {
	Month      cal.Month   `json:"month"`
	Once       bool        `json:"once"`
	Gross      money.Paise `json:"gross"`
	PF         money.Paise `json:"pf"`
	Tax        money.Paise `json:"tax"`
	TaxFeb     money.Paise `json:"tax_feb"`
	Other      money.Paise `json:"other"`
	EmployerPF money.Paise `json:"employer_pf"`
}

type Entry struct {
	ID         string       `json:"id"`
	Kind       Kind         `json:"kind"`
	Amount     money.Paise  `json:"amount"`
	Date       cal.Date     `json:"date"`
	Note       string       `json:"note"`
	CategoryID *string      `json:"category_id"`
	GoalID     *string      `json:"goal_id"`
	BillID     *string      `json:"bill_id"`
	BillMonth  *cal.Month   `json:"bill_month"`
	PaidBy     PaidBy       `json:"paid_by"`
	CreatedAt  int64        `json:"created_at"`
	LeftAfter  *money.Paise `json:"left_after"`
}

type Bill struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Amount     money.Paise `json:"amount"`
	Day        int         `json:"day"`
	CategoryID *string     `json:"category_id"`
	GoalID     *string     `json:"goal_id"`
	PaidBy     PaidBy      `json:"paid_by"`
	Auto       bool        `json:"auto"`
	From       cal.Month   `json:"from"`
	Until      *cal.Month  `json:"until"`
}

func (b Bill) Kind() Kind {
	if b.GoalID != nil {
		return Save
	}
	return Spend
}

func (b Bill) In(m cal.Month) bool {
	return !m.Before(b.From) && (b.Until == nil || !m.After(*b.Until))
}

type Mark struct {
	BillID  string
	Month   cal.Month
	Paid    bool
	EntryID *string
	Amount  money.Paise
}

type Goal struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Target  money.Paise `json:"target"`
	Opening money.Paise `json:"opening"`
	By      *cal.Month  `json:"by"`
	Closed  bool        `json:"closed"`
}

type DayTotal struct {
	Date       cal.Date
	Kind       Kind
	CategoryID *string
	GoalID     *string
	Amount     money.Paise
	Count      int
}
