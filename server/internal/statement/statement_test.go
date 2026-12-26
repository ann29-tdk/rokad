package statement

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"rokad/internal/money"
)

const hdfc = `HDFC BANK Ltd.,,,,,,
Statement of account,,,,,,
From : 01/12/2026 To : 17/12/2026,,,,,,

Date,Narration,Chq./Ref.No.,Value Dt,Withdrawal Amt.,Deposit Amt.,Closing Balance
********,**********,**********,********,********,********,********
01/12/26,NEFT CR-SBIN0001234-SUNRISE COLLEGE TRUST-ASHA-SBINN52026120112345,SBINN5202612,01/12/26,,"34,000.00","36,420.50"
01/12/26,IMPS-634512345678-SURESH PATIL-SBIN-XXXXXXX1234-DECEMBER RENT,0000634512345678,01/12/26,"8,500.00",,"27,920.50"
03/12/26,UPI-SWIGGY-SWIGGYSTORES@ICICI-ICIC0DC0099-634611111111-PAYMENT FROM PHONE,0000634611111111,03/12/26,264.00,,"27,656.50"
05/12/26,ATW-416021XXXXXX1234-S1ANMU12-SATARA,0000000004321,05/12/26,"2,000.00",,"25,656.50"
09/12/26,POS 416021XXXXXX1234 DMART SATARA,0000634700000001,09/12/26,"1,140.00",,"24,516.50"

STATEMENT SUMMARY :-,,,,,,
Opening Balance,Dr Count,Cr Count,Debits,Credits,Closing Bal,
`

const sbi = "Account Name\t:\tMr. ASHOK\r\nTxn Date\tValue Date\tDescription\tRef No./Cheque No.\t        Debit\tCredit\tBalance\r\n" +
	"2 Dec 2026\t2 Dec 2026\tTO TRANSFER-UPI/DR/634512345678/RAVI KUM/YESB/ravi.k@ybl/lunch--\t123\t180.00\t \t22,000.00\r\n" +
	"4 Dec 2026\t4 Dec 2026\tBY TRANSFER-UPI/CR/634512345679/PRIYA S/HDFC/priya@okhdfc/share--\t124\t \t450.00\t22,450.00\r\n"

const icici = `"S No.","Value Date","Transaction Date","Cheque Number","Transaction Remarks","Withdrawal Amount (INR )","Deposit Amount (INR )","Balance (INR )"
"1","03/12/2026","02/12/2026","-","UPI/634512345678/Payment from Ph/swiggy@ybl/YES BANK/ICIabcd","320.0","0.0","9680.0"
"2","04/12/2026","04/12/2026","-","BIL/INFT/000123/NEFT/Exam duty","0.0","1200.0","10880.0"
`

const axis = `Tran Date;CHQNO;PARTICULARS;DR;CR;BAL;SOL
05-12-2026;-;UPI/P2M/634512345678/BLINKIT /Payment fr/AXIS BANK;412.50;;1000.00;123
06-12-2026;-;ECOM PUR/AMAZON/MUMBAI/061226;899;;101.00;123
`

const app = `Date,Transaction Details,Type,Amount
"Dec 05, 2026 09:12 PM",Paid to Sharma Tea Stall,DEBIT,₹40
"Dec 06, 2026",Received from Aman,CREDIT,₹500
2026-12-07T10:20:30,Paid to IRCTC,DEBIT,"₹1,865"
`

func rows(t *testing.T, text string) []Row {
	t.Helper()
	s, err := Read([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return s.Rows
}

func show(r Row) string {
	side := "out"
	if r.In {
		side = "in"
	}
	return fmt.Sprintf("%s %s %s %s [%s]", r.Date, side, r.Amount.Plain(), r.PaidBy, r.Note)
}

func TestBanks(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"hdfc": {hdfc, []string{
			"2026-12-01 in 34000.00 bank [Sunrise College Trust, Asha]",
			"2026-12-01 out 8500.00 bank [Suresh Patil, December Rent]",
			"2026-12-03 out 264.00 upi [Swiggy]",
			"2026-12-05 out 2000.00 cash [Cash withdrawal]",
			"2026-12-09 out 1140.00 card [Dmart Satara]",
		}},
		"sbi": {sbi, []string{
			"2026-12-02 out 180.00 upi [Ravi Kum, Lunch]",
			"2026-12-04 in 450.00 upi [Priya S, Share]",
		}},
		"icici": {icici, []string{
			"2026-12-02 out 320.00 upi [Swiggy]",
			"2026-12-04 in 1200.00 bank [Exam duty]",
		}},
		"axis": {axis, []string{
			"2026-12-05 out 412.50 upi [Blinkit]",
			"2026-12-06 out 899.00 card [Amazon, Mumbai]",
		}},
		"app": {app, []string{
			"2026-12-05 out 40.00 bank [Paid to Sharma Tea Stall]",
			"2026-12-06 in 500.00 bank [Received from Aman]",
			"2026-12-07 out 1865.00 bank [Paid to IRCTC]",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			got := rows(t, c.text)
			if len(got) != len(c.want) {
				t.Fatalf("got %d rows, want %d: %v", len(got), len(c.want), got)
			}
			for i, w := range c.want {
				if s := show(got[i]); s != w {
					t.Errorf("row %d is %s, want %s", i, s, w)
				}
			}
		})
	}
}

func TestSkipsAreExplained(t *testing.T) {
	s, err := Read([]byte("Date,Narration,Debit,Credit\n01/12/2026,ok,10,\nOpening Balance,,,\n02/12/2026,nothing,,\n03/12/2026,odd,abc,\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rows) != 1 || fmt.Sprint(s.Skips) != "[{3 no date} {4 no amount} {5 amount not readable}]" {
		t.Fatalf("got %v and %v", s.Rows, s.Skips)
	}
}

func TestTaggedAndSignedAmounts(t *testing.T) {
	got := rows(t, "Date,Particulars,Amount\n01/12/2026,a,500.00 Dr\n01/12/2026,b,750.00Cr\n01/12/2026,c,-20\n01/12/2026,d,\"1,000\"\n")
	want := "false false:50000 true:75000 false:2000 true:100000"
	text := "false"
	for _, r := range got {
		text += fmt.Sprintf(" %v:%d", r.In, r.Amount)
	}
	if text != want {
		t.Fatalf("got %s, want %s", text, want)
	}
}

func TestEncodings(t *testing.T) {
	text := "Date,Narration,Debit,Credit\r\n01/12/2026,Café चाय,10,\r\n"
	units := utf16.Encode([]rune(text))
	little, big := []byte{0xFF, 0xFE}, []byte{0xFE, 0xFF}
	for _, u := range units {
		little = append(little, byte(u), byte(u>>8))
		big = append(big, byte(u>>8), byte(u))
	}
	for name, data := range map[string][]byte{"plain": []byte(text), "marked": append([]byte{0xEF, 0xBB, 0xBF}, text...), "little": little, "big": big} {
		s, err := Read(data)
		if err != nil || len(s.Rows) != 1 || s.Rows[0].Note != "Café चाय" {
			t.Errorf("%s: got %+v, %v", name, s.Rows, err)
		}
	}
	s, err := Read([]byte("Date,Narration,Debit,Credit\n01/12/2026,Caf\xe9,10,\n"))
	if err != nil || s.Rows[0].Note != "Café" {
		t.Errorf("latin: got %+v, %v", s.Rows, err)
	}
}

func TestRefusals(t *testing.T) {
	long := "Date,Narration,Debit,Credit\n" + strings.Repeat("01/12/2026,x,1,\n", MaxRows+1)
	for text, want := range map[string]error{"": ErrEmpty, " \n ": ErrEmpty, "hello": ErrNoHeader, "a,b\n1,2\n": ErrNoHeader, "Date,Narration,Debit,Credit\n": ErrNoRows, "%PDF-1.7 binary": ErrNoHeader, long: ErrTooLong} {
		if _, err := Read([]byte(text)); !errors.Is(err, want) {
			t.Errorf("%.20q: got %v, want %v", text, err, want)
		}
	}
}

func TestGuessFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../../fixtures/guess.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Note string
		Word *string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got, ok := Match(c.Note, Dictionary, func(w Word) string { return w.Text })
		if ok != (c.Word != nil) || ok && got.Text != *c.Word {
			t.Errorf("%q matched %q", c.Note, got.Text)
		}
	}
}

func TestTidyNames(t *testing.T) {
	for raw, want := range map[string]string{
		"UPI-MSRTC SATARA-MSRTC@SBI-SBIN0000454-612345678902-TICKET":           "MSRTC Satara, Ticket",
		"UPI-DR S K PATIL-DRPATIL@OKAXIS-UTIB0000001-612345678902-PAYMENT":     "S K Patil",
		"UPI-BSNL RECHARGE-BSNL@ICICI-ICIC0000001-612345678902-UPI":            "BSNL Recharge",
		"UPI-GYM AND SPA-GYM@OKSBI-SBIN0000454-612345678902-UPI":               "Gym And Spa",
		"UPI/612345678901/swiggy/swiggy@ybl/YES BANK LTD":                      "Swiggy",
		"NEFT*HDFC0000001*N123*Acme Corp Pvt Ltd":                              "Acme Corp Pvt Ltd",
		"ATM WDL 12345678 SATARA":                                              "Cash withdrawal",
		"Lunch with friends":                                                   "Lunch with friends",
		"POS 416021XXXXXX1234 DMART PUNE":                                      "Dmart Pune",
		"UPI-KIRANA-9876543210@YBL-YESB0YBLUPI-612345678902-MONTHLY GROCERIES": "Kirana, Monthly Groceries",
	} {
		if got := Tidy(raw); got != want {
			t.Errorf("%q became %q, want %q", raw, got, want)
		}
	}
}

func TestDictionary(t *testing.T) {
	seen := map[string]int{}
	for _, w := range Dictionary {
		if Normal(w.Text) != w.Text || w.Text == "" {
			t.Errorf("%q is not in its plain form", w.Text)
		}
		if at, ok := seen[w.Text]; ok {
			t.Errorf("%q is in %d and %d", w.Text, at, w.Slot)
		}
		seen[w.Text] = w.Slot
	}
}

func FuzzRead(f *testing.F) {
	for _, s := range []string{hdfc, sbi, icici, axis, app} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Read(data)
		if err != nil {
			return
		}
		if len(s.Rows) == 0 || len(s.Rows) > MaxRows {
			t.Fatalf("%d rows without an error", len(s.Rows))
		}
		for _, r := range s.Rows {
			if r.Amount <= 0 || r.Amount > money.Max || r.Date.Y < 1990 || len([]rune(r.Note)) > NoteMax {
				t.Fatalf("bad row %+v", r)
			}
		}
	})
}

func FuzzTidy(f *testing.F) {
	f.Add("UPI-SWIGGY-SWIGGY@YBL-123456789012-PAY")
	f.Add("NEFT CR-SBIN0001234-X-Y")
	f.Fuzz(func(t *testing.T, s string) {
		if n := len([]rune(Tidy(s))); n > NoteMax {
			t.Fatalf("note is %d letters", n)
		}
	})
}
