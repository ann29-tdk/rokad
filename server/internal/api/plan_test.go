package api

import (
	"fmt"
	"sync"
	"testing"
)

func TestSlips(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.get("/api/months/2026-12").wants("salary.source", "none", "available", 0, "left", 0)
		c.salary("2026-12", 36000, 1800)
		c.get("/api/months/2026-12").wants("salary.in_hand", 3400000, "salary.source", "slip", "salary.from", "2026-12", "left", 3400000, "per_day", 3400000/15)
		c.get("/api/months/2027-02").wants("salary.in_hand", 3390000)
		c.get("/api/months/2026-11").wants("salary.source", "none")
		c.send("PUT", "/api/slips/2027-01", object2{"once": true, "gross": 2000000, "pf": 0}).is(200)
		c.get("/api/months/2027-01").wants("salary.in_hand", 2000000, "salary.source", "once")
		c.get("/api/months/2027-03").wants("salary.in_hand", 3400000)
		c.salary("2026-12", 40000, 1800)
		if n := c.get("/api/slips").wants("slips.0.gross", 4000000).size("slips"); n != 2 {
			t.Errorf("there are %d slips", n)
		}
		c.send("DELETE", "/api/slips/2027-01", nil).fails(404, "not_found")
		c.send("DELETE", "/api/slips/2027-01?once=true", nil).is(204)
		c.get("/api/months/2027-01").wants("salary.in_hand", 3800000)
		for field, value := range map[string]any{"gross": 0, "pf": -1, "tax": -5, "tax_feb": 99999999999, "other": "x", "employer_pf": -1} {
			body := object2{"gross": 3600000}
			body[field] = value
			c.send("PUT", "/api/slips/2026-12", body).fails(422, "invalid", field)
		}
		c.send("PUT", "/api/slips/2026-12", object2{"gross": 100, "pf": 60, "tax": 10, "tax_feb": 41}).fails(422, "invalid", "gross")
		c.send("PUT", "/api/slips/december", object2{"gross": 100}).fails(404, "not_found")
	})
}

func TestCategories(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.post("/api/categories", object2{"name": "Pets"}).fails(409, "no_free_colour")
		fun, food := c.category("Fun"), c.category("Food")
		c.send("PATCH", "/api/categories/"+fun, object2{"name": "Cricket", "limit": 200000}).is(200).wants("name", "Cricket", "limit", 200000, "slot", 6)
		c.send("PATCH", "/api/categories/"+fun, object2{"name": "food"}).fails(409, "name_taken", "name")
		c.send("PATCH", "/api/categories/"+fun, object2{"name": "", "limit": -1}).fails(422, "invalid", "name", "limit")
		c.send("PATCH", "/api/categories/nope", object2{"name": "X"}).fails(404, "not_found")
		c.send("DELETE", "/api/categories/"+fun, nil).is(204)
		if n := c.get("/api/categories").size("categories"); n != 7 {
			t.Errorf("an unused category stayed, %d left", n)
		}
		pets := c.post("/api/categories", object2{"name": "Pets", "limit": 50000}).is(201).wants("slot", 6).str("id")
		c.post("/api/categories", object2{"name": "", "limit": 1}).fails(422, "invalid", "name")
		c.send("DELETE", "/api/categories/"+pets, nil).is(204)
		c.post("/api/categories", object2{"name": "FOOD"}).fails(409, "name_taken")

		c.spend(240, "2026-12-03", "Dinner", food)
		c.send("DELETE", "/api/categories/"+food, nil).is(204)
		all := c.get("/api/categories")
		last := all.size("categories") - 1
		all.wants(fmt.Sprintf("categories.%d.name", last), "Food", fmt.Sprintf("categories.%d.archived", last), true)
		c.get("/api/entries").wants("entries.0.category_id", food)
		c.send("DELETE", "/api/categories/"+food, nil).fails(404, "not_found")
		c.post("/api/categories", object2{"name": "Food"}).is(201).wants("slot", 2)
	})
}

func TestGoals(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.salary("2026-12", 36000, 1800)
		fund := c.post("/api/goals", object2{"name": "Emergency fund", "target": 10000000, "opening": 500000, "by": "2027-12"}).is(201).wants("by", "2027-12", "closed", false).str("id")
		c.save("save", fund, 3000, "2026-12-05").is(201)
		c.get("/api/goals").wants("goals.0.balance", 800000, "goals.0.pace", 300000, "goals.0.reached", false, "put_away", 800000, "pf.monthly", 360000, "goals.0.needed", (10000000-800000+11)/12)
		c.get("/api/months/2026-12").wants("saved", 300000, "left", 3400000-300000)
		c.save("withdraw", fund, 9000, "2026-12-06").fails(409, "goal_short", "amount")
		c.save("withdraw", fund, 8000, "2026-12-06").is(201)
		c.get("/api/months/2026-12").wants("saved", 0, "withdrawn", 500000, "available", 3400000+500000, "left", 3400000-300000+800000)
		c.send("PATCH", "/api/goals/"+fund, object2{"opening": 0}).fails(409, "goal_short")
		c.send("PATCH", "/api/goals/"+fund, object2{"name": "Safety", "target": 5000, "by": nil}).is(200).wants("name", "Safety", "by", nil, "target", 5000)
		c.send("PATCH", "/api/goals/"+fund, object2{"name": "", "target": 0, "opening": -1}).fails(422, "invalid", "name", "target", "opening")
		c.send("PATCH", "/api/goals/"+fund, object2{"by": "soon"}).fails(422, "invalid")
		c.send("PATCH", "/api/goals/nope", object2{"name": "X"}).fails(404, "not_found")
		c.post("/api/goals", object2{"name": "X", "target": 0}).fails(422, "invalid", "target")

		c.save("save", fund, 10, "2026-12-07").is(201)
		c.send("DELETE", "/api/goals/"+fund, nil).fails(409, "goal_has_money")
		c.save("withdraw", fund, 10, "2026-12-07").is(201)
		c.send("DELETE", "/api/goals/"+fund, nil).is(204)
		c.send("DELETE", "/api/goals/"+fund, nil).fails(404, "not_found")
		if n := c.get("/api/goals").size("goals"); n != 0 {
			t.Errorf("%d goals stay", n)
		}
		c.save("save", fund, 10, "2026-12-07").fails(422, "invalid", "goal_id")
		empty := c.goal("Empty", 10)
		c.send("DELETE", "/api/goals/"+empty, nil).is(204)
	})
}

func TestGoalCannotGoBelowZero(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		fund, other := c.goal("Fund", 1000), c.goal("Other", 1000)
		saved := c.save("save", fund, 100, "2026-12-01").is(201).str("id")
		taken := c.save("withdraw", fund, 80, "2026-12-02").is(201).str("id")
		c.send("DELETE", "/api/entries/"+saved, nil).fails(409, "goal_short")
		c.send("PATCH", "/api/entries/"+saved, object2{"amount": 7900}).fails(409, "goal_short")
		c.send("PATCH", "/api/entries/"+saved, object2{"goal_id": other}).fails(409, "goal_short")
		c.send("PATCH", "/api/entries/"+taken, object2{"amount": 10100}).fails(409, "goal_short")
		c.send("DELETE", "/api/entries/"+taken, nil).is(204)
		c.send("DELETE", "/api/entries/"+saved, nil).is(204)
		c.post("/api/entries/"+taken+"/restore", nil).fails(409, "goal_short")
		c.post("/api/entries/"+saved+"/restore", nil).is(200)
		c.post("/api/entries/"+taken+"/restore", nil).is(200)
		c.get("/api/goals").wants("goals.0.balance", 2000)

		var wait sync.WaitGroup
		statuses := make([]int, 6)
		for i := range statuses {
			wait.Go(func() { statuses[i] = c.save("withdraw", fund, 15, "2026-12-03").Status })
		}
		wait.Wait()
		won := 0
		for _, s := range statuses {
			if s == 201 {
				won++
			}
		}
		if won != 1 {
			t.Errorf("%d of 6 withdrawals went through at once: %v", won, statuses)
		}
		c.get("/api/goals").wants("goals.0.balance", 500)
	})
}

func TestBills(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.salary("2026-12", 36000, 1800)
		home := c.category("Home")
		rent := c.post("/api/bills", object2{"name": "Rent", "amount": 850000, "day": 1, "category_id": home, "paid_by": "bank"}).is(201).wants("from", "2026-12", "auto", false, "until", nil).str("id")
		c.get("/api/months/2026-12").wants("due", 850000, "left", 2550000, "bills.0.state", "late", "bills.0.date", "2026-12-01")
		c.get("/api/months/2027-01").wants("bills.0.state", "due", "bills.0.date", "2027-01-01")
		if n := c.get("/api/months/2026-11").size("bills"); n != 0 {
			t.Errorf("a bill shows %d times before it starts", n)
		}
		paid := c.post("/api/bills/"+rent+"/pay", object2{"month": "2026-12", "amount": 860000, "date": "2026-12-02"}).is(201).wants("note", "Rent", "category_id", home, "bill_id", rent, "bill_month", "2026-12", "paid_by", "bank", "kind", "spend").str("id")
		c.get("/api/months/2026-12").wants("due", 0, "spent", 860000, "bills.0.state", "paid", "bills.0.amount", 860000, "bills.0.entry_id", paid)
		c.post("/api/bills/"+rent+"/pay", object2{"month": "2026-12"}).fails(409, "already_settled")
		c.post("/api/bills/"+rent+"/skip", object2{"month": "2026-12"}).fails(409, "already_settled")
		if n := c.get("/api/entries").num("count"); n != 1 {
			t.Errorf("a second payment left %d entries", n)
		}
		c.send("DELETE", "/api/bills/"+rent+"/marks/2026-12", nil).is(204)
		c.get("/api/months/2026-12").wants("due", 850000, "spent", 0, "bills.0.state", "late")
		c.send("DELETE", "/api/bills/"+rent+"/marks/2026-12", nil).fails(404, "not_found")
		c.post("/api/bills/"+rent+"/skip", object2{"month": "2026-12"}).is(204)
		c.get("/api/months/2026-12").wants("due", 0, "spent", 0, "bills.0.state", "skipped")
		c.send("DELETE", "/api/bills/"+rent+"/marks/2026-12", nil).is(204)

		again := c.post("/api/bills/"+rent+"/pay", object2{"month": "2026-12"}).is(201).wants("amount", 850000, "date", "2026-12-17").str("id")
		c.send("DELETE", "/api/entries/"+again, nil).is(204)
		c.get("/api/months/2026-12").wants("due", 850000, "bills.0.state", "late")
		c.post("/api/entries/"+again+"/restore", nil).is(200)
		c.get("/api/months/2026-12").wants("due", 0, "bills.0.state", "paid", "bills.0.entry_id", again)
		c.send("DELETE", "/api/entries/"+again, nil).is(204)
		c.post("/api/bills/"+rent+"/pay", object2{"month": "2026-12"}).is(201)
		c.post("/api/entries/"+again+"/restore", nil).fails(409, "already_settled")

		c.post("/api/bills/"+rent+"/pay", object2{"month": "2027-01"}).is(201).wants("date", "2027-01-01", "bill_month", "2027-01")
		c.post("/api/bills/"+rent+"/pay", object2{"month": "2026-11"}).fails(409, "bill_not_in_month")
		c.post("/api/bills/"+rent+"/skip", object2{"month": "2026-11"}).fails(409, "bill_not_in_month")
		c.post("/api/bills/"+rent+"/pay", object2{}).fails(422, "invalid", "month")
		c.post("/api/bills/"+rent+"/skip", object2{}).fails(422, "invalid", "month")
		c.post("/api/bills/"+rent+"/pay", object2{"month": "2027-02", "amount": 0}).fails(422, "invalid", "amount")
		c.post("/api/bills/"+rent+"/pay", object2{"month": "2027-02", "date": "1999-01-01"}).fails(422, "invalid", "date")
		c.post("/api/bills/nope/pay", object2{"month": "2026-12"}).fails(404, "not_found")
		c.post("/api/bills/nope/skip", object2{"month": "2026-12"}).fails(404, "not_found")

		c.send("PATCH", "/api/bills/"+rent, object2{"amount": 900000, "day": 31, "until": "2027-02", "category_id": nil}).is(200).wants("amount", 900000, "day", 31, "until", "2027-02", "category_id", nil)
		c.get("/api/months/2027-02").wants("bills.0.date", "2027-02-28", "bills.0.amount", 900000)
		if n := c.get("/api/months/2027-03").size("bills"); n != 0 {
			t.Error("a bill shows after it ended")
		}
		c.send("PATCH", "/api/bills/"+rent, object2{"until": "2026-01"}).fails(422, "invalid", "until")
		c.send("PATCH", "/api/bills/"+rent, object2{"category_id": "nope"}).fails(422, "invalid", "category_id")
		c.send("PATCH", "/api/bills/nope", object2{"day": 2}).fails(404, "not_found")
		c.send("DELETE", "/api/bills/"+rent, nil).is(204)
		c.send("DELETE", "/api/bills/"+rent, nil).fails(404, "not_found")
		c.get("/api/entries").wants("count", 2, "entries.0.bill_id", nil)
		for field, value := range map[string]any{"name": "", "amount": 0, "day": 32, "paid_by": "cheque", "category_id": "nope", "goal_id": "nope"} {
			body := object2{"name": "Rent", "amount": 100, "day": 1}
			body[field] = value
			c.post("/api/bills", body).fails(422, "invalid", field)
		}
		c.post("/api/bills", object2{"name": "Rent", "amount": 100, "day": 1, "category_id": home, "goal_id": c.goal("G", 5)}).fails(422, "invalid", "goal_id")
	})
}

func TestBillsPostThemselves(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		fund := c.goal("Fund", 100000)
		c.post("/api/bills", object2{"name": "Monthly fund", "amount": 100000, "day": 5, "goal_id": fund, "auto": true, "paid_by": "bank", "from": "2026-10"}).is(201)
		late := c.post("/api/bills", object2{"name": "Broadband", "amount": 49900, "day": 20, "auto": true}).is(201).str("id")
		c.get("/api/months/2026-12").wants("saved", 100000, "due", 49900, "bills.0.state", "paid", "bills.0.auto", true, "bills.1.state", "due")
		c.get("/api/goals").wants("goals.0.balance", 300000)
		c.get("/api/entries").wants("count", 3, "entries.0.date", "2026-12-05", "entries.2.date", "2026-10-05")
		l.clock.set("2026-12-20")
		c.get("/api/entries").wants("count", 4, "entries.0.note", "Broadband", "entries.0.date", "2026-12-20")
		c.get("/api/entries").wants("count", 4)
		c.send("DELETE", "/api/bills/"+late+"/marks/2026-12", nil).is(204)
		c.post("/api/bills/"+late+"/skip", object2{"month": "2026-12"}).is(204)
		l.clock.set("2027-01-06")
		c.get("/api/years/2026").wants("saved", 400000, "spent", 0)
		c.get("/api/entries").wants("count", 4)

		var wait sync.WaitGroup
		l.clock.set("2027-03-25")
		c.post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).is(200)
		for range 6 {
			wait.Go(func() { c.get("/api/entries") })
		}
		wait.Wait()
		c.get("/api/entries").wants("count", 4+2+3)
	})
}

func TestGoalBillCannotOverdraw(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		fund := c.goal("Fund", 1000)
		bill := c.post("/api/bills", object2{"name": "Fund", "amount": 10000, "day": 1, "goal_id": fund}).is(201).str("id")
		c.post("/api/bills/"+bill+"/pay", object2{"month": "2026-12"}).is(201).wants("kind", "save", "goal_id", fund)
		c.save("withdraw", fund, 100, "2026-12-05").is(201)
		c.send("DELETE", "/api/bills/"+bill+"/marks/2026-12", nil).fails(409, "goal_short")
		c.send("DELETE", "/api/goals/"+fund, nil).is(204)
		if n := c.get("/api/bills").size("bills"); n != 0 {
			t.Errorf("%d bills still feed a closed goal", n)
		}
	})
}

func TestPayBillOnce(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		bill := c.post("/api/bills", object2{"name": "Rent", "amount": 100, "day": 1}).is(201).str("id")
		var wait sync.WaitGroup
		statuses := make([]int, 8)
		for i := range statuses {
			wait.Go(func() { statuses[i] = c.post("/api/bills/"+bill+"/pay", object2{"month": "2026-12"}).Status })
		}
		wait.Wait()
		c.get("/api/entries").wants("count", 1)
	})
}
