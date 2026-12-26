package sample

import (
	"reflect"
	"testing"

	"rokad/internal/book"
	"rokad/internal/cal"
)

func TestSampleOnAnyDay(t *testing.T) {
	for d := cal.NewDate(2026, 12, 1); d.Before(cal.NewDate(2028, 3, 2)); d = d.Add(1) {
		b := Book(d)
		if len(b.Categories) != book.Slots || len(b.Entries) < 150 {
			t.Fatalf("%s: %d categories, %d entries", d, len(b.Categories), len(b.Entries))
		}
		marks := map[string]bool{}
		for _, m := range b.Marks {
			key := m.BillID + m.Month.String()
			if marks[key] {
				t.Fatalf("%s: a bill is settled twice", d)
			}
			marks[key] = true
		}
		for _, e := range b.Entries {
			if e.Date.After(d) || e.Amount <= 0 || !e.Kind.Valid() || !e.PaidBy.Valid() || e.Kind.NeedsGoal() != (e.GoalID != nil) {
				t.Fatalf("%s: bad entry %+v", d, e)
			}
		}
	}
	if !reflect.DeepEqual(Book(cal.NewDate(2026, 12, 26)), Book(cal.NewDate(2026, 12, 26))) {
		t.Error("the sample changes between calls")
	}
}
