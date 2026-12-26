package api

import (
	"encoding/csv"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestEntryLife(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		food, travel := c.category("Food"), c.category("Travel")
		a := c.post("/api/entries", object2{"kind": "spend", "amount": 24000, "note": "  Dinner\n at   the mess ", "category_id": food}).is(201)
		a.wants("note", "Dinner at the mess", "date", "2026-12-17", "paid_by", "upi", "amount", 24000, "goal_id", nil, "bill_id", nil)
		at := "/api/entries/" + a.str("id")
		c.get(at).wants("note", "Dinner at the mess", "category_id", food)
		c.send("PATCH", at, object2{"amount": 26050, "date": "2026-12-16", "note": "Dinner", "category_id": travel, "paid_by": "cash"}).is(200).wants("amount", 26050, "date", "2026-12-16", "category_id", travel, "paid_by", "cash")
		c.send("PATCH", at, object2{"category_id": nil}).is(200).wants("category_id", nil, "amount", 26050)
		c.send("DELETE", at, nil).is(204)
		c.send("GET", at, nil).fails(404, "not_found")
		c.send("PATCH", at, object2{"note": "x"}).fails(404, "not_found")
		c.send("DELETE", at, nil).fails(404, "not_found")
		c.get("/api/entries").wants("count", 0, "next", nil)
		c.post(at+"/restore", nil).is(200).wants("note", "Dinner")
		c.post(at+"/restore", nil).fails(404, "not_found")
		c.get("/api/entries").wants("count", 1, "out", 26050)
	})
}

func TestEntryRefusals(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		goal, food := c.goal("Fund", 10), c.category("Food")
		for _, bad := range []struct {
			field string
			body  object2
		}{
			{"kind", object2{"kind": "gift", "amount": 1}}, {"kind", object2{"amount": 1}},
			{"amount", object2{"kind": "spend"}}, {"amount", object2{"kind": "spend", "amount": -5}}, {"amount", object2{"kind": "spend", "amount": 99999999901}}, {"amount", object2{"kind": "spend", "amount": 1.5}}, {"amount", object2{"kind": "spend", "amount": "5"}},
			{"date", object2{"kind": "spend", "amount": 1, "date": "17/12/2026"}}, {"date", object2{"kind": "spend", "amount": 1, "date": "1999-12-31"}}, {"date", object2{"kind": "spend", "amount": 1, "date": "2028-01-01"}}, {"date", object2{"kind": "spend", "amount": 1, "date": "2026-02-30"}},
			{"note", object2{"kind": "spend", "amount": 1, "note": strings.Repeat("a", 121)}},
			{"paid_by", object2{"kind": "spend", "amount": 1, "paid_by": "barter"}},
			{"category_id", object2{"kind": "spend", "amount": 1, "category_id": "nope"}}, {"category_id", object2{"kind": "income", "amount": 1, "category_id": food}},
			{"goal_id", object2{"kind": "save", "amount": 1}}, {"goal_id", object2{"kind": "spend", "amount": 1, "goal_id": goal}}, {"goal_id", object2{"kind": "save", "amount": 1, "goal_id": "nope"}},
			{"left_after", object2{"kind": "spend", "amount": 1, "left_after": 5}},
		} {
			c.post("/api/entries", bad.body).fails(422, "invalid", bad.field)
		}
		c.get("/api/entries").wants("count", 0)
		id := c.spend(10, "2026-12-01", "x", food)
		c.send("PATCH", "/api/entries/"+id, object2{"amount": 0}).fails(422, "invalid", "amount")
		c.send("PATCH", "/api/entries/"+id, object2{"goal_id": goal}).fails(422, "invalid", "goal_id")
		c.send("PATCH", "/api/entries/"+id, object2{"kind": "income"}).fails(422, "invalid", "kind")
		c.send("PATCH", "/api/entries/"+id, object2{"date": "2030-01-01"}).fails(422, "invalid", "date")
		c.get("/api/entries/"+id).wants("amount", 1000, "date", "2026-12-01")
	})
}

func TestSameRequestTwice(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c, other := l.join("asha"), l.join("ravi")
		body := object2{"kind": "spend", "amount": 4000, "note": "Auto"}
		first := c.send("POST", "/api/entries", body, "Idempotency-Key", "k1").is(201)
		again := c.send("POST", "/api/entries", body, "Idempotency-Key", "k1").is(201)
		if first.str("id") != again.str("id") || again.Header.Get("Idempotency-Replayed") != "true" || first.Header.Get("Idempotency-Replayed") != "" {
			t.Error("the second request was not recognised")
		}
		other.send("POST", "/api/entries", body, "Idempotency-Key", "k1").is(201)
		c.send("POST", "/api/entries", body, "Idempotency-Key", strings.Repeat("k", 81)).fails(422, "invalid")
		var wait sync.WaitGroup
		for range 8 {
			wait.Go(func() { c.send("POST", "/api/entries", body, "Idempotency-Key", "k2").is(201) })
		}
		wait.Wait()
		c.get("/api/entries").wants("count", 2)
		other.get("/api/entries").wants("count", 1)
	})
}

func TestSearch(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.salary("2026-12", 36000, 1800)
		food, fund := c.category("Food"), c.goal("Fund", 1000)
		c.spend(120, "2026-12-03", "Mess dinner", food)
		c.spend(100, "2026-12-03", "100% juice_box", food)
		c.spend(380, "2026-12-10", "Bus to Pune", c.category("Travel"))
		c.spend(50, "2026-11-20", "चाय और समोसा", nil)
		c.post("/api/entries", object2{"kind": "income", "amount": 120000, "note": "Exam duty", "date": "2026-12-12", "paid_by": "bank"}).is(201)
		c.save("save", fund, 500, "2026-12-05").is(201)
		c.save("withdraw", fund, 200, "2026-12-15").is(201)
		for query, want := range map[string]int{
			"": 7, "month=2026-12": 6, "month=2026-11": 1, "month=2025-01": 0, "kind=spend": 4, "kind=save": 1, "category=" + food: 2, "category=none": 1,
			"goal=" + fund: 2, "paid_by=bank": 1, "q=dinner": 1, "q=DINNER": 1, "q=100%25": 1, "q=_box": 1, "q=%25": 1, "q=" + url.QueryEscape("चाय"): 1, "q=nothing": 0,
			"min=12000": 5, "max=12000": 3, "min=10000&max=38000": 4, "from=2026-12-04&to=2026-12-12": 3, "from=2026-12-13": 1, "q=juice&category=" + food: 1, "category=someone-else": 0,
		} {
			if n := c.get("/api/entries?" + query).num("count"); n != want {
				t.Errorf("%q finds %d, want %d", query, n, want)
			}
		}
		c.get("/api/entries?month=2026-12").wants("out", 60000, "in", 120000, "saved", 30000)
		for query, field := range map[string]string{"month=dec": "month", "from=x": "from", "kind=gift": "kind", "paid_by=x": "paid_by", "limit=501": "limit", "limit=x": "limit", "min=x": "min", "after=%25": "after", "after=YWJj": "after", "month=2026-12&from=2026-12-01": "month", "q=" + strings.Repeat("a", 201): "q"} {
			c.send("GET", "/api/entries?"+query, nil).fails(422, "invalid", field)
		}
	})
}

func TestPassbookBalance(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.salary("2026-12", 36000, 1800)
		food := c.category("Food")
		c.spend(8500, "2026-12-01", "Rent", nil)
		c.spend(300, "2026-12-03", "Dinner", food)
		l.clock.add(1000000)
		c.post("/api/entries", object2{"kind": "income", "amount": 50000, "date": "2026-12-03"}).is(201)
		c.spend(100, "2026-11-30", "Before", nil)
		a := c.get("/api/entries?month=2026-12")
		a.wants("entries.0.left_after", 2570000, "entries.1.left_after", 2520000, "entries.2.left_after", 2550000)
		c.get("/api/entries?month=2026-12&category="+food).wants("count", 1, "entries.0.left_after", 2520000)
		c.get("/api/entries").wants("entries.0.left_after", nil)
		c.get("/api/months/2026-12").wants("left", 2570000)
	})
}

func TestPages(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		rows := []object2{}
		for i := range 127 {
			rows = append(rows, object2{"date": fmt.Sprintf("2026-12-%02d", 1+i%9), "note": fmt.Sprintf("n%d", i), "kind": "spend", "amount": 100 + i, "paid_by": "upi", "category_id": nil})
		}
		c.post("/api/statements/keep", object2{"rows": rows}).is(201).wants("added", 127)
		seen := map[string]bool{}
		last, after := "9999", ""
		pages := 0
		for {
			a := c.get("/api/entries?limit=25&after=" + after)
			a.wants("count", 127)
			for _, e := range a.at("entries").([]any) {
				m := e.(object2)
				id, key := m["id"].(string), fmt.Sprintf("%s %013.0f", m["date"], m["created_at"])
				if seen[id] || key > last {
					t.Fatalf("entry %s is out of order", key)
				}
				seen[id], last = true, key
			}
			pages++
			next, more := a.at("next").(string)
			if !more {
				break
			}
			after = next
		}
		if len(seen) != 127 || pages != 6 {
			t.Errorf("saw %d entries on %d pages", len(seen), pages)
		}
		if n := c.get("/api/entries").size("entries"); n != pageSize {
			t.Errorf("a page has %d", n)
		}
	})
}

func TestWords(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		food, fun := c.category("Food"), c.category("Fun")
		c.spend(10, "2026-12-01", "Sharma Tea", fun)
		c.spend(10, "2026-12-02", "sharma tea!", food)
		c.spend(10, "2026-12-03", "SHARMA TEA", food)
		a := c.get("/api/words").wants("learned.0.text", "sharma tea", "learned.0.category_id", food)
		if a.size("learned") != 1 || a.size("common") < 150 {
			t.Errorf("got %d learned and %d common words", a.size("learned"), a.size("common"))
		}
		c.send("DELETE", "/api/categories/"+c.category("Travel"), nil).is(204)
		if strings.Contains(string(c.get("/api/words").Raw), `"petrol"`) {
			t.Error("words point to a removed category")
		}
	})
}

const statementCSV = "Date,Narration,Withdrawal Amt.,Deposit Amt.,Closing Balance\n" +
	"01/12/26,UPI-SWIGGY-SWIGGY@ICICI-ICIC0DC0099-634611111111-PAY,264.00,,1\n" +
	"02/12/26,UPI-SHARMA TEA-tea@ybl-YESB0000001-634611111112-PAY,20.00,,1\n" +
	"02/12/26,UPI-SHARMA TEA-tea@ybl-YESB0000001-634611111113-PAY,20.00,,1\n" +
	"03/12/26,NEFT CR-SBIN0001234-EXAM CELL-X1,,1200.00,1\n" +
	"nonsense,,,,\n" +
	"04/12/16,UPI-OLD-old@ybl-YESB0000001-1-PAY,5.00,,1\n" +
	"04/12/99,TOO OLD,5.00,,1\n"

func TestStatement(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		food, fun := c.category("Food"), c.category("Fun")
		c.spend(20, "2026-12-02", "Sharma Tea", fun)
		a := c.post("/api/statements/read", []byte(statementCSV)).is(200)
		a.wants("rows.0.note", "Swiggy", "rows.0.category_id", food, "rows.0.kind", "spend", "rows.0.amount", 26400, "rows.0.duplicate", false, "rows.0.paid_by", "upi",
			"rows.1.duplicate", true, "rows.1.category_id", fun, "rows.2.duplicate", false, "rows.3.kind", "income", "rows.3.category_id", nil, "rows.3.note", "Exam Cell", "out", 26400+2000+2000+500, "in", 120000)
		if a.size("rows") != 5 || a.size("skipped") != 2 {
			t.Errorf("got %d rows and %d skipped: %s", a.size("rows"), a.size("skipped"), a.Raw)
		}
		c.get("/api/entries").wants("count", 1)
		keep := []object2{}
		for _, r := range a.at("rows").([]any) {
			m := r.(object2)
			if m["duplicate"] == false {
				keep = append(keep, object2{"date": m["date"], "note": m["note"], "kind": m["kind"], "amount": m["amount"], "category_id": m["category_id"], "paid_by": m["paid_by"]})
			}
		}
		c.post("/api/statements/keep", object2{"rows": keep}).is(201).wants("added", 4)
		again := c.post("/api/statements/read", []byte(statementCSV)).is(200)
		for i := range again.size("rows") {
			again.wants(fmt.Sprintf("rows.%d.duplicate", i), true)
		}
		c.post("/api/statements/read", []byte("hello")).fails(422, "unreadable")
		c.post("/api/statements/read", []byte("")).fails(422, "unreadable")
		c.post("/api/statements/read", make([]byte, 2<<20+1)).fails(413, "too_large")
		c.post("/api/statements/keep", object2{"rows": []object2{}}).fails(422, "invalid", "rows")
		c.post("/api/statements/keep", object2{"rows": []object2{{"date": "2026-12-01", "kind": "spend", "amount": 1, "paid_by": "upi"}, {"date": "2026-12-01", "kind": "spend", "amount": 0, "paid_by": "upi"}}}).fails(422, "invalid", "rows.1.amount")
		c.post("/api/statements/keep", object2{"rows": []object2{{"kind": "spend", "amount": 1, "paid_by": "upi"}}}).fails(422, "invalid", "rows.0.date")
		c.post("/api/statements/keep", object2{"rows": []object2{{"date": "1980-01-01", "kind": "spend", "amount": 1, "paid_by": "upi"}}}).fails(422, "invalid", "rows.0.date")
		c.post("/api/statements/keep", object2{"rows": []object2{{"date": "2026-12-01", "kind": "spend", "amount": 1, "paid_by": "upi", "category_id": "nope"}}}).fails(422, "invalid", "category_id")
		many := make([]object2, 2001)
		for i := range many {
			many[i] = object2{"date": "2026-12-01", "kind": "spend", "amount": 1, "paid_by": "upi"}
		}
		c.post("/api/statements/keep", object2{"rows": many}).fails(422, "invalid", "rows")
		c.post("/api/statements/keep", object2{"rows": many[:2000]}).is(201)
		c.get("/api/entries").wants("count", 2005)
		c.post("/api/statements/keep", `{"rows":[`+strings.Repeat(" ", 2<<20)+`]}`).fails(413, "too_large")
	})
}

func TestSpreadsheet(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.spend(240, "2026-12-03", `Dinner, "special"`, c.category("Food"))
		c.spend(5, "2026-12-04", "=HYPERLINK(1)", nil)
		c.spend(5, "2026-11-04", "Earlier", nil)
		c.save("save", c.goal("Fund", 10), 7, "2026-12-05").is(201)
		c.post("/api/entries", object2{"kind": "income", "amount": 120050, "date": "2026-12-06", "note": "Exam duty"}).is(201)
		a := c.get("/api/entries.csv?month=2026-12")
		if a.Header.Get("Content-Type") != "text/csv; charset=utf-8" || !strings.Contains(a.Header.Get("Content-Disposition"), "rokad-2026-12.csv") {
			t.Errorf("headers are %v", a.Header)
		}
		rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(a.Raw), "\ufeff"))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(rows[1:]); got != `[[2026-12-06 Exam duty income   upi  1200.50] [2026-12-05  save  Fund upi 7.00 ] [2026-12-04 '=HYPERLINK(1) spend   upi 5.00 ] [2026-12-03 Dinner, "special" spend Food  upi 240.00 ]]` {
			t.Errorf("got %s", got)
		}
		if n := strings.Count(string(c.get("/api/entries.csv").Raw), "\n"); n != 6 {
			t.Errorf("the whole book has %d lines", n)
		}
		c.send("GET", "/api/entries.csv?month=x", nil).fails(422, "invalid", "month")
		c.send("GET", "/api/entries.csv?month=2026-12&to=2026-12-01", nil).fails(422, "invalid", "month")

		other := l.join("ravi")
		read := other.post("/api/statements/read", a.Raw).is(200)
		if read.size("rows") != 3 || read.size("skipped") != 1 {
			t.Errorf("our own file reads back as %s", read.Raw)
		}
		read.wants("rows.0.kind", "income", "rows.0.amount", 120050, "rows.2.note", `Dinner, "special"`)
	})
}

func TestSavedBook(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		sample := l.client()
		sample.post("/api/sample", nil).is(201)
		saved := sample.get("/api/book")
		if !strings.Contains(saved.Header.Get("Content-Disposition"), "rokad-book.json") {
			t.Error("the book is not offered as a file")
		}
		c := l.join("asha")
		c.post("/api/book", string(saved.Raw)).is(204)
		for _, path := range []string{"/api/months/2026-12", "/api/months/2026-10", "/api/years/2026", "/api/goals", "/api/entries?month=2026-11&limit=500"} {
			a, b := sample.get(path), c.get(path)
			if string(anonymous(a.Raw)) != string(anonymous(b.Raw)) {
				t.Errorf("%s differs after moving the book:\n%s\n%s", path, a.Raw, b.Raw)
			}
		}
		c.post("/api/book", string(saved.Raw)).fails(409, "not_empty")
		fresh := l.join("ravi")
		fresh.post("/api/book", object2{"format": "other"}).fails(422, "invalid", "format")
		fresh.post("/api/book", `{"format":"rokad-book-1","payday":40,"categories":[],"slips":[],"goals":[],"bills":[],"marks":[],"entries":[]}`).fails(422, "invalid", "payday", "categories")
		for _, broken := range []string{
			strings.Replace(string(saved.Raw), `"kind":"spend"`, `"kind":"theft"`, 1),
			strings.Replace(string(saved.Raw), `"slot":2`, `"slot":1`, 1),
			strings.Replace(string(saved.Raw), `"slot":2`, `"slot":9`, 1),
			strings.Replace(string(saved.Raw), `"gross":3600000`, `"gross":-1`, 1),
			strings.Replace(string(saved.Raw), `"target":10000000`, `"target":0`, 1),
			strings.Replace(string(saved.Raw), `"day":18`, `"day":99`, 1),
		} {
			fresh.post("/api/book", broken).fails(422, "invalid")
		}
		fresh.post("/api/book", strings.Repeat(" ", 8<<20+1)).fails(413, "too_large")
		fresh.get("/api/entries").wants("count", 0)
		fresh.post("/api/book", string(saved.Raw)).is(204)
		if os.Getenv("KEEP_BOOK") != "" {
			os.WriteFile(os.Getenv("KEEP_BOOK"), saved.Raw, 0o600)
		}
	})
}
