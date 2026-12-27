package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"rokad/internal/auth"
	"rokad/internal/cal"
	"rokad/internal/mail"
	"rokad/internal/store"
)

type object2 = map[string]any

type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func (c *clock) set(day string) {
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" 11:30", india)
	if err != nil {
		panic(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = t
}

type mailbox struct {
	mu      sync.Mutex
	letters []mail.Message
	broken  bool
}

func (m *mailbox) Send(_ context.Context, letter mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broken {
		return errors.New("no route to mail server")
	}
	m.letters = append(m.letters, letter)
	return nil
}

func (m *mailbox) all() []mail.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.letters)
}

func (m *mailbox) fail(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.broken = on
}

var india = time.FixedZone("IST", 5*3600+1800)

type lab struct {
	t     *testing.T
	app   *Server
	clock *clock
	mail  *mailbox
	http  *httptest.Server
	kind  string
}

var hits = struct {
	sync.Mutex
	codes map[string]map[string]bool
}{codes: map[string]map[string]bool{}}

var contract = func() object2 {
	raw, err := json.Marshal(Describe("test"))
	if err != nil {
		panic(err)
	}
	var doc object2
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	return doc
}()

func TestMain(m *testing.M) {
	auth.Rounds = 2
	code := m.Run()
	if code == 0 && os.Getenv("ROUTE_COVERAGE") != "off" && !filtered() {
		code = routeCoverage()
	}
	os.Exit(code)
}

func filtered() bool {
	return slices.ContainsFunc(os.Args, func(a string) bool {
		name, value, _ := strings.Cut(a, "=")
		return (name == "-test.run" || name == "-test.fuzz" || name == "-test.list") && value != "" && value != "^$"
	})
}

func routeCoverage() int {
	missing := 0
	total := 0
	for _, r := range Routes() {
		for _, want := range append([]string{"ok"}, r.allCodes()...) {
			total++
			if !hits.codes[r.Pattern()][want] {
				fmt.Printf("not tested: %s answers %s\n", r.Pattern(), want)
				missing++
			}
		}
	}
	fmt.Printf("route coverage: %d routes, %d of %d documented answers tested\n", len(Routes()), total-missing, total)
	return min(missing, 1)
}

func each(t *testing.T, do func(t *testing.T, l *lab), tweaks ...func(*Config)) {
	t.Helper()
	for kind, open := range databases(t) {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			do(t, newLab(t, kind, open(t), tweaks...))
		})
	}
}

func newLab(t *testing.T, kind string, st *store.Store, tweaks ...func(*Config)) *lab {
	t.Helper()
	l := &lab{t: t, clock: &clock{}, mail: &mailbox{}, kind: kind}
	l.clock.set("2026-12-17")
	st.Now = l.clock.Now
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Signups: true, Samples: true, VerifyEmail: true, Mail: l.mail, Places: true, Zone: india, Now: l.clock.Now, Version: "test", PerMinute: 100000}
	for _, tweak := range tweaks {
		tweak(&cfg)
	}
	app, err := New(st, cfg)
	if err != nil {
		t.Fatal(err)
	}
	app.seen = l.record
	l.app = app
	l.http = httptest.NewServer(app)
	t.Cleanup(func() {
		l.http.Close()
		l.app.Wait()
	})
	return l
}

func (l *lab) restart() {
	l.t.Helper()
	l.http.Close()
	l.app.Wait()
	app, err := New(l.app.store, l.app.cfg)
	if err != nil {
		l.t.Fatal(err)
	}
	app.seen = l.record
	l.app = app
	l.http = httptest.NewServer(app)
}

func (l *lab) record(pattern string, status int, body []byte) {
	var route Route
	for _, r := range l.app.routes {
		if r.Pattern() == pattern {
			route = r
		}
	}
	code := "ok"
	if status != route.Status {
		var e errorBody
		if err := json.Unmarshal(plain(body), &e); err != nil || e.Error == nil {
			l.t.Errorf("%s answered %d with %q", pattern, status, body)
			return
		}
		code = e.Error.Code
		if want := statusOf()[code]; want != status {
			l.t.Errorf("%s answered %s with %d, documented as %d", pattern, code, status, want)
		}
		if !slices.Contains(route.allCodes(), code) && !slices.Contains([]string{"too_many", "server_error"}, code) {
			l.t.Errorf("%s answered %s, which is not documented", pattern, code)
		}
	}
	if len(body) > 0 && route.Out != fileType {
		l.conforms(route, status, plain(body))
	}
	hits.Lock()
	defer hits.Unlock()
	if hits.codes[pattern] == nil {
		hits.codes[pattern] = map[string]bool{}
	}
	hits.codes[pattern][code] = true
}

func (l *lab) conforms(route Route, status int, body []byte) {
	answers := contract["paths"].(object2)[route.Path].(object2)[strings.ToLower(route.Method)].(object2)["responses"].(object2)
	answer, ok := answers[strconv.Itoa(status)].(object2)
	if !ok {
		return
	}
	content, ok := answer["content"].(object2)
	if !ok {
		l.t.Errorf("%s sent a body with %d", route.Pattern(), status)
		return
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		l.t.Errorf("%s sent broken JSON: %v", route.Pattern(), err)
		return
	}
	if err := fits(content[jsonType].(object2)["schema"].(object2), v, "$"); err != nil {
		l.t.Errorf("%s does not match its description: %v", route.Pattern(), err)
	}
}

func fits(schema object2, v any, at string) error {
	if ref, ok := schema["$ref"].(string); ok {
		return fits(contract["components"].(object2)["schemas"].(object2)[strings.TrimPrefix(ref, "#/components/schemas/")].(object2), v, at)
	}
	if options, ok := schema["anyOf"].([]any); ok {
		var last error
		for _, o := range options {
			if last = fits(o.(object2), v, at); last == nil {
				return nil
			}
		}
		return last
	}
	kinds := []any{schema["type"]}
	if many, ok := schema["type"].([]any); ok {
		kinds = many
	}
	if schema["type"] == nil {
		return nil
	}
	kind := "null"
	switch x := v.(type) {
	case string:
		kind = "string"
	case bool:
		kind = "boolean"
	case float64:
		kind = "integer"
		if x != float64(int64(x)) {
			kind = "number"
		}
	case []any:
		kind = "array"
	case object2:
		kind = "object"
	}
	if !slices.Contains(kinds, any(kind)) {
		return fmt.Errorf("%s is %s, want %v", at, kind, kinds)
	}
	switch x := v.(type) {
	case string:
		if pattern, ok := schema["pattern"].(string); ok && !regexp.MustCompile(pattern).MatchString(x) {
			return fmt.Errorf("%s is %q, want %s", at, x, pattern)
		}
		if schema["format"] == "date" {
			if _, err := cal.ParseDate(x); err != nil {
				return fmt.Errorf("%s is %q, want a date", at, x)
			}
		}
	case []any:
		for i, item := range x {
			if err := fits(schema["items"].(object2), item, fmt.Sprintf("%s[%d]", at, i)); err != nil {
				return err
			}
		}
	case object2:
		properties, _ := schema["properties"].(object2)
		for name, item := range x {
			inner, ok := properties[name].(object2)
			if !ok {
				if extra, open := schema["additionalProperties"].(object2); open {
					inner = extra
				} else {
					return fmt.Errorf("%s.%s is not described", at, name)
				}
			}
			if err := fits(inner, item, at+"."+name); err != nil {
				return err
			}
		}
		required, _ := schema["required"].([]any)
		for _, name := range required {
			if _, ok := x[name.(string)]; !ok {
				return fmt.Errorf("%s.%s is missing", at, name)
			}
		}
	}
	return nil
}

func plain(body []byte) []byte {
	if len(body) > 2 && body[0] == 0x1f && body[1] == 0x8b {
		if r, err := gunzip(body); err == nil {
			return r
		}
	}
	return body
}

type client struct {
	l     *lab
	http  *http.Client
	agent string
	city  string
}

func (l *lab) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{l: l, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

const (
	laptopAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36"
	phoneAgent  = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Mobile Safari/537.36"
)

func (l *lab) laptop() *client {
	c := l.client()
	c.agent, c.city = laptopAgent, "Ranchi"
	return c
}

func (l *lab) phone() *client {
	c := l.client()
	c.agent, c.city = phoneAgent, "New%20Delhi"
	return c
}

type answer struct {
	t      *testing.T
	what   string
	Status int
	Header http.Header
	Raw    []byte
	Body   object2
}

func (c *client) send(method, path string, body any, headers ...string) *answer {
	c.l.t.Helper()
	var r io.Reader
	kind := ""
	switch b := body.(type) {
	case nil:
	case string:
		r, kind = strings.NewReader(b), jsonType
	case []byte:
		r, kind = bytes.NewReader(b), "text/csv"
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.l.t.Fatal(err)
		}
		r, kind = bytes.NewReader(raw), jsonType
	}
	req, err := http.NewRequestWithContext(c.l.t.Context(), method, c.l.http.URL+path, r)
	if err != nil {
		c.l.t.Fatal(err)
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	if c.agent != "" {
		req.Header.Set("User-Agent", c.agent)
	}
	if c.city != "" {
		req.Header.Set("X-Vercel-Ip-City", c.city)
		req.Header.Set("X-Vercel-Ip-Country", "IN")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.l.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.l.t.Fatal(err)
	}
	a := &answer{t: c.l.t, what: method + " " + path, Status: res.StatusCode, Header: res.Header, Raw: raw}
	json.Unmarshal(raw, &a.Body)
	return a
}

func (c *client) get(path string) *answer {
	c.l.t.Helper()
	return c.send("GET", path, nil).is(200)
}

func (c *client) post(path string, body any) *answer {
	c.l.t.Helper()
	return c.send("POST", path, body)
}

func (a *answer) is(status int) *answer {
	a.t.Helper()
	if a.Status != status {
		a.t.Fatalf("%s answered %d %s, want %d", a.what, a.Status, a.Raw, status)
	}
	return a
}

func (a *answer) fails(status int, code string, fields ...string) *answer {
	a.t.Helper()
	a.is(status)
	e, _ := a.Body["error"].(object2)
	if e["code"] != code {
		a.t.Fatalf("%s failed with %v, want %s", a.what, e["code"], code)
	}
	if message, _ := e["message"].(string); message == "" {
		a.t.Fatalf("%s failed without a message", a.what)
	}
	got, _ := e["fields"].(object2)
	for _, f := range fields {
		if _, ok := got[f]; !ok {
			a.t.Fatalf("%s blames %v, want %s", a.what, got, f)
		}
	}
	return a
}

func (a *answer) at(path string) any {
	a.t.Helper()
	var v any = a.Body
	for part := range strings.SplitSeq(path, ".") {
		switch x := v.(type) {
		case object2:
			next, ok := x[part]
			if !ok {
				a.t.Fatalf("%s has no %s in %s", a.what, part, a.Raw)
			}
			v = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i >= len(x) {
				a.t.Fatalf("%s has %d items, no %s", a.what, len(x), part)
			}
			v = x[i]
		default:
			a.t.Fatalf("%s stops before %s", a.what, part)
		}
	}
	return v
}

func (a *answer) str(path string) string {
	a.t.Helper()
	s, _ := a.at(path).(string)
	return s
}

func (a *answer) num(path string) int {
	a.t.Helper()
	n, _ := a.at(path).(float64)
	return int(n)
}

func (a *answer) size(path string) int {
	a.t.Helper()
	return len(a.at(path).([]any))
}

func (a *answer) wants(pairs ...any) *answer {
	a.t.Helper()
	for i := 0; i+1 < len(pairs); i += 2 {
		got, want := a.at(pairs[i].(string)), pairs[i+1]
		if n, ok := want.(int); ok {
			want = float64(n)
		}
		if got != want {
			a.t.Errorf("%s has %s = %v, want %v", a.what, pairs[i], got, want)
		}
	}
	return a
}

var (
	sixDigits  = regexp.MustCompile(`\b\d{6}\b`)
	codeTitles = regexp.MustCompile(`^(\d{6}) is your `)
)

func (l *lab) lastCode() string {
	l.t.Helper()
	l.app.Wait()
	for _, letter := range slices.Backward(l.mail.all()) {
		if code := codeTitles.FindStringSubmatch(letter.Subject); code != nil {
			return code[1]
		}
	}
	l.t.Fatal("no code was mailed")
	return ""
}

func (l *lab) titles(to string) []string {
	l.t.Helper()
	l.app.Wait()
	var out []string
	for _, letter := range l.mail.all() {
		if letter.To == to {
			out = append(out, letter.Subject)
		}
	}
	return out
}

func (l *lab) lastLetter(to, subject string) mail.Message {
	l.t.Helper()
	l.app.Wait()
	for _, letter := range slices.Backward(l.mail.all()) {
		if letter.To == to && letter.Subject == subject {
			return letter
		}
	}
	l.t.Fatalf("no letter %q went to %s, only %q", subject, to, l.titles(to))
	return mail.Message{}
}

const pass = "chai at the bus stand"

func (l *lab) join(name string) *client {
	l.t.Helper()
	return l.client().join(name)
}

func (c *client) join(name string) *client {
	l := c.l
	l.t.Helper()
	a := c.post("/api/join", object2{"name": name, "email": name + "@example.com", "password": pass}).is(202)
	c.post("/api/join/confirm", object2{"ticket": a.str("ticket"), "code": l.lastCode()}).is(201)
	l.app.Wait()
	return c
}

func (c *client) signIn(name string) *answer {
	c.l.t.Helper()
	return c.post("/api/sign-in", object2{"email": name + "@example.com", "password": pass}).is(200)
}

func (c *client) isOut() {
	c.l.t.Helper()
	c.send("GET", "/api/slips", nil).fails(401, "signed_out")
}

func (c *client) category(name string) string {
	c.l.t.Helper()
	for _, k := range c.get("/api/categories").at("categories").([]any) {
		if k.(object2)["name"] == name {
			return k.(object2)["id"].(string)
		}
	}
	c.l.t.Fatalf("no category %s", name)
	return ""
}

func (c *client) spend(rupees int, date, note string, category any) string {
	c.l.t.Helper()
	return c.post("/api/entries", object2{"kind": "spend", "amount": rupees * 100, "date": date, "note": note, "category_id": category}).is(201).str("id")
}

func (c *client) salary(month string, gross, pf int) {
	c.l.t.Helper()
	c.send("PUT", "/api/slips/"+month, object2{"gross": gross * 100, "pf": pf * 100, "tax": 20000, "tax_feb": 30000, "employer_pf": pf * 100}).is(200)
}

func (c *client) goal(name string, target int) string {
	c.l.t.Helper()
	return c.post("/api/goals", object2{"name": name, "target": target * 100}).is(201).str("id")
}

func (c *client) save(kind, goal string, rupees int, date string) *answer {
	c.l.t.Helper()
	return c.post("/api/entries", object2{"kind": kind, "amount": rupees * 100, "goal_id": goal, "date": date})
}
