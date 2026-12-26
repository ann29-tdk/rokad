package statement

import (
	"strings"
	"unicode"
)

type Word struct {
	Text string `json:"text"`
	Slot int    `json:"slot"`
}

var dictionary = map[int]string{
	1: "rent,house rent,room rent,deposit,maintenance,electricity,light bill,mseb,msedcl,mahavitaran,water bill,gas cylinder,indane,hp gas,bharat gas,maid,plumber,electrician,furniture,laundry,society,pest control",
	2: "mess,dinner,lunch,breakfast,snacks,chai,tea,coffee,juice,milk,curd,paneer,vegetables,sabzi,fruits,eggs,bread,groceries,grocery,kirana,ration,dmart,d mart,bigbasket,blinkit,zepto,instamart,swiggy,zomato,dominos,pizza,burger,biryani,thali,samosa,vada pav,dosa,idli,hotel,restaurant,dhaba,canteen,cafe,bakery,sweets,ice cream,water bottle",
	3: "bus,train,irctc,auto,rickshaw,cab,taxi,ola,uber,rapido,petrol,diesel,fuel,metro,redbus,msrtc,st bus,flight,indigo,air india,toll,fastag,parking,bike service,ticket to,indian oil,hpcl,bpcl,cycle",
	4: "home,sent home,mummy,maa,mother,papa,father,bhai,brother,sister,didi,family,parents,gift,rakhi,wedding,shaadi",
	5: "recharge,mobile recharge,phone,jio,airtel,vi recharge,vodafone,bsnl,wifi,broadband,internet,act fibernet,icloud,google one,dth,tata play,postpaid,insurance,lic,bank charges,sms charges",
	6: "movie,film,cinema,pvr,inox,bookmyshow,netflix,prime video,hotstar,jiohotstar,spotify,youtube premium,cricket,turf,game,steam,party,trek,trip,museum,concert,kite",
	7: "medicine,medicines,doctor,clinic,hospital,pharmacy,chemist,medical,apollo,1mg,tata 1mg,pharmeasy,netmeds,dentist,eye test,spectacles,lenskart,blood test,gym,haircut,salon",
	8: "amazon,flipkart,myntra,ajio,meesho,nykaa,decathlon,croma,reliance digital,clothes,shirt,shoes,sweater,jacket,jeans,kurta,bag,headphones,charger,book,books,stationery,print,xerox,notebook,pen",
}

var Dictionary = func() []Word {
	var out []Word
	for slot := 1; slot <= 8; slot++ {
		for t := range strings.SplitSeq(dictionary[slot], ",") {
			out = append(out, Word{t, slot})
		}
	}
	return out
}()

func Normal(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			if gap && b.Len() > 0 {
				b.WriteByte(' ')
			}
			gap = false
			b.WriteRune(r)
			continue
		}
		gap = true
	}
	return b.String()
}

const longWord = 5

func Has(text, phrase string) bool {
	tokens, want := strings.Fields(text), strings.Fields(phrase)
	if len(want) == 0 {
		return false
	}
	for i := 0; i+len(want) <= len(tokens); i++ {
		hit := true
		for j, w := range want {
			t := tokens[i+j]
			if t != w && !(len(want) == 1 && len(w) >= longWord && strings.HasPrefix(t, w)) {
				hit = false
				break
			}
		}
		if hit {
			return true
		}
	}
	return false
}

func Match[T any](note string, words []T, read func(T) string) (best T, ok bool) {
	text := Normal(note)
	longest := 0
	for _, w := range words {
		phrase := read(w)
		if len(phrase) > longest && Has(text, phrase) {
			best, ok, longest = w, true, len(phrase)
		}
	}
	return best, ok
}
