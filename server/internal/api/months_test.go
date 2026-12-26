package api

import (
	"fmt"
	"regexp"
	"testing"
)

var ids = regexp.MustCompile(`"(id|category_id|goal_id|bill_id|entry_id)":"[a-z0-9]{26}"|"created_at":\d+`)

func anonymous(raw []byte) []byte { return ids.ReplaceAll(raw, []byte(`"$1"`)) }

func TestMonthAgreesWithEntries(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		c.post("/api/sample", nil).is(201)
		for _, month := range []string{"2026-07", "2026-08", "2026-09", "2026-10", "2026-11", "2026-12"} {
			m, e := c.get("/api/months/"+month), c.get("/api/entries?limit=500&month="+month)
			spent, daily := 0, 0
			for i := range m.size("categories") {
				spent += m.num(fmt.Sprintf("categories.%d.spent", i))
			}
			for i := range m.size("daily") {
				if m.str(fmt.Sprintf("daily.%d.kind", i)) == "spend" {
					daily += m.num(fmt.Sprintf("daily.%d.amount", i))
				}
			}
			if m.num("spent") != e.num("out") || spent != e.num("out") || daily != e.num("out") || m.num("count") != e.num("count") {
				t.Errorf("%s: month says %d, categories %d, days %d, entries %d", month, m.num("spent"), spent, daily, e.num("out"))
			}
			if m.num("available")-m.num("spent")-m.num("saved")-m.num("due") != m.num("left") {
				t.Errorf("%s does not add up: %s", month, m.Raw)
			}
			if got := e.num("entries.0.left_after"); got != m.num("left")+m.num("due") {
				t.Errorf("%s: passbook ends at %d, month at %d", month, got, m.num("left")+m.num("due"))
			}
		}
		y := c.get("/api/years/2026")
		total := 0
		for i := range 12 {
			total += y.num(fmt.Sprintf("months.%d.spent", i))
		}
		if total != y.num("spent") || y.num("in_hand")+y.num("extra")-y.num("spent")-y.num("saved") != y.num("left") {
			t.Errorf("the year does not add up: %s", y.Raw)
		}
	})
}

func TestMonthPaths(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		for _, path := range []string{"/api/months/now", "/api/months/2026-13", "/api/months/2026-1", "/api/months/0000-01", "/api/years/abc", "/api/years/1", "/api/years/99999"} {
			c.send("GET", path, nil).fails(404, "not_found")
		}
		if n := c.get("/api/years/2026").wants("start", "2026-04-01", "end", "2027-03-31").size("months"); n != 12 {
			t.Errorf("the year has %d months", n)
		}
	})
}

func TestPaydayMovesTheMonth(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.salary("2026-12", 36000, 1800)
		c.spend(100, "2026-12-06", "Before payday", nil)
		c.spend(200, "2026-12-07", "On payday", nil)
		c.post("/api/bills", object2{"name": "Rent", "amount": 850000, "day": 3, "auto": true}).is(201)
		c.get("/api/months/2026-12").wants("spent", 10000+20000+850000, "start", "2026-12-01")
		c.send("PATCH", "/api/me", object2{"payday": 7}).is(200)
		c.get("/api/months/2026-12").wants("start", "2026-12-07", "end", "2027-01-06", "spent", 20000, "days", 31, "day", 11, "days_left", 21)
		c.get("/api/months/2026-11").wants("spent", 10000+850000, "phase", "past")
	})
}

func TestTodayFollowsIndia(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		l.clock.set("2026-12-31")
		l.clock.add(12*3600*1e9 + 29*60*1e9)
		c.get("/api/start").wants("today", "2026-12-31")
		l.clock.add(60 * 1e9)
		c.get("/api/start").wants("today", "2027-01-01")
	})
}
