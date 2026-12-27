package device

import (
	_ "embed"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const Unknown = "An unknown device"

type mark struct{ sign, name string }

var browsers = []mark{
	{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"}, {"OPR/", "Opera"}, {"OPT/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"}, {"Vivaldi/", "Vivaldi"},
	{"DuckDuckGo/", "DuckDuckGo"}, {"UCBrowser/", "UC Browser"}, {"MiuiBrowser/", "Mi Browser"}, {"FxiOS/", "Firefox"}, {"Firefox/", "Firefox"},
	{"CriOS/", "Chrome"}, {"HeadlessChrome/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
}

var systems = []mark{
	{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "Chromebook"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"},
}

func first(agent string, marks []mark) string {
	for _, m := range marks {
		if strings.Contains(agent, m.sign) {
			return m.name
		}
	}
	return ""
}

func Name(agent string) string {
	browser, system := first(agent, browsers), first(agent, systems)
	switch {
	case browser != "" && system != "":
		return browser + " on " + system
	case browser+system != "":
		return browser + system
	}
	return Unknown
}

//go:embed countries.tsv
var table string

var countries = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(table) {
		code, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		out[code] = name
	}
	return out
})

func Place(h http.Header) string {
	country := countries()[strings.ToUpper(h.Get("X-Vercel-Ip-Country"))]
	if country == "" {
		return ""
	}
	city, err := url.PathUnescape(h.Get("X-Vercel-Ip-City"))
	city = strings.TrimSpace(city)
	if err != nil || city == "" || city == country || !utf8.ValidString(city) || utf8.RuneCountInString(city) > 80 || strings.ContainsFunc(city, unicode.IsControl) {
		return country
	}
	return city + ", " + country
}
