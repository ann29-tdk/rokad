package statement

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"rokad/internal/cal"
	"rokad/internal/money"
)

const (
	MaxRows    = 2000
	headerSpan = 60
)

var (
	ErrEmpty    = errors.New("this file is empty")
	ErrNoHeader = errors.New("no row with a date column and amount columns was found")
	ErrNoRows   = errors.New("the columns were found but no dated rows with amounts follow them")
	ErrTooLong  = errors.New("this file has more than 2,000 rows, export a shorter period")
)

type Row struct {
	Line     int
	Date     cal.Date
	Raw      string
	Note     string
	Amount   money.Paise
	In       bool
	PaidBy   string
	Category string
	Kind     string
}

type Skip struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

type Sheet struct {
	Rows  []Row
	Skips []Skip
}

type columns struct {
	date, note, debit, credit, amount, side, category, kind, paid int
}

func Read(data []byte) (Sheet, error) {
	text := decode(data)
	if strings.TrimSpace(text) == "" {
		return Sheet{}, ErrEmpty
	}
	var best Sheet
	failure := ErrNoHeader
	for _, comma := range []rune{',', '\t', ';', '|'} {
		sheet, err := readWith(text, comma)
		if errors.Is(err, ErrTooLong) {
			return Sheet{}, err
		}
		if errors.Is(err, ErrNoRows) {
			failure = err
		}
		if err == nil && len(sheet.Rows) > len(best.Rows) {
			best = sheet
		}
	}
	if len(best.Rows) == 0 {
		return Sheet{}, failure
	}
	return best, nil
}

func readWith(text string, comma rune) (Sheet, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = comma
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = comma != '\t'
	var sheet Sheet
	var cols columns
	found := false
	seen := 0
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		seen++
		if !found {
			if cols, found = header(record); !found && seen > headerSpan {
				return Sheet{}, ErrNoHeader
			}
			continue
		}
		line, _ := r.FieldPos(0)
		row, reason := cols.row(record)
		if reason != "" {
			if reason != blank {
				sheet.Skips = append(sheet.Skips, Skip{line, reason})
			}
			continue
		}
		row.Line = line
		sheet.Rows = append(sheet.Rows, row)
		if len(sheet.Rows) > MaxRows {
			return Sheet{}, ErrTooLong
		}
	}
	if !found {
		return Sheet{}, ErrNoHeader
	}
	if len(sheet.Rows) == 0 {
		return Sheet{}, ErrNoRows
	}
	return sheet, nil
}

func decode(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return wide(data[2:], func(a, b byte) uint16 { return uint16(a) | uint16(b)<<8 })
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return wide(data[2:], func(a, b byte) uint16 { return uint16(a)<<8 | uint16(b) })
	}
	data = bytes.ReplaceAll(data, []byte{0}, nil)
	if utf8.Valid(data) {
		return string(data)
	}
	runes := make([]rune, len(data))
	for i, b := range data {
		runes[i] = rune(b)
	}
	return string(runes)
}

func wide(data []byte, join func(a, b byte) uint16) string {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		units = append(units, join(data[i], data[i+1]))
	}
	return string(utf16.Decode(units))
}

func header(record []string) (columns, bool) {
	c := columns{-1, -1, -1, -1, -1, -1, -1, -1, -1}
	set := func(at *int, i int) {
		if *at < 0 {
			*at = i
		}
	}
	for i, cell := range record {
		h := Normal(cell)
		switch {
		case h == "":
		case strings.Contains(h, "balance"):
		case h == "category":
			set(&c.category, i)
		case h == "kind":
			set(&c.kind, i)
		case h == "paid by":
			set(&c.paid, i)
		case oneOf(h, "type", "dr cr", "cr dr", "debit credit", "credit debit", "transaction type", "txn type"):
			set(&c.side, i)
		case strings.HasPrefix(h, "value da"):
			if c.date < 0 {
				c.date = i
			}
		case h == "date" || strings.HasSuffix(h, " date") || strings.HasPrefix(h, "date "):
			if c.date < 0 || strings.HasPrefix(Normal(record[c.date]), "value") {
				c.date = i
			}
		case oneOf(h, "dr", "debit", "out") || has(h, "withdraw", "debit am", "dr am", "paid out", "money out"):
			set(&c.debit, i)
		case oneOf(h, "cr", "credit", "in") || has(h, "deposit", "credit am", "cr am", "paid in", "money in"):
			set(&c.credit, i)
		case strings.Contains(h, "amount"):
			set(&c.amount, i)
		case has(h, "narration", "description", "particular", "remark", "detail", "merchant", "payee") || h == "note":
			set(&c.note, i)
		}
	}
	split := c.debit >= 0 && c.credit >= 0
	return c, c.date >= 0 && (split || c.amount >= 0)
}

func oneOf(s string, options ...string) bool {
	for _, o := range options {
		if s == o {
			return true
		}
	}
	return false
}

func has(s string, parts ...string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

const blank = "blank"

func (c columns) row(record []string) (Row, string) {
	cell := func(i int) string {
		if i < 0 || i >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[i])
	}
	if strings.TrimSpace(strings.Join(record, "")) == "" {
		return Row{}, blank
	}
	date, ok := day(cell(c.date))
	if !ok {
		return Row{}, "no date"
	}
	row := Row{Date: date, Raw: squeeze(cell(c.note)), Category: cell(c.category), Kind: strings.ToLower(cell(c.kind))}
	switch {
	case c.debit >= 0 && c.credit >= 0:
		out, errOut := loose(cell(c.debit))
		in, errIn := loose(cell(c.credit))
		if errOut != nil || errIn != nil {
			return Row{}, "amount not readable"
		}
		net := in - out
		row.Amount, row.In = max(net, -net), net > 0
	default:
		text := cell(c.amount)
		side := Normal(cell(c.side))
		amount, tail, err := tagged(text)
		if err != nil {
			return Row{}, "amount not readable"
		}
		if side == "" {
			side = tail
		}
		row.In = amount > 0
		row.Amount = max(amount, -amount)
		switch {
		case oneOf(side, "dr", "debit", "d", "withdrawal", "sent", "paid"):
			row.In = false
		case oneOf(side, "cr", "credit", "c", "deposit", "received"):
			row.In = true
		}
	}
	if row.Amount == 0 {
		return Row{}, "no amount"
	}
	if row.Amount > money.Max {
		return Row{}, "amount too large"
	}
	row.Note = Tidy(row.Raw)
	row.PaidBy = method(row.Raw)
	if p := strings.ToLower(cell(c.paid)); oneOf(p, "upi", "cash", "card", "bank") {
		row.PaidBy = p
	}
	return row, ""
}

func loose(s string) (money.Paise, error) {
	if s == "" || strings.Trim(s, "-–. ") == "" {
		return 0, nil
	}
	n, _, err := tagged(s)
	return max(n, -n), err
}

func tagged(s string) (money.Paise, string, error) {
	low := strings.ToLower(strings.TrimSpace(s))
	tail := ""
	for _, t := range []string{"dr", "cr"} {
		if rest, ok := strings.CutSuffix(strings.TrimRight(low, ". )"), t); ok {
			low, tail = strings.TrimRight(rest, " (."), t
			break
		}
	}
	n, err := money.Parse(low)
	return n, tail, err
}

var layouts = []string{
	"02/01/2006", "02/01/06", "02-01-2006", "02-01-06", "2006-01-02", "2006/01/02", "02.01.2006",
	"02 Jan 2006", "02-Jan-2006", "02-Jan-06", "02 Jan 06", "02/Jan/2006", "02Jan2006", "02 January 2006",
	"Jan 02, 2006", "January 02, 2006", "2/1/2006", "2-1-2006", "2 Jan 2006", "Jan 2, 2006",
}

func day(s string) (cal.Date, bool) {
	s = squeeze(s)
	for range 2 {
		for _, l := range layouts {
			if t, err := time.Parse(l, s); err == nil && t.Year() >= 1990 && t.Year() <= 2200 {
				return cal.DateOf(t), true
			}
		}
		cut := strings.IndexAny(s, "T")
		if cut != 10 {
			cut = clock(s)
		}
		if cut <= 0 {
			break
		}
		s = strings.TrimRight(s[:cut], " ,")
	}
	return cal.Date{}, false
}

func clock(s string) int {
	colon := strings.Index(s, ":")
	if colon < 0 {
		return -1
	}
	return strings.LastIndex(s[:colon], " ")
}

func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }
