package money

import (
	"errors"
	"strconv"
	"strings"
)

type Paise int64

const Max Paise = 999_999_999_00

var ErrFormat = errors.New("not an amount")

var prefixes = []string{"₹", "inr", "rs.", "rs"}

func Parse(s string) (Paise, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	negative := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		negative = true
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	s, negative = sign(s, negative)
	for _, p := range prefixes {
		if rest, ok := strings.CutPrefix(s, p); ok {
			s = strings.TrimSpace(rest)
			break
		}
	}
	s, negative = sign(s, negative)
	whole, fraction, dotted := strings.Cut(s, ".")
	whole = strings.NewReplacer(",", "", " ", "", "\u00a0", "").Replace(whole)
	if whole == "" && (!dotted || fraction == "") {
		return 0, ErrFormat
	}
	if whole == "" {
		whole = "0"
	}
	if !digits(whole) || !digits(fraction) || (dotted && fraction == "" && whole == "0") {
		return 0, ErrFormat
	}
	switch {
	case len(fraction) > 2 && strings.Trim(fraction[2:], "0") != "":
		return 0, ErrFormat
	case len(fraction) > 2:
		fraction = fraction[:2]
	case len(fraction) == 1:
		fraction += "0"
	case len(fraction) == 0:
		fraction = "00"
	}
	n, err := strconv.ParseInt(whole+fraction, 10, 64)
	if err != nil || Paise(n) > Max {
		return 0, ErrFormat
	}
	if negative {
		n = -n
	}
	return Paise(n), nil
}

func sign(s string, negative bool) (string, bool) {
	switch {
	case strings.HasPrefix(s, "-"):
		return strings.TrimSpace(s[1:]), !negative
	case strings.HasPrefix(s, "+"):
		return strings.TrimSpace(s[1:]), negative
	}
	return s, negative
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (p Paise) Plain() string {
	n := int64(p)
	prefix := ""
	if n < 0 {
		prefix = "-"
		n = -n
	}
	paise := strconv.FormatInt(n%100, 10)
	if len(paise) == 1 {
		paise = "0" + paise
	}
	return prefix + strconv.FormatInt(n/100, 10) + "." + paise
}
