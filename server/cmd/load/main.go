package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"os"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

type result struct {
	name string
	took time.Duration
	ok   bool
}

type person struct {
	base    string
	address string
	client  *http.Client
	today   string
	results []result
}

func (p *person) call(name, method, path string, body any) []byte {
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, p.base+path, reader)
	if err != nil {
		panic(err)
	}
	req.Header.Set("X-Forwarded-For", p.address)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	start := time.Now()
	res, err := p.client.Do(req)
	if err != nil {
		p.results = append(p.results, result{name, time.Since(start), false})
		return nil
	}
	defer res.Body.Close()
	reply, err := io.ReadAll(res.Body)
	p.results = append(p.results, result{name, time.Since(start), err == nil && res.StatusCode < 400})
	return reply
}

func (p *person) live(until time.Time) {
	p.call("open a sample book", "POST", "/api/sample", nil)
	var start struct{ Today string }
	json.Unmarshal(p.call("start", "GET", "/api/start", nil), &start)
	p.today = start.Today
	if p.today == "" {
		return
	}
	month := p.today[:7]
	for time.Now().Before(until) {
		switch n := rand.IntN(100); {
		case n < 45:
			p.call("month", "GET", "/api/months/"+month, nil)
		case n < 65:
			p.call("entries", "GET", "/api/entries?month="+month+"&limit=500", nil)
		case n < 72:
			p.call("year", "GET", "/api/years/"+p.today[:4], nil)
		case n < 78:
			p.call("goals", "GET", "/api/goals", nil)
		case n < 97:
			p.call("add an entry", "POST", "/api/entries", map[string]any{"kind": "spend", "amount": 1000 + rand.IntN(50000), "note": "Chai", "date": p.today, "paid_by": "upi"})
		default:
			p.call("download", "GET", "/api/entries.csv", nil)
		}
		time.Sleep(time.Duration(rand.IntN(40)) * time.Millisecond)
	}
}

func main() {
	base := flag.String("url", "http://localhost:8080", "server to load, started with TRUSTED_HOPS=1 and PER_MINUTE=100000")
	people := flag.Int("people", 50, "people using it at once")
	span := flag.Duration("for", 20*time.Second, "how long to keep going")
	flag.Parse()

	shared := &http.Transport{MaxIdleConnsPerHost: *people, MaxConnsPerHost: 0}
	crowd := make([]*person, *people)
	var wait sync.WaitGroup
	begun := time.Now()
	until := begun.Add(*span)
	for i := range crowd {
		jar, _ := cookiejar.New(nil)
		p := &person{base: strings.TrimRight(*base, "/"), address: fmt.Sprintf("10.9.%d.%d", i/250, i%250+1), client: &http.Client{Jar: jar, Transport: shared, Timeout: 30 * time.Second}}
		crowd[i] = p
		wait.Go(func() { p.live(until) })
	}
	wait.Wait()
	took := time.Since(begun)

	times := map[string][]time.Duration{}
	bad, all := 0, 0
	for _, p := range crowd {
		for _, r := range p.results {
			all++
			if !r.ok {
				bad++
			}
			times[r.name] = append(times[r.name], r.took)
			times["everything"] = append(times["everything"], r.took)
		}
	}
	names := make([]string, 0, len(times))
	for n := range times {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int { return len(times[b]) - len(times[a]) })
	out := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', tabwriter.AlignRight)
	fmt.Fprintln(out, "request\tcount\thalf within\t95 of 100 within\t99 of 100 within\tslowest\t")
	for _, n := range names {
		d := times[n]
		slices.Sort(d)
		at := func(share float64) time.Duration {
			return d[min(len(d)-1, int(share*float64(len(d))))].Round(100 * time.Microsecond)
		}
		fmt.Fprintf(out, "%s\t%d\t%v\t%v\t%v\t%v\t\n", n, len(d), at(.5), at(.95), at(.99), d[len(d)-1].Round(100*time.Microsecond))
	}
	out.Flush()
	fmt.Printf("%d people, %.0f requests a second, %d failed of %d\n", *people, float64(all)/took.Seconds(), bad, all)
	if bad > 0 {
		os.Exit(1)
	}
}
