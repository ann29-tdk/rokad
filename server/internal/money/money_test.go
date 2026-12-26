package money

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	good := map[string]Paise{
		"0": 0, "240": 24000, "240.5": 24050, "240.50": 24050, "1,23,456.78": 12345678, "₹1,200": 120000, "₹ 99.90": 9990,
		"Rs. 500": 50000, "rs500": 50000, "INR 10": 1000, "-350": -35000, "- 350.00": -35000, "₹-20": -2000, "(500.00)": -50000,
		"+75": 7500, " 12 ": 1200, ".5": 50, "8500.000": 850000, "1 200": 120000, "999999999": 99999999900,
	}
	for in, want := range good {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", " ", "-", ".", "₹", "abc", "12a", "1.234", "1.2.3", "1e5", "0x10", "1000000000", "99999999999999999999", "()", "--", "५०"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %d, want an error", in, got)
		}
	}
}

func TestPlain(t *testing.T) {
	for in, want := range map[Paise]string{0: "0.00", 5: "0.05", 50: "0.50", 850000: "8500.00", -2005: "-20.05", Max: "999999999.00"} {
		if got := in.Plain(); got != want {
			t.Errorf("%d.Plain() = %q, want %q", in, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"1,23,456.78", "₹ -5", "(10)", "", "1.005"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, err := Parse(s)
		if err != nil {
			return
		}
		if n > Max || n < -Max {
			t.Fatalf("Parse(%q) = %d is out of range", s, n)
		}
		again, err := Parse(n.Plain())
		if err != nil || again != n {
			t.Fatalf("Parse(%q) = %d but %q reads back as %d, %v", s, n, n.Plain(), again, err)
		}
		if strings.Count(n.Plain(), ".") != 1 {
			t.Fatalf("Plain gives %q", n.Plain())
		}
	})
}
