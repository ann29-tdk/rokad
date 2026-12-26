package cal

import (
	"encoding/json"
	"testing"
	"time"
)

func date(s string) Date {
	d, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

func month(s string) Month {
	m, err := ParseMonth(s)
	if err != nil {
		panic(err)
	}
	return m
}

func TestMonthRange(t *testing.T) {
	for _, c := range []struct {
		month      string
		payday     int
		start, end string
		days       int
	}{
		{"2026-12", 1, "2026-12-01", "2026-12-31", 31},
		{"2027-02", 1, "2027-02-01", "2027-02-28", 28},
		{"2028-02", 1, "2028-02-01", "2028-02-29", 29},
		{"2026-12", 7, "2026-12-07", "2027-01-06", 31},
		{"2027-01", 28, "2027-01-28", "2027-02-27", 31},
		{"2027-02", 28, "2027-02-28", "2027-03-27", 28},
	} {
		m := month(c.month)
		if m.Start(c.payday).String() != c.start || m.End(c.payday).String() != c.end || m.Days(c.payday) != c.days {
			t.Errorf("%s from day %d is %s to %s, %d days", c.month, c.payday, m.Start(c.payday), m.End(c.payday), m.Days(c.payday))
		}
	}
}

func TestEveryDayBelongsToOneMonth(t *testing.T) {
	for payday := 1; payday <= 28; payday++ {
		for d := date("2026-01-01"); d.Before(date("2028-03-05")); d = d.Add(1) {
			m := MonthOf(d, payday)
			if d.Before(m.Start(payday)) || d.After(m.End(payday)) {
				t.Fatalf("%s with payday %d landed in %s", d, payday, m)
			}
		}
	}
}

func TestBillDay(t *testing.T) {
	for _, c := range []struct {
		month       string
		payday, day int
		want        string
	}{
		{"2026-12", 1, 18, "2026-12-18"}, {"2027-02", 1, 31, "2027-02-28"}, {"2028-02", 1, 30, "2028-02-29"},
		{"2026-12", 15, 5, "2027-01-05"}, {"2026-12", 15, 15, "2026-12-15"}, {"2027-01", 28, 31, "2027-01-31"}, {"2027-02", 28, 31, "2027-02-28"},
	} {
		if got := month(c.month).Day(c.payday, c.day).String(); got != c.want {
			t.Errorf("day %d of %s with payday %d is %s, want %s", c.day, c.month, c.payday, got, c.want)
		}
	}
	for payday := 1; payday <= 28; payday++ {
		for day := 1; day <= 31; day++ {
			for m := month("2026-01"); m.Before(month("2028-04")); m = m.Add(1) {
				if d := m.Day(payday, day); d.Before(m.Start(payday)) || d.After(m.End(payday)) {
					t.Fatalf("bill day %d of %s with payday %d fell on %s", day, m, payday, d)
				}
			}
		}
	}
}

func TestText(t *testing.T) {
	type both struct {
		D Date   `json:"d"`
		M Month  `json:"m"`
		N *Month `json:"n"`
	}
	in := both{D: date("2026-12-17"), M: month("2026-12")}
	raw, _ := json.Marshal(in)
	if string(raw) != `{"d":"2026-12-17","m":"2026-12","n":null}` {
		t.Fatalf("got %s", raw)
	}
	var out both
	if err := json.Unmarshal(raw, &out); err != nil || out != in {
		t.Fatalf("got %+v, %v", out, err)
	}
	for _, bad := range []string{"", "2026", "2026-13-01", "2026-02-30", "17-12-2026", "1969-01-01", "2201-01-01", "2026-12-17T00:00:00Z"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("date %q was accepted", bad)
		}
	}
	for _, bad := range []string{"", "2026-00", "2026-13", "2026-1", "12-2026", "2026-12-01"} {
		if _, err := ParseMonth(bad); err == nil {
			t.Errorf("month %q was accepted", bad)
		}
	}
	var d Date
	if d.Scan(12) == nil || d.Scan([]byte("2026-01-02")) != nil || d.String() != "2026-01-02" {
		t.Error("scan is wrong")
	}
}

func TestMonthSums(t *testing.T) {
	if got := month("2026-11").Add(3); got != (Month{2027, time.February}) {
		t.Errorf("got %s", got)
	}
	if got := month("2027-01").Add(-13).String(); got != "2025-12" {
		t.Errorf("got %s", got)
	}
	if n := month("2027-02").Since(month("2025-12")); n != 14 {
		t.Errorf("got %d", n)
	}
	if n := date("2028-03-01").Since(date("2028-02-01")); n != 29 {
		t.Errorf("got %d", n)
	}
}
