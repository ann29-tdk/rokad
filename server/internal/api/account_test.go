package api

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJoin(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		a := c.post("/api/join", object2{"name": "  Asha   Patil ", "email": " Asha@Example.com ", "password": pass}).is(202)
		a.wants("email", "asha@example.com", "user", nil)
		letters := l.mail.all()
		if len(letters) != 1 || letters[0].To != "asha@example.com" || !strings.Contains(letters[0].Text, "Hello Asha Patil") {
			t.Fatalf("mail is %+v", letters)
		}
		ticket, code := a.str("ticket"), l.lastCode()
		if strings.Contains(string(a.Raw), code) {
			t.Fatal("the code came back in the answer")
		}
		c.get("/api/start").wants("user", nil, "signups", true, "verify_email", true, "today", "2026-12-17")
		wrong := "000000"
		if wrong == code {
			wrong = "000001"
		}
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": wrong}).fails(422, "wrong_code", "code")
		spaced := code[:3] + " " + code[3:]
		done := c.post("/api/join/confirm", object2{"ticket": ticket, "code": spaced}).is(201)
		done.wants("name", "Asha Patil", "email", "asha@example.com", "payday", 1, "sample", false)
		cookie := done.Header.Get("Set-Cookie")
		for _, part := range []string{"rokad=", "HttpOnly", "SameSite=Lax", "Path=/", "Max-Age=2592000"} {
			if !strings.Contains(cookie, part) {
				t.Errorf("cookie %q has no %s", cookie, part)
			}
		}
		if strings.Contains(string(done.Raw), "password") {
			t.Error("the answer mentions the password")
		}
		c.get("/api/start").wants("user.name", "Asha Patil")
		if n := c.get("/api/categories").size("categories"); n != 8 {
			t.Errorf("a new account has %d categories", n)
		}
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": code}).fails(410, "start_again")
	})
}

func TestJoinHidesExistingAccounts(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		c := l.client()
		a := c.post("/api/join", object2{"name": "Other", "email": "asha@example.com", "password": pass}).is(202)
		b := c.post("/api/join", object2{"name": "Other", "email": "fresh@example.com", "password": pass}).is(202)
		if len(a.Body) != len(b.Body) || a.at("resend_at") != b.at("resend_at") {
			t.Error("the two answers look different")
		}
		letters := l.mail.all()
		told := letters[len(letters)-2]
		if told.To != "asha@example.com" || !strings.Contains(told.Subject, "already have") || sixDigits.MatchString(told.Text) {
			t.Errorf("the owner got %+v", told)
		}
		for _, code := range []string{"000000", l.lastCode()} {
			c.post("/api/join/confirm", object2{"ticket": a.str("ticket"), "code": code}).fails(422, "wrong_code")
		}
	})
}

func TestCodeBelongsToOneTicket(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		attacker, victim := l.client(), l.client()
		trap := attacker.post("/api/join", object2{"name": "Trap", "email": "asha@example.com", "password": "attacker password"}).is(202)
		real := victim.post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).is(202)
		code := l.lastCode()
		attacker.post("/api/join/confirm", object2{"ticket": trap.str("ticket"), "code": code}).fails(422, "wrong_code")
		victim.post("/api/join/confirm", object2{"ticket": real.str("ticket"), "code": code}).is(201).wants("name", "Asha")
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": "attacker password"}).fails(401, "wrong_login")
	})
}

func TestCodeLimits(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		a := c.post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).is(202)
		ticket, code := a.str("ticket"), l.lastCode()
		wrong := "123456"
		if code == wrong {
			wrong = "654321"
		}
		for range codeTries - 1 {
			c.post("/api/join/confirm", object2{"ticket": ticket, "code": wrong}).fails(422, "wrong_code")
		}
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": wrong}).fails(410, "code_expired")
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": code}).fails(410, "code_expired")
		early := c.post("/api/join/resend", object2{"ticket": ticket}).fails(429, "too_many")
		if early.Header.Get("Retry-After") == "" || early.num("error.wait") < 1 {
			t.Error("no waiting time was given")
		}
		l.clock.add(codeCooldown)
		c.post("/api/join/resend", object2{"ticket": ticket}).is(202)
		second := l.lastCode()
		if second != code {
			c.post("/api/join/confirm", object2{"ticket": ticket, "code": code}).fails(422, "wrong_code")
		}
		l.clock.add(codeLife + time.Second)
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": second}).fails(410, "code_expired")
		c.post("/api/join/resend", object2{"ticket": ticket}).is(202)
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": l.lastCode()}).is(201)
		c.post("/api/join/resend", object2{"ticket": ticket}).fails(410, "start_again")
	})
}

func TestCodeResendsRunOut(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		ticket := c.post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).is(202).str("ticket")
		for range codeSends - 1 {
			l.clock.add(20 * time.Minute)
			c.post("/api/join/resend", object2{"ticket": ticket}).is(202)
		}
		l.clock.add(2 * time.Hour)
		c.post("/api/join/resend", object2{"ticket": ticket}).fails(410, "start_again")
	})
}

func TestMailLimitPerAddress(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		body := object2{"name": "Asha", "email": "asha@example.com", "password": pass}
		for range hourlyMails {
			l.client().post("/api/join", body).is(202)
		}
		l.client().post("/api/join", body).fails(429, "too_many")
		l.client().post("/api/forgot", object2{"email": "asha@example.com"}).fails(429, "too_many")
		l.clock.add(time.Hour + time.Minute)
		l.client().post("/api/join", body).is(202)
	})
}

func TestJoinRefusals(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		good := object2{"name": "Asha", "email": "asha@example.com", "password": pass}
		for _, bad := range []struct {
			field string
			value any
		}{
			{"name", ""}, {"name", "   "}, {"name", strings.Repeat("a", 61)}, {"name", 5},
			{"email", ""}, {"email", "asha"}, {"email", "asha@"}, {"email", "asha@localhost"}, {"email", "a b@example.com"}, {"email", "Asha <asha@example.com>"}, {"email", strings.Repeat("a", 250) + "@example.com"},
			{"password", "short"}, {"password", "password123"}, {"password", "aaaaaaaaaaaa"}, {"password", "asha@example.com"}, {"password", strings.Repeat("x1", 101)},
		} {
			body := object2{}
			for k, v := range good {
				body[k] = v
			}
			body[bad.field] = bad.value
			c.post("/api/join", body).fails(422, "invalid", bad.field)
		}
		c.post("/api/join/confirm", object2{"ticket": "x", "code": "12345"}).fails(422, "invalid", "code")
		c.post("/api/join/confirm", object2{"ticket": "", "code": "123456"}).fails(422, "invalid", "ticket")
		c.post("/api/join/confirm", object2{"ticket": "unknown", "code": "123456"}).fails(410, "start_again")
		c.post("/api/join/resend", object2{"ticket": ""}).fails(422, "invalid", "ticket")
		if len(l.mail.all()) != 0 {
			t.Error("a refused request sent mail")
		}
	})
}

func TestJoinWhenMailIsDown(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		body := object2{"name": "Asha", "email": "asha@example.com", "password": pass}
		l.mail.fail(true)
		c.post("/api/join", body).fails(502, "mail_failed")
		l.mail.fail(false)
		ticket := c.post("/api/join", body).is(202).str("ticket")
		l.clock.add(time.Minute)
		l.mail.fail(true)
		c.post("/api/join/resend", object2{"ticket": ticket}).fails(502, "mail_failed")
	})
}

func TestJoinSettings(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.client().post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).fails(403, "signups_closed")
		l.client().get("/api/start").wants("signups", false, "mail", true, "verify_email", true)
	}, func(c *Config) { c.Signups = false })
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		body := object2{"name": "Asha", "email": "asha@example.com", "password": pass}
		c.post("/api/join", body).is(202).wants("user.name", "Asha", "ticket", nil)
		c.get("/api/start").wants("user.email", "asha@example.com", "mail", false, "verify_email", false)
		l.client().post("/api/join", body).fails(409, "email_taken", "email")
		l.client().post("/api/forgot", object2{"email": "asha@example.com"}).fails(502, "mail_failed")
	}, func(c *Config) { c.VerifyEmail, c.Mail = false, nil })
}

func TestJoinRace(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		a := l.client().post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).is(202)
		first := l.lastCode()
		b := l.client().post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).is(202)
		l.client().post("/api/join/confirm", object2{"ticket": b.str("ticket"), "code": l.lastCode()}).is(201)
		l.client().post("/api/join/confirm", object2{"ticket": a.str("ticket"), "code": first}).fails(409, "email_taken")

		one := l.client().post("/api/join", object2{"name": "Ravi", "email": "ravi@example.com", "password": pass}).is(202)
		code := l.lastCode()
		var wait sync.WaitGroup
		statuses := make([]int, 4)
		for i := range statuses {
			wait.Go(func() {
				statuses[i] = l.client().post("/api/join/confirm", object2{"ticket": one.str("ticket"), "code": code}).Status
			})
		}
		wait.Wait()
		made := 0
		for _, s := range statuses {
			if s == 201 {
				made++
			}
		}
		if made != 1 {
			t.Errorf("one code opened %d accounts: %v", made, statuses)
		}
	})
}

func TestForgot(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		here := l.join("asha")
		before := len(l.mail.all())
		c := l.client()
		stranger := c.post("/api/forgot", object2{"email": "stranger@example.com"}).is(202)
		l.app.Wait()
		if len(l.mail.all()) != before {
			t.Error("mail went to an address without an account")
		}
		c.post("/api/forgot/confirm", object2{"ticket": stranger.str("ticket"), "code": "123456", "password": "a new long password"}).fails(422, "wrong_code")
		a := c.post("/api/forgot", object2{"email": "ASHA@example.com"}).is(202)
		if len(a.Body) != len(stranger.Body) {
			t.Error("the answer gives away whether an account exists")
		}
		ticket, code := a.str("ticket"), l.lastCode()
		c.post("/api/forgot/confirm", object2{"ticket": ticket, "code": code, "password": "short"}).fails(422, "invalid", "password")
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": code}).fails(410, "start_again")
		c.post("/api/forgot/confirm", object2{"ticket": ticket, "code": code, "password": "a new long password"}).is(200).wants("user.name", "asha", "second", nil)
		c.get("/api/start").wants("user.name", "asha")
		here.send("GET", "/api/slips", nil).fails(401, "signed_out")
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).fails(401, "wrong_login")
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": "a new long password"}).is(200)
		c.post("/api/forgot/confirm", object2{"ticket": ticket, "code": code, "password": "a new long password"}).fails(410, "start_again")
		c.post("/api/forgot", object2{"email": "nope"}).fails(422, "invalid", "email")
	})
}

func TestForgotLimits(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		c := l.client()
		ticket := c.post("/api/forgot", object2{"email": "asha@example.com"}).is(202).str("ticket")
		c.post("/api/forgot/resend", object2{"ticket": ticket}).fails(429, "too_many")
		l.clock.add(time.Minute)
		c.post("/api/forgot/resend", object2{"ticket": ticket}).is(202)
		code := l.lastCode()
		c.post("/api/forgot/resend", object2{"ticket": "unknown"}).fails(410, "start_again")
		c.post("/api/forgot/resend", object2{}).fails(422, "invalid")
		l.clock.add(codeLife)
		c.post("/api/forgot/confirm", object2{"ticket": ticket, "code": code, "password": "a new long password"}).fails(410, "code_expired")
	})
}

func TestSignIn(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		c := l.client()
		c.post("/api/sign-in", object2{"email": "", "password": ""}).fails(422, "invalid", "email", "password")
		c.post("/api/sign-in", object2{"email": " ASHA@example.com", "password": pass}).is(200).wants("user.name", "asha", "second", nil)
		c.get("/api/slips")
		c.post("/api/sign-out", nil).is(204)
		c.send("GET", "/api/slips", nil).fails(401, "signed_out")
		for range 8 {
			l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": "guess"}).fails(401, "wrong_login")
		}
		if h := l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).fails(429, "too_many").Header.Get("Retry-After"); h == "" {
			t.Error("no waiting time was given")
		}
		l.clock.add(quarter)
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).is(200)
		l.client().post("/api/sign-in", object2{"email": "stranger@example.com", "password": "guess"}).fails(401, "wrong_login")
	})
}

func TestTriesPerAddress(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		for i := range 40 {
			l.client().post("/api/sign-in", object2{"email": strings.Repeat("x", i+1) + "@example.com", "password": "guess"}).fails(401, "wrong_login")
		}
		c := l.client()
		c.post("/api/sign-in", object2{"email": "y@example.com", "password": "guess"}).fails(429, "too_many")
		c.post("/api/join", object2{"name": "A", "email": "y@example.com", "password": pass}).fails(429, "too_many")
		c.post("/api/join/confirm", object2{"ticket": "x", "code": "123456"}).fails(429, "too_many")
		c.post("/api/forgot/confirm", object2{"ticket": "x", "code": "123456", "password": pass}).fails(429, "too_many")
		c.post("/api/sign-in/second", object2{"ticket": "x", "code": "123456"}).fails(429, "too_many")
		c.post("/api/sign-in/passkey/confirm", object2{"id": "eA", "client_data": "eA", "authenticator_data": "eA", "signature": "eA", "user_handle": ""}).fails(429, "too_many")
	})
}

func TestSessions(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		a := l.join("asha")
		b := l.client()
		b.post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).is(200)
		b.post("/api/sign-out-others", nil).is(204)
		a.send("GET", "/api/slips", nil).fails(401, "signed_out")
		b.get("/api/slips")
		for range 5 {
			l.clock.add(20 * 24 * time.Hour)
			b.get("/api/slips")
		}
		l.clock.add(31 * 24 * time.Hour)
		b.send("GET", "/api/slips", nil).fails(401, "signed_out")
		if err := l.app.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		var left int
		if err := l.app.store.DB().QueryRow("SELECT COUNT(*) FROM sessions").Scan(&left); err != nil || left != 0 {
			t.Errorf("%d old sessions stay, %v", left, err)
		}
		c := l.client()
		c.send("GET", "/api/slips", nil, "Cookie", "rokad=made-up").fails(401, "signed_out")
		c.send("GET", "/api/slips", nil, "Cookie", "rokad="+strings.Repeat("a", 500)).fails(401, "signed_out")
	})
}

func TestTokensAreNotStored(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		var token string
		u, _ := http.NewRequest("GET", l.http.URL, nil)
		for _, k := range c.http.Jar.Cookies(u.URL) {
			token = k.Value
		}
		var n int
		if err := l.app.store.DB().QueryRow("SELECT COUNT(*) FROM sessions WHERE digest LIKE $1", "%"+token+"%").Scan(&n); err != nil || n != 0 || token == "" {
			t.Errorf("found the token %d times, %v", n, err)
		}
		var stored string
		if err := l.app.store.DB().QueryRow("SELECT password FROM users").Scan(&stored); err != nil || !strings.HasPrefix(stored, "pbkdf2-sha256$") {
			t.Errorf("password is stored as %q, %v", stored, err)
		}
	})
}

func TestProfile(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.send("PATCH", "/api/me", object2{"name": "Asha P", "payday": 7, "theme": "dark"}).is(200).wants("name", "Asha P", "payday", 7, "theme", "dark")
		c.send("PATCH", "/api/me", object2{"theme": "light"}).is(200)
		c.get("/api/start").wants("user.name", "Asha P", "user.payday", 7, "user.theme", "light")
		c.send("PATCH", "/api/me", object2{"name": ""}).fails(422, "invalid", "name")
		c.send("PATCH", "/api/me", object2{"payday": 29}).fails(422, "invalid", "payday")
		c.send("PATCH", "/api/me", object2{"theme": "neon"}).fails(422, "invalid", "theme")
		c.send("PATCH", "/api/me", object2{"email": "x@example.com"}).fails(422, "invalid", "email")
		c.send("PATCH", "/api/me", object2{"sample": true}).fails(422, "invalid", "sample")
	})
}

func TestChangePassword(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		a := l.join("asha")
		b := l.client()
		b.post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).is(200)
		a.post("/api/me/password", object2{"current": "wrong", "password": "another long one"}).fails(422, "invalid", "current")
		a.post("/api/me/password", object2{"current": "", "password": "short"}).fails(422, "invalid", "current", "password")
		a.post("/api/me/password", object2{"current": pass, "password": "another long one"}).is(204)
		a.get("/api/slips")
		b.send("GET", "/api/slips", nil).fails(401, "signed_out")
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": "another long one"}).is(200)
		for range 8 {
			a.post("/api/me/password", object2{"current": "wrong", "password": "another long one"}).fails(422, "invalid")
		}
		a.post("/api/me/password", object2{"current": "another long one", "password": "another long one"}).fails(429, "too_many")
	})
}

func TestCloseAccount(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c, other := l.join("asha"), l.join("ravi")
		c.salary("2026-12", 36000, 1800)
		goal := c.goal("Fund", 1000)
		c.save("save", goal, 100, "2026-12-02").is(201)
		c.spend(10, "2026-12-03", "Chai", c.category("Food"))
		bill := c.post("/api/bills", object2{"name": "Rent", "amount": 100, "day": 1}).is(201).str("id")
		c.post("/api/bills/"+bill+"/pay", object2{"month": "2026-12"}).is(201)
		other.spend(20, "2026-12-03", "Tea", nil)
		c.post("/api/me/close", object2{"password": pass}).fails(422, "invalid", "code", "ticket")
		a := c.post("/api/me/close/code", nil).is(202).wants("email", "asha@example.com")
		ticket, code := a.str("ticket"), l.lastCode()
		if letter := l.lastLetter("asha@example.com", code+" is your code to delete your Rokad account"); !strings.Contains(letter.Text, "Hello asha,") {
			t.Errorf("the letter says %q", letter.Text)
		}
		other.post("/api/me/close", object2{"ticket": ticket, "code": other.closeCode()}).fails(422, "wrong_code", "code")
		c.post("/api/me/close", object2{"ticket": ticket, "code": other.closeCode()}).fails(422, "wrong_code", "code")
		c.get("/api/slips")
		l.clock.add(codeCooldown)
		c.post("/api/me/close/resend", object2{"ticket": ticket}).is(202)
		code = l.lastCode()
		stolen := other.post("/api/me/close/code", nil).is(202).str("ticket")
		c.post("/api/me/close", object2{"ticket": stolen, "code": l.lastCode()}).fails(410, "start_again")
		c.post("/api/me/close", object2{"ticket": ticket, "code": code}).is(204)
		c.isOut()
		letter := l.lastLetter("asha@example.com", "Your Rokad account is deleted")
		if !strings.Contains(letter.Text, "Time: 17 December 2026, 11:30 am IST") {
			t.Errorf("the last letter says %q", letter.Text)
		}
		c.post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).fails(401, "wrong_login")
		for table, want := range map[string]int{"users": 1, "sessions": 1, "slips": 0, "goals": 0, "bills": 0, "marks": 0, "categories": 8, "entries": 1, "letters": 0} {
			var n int
			if err := l.app.store.DB().QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil || n != want {
				t.Errorf("%s has %d rows after closing, want %d, %v", table, n, want, err)
			}
		}
		if n := other.get("/api/entries").num("count"); n != 1 {
			t.Errorf("the other account has %d entries", n)
		}
	})
}

func (c *client) closeCode() string {
	c.l.t.Helper()
	c.post("/api/me/close/code", nil).is(202)
	return c.l.lastCode()
}

func TestCloseAccountLimits(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		l.mail.fail(true)
		c.post("/api/me/close/code", nil).fails(502, "mail_failed")
		l.mail.fail(false)
		ticket := c.post("/api/me/close/code", nil).is(202).str("ticket")
		code := l.lastCode()
		wrong := "111111"
		if code == wrong {
			wrong = "222222"
		}
		c.post("/api/me/close/resend", object2{"ticket": ticket}).fails(429, "too_many")
		for range codeTries - 1 {
			c.post("/api/me/close", object2{"ticket": ticket, "code": wrong}).fails(422, "wrong_code")
		}
		c.post("/api/me/close", object2{"ticket": ticket, "code": wrong}).fails(410, "code_expired")
		c.post("/api/me/close", object2{"ticket": ticket, "code": code}).fails(410, "code_expired")
		c.post("/api/me/close/resend", object2{"ticket": "unknown"}).fails(410, "start_again")
		c.post("/api/me/close/resend", object2{"ticket": ""}).fails(422, "invalid", "ticket")
		l.clock.add(time.Minute)
		l.mail.fail(true)
		c.post("/api/me/close/resend", object2{"ticket": ticket}).fails(502, "mail_failed")
		l.mail.fail(false)
		for range hourlyMails - 2 {
			c.post("/api/me/close/code", nil).is(202)
		}
		c.post("/api/me/close/code", nil).fails(429, "too_many")
		c.get("/api/slips")
	})
}

func TestCloseAccountWithoutMail(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		c.post("/api/join", object2{"name": "Asha", "email": "asha@example.com", "password": pass}).is(202)
		c.post("/api/me/close/code", nil).fails(502, "mail_failed")
		for range 8 {
			c.post("/api/me/close", object2{"password": "wrong"}).fails(422, "invalid", "password")
		}
		c.post("/api/me/close", object2{"password": pass}).fails(429, "too_many")
		l.clock.add(quarter)
		c.post("/api/me/close", object2{"password": pass}).is(204)
		c.isOut()
	}, func(c *Config) { c.VerifyEmail, c.Mail = false, nil })
}

func TestSample(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		c.post("/api/sample", nil).is(201).wants("sample", true, "name", "Sample book")
		m := c.get("/api/months/2026-12").wants("phase", "current", "salary.in_hand", 3800000)
		if m.num("spent") == 0 || m.num("saved") == 0 || m.size("bills") != 5 || m.num("left") <= 0 {
			t.Errorf("the sample month is thin: %s", m.Raw)
		}
		c.post("/api/me/password", object2{"current": "none", "password": "another long one"}).fails(403, "sample_account")
		c.post("/api/me/close/code", nil).fails(403, "sample_account")
		c.post("/api/sign-out-others", nil).is(204)
		if n := len(l.mail.all()); n != 0 {
			t.Errorf("a sample book sent %d letters", n)
		}
		l.clock.add(sampleLife + time.Minute)
		c.send("GET", "/api/slips", nil).fails(401, "signed_out")
		if err := l.app.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := l.app.store.DB().QueryRow("SELECT (SELECT COUNT(*) FROM users) + (SELECT COUNT(*) FROM entries)").Scan(&n); err != nil || n != 0 {
			t.Errorf("%d rows of the sample stay, %v", n, err)
		}
		for range 9 {
			l.client().post("/api/sample", nil).is(201)
		}
		c = l.client()
		c.post("/api/sample", nil).is(201)
		c.post("/api/sample", nil).fails(429, "too_many")
		c.post("/api/me/close", object2{"password": ""}).is(204)
	})
	each(t, func(t *testing.T, l *lab) {
		l.client().post("/api/sample", nil).fails(403, "samples_closed")
	}, func(c *Config) { c.Samples = false })
}

func TestLimitsSurviveARestart(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		for range 8 {
			l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": "guess"}).fails(401, "wrong_login")
		}
		l.restart()
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).fails(429, "too_many")
		l.clock.add(quarter)
		l.client().post("/api/sign-in", object2{"email": "asha@example.com", "password": pass}).is(200)
	})
}

func TestResetLetterGoesOutBeforeTheAnswer(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		before := len(l.mail.all())
		l.app.pace.Store(int64(40 * time.Millisecond))
		start := time.Now()
		l.client().post("/api/forgot", object2{"email": "stranger@example.com"}).is(202)
		if took := time.Since(start); took < 30*time.Millisecond {
			t.Errorf("an unknown address was answered in %v, which gives it away", took)
		}
		if n := len(l.mail.all()); n != before {
			t.Errorf("%d letters went to an address without an account", n-before)
		}
		l.client().post("/api/forgot", object2{"email": "asha@example.com"}).is(202)
		if n := len(l.mail.all()); n != before+1 {
			t.Error("the answer came before the letter was sent")
		}
		if l.app.pace.Load() == int64(40*time.Millisecond) {
			t.Error("the waiting time does not follow the mail server")
		}
	}, func(c *Config) { c.AwaitMail = true })
}
