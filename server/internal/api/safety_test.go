package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rokad/internal/passkey"
	"rokad/internal/passkey/passkeytest"
	"rokad/internal/store"
)

func filled(path string, values map[string]string) string {
	for name, v := range values {
		path = strings.ReplaceAll(path, "{"+name+"}", v)
	}
	return path
}

var samples = map[string]object2{
	"PATCH /api/categories/{id}": {"name": "Stolen"}, "PATCH /api/entries/{id}": {"note": "Stolen"}, "PATCH /api/bills/{id}": {"name": "Stolen"}, "PATCH /api/goals/{id}": {"name": "Stolen"},
	"POST /api/bills/{id}/pay": {"month": "2026-12"}, "POST /api/bills/{id}/skip": {"month": "2026-12"},
}

func TestNobodyReachesAnotherAccount(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		owner, thief := l.join("asha"), l.join("thief")
		owner.salary("2026-12", 36000, 1800)
		food := owner.category("Food")
		entry := owner.spend(240, "2026-12-03", "Dinner", food)
		goal := owner.goal("Fund", 1000)
		owner.save("save", goal, 100, "2026-12-04").is(201)
		bill := owner.post("/api/bills", object2{"name": "Rent", "amount": 850000, "day": 1, "category_id": food}).is(201).str("id")
		skipped := owner.post("/api/bills", object2{"name": "Gym", "amount": 5000, "day": 1}).is(201).str("id")
		owner.post("/api/bills/"+skipped+"/skip", object2{"month": "2026-12"}).is(204)
		deleted := owner.spend(5, "2026-12-03", "Gone", nil)
		owner.send("DELETE", "/api/entries/"+deleted, nil).is(204)
		before := owner.get("/api/book").Raw
		device := owner.get("/api/devices").str("devices.0.id")
		key := owner.addPasskey(passkeytest.New(passkey.ES256)).is(201).str("id")
		tried := 0
		for _, r := range Routes() {
			if !strings.Contains(r.Path, "{id}") {
				continue
			}
			for _, id := range []string{food, entry, goal, bill, skipped, deleted, device, key} {
				a := thief.send(r.Method, filled(r.Path, map[string]string{"id": id, "month": "2026-12"}), body(samples[r.Pattern()]))
				a.fails(404, "not_found")
				tried++
			}
		}
		if tried < 100 {
			t.Errorf("only %d attempts were made", tried)
		}
		thief.post("/api/entries", object2{"kind": "spend", "amount": 1, "category_id": food}).fails(422, "invalid", "category_id")
		thief.post("/api/entries", object2{"kind": "withdraw", "amount": 1, "goal_id": goal}).fails(422, "invalid", "goal_id")
		thief.post("/api/bills", object2{"name": "x", "amount": 1, "day": 1, "goal_id": goal}).fails(422, "invalid", "goal_id")
		thief.get("/api/entries?category="+food).wants("count", 0)
		thief.get("/api/entries?goal="+goal).wants("count", 0)
		thief.get("/api/months/2026-12").wants("count", 0, "available", 0)
		if after := owner.get("/api/book").Raw; string(after) != string(before) {
			t.Error("the owner's book changed")
		}
		if n := owner.get("/api/security").size("passkeys"); n != 1 {
			t.Errorf("the owner has %d passkeys left", n)
		}
	})
}

func body(b object2) any {
	if b == nil {
		return nil
	}
	return b
}

func TestEveryPrivateRouteNeedsASession(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		n := 0
		for _, r := range Routes() {
			if !r.Open {
				c.send(r.Method, filled(r.Path, map[string]string{"id": "x", "month": "2026-12", "year": "2026"}), nil).fails(401, "signed_out")
				n++
			}
		}
		if n < 45 {
			t.Errorf("only %d private routes", n)
		}
	})
}

func TestOtherSitesCannotAct(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		for _, r := range Routes() {
			if r.Method == "GET" {
				continue
			}
			path := filled(r.Path, map[string]string{"id": "x", "month": "2026-12"})
			c.send(r.Method, path, nil, "Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site").fails(403, "cross_site")
			c.send(r.Method, path, nil, "Origin", "https://evil.example").fails(403, "cross_site")
		}
		c.send("PATCH", "/api/me", object2{"name": "Asha"}, "Origin", l.http.URL, "Sec-Fetch-Site", "same-origin").is(200)
		c.send("PATCH", "/api/me", object2{"name": "Asha"}, "Origin", "https://app.example").is(200)
	}, func(c *Config) { c.Origins = []string{"https://app.example"} })
}

func TestTextIsOnlyText(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.spend(1, "2026-12-01", "Safe", nil)
		for _, nasty := range []string{`'; DROP TABLE entries; --`, `" OR 1=1 --`, `%' OR '1'='1`, `<script>alert(1)</script>`, `$1 ?1 \`, "\u202eevil", "🙂 emoji", `{"a":1}`} {
			id := c.spend(1, "2026-12-01", nasty, nil)
			if got := c.get("/api/entries/" + id).str("note"); got != nasty {
				t.Errorf("%q came back as %q", nasty, got)
			}
			c.send("GET", "/api/entries?"+encode("q", nasty), nil).is(200).wants("count", 1)
			c.send("GET", "/api/entries?"+encode("category", nasty), nil).is(200).wants("count", 0)
			c.send("GET", "/api/entries/"+escape(nasty), nil).fails(404, "not_found")
		}
		c.spend(1, "2026-12-01", "zero\u0000width\u0007", nil)
		c.get("/api/entries").wants("entries.0.note", "zero width")
	})
}

func TestBadRequests(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		for _, text := range []string{"", "{", "[]x", `{"kind":"spend"} {}`, "null null", `{"kind":`} {
			c.post("/api/entries", text).fails(400, "bad_json")
		}
		c.post("/api/entries", `[]`).is(400)
		c.post("/api/entries", `null`).fails(422, "invalid")
		c.send("POST", "/api/entries", []byte("a=1")).fails(415, "not_json")
		c.post("/api/entries", `{"note":"`+strings.Repeat("a", smallBody)+`"}`).fails(413, "too_large")
		c.send("GET", "/api/nothing", nil).fails(404, "no_route")
		wrong := c.send("PUT", "/api/entries", object2{}).fails(405, "wrong_method")
		if wrong.Header.Get("Allow") != "GET, POST" {
			t.Errorf("Allow is %q", wrong.Header.Get("Allow"))
		}
		c.send("DELETE", "/api/months/2026-12", nil).fails(405, "wrong_method")
	})
}

func TestEveryBodyIsChecked(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		n := 0
		for _, r := range Routes() {
			if !r.takesJSON() {
				continue
			}
			path := filled(r.Path, map[string]string{"id": "x", "month": "2026-12"})
			c.send(r.Method, path, "{").fails(400, "bad_json")
			c.send(r.Method, path, []byte("a,b")).fails(415, "not_json")
			c.send(r.Method, path, `{"x`+strings.Repeat("x", int(r.Limit))+`":1}`).fails(413, "too_large")
			c.send(r.Method, path, object2{"surprise": 1}).fails(422, "invalid", "surprise")
			n++
		}
		if n < 32 {
			t.Errorf("only %d routes take a body", n)
		}
	})
}

func TestHeaders(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		h := l.client().get("/api/start").Header
		for name, want := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "same-origin", "Cache-Control": "no-store", "Cross-Origin-Opener-Policy": "same-origin"} {
			if h.Get(name) != want {
				t.Errorf("%s is %q", name, h.Get(name))
			}
		}
		if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe-inline") {
			t.Errorf("the content policy is %q", csp)
		}
		if !strings.Contains(h.Get("Strict-Transport-Security"), "max-age=") || h.Get("X-Request-Id") == "" {
			t.Error("headers are missing")
		}
		req := httptest.NewRequest("POST", "/api/sample", nil)
		rec := httptest.NewRecorder()
		l.app.ServeHTTP(rec, req)
		if cookie := rec.Header().Get("Set-Cookie"); !strings.HasPrefix(cookie, "__Host-rokad=") || !strings.Contains(cookie, "Secure") {
			t.Errorf("cookie is %q", cookie)
		}
	}, func(c *Config) { c.Secure = true })
}

func TestCompression(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		c.post("/api/sample", nil).is(201)
		packed := c.send("GET", "/api/months/2026-12", nil, "Accept-Encoding", "gzip").is(200)
		if packed.Header.Get("Content-Encoding") != "gzip" {
			t.Fatal("the answer is not packed")
		}
		open, err := gunzip(packed.Raw)
		if err != nil {
			t.Fatal(err)
		}
		bare := c.send("GET", "/api/months/2026-12", nil, "Accept-Encoding", "identity").is(200)
		if string(open) != string(bare.Raw) || len(packed.Raw)*2 > len(bare.Raw) {
			t.Errorf("packed %d bytes, plain %d", len(packed.Raw), len(bare.Raw))
		}
		c.send("GET", "/api/entries/nope", nil, "Accept-Encoding", "gzip").is(404)
	})
}

func TestTooManyCalls(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		for range 30 {
			c.get("/api/start")
		}
		c.send("GET", "/api/start", nil).fails(429, "too_many")
		l.clock.add(time.Minute)
		c.get("/api/start")
	}, func(c *Config) { c.PerMinute = 30 })
}

func TestAddressBehindProxy(t *testing.T) {
	s := &Server{cfg: Config{Hops: 1}}
	for chain, want := range map[string]string{"": "10.0.0.1", "1.2.3.4": "1.2.3.4", "6.6.6.6, 1.2.3.4": "1.2.3.4", "6.6.6.6, junk": "10.0.0.1", "::1": "::1"} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.1:5000"
		if chain != "" {
			r.Header.Set("X-Forwarded-For", chain)
		}
		if got := s.address(r); got != want {
			t.Errorf("%q gives %s, want %s", chain, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5000"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := (&Server{}).address(r); got != "10.0.0.1" {
		t.Errorf("a direct server trusted the header and got %s", got)
	}
}

func TestDatabaseGone(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.get("/api/health").wants("status", "ok", "version", "test")
		l.app.store.Close()
		c.send("GET", "/api/health", nil).fails(503, "busy")
		c.send("GET", "/api/slips", nil).fails(500, "server_error")
		c.send("GET", "/api/start", nil).fails(500, "server_error")
	})
}

func TestPanicBecomesAnAnswer(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		h := l.app.outer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/x", nil))
		if rec.Code != 500 || !strings.Contains(rec.Body.String(), "server_error") || strings.Contains(rec.Body.String(), "boom") {
			t.Errorf("got %d %s", rec.Code, rec.Body)
		}
	})
}

func TestDescription(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		a := l.client().get("/api/openapi.json").wants("openapi", "3.1.0")
		paths := a.at("paths").(object2)
		for _, r := range Routes() {
			op, ok := paths[r.Path].(object2)[strings.ToLower(r.Method)].(object2)
			if !ok || op["summary"] == "" {
				t.Errorf("%s is not described", r.Pattern())
			}
		}
	})
}

func TestMigrateTwice(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		errs := make(chan error, 4)
		for range 4 {
			go func() { errs <- l.app.store.Migrate(context.Background()) }()
		}
		for range 4 {
			if err := <-errs; err != nil {
				t.Error(err)
			}
		}
		c.get("/api/start").wants("user.name", "asha")
		if _, err := l.app.store.UserByEmail(t.Context(), "nobody@example.com"); err != store.ErrNotFound {
			t.Errorf("got %v", err)
		}
	})
}

func FuzzEntryBody(f *testing.F) {
	f.Add(`{"kind":"spend","amount":100,"note":"x"}`)
	f.Add(`{"kind":"save","amount":1e3}`)
	f.Add(`{"date":"2026-12-01","category_id":null}`)
	f.Fuzz(func(t *testing.T, text string) {
		r := httptest.NewRequest("POST", "/api/entries", strings.NewReader(text))
		r.Header.Set("Content-Type", jsonType)
		var in entryIn
		if err := bind(r, &in); err == nil && (in.Amount <= 0 || !in.Kind.Valid()) {
			t.Fatalf("%q was accepted as %+v", text, in)
		} else if err != nil {
			if _, known := asAPIError(err); !known {
				t.Fatalf("%q gave %v", text, err)
			}
		}
		io.Discard.Write(nil)
	})
}
