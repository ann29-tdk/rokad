package device

import (
	"net/http"
	"testing"
)

func TestName(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36":                                            "Chrome on Windows",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36 Edg/149.0.0.0":                              "Edge on Windows",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Mobile Safari/537.36":                                            "Chrome on Android",
		"Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/29.0 Chrome/136.0.0.0 Mobile Safari/537.36":         "Samsung Internet on Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1":                    "Safari on iPhone",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/149.0.7100.20 Mobile/15E148 Safari/604.1":             "Chrome on iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15":                                      "Safari on Mac",
		"Mozilla/5.0 (X11; Linux x86_64; rv:150.0) Gecko/20100101 Firefox/150.0":                                                                                     "Firefox on Linux",
		"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36":                                             "Chrome on Chromebook",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36 OPR/120.0.0.0":                              "Opera on Windows",
		"Mozilla/5.0 (iPad; CPU OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/150.0 Mobile/15E148 Safari/605.1.15":                           "Firefox on iPad",
		"Mozilla/5.0 (Linux; Android 13; M2101K6G) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/112.0 Mobile Safari/537.36 XiaoMi/MiuiBrowser/14.4.0-g": "Mi Browser on Android",
		"curl/8.9.1": Unknown, "": Unknown, "SomeBot (Linux)": "Linux",
	} {
		if got := Name(agent); got != want {
			t.Errorf("%q is called %q, want %q", agent, got, want)
		}
	}
}

func TestPlace(t *testing.T) {
	for _, c := range []struct{ city, country, want string }{
		{"Ranchi", "IN", "Ranchi, India"},
		{"New%20Delhi", "in", "New Delhi, India"},
		{"S%C3%A3o%20Paulo", "BR", "São Paulo, Brazil"},
		{"Singapore", "SG", "Singapore"},
		{"", "IN", "India"},
		{"Ranchi", "", ""},
		{"Ranchi", "XX", ""},
		{"%zz", "IN", "India"},
		{"%FF%FE", "IN", "India"},
		{"a%0Ab", "IN", "India"},
	} {
		h := http.Header{}
		h.Set("X-Vercel-Ip-City", c.city)
		h.Set("X-Vercel-Ip-Country", c.country)
		if got := Place(h); got != c.want {
			t.Errorf("%q in %q is %q, want %q", c.city, c.country, got, c.want)
		}
	}
	if n := len(countries()); n < 245 {
		t.Errorf("only %d countries are known", n)
	}
}
