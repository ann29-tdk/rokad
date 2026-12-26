package statement

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const NoteMax = 120

var (
	ifsc    = regexp.MustCompile(`^[A-Z]{4}0[A-Z0-9]{6}$`)
	divider = regexp.MustCompile(`[/*|:]+|-+`)
	masked  = regexp.MustCompile(`(?i)^[0-9]*x{2,}[0-9]*$`)
)

var noise = set("upi,dr,cr,p2m,p2a,p2p,neft,rtgs,imps,pos,ecom,ach,nach,ecs,emandate,mandate,d,c,mb,ib,bil,inf,inft,mmt,vps,ips,me,txn,ref,no,to,by,transfer,payment,paid,pay,from,via,phone,ph,phonepe,paytm,gpay,bharatpe,intent,collect,upiintent,atw,atm,nwd,eaw,cash,wdl,withdrawal,debit,credit,card,visa,rupay,master,purchase,pur,order,na,null,fr,p,ybl,okhdfcbank,oksbi,okaxis,okicici")

var banks = set("hdfc,sbin,sbi,utib,yesb,icic,kkbk,punb,barb,cnrb,ubin,idib,mahb,bkid,ioba,ucba,cbin,fdrl,idfb,indb,ratn,airp,pytm,jiop,ici,axis,axl,ybs,hdfc bank,yes bank,yes bank ltd,axis bank,icici bank,state bank of india,state bank of i,kotak mahindra bank,punjab national bank,bank of baroda,bank of maharashtra,canara bank,union bank of india,idfc first bank,airtel payments bank,paytm payments bank,federal bank,indusind bank")

func set(list string) map[string]bool {
	m := map[string]bool{}
	for w := range strings.SplitSeq(list, ",") {
		m[w] = true
	}
	return m
}

func Tidy(raw string) string {
	raw = squeeze(raw)
	low := Normal(raw)
	if withdrawn(low) {
		return "Cash withdrawal"
	}
	if !coded(raw, low) {
		return clip(raw)
	}
	var kept []string
	for _, part := range divider.Split(raw, -1) {
		part = strings.TrimSpace(part)
		if local, _, ok := strings.Cut(part, "@"); ok {
			handle := strings.Trim(strings.TrimRight(local, "0123456789"), ". ")
			if len(kept) == 0 && letters(handle) >= 2 {
				return clip(proper(handle))
			}
			continue
		}
		if ifsc.MatchString(part) || banks[strings.ToLower(part)] {
			continue
		}
		var words []string
		for w := range strings.FieldsSeq(part) {
			if !noise[Normal(w)] && !masked.MatchString(w) && digitCount(w) < 5 {
				words = append(words, w)
			}
		}
		name := strings.Trim(strings.Join(words, " "), " .,")
		if letters(name) < 2 || (len(kept) > 0 && strings.EqualFold(kept[0], name)) {
			continue
		}
		kept = append(kept, proper(name))
		if len(kept) == 2 {
			break
		}
	}
	if len(kept) > 0 {
		return clip(strings.Join(kept, ", "))
	}
	return clip(raw)
}

func coded(raw, low string) bool {
	if strings.ContainsAny(raw, "/*@") || digitCount(raw) >= 8 {
		return true
	}
	first, _, _ := strings.Cut(low, " ")
	return oneOf(first, "upi", "neft", "imps", "rtgs", "pos", "ach", "ecom", "mmt", "vps")
}

func withdrawn(low string) bool {
	first, _, _ := strings.Cut(low, " ")
	return oneOf(first, "atw", "nwd", "eaw", "atm") || Has(low, "atm wdl") || Has(low, "cash withdrawal") || Has(low, "atm cash")
}

func method(raw string) string {
	low := Normal(raw)
	first, _, _ := strings.Cut(low, " ")
	switch {
	case withdrawn(low):
		return "cash"
	case Has(low, "upi"):
		return "upi"
	case oneOf(first, "pos", "ecom", "vps", "ips") || Has(low, "debit card") || Has(low, "credit card"):
		return "card"
	}
	return "bank"
}

func digitCount(s string) (n int) {
	for _, r := range s {
		if unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

func letters(s string) (n int) {
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

func proper(s string) string {
	if s != strings.ToUpper(s) && s != strings.ToLower(s) {
		return s
	}
	shout := s == strings.ToUpper(s)
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if shout && initials(w) {
			words[i] = strings.ToUpper(w)
			continue
		}
		r, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(words, " ")
}

func initials(word string) bool {
	return len(word) > 1 && len(word) < 7 && letters(word) > 1 && !strings.ContainsAny(word, "aeiouy") && !oneOf(word, "mr", "mrs", "ms", "dr", "st", "bros")
}

func clip(s string) string {
	if utf8.RuneCountInString(s) <= NoteMax {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:NoteMax]))
}
