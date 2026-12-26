package book

import (
	"time"

	"rokad/internal/cal"
	"rokad/internal/money"
)

type Salary struct {
	Gross      money.Paise `json:"gross"`
	PF         money.Paise `json:"pf"`
	Tax        money.Paise `json:"tax"`
	Other      money.Paise `json:"other"`
	EmployerPF money.Paise `json:"employer_pf"`
	InHand     money.Paise `json:"in_hand"`
	Source     string      `json:"source"`
	From       *cal.Month  `json:"from"`
}

func SalaryIn(slips []Slip, m cal.Month) Salary {
	var found *Slip
	for i := range slips {
		s := &slips[i]
		if s.Once {
			if s.Month == m {
				found = s
				break
			}
			continue
		}
		if s.Month.After(m) {
			continue
		}
		if found == nil || s.Month.After(found.Month) {
			found = s
		}
	}
	if found == nil {
		return Salary{Source: "none"}
	}
	tax := found.Tax
	if m.M == time.February {
		tax = found.TaxFeb
	}
	source := "slip"
	if found.Once {
		source = "once"
	}
	from := found.Month
	return Salary{
		Gross: found.Gross, PF: found.PF, Tax: tax, Other: found.Other, EmployerPF: found.EmployerPF,
		InHand: max(0, found.Gross-found.PF-tax-found.Other), Source: source, From: &from,
	}
}
