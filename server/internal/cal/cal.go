package cal

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"time"
)

var (
	ErrDate  = errors.New("use a date like 2026-12-01")
	ErrMonth = errors.New("use a month like 2026-12")
)

type Date struct {
	Y int
	M time.Month
	D int
}

type Month struct {
	Y int
	M time.Month
}

func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{y, m, d}
}

func NewDate(y int, m time.Month, d int) Date {
	return DateOf(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
}

func ParseDate(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < 1970 || t.Year() > 2200 {
		return Date{}, ErrDate
	}
	return DateOf(t), nil
}

func ParseMonth(s string) (Month, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil || t.Year() < 1970 || t.Year() > 2200 {
		return Month{}, ErrMonth
	}
	return Month{t.Year(), t.Month()}, nil
}

func (d Date) Time() time.Time { return time.Date(d.Y, d.M, d.D, 0, 0, 0, 0, time.UTC) }

func (d Date) Add(days int) Date { return NewDate(d.Y, d.M, d.D+days) }

func (d Date) Since(o Date) int { return int(d.Time().Sub(o.Time()) / (24 * time.Hour)) }

func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }

func (d Date) After(o Date) bool { return d.Time().After(o.Time()) }

func (d Date) Zero() bool { return d == Date{} }

func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Y, d.M, d.D) }

func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

func (d *Date) UnmarshalText(b []byte) (err error) {
	*d, err = ParseDate(string(b))
	return err
}

func (d Date) Value() (driver.Value, error) { return d.String(), nil }

func (d *Date) Scan(v any) error {
	s, err := text(v)
	if err != nil {
		return err
	}
	return d.UnmarshalText([]byte(s))
}

func (m Month) Add(n int) Month {
	t := time.Date(m.Y, m.M+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	return Month{t.Year(), t.Month()}
}

func (m Month) Since(o Month) int { return (m.Y-o.Y)*12 + int(m.M) - int(o.M) }

func (m Month) Before(o Month) bool { return m.Since(o) < 0 }

func (m Month) After(o Month) bool { return m.Since(o) > 0 }

func (m Month) Zero() bool { return m == Month{} }

func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Y, m.M) }

func (m Month) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

func (m *Month) UnmarshalText(b []byte) (err error) {
	*m, err = ParseMonth(string(b))
	return err
}

func (m Month) Value() (driver.Value, error) { return m.String(), nil }

func (m *Month) Scan(v any) error {
	s, err := text(v)
	if err != nil {
		return err
	}
	return m.UnmarshalText([]byte(s))
}

func (m Month) Start(payday int) Date { return Date{m.Y, m.M, payday} }

func (m Month) End(payday int) Date { return m.Add(1).Start(payday).Add(-1) }

func (m Month) Days(payday int) int { return m.Add(1).Start(payday).Since(m.Start(payday)) }

func MonthOf(d Date, payday int) Month {
	m := Month{d.Y, d.M}
	if d.D < payday {
		return m.Add(-1)
	}
	return m
}

func (m Month) Day(payday, day int) Date {
	d := m.clamp(day)
	if d.Before(m.Start(payday)) {
		return m.Add(1).clamp(day)
	}
	return d
}

func (m Month) clamp(day int) Date {
	last := NewDate(m.Y, m.M+1, 0).D
	return Date{m.Y, m.M, min(day, last)}
}

func text(v any) (string, error) {
	switch s := v.(type) {
	case string:
		return s, nil
	case []byte:
		return string(s), nil
	}
	return "", fmt.Errorf("cannot read %T as a date", v)
}
