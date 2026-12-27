package api

import (
	"slices"
	"strings"
	"testing"
	"time"

	"rokad/internal/otp"
)

func (l *lab) appCode(secret string, shift int64) string {
	l.t.Helper()
	code, err := otp.At(secret, otp.Step(l.clock.Now())+shift)
	if err != nil {
		l.t.Fatal(err)
	}
	return code
}

func (l *lab) wrongCode(secret string) string {
	l.t.Helper()
	for _, code := range []string{"000000", "111111", "222222", "333333"} {
		if _, ok := otp.Match(secret, code, l.clock.Now()); !ok {
			return code
		}
	}
	return ""
}

func (c *client) turnOnApp() (secret string, spares []string) {
	c.l.t.Helper()
	a := c.post("/api/authenticator", object2{"password": pass}).is(201)
	secret = a.str("secret")
	done := c.post("/api/authenticator/confirm", object2{"ticket": a.str("ticket"), "code": c.l.appCode(secret, 0)}).is(200)
	for _, code := range done.at("codes").([]any) {
		spares = append(spares, code.(string))
	}
	c.l.clock.add(time.Minute)
	return secret, spares
}

func TestAuthenticatorSetup(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.laptop().join("asha")
		c.get("/api/security").wants("app", false, "backup_codes", 0)
		c.post("/api/authenticator", object2{"password": ""}).fails(422, "invalid", "password")
		c.post("/api/authenticator", object2{"password": "wrong"}).fails(422, "invalid", "password")
		a := c.post("/api/authenticator", object2{"password": pass}).is(201)
		ticket, secret := a.str("ticket"), a.str("secret")
		if want := "otpauth://totp/Rokad:asha%40example.com?secret=" + secret + "&issuer=Rokad"; a.str("address") != want || len(secret) != 32 {
			t.Errorf("the address is %s", a.str("address"))
		}
		c.get("/api/security").wants("app", false)
		c.post("/api/authenticator/confirm", object2{"ticket": ticket, "code": "12"}).fails(422, "invalid", "code")
		c.post("/api/authenticator/confirm", object2{"ticket": ticket, "code": l.wrongCode(secret)}).fails(422, "wrong_code", "code")
		c.post("/api/authenticator/confirm", object2{"ticket": "unknown", "code": "123456"}).fails(410, "start_again")
		stranger := l.join("ravi")
		stranger.post("/api/authenticator/confirm", object2{"ticket": ticket, "code": l.appCode(secret, 0)}).fails(410, "start_again")
		code := l.appCode(secret, 0)
		done := c.post("/api/authenticator/confirm", object2{"ticket": ticket, "code": code[:3] + " " + code[3:]}).is(200)
		if done.size("codes") != spareCodes {
			t.Fatalf("got %s", done.Raw)
		}
		c.get("/api/security").wants("app", true, "backup_codes", spareCodes)
		if a := c.get("/api/start"); strings.Contains(string(a.Raw), secret) {
			t.Error("the secret is shown again")
		}
		l.lastLetter(mine, "Rokad now asks for a second code")
		c.post("/api/authenticator/confirm", object2{"ticket": ticket, "code": code}).fails(410, "start_again")
		c.post("/api/authenticator", object2{"password": pass}).fails(409, "already_on")

		one, two := stranger.post("/api/authenticator", object2{"password": pass}).is(201), stranger.post("/api/authenticator", object2{"password": pass}).is(201)
		stranger.post("/api/authenticator/confirm", object2{"ticket": one.str("ticket"), "code": l.appCode(one.str("secret"), 0)}).is(200)
		stranger.post("/api/authenticator/confirm", object2{"ticket": two.str("ticket"), "code": l.appCode(two.str("secret"), 0)}).fails(409, "already_on")
	})
}

func TestAuthenticatorSetupLimits(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		a := c.post("/api/authenticator", object2{"password": pass}).is(201)
		for range appTries - 1 {
			c.post("/api/authenticator/confirm", object2{"ticket": a.str("ticket"), "code": l.wrongCode(a.str("secret"))}).fails(422, "wrong_code")
		}
		c.post("/api/authenticator/confirm", object2{"ticket": a.str("ticket"), "code": l.wrongCode(a.str("secret"))}).fails(410, "start_again")
		c.post("/api/authenticator/confirm", object2{"ticket": a.str("ticket"), "code": l.appCode(a.str("secret"), 0)}).fails(410, "start_again")
		a = c.post("/api/authenticator", object2{"password": pass}).is(201)
		l.clock.add(appLife + time.Second)
		c.post("/api/authenticator/confirm", object2{"ticket": a.str("ticket"), "code": l.appCode(a.str("secret"), 0)}).fails(410, "start_again")
		for _, path := range []string{"/api/authenticator", "/api/authenticator/off", "/api/authenticator/codes", "/api/passkeys/new"} {
			for range 8 {
				c.post(path, object2{"password": "wrong"}).fails(422, "invalid", "password")
			}
			c.post(path, object2{"password": pass}).fails(429, "too_many")
			l.clock.add(quarter)
		}
		s := l.client()
		s.post("/api/sample", nil).is(201)
		for _, path := range []string{"/api/authenticator", "/api/authenticator/off", "/api/authenticator/codes", "/api/passkeys/new"} {
			s.post(path, object2{"password": "none"}).fails(403, "sample_account")
		}
	})
}

func TestSecondStep(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		secret, _ := l.join("asha").turnOnApp()
		c := l.laptop()
		a := c.signIn("asha").wants("user", nil)
		ticket := a.str("second")
		if a.Header.Get("Set-Cookie") != "" {
			t.Fatal("the password alone opened a session")
		}
		c.isOut()
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": "12"}).fails(422, "invalid", "code")
		wrong := c.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.wrongCode(secret)}).fails(422, "wrong_code", "code")
		if wrong.str("error.message") != "That code is not right. 4 tries left." {
			t.Errorf("the answer says %q", wrong.str("error.message"))
		}
		c.post("/api/join/confirm", object2{"ticket": ticket, "code": l.appCode(secret, 0)}).fails(410, "start_again")
		code := l.appCode(secret, 0)
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": code}).is(200).wants("name", "asha")
		c.get("/api/slips")
		if text := l.lastLetter(mine, "New sign-in to Rokad on Chrome on Windows").Text; !strings.Contains(text, "Opened with: Password and authenticator app") {
			t.Errorf("the letter says %q", text)
		}
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": code}).fails(410, "start_again")

		again := l.client()
		ticket = again.signIn("asha").str("second")
		used := again.post("/api/sign-in/second", object2{"ticket": ticket, "code": code}).fails(422, "wrong_code", "code")
		if !strings.Contains(used.str("error.message"), "already used") {
			t.Errorf("a used code gives %q", used.str("error.message"))
		}
		again.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.appCode(secret, -1)}).fails(422, "wrong_code")
		again.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.appCode(secret, 1)}).is(200)
		again.get("/api/slips")

		late := l.client()
		ticket = late.signIn("asha").str("second")
		l.clock.add(codeLife + time.Second)
		late.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.appCode(secret, 0)}).fails(410, "start_again")
	})
}

func TestSecondStepLimits(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		secret, spares := l.join("asha").turnOnApp()
		c := l.client()
		for range 2 {
			ticket := c.signIn("asha").str("second")
			for range codeTries - 1 {
				c.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.wrongCode(secret)}).fails(422, "wrong_code")
			}
			c.post("/api/sign-in/second", object2{"ticket": ticket, "code": "zzzzz-zzzzz"}).fails(410, "start_again")
		}
		ticket := c.signIn("asha").str("second")
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.appCode(secret, 0)}).fails(429, "too_many")
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": spares[0]}).fails(429, "too_many")
		l.clock.add(quarter)
		c.signIn("asha")
		ticket = c.signIn("asha").str("second")
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.appCode(secret, 0)}).is(200)
	})
}

func TestBackupCodes(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		owner := l.join("asha")
		_, spares := owner.turnOnApp()
		c := l.laptop()
		c.post("/api/sign-in/second", object2{"ticket": c.signIn("asha").str("second"), "code": " " + strings.ToUpper(spares[3]) + " "}).is(200)
		owner.get("/api/security").wants("backup_codes", spareCodes-1)
		if text := l.lastLetter(mine, "New sign-in to Rokad on Chrome on Windows").Text; !strings.Contains(text, "Opened with: Password and a backup code, 9 left") {
			t.Errorf("the letter says %q", text)
		}
		ticket := l.client().signIn("asha").str("second")
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": spares[3]}).fails(422, "wrong_code")

		var stored int
		if err := l.app.store.DB().QueryRow("SELECT COUNT(*) FROM spares WHERE digest LIKE $1", "%"+otp.Tidy(spares[0])+"%").Scan(&stored); err != nil || stored != 0 {
			t.Errorf("a backup code is stored as it is, %v", err)
		}

		fresh := owner.post("/api/authenticator/codes", object2{"password": pass}).is(200)
		if fresh.size("codes") != spareCodes || slices.Contains(spares, fresh.str("codes.0")) {
			t.Errorf("the new codes are %s", fresh.Raw)
		}
		l.lastLetter(mine, "You have new Rokad backup codes")
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": spares[0]}).fails(422, "wrong_code")
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": fresh.str("codes.0")}).is(200)
	})
}

func TestAuthenticatorOff(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.post("/api/authenticator/off", object2{"password": pass}).fails(409, "already_off")
		c.post("/api/authenticator/codes", object2{"password": pass}).fails(409, "already_off")
		secret, _ := c.turnOnApp()
		pending := l.client().signIn("asha").str("second")
		c.post("/api/authenticator/off", object2{"password": pass}).is(204)
		c.get("/api/security").wants("app", false, "backup_codes", 0)
		l.lastLetter(mine, "Rokad no longer asks for a second code")
		l.client().post("/api/sign-in/second", object2{"ticket": pending, "code": l.appCode(secret, 0)}).fails(410, "start_again")
		l.client().signIn("asha").wants("second", nil, "user.name", "asha")
		c.turnOnApp()
		c.get("/api/security").wants("app", true, "backup_codes", spareCodes)
	})
}

func TestResetNeedsTheSecondStep(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		owner := l.join("asha")
		secret, spares := owner.turnOnApp()
		thief := l.phone()
		ticket := thief.post("/api/forgot", object2{"email": mine}).is(202).str("ticket")
		second := thief.post("/api/forgot/confirm", object2{"ticket": ticket, "code": l.lastCode(), "password": "a stolen mailbox"}).is(200).wants("user", nil).str("second")
		thief.isOut()
		owner.get("/api/slips")
		l.client().signIn("asha")
		l.client().post("/api/sign-in", object2{"email": mine, "password": "a stolen mailbox"}).fails(401, "wrong_login")
		thief.post("/api/sign-in/second", object2{"ticket": second, "code": l.wrongCode(secret)}).fails(422, "wrong_code")
		if slices.Contains(l.titles(mine), "Your Rokad password was changed") {
			t.Error("a letter says the password changed, and it did not")
		}
		thief.post("/api/sign-in/second", object2{"ticket": second, "code": spares[0]}).is(200)
		thief.get("/api/slips")
		owner.isOut()
		l.lastLetter(mine, "Your Rokad password was changed")
		l.client().post("/api/sign-in", object2{"email": mine, "password": "a stolen mailbox"}).is(200).wants("user", nil)
	})
}

func TestANewPasswordEndsOldTickets(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		owner := l.join("asha")
		secret, _ := owner.turnOnApp()
		c := l.client()
		ticket := c.signIn("asha").str("second")
		owner.post("/api/me/password", object2{"current": pass, "password": "another long one"}).is(204)
		c.post("/api/sign-in/second", object2{"ticket": ticket, "code": l.appCode(secret, 0)}).fails(410, "start_again")
	})
}

func TestOneCodeOpensOneSession(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		secret, _ := l.join("asha").turnOnApp()
		code := l.appCode(secret, 0)
		tickets := make([]string, 6)
		for i := range tickets {
			tickets[i] = l.client().signIn("asha").str("second")
		}
		done := make(chan int, len(tickets))
		for _, ticket := range tickets {
			go func() {
				done <- l.client().post("/api/sign-in/second", object2{"ticket": ticket, "code": code}).Status
			}()
		}
		opened := 0
		for range tickets {
			if <-done == 200 {
				opened++
			}
		}
		if opened != 1 {
			t.Errorf("one code opened %d sessions", opened)
		}
	})
}
