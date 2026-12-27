package api

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"rokad/internal/mail"
)

const mine = "asha@example.com"

func TestLettersAboutTheAccount(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		laptop := l.laptop().join("asha")
		welcome := l.lastLetter(mine, "Your Rokad account is open")
		for _, part := range []string{"Hello asha,", "Device: Chrome on Windows\n", "Place: Ranchi, India\n", "Time: 17 December 2026, 11:30 am IST\n", "a town nearby"} {
			if !strings.Contains(welcome.Text, part) {
				t.Errorf("the first letter has no %q in %q", part, welcome.Text)
			}
		}
		if !strings.Contains(welcome.HTML, ">Ranchi, India</td>") {
			t.Error("the place is missing in the HTML letter")
		}

		phone := l.phone()
		phone.signIn("asha")
		in := l.lastLetter(mine, "New sign-in to Rokad on Chrome on Android")
		if !strings.Contains(in.Text, "Place: New Delhi, India") || !strings.Contains(in.Text, "Opened with: Password") {
			t.Errorf("the sign-in letter says %q", in.Text)
		}

		l.clock.add(90 * time.Minute)
		phone.post("/api/sign-out", nil).is(204)
		out := l.lastLetter(mine, "Signed out of Rokad on Chrome on Android")
		if !strings.Contains(out.Text, "You signed out of your cash book on this device.") || !strings.Contains(out.Text, "Place: New Delhi, India") || !strings.Contains(out.Text, "Time: 17 December 2026, 1:00 pm IST") {
			t.Errorf("the sign-out letter says %q", out.Text)
		}

		laptop.post("/api/me/password", object2{"current": pass, "password": "another long one"}).is(204)
		l.lastLetter(mine, "Your Rokad password was changed")
		ticket := l.phone().post("/api/forgot", object2{"email": mine}).is(202).str("ticket")
		before := len(l.titles(mine))
		l.phone().post("/api/forgot/confirm", object2{"ticket": ticket, "code": l.lastCode(), "password": "a third long one"}).is(200)
		after := l.titles(mine)[before:]
		if !slices.Equal(after, []string{"Your Rokad password was changed"}) {
			t.Errorf("a reset sent %q", after)
		}
	})
}

func TestLettersAboutSignInsCanBeSwitchedOff(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		c.get("/api/start").wants("user.notices", true)
		c.send("PATCH", "/api/me", object2{"notices": false}).is(200).wants("notices", false)
		before := len(l.titles(mine))
		l.laptop().signIn("asha")
		c.post("/api/sign-out-others", nil).is(204)
		c.post("/api/sign-out", nil).is(204)
		if after := l.titles(mine)[before:]; len(after) != 0 {
			t.Errorf("still got %q", after)
		}
		c.signIn("asha")
		c.post("/api/me/password", object2{"current": pass, "password": "another long one"}).is(204)
		l.lastLetter(mine, "Your Rokad password was changed")
	})
}

func TestLettersWaitForAMailServer(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		before := len(l.titles(mine))
		l.mail.fail(true)
		l.laptop().signIn("asha")
		l.app.Wait()
		l.mail.fail(false)
		if err := l.app.Deliver(t.Context()); err != nil || len(l.titles(mine)) != before {
			t.Fatalf("the letter was tried again at once, %v", err)
		}
		l.clock.add(letterWaits[0] + time.Second)
		if err := l.app.Deliver(t.Context()); err != nil {
			t.Fatal(err)
		}
		if after := l.titles(mine)[before:]; !slices.Equal(after, []string{"New sign-in to Rokad on Chrome on Windows"}) {
			t.Errorf("got %q", after)
		}

		l.mail.fail(true)
		l.laptop().signIn("asha")
		l.app.Wait()
		for i, wait := range letterWaits {
			var left int
			l.app.store.DB().QueryRow("SELECT COUNT(*) FROM letters").Scan(&left)
			if left != 1 {
				t.Fatalf("%d letters wait after %d tries", left, i+1)
			}
			l.clock.add(wait + time.Second)
			if err := l.app.Deliver(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		var left int
		if err := l.app.store.DB().QueryRow("SELECT COUNT(*) FROM letters").Scan(&left); err != nil || left != 0 {
			t.Errorf("%d letters are kept for ever, %v", left, err)
		}
	})
}

func TestLettersOnAServerThatPauses(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		waiting := func(a *answer) bool { return a.Header.Get("X-Letters") == "waiting" }
		if got := l.titles(mine); len(got) != 1 {
			t.Fatalf("a letter left before it was asked for: %q", got)
		}
		c.send("POST", "/api/letters", nil).is(204)
		if got := l.titles(mine); len(got) != 2 {
			t.Fatalf("the first letter did not leave: %q", got)
		}
		if a := l.laptop().signIn("asha"); !waiting(a) {
			t.Error("the answer does not mention the letter")
		}
		if waiting(c.get("/api/slips")) {
			t.Error("a plain answer asks for letters")
		}
		l.client().send("POST", "/api/letters", nil).is(204)
		l.lastLetter(mine, "New sign-in to Rokad on Chrome on Windows")
		if a := c.post("/api/sign-out", nil).is(204); !waiting(a) {
			t.Error("signing out does not mention the letter")
		}
		if err := l.app.Deliver(t.Context()); err != nil {
			t.Fatal(err)
		}
		l.lastLetter(mine, "Signed out of Rokad on An unknown device")
	}, func(c *Config) { c.AwaitMail = true })
}

func TestLettersAreCapped(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		for i := range 40 {
			if i%20 == 0 {
				l.clock.add(quarter)
			}
			c.post("/api/sign-out", nil).is(204)
			c.signIn("asha")
		}
		n := 0
		for _, title := range l.titles(mine) {
			if strings.Contains(title, "sign-in") || strings.Contains(title, "Signed out") {
				n++
			}
		}
		if n != 30 {
			t.Errorf("%d letters went out in one hour", n)
		}
		c.post("/api/me/password", object2{"current": pass, "password": "another long one"}).is(204)
		l.lastLetter(mine, "Your Rokad password was changed")
	})
}

func TestLettersLeaveOnce(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.join("asha")
		before := len(l.titles(mine))
		l.mail.fail(true)
		for range 12 {
			l.laptop().signIn("asha")
		}
		l.app.Wait()
		l.mail.fail(false)
		l.clock.add(time.Hour)
		twin, err := New(l.app.store, l.app.cfg)
		if err != nil {
			t.Fatal(err)
		}
		var wait sync.WaitGroup
		for _, app := range []*Server{l.app, twin, l.app, twin} {
			wait.Go(func() {
				if err := app.Deliver(t.Context()); err != nil {
					t.Error(err)
				}
			})
		}
		wait.Wait()
		if n := len(l.titles(mine)) - before; n != 12 {
			t.Errorf("12 letters became %d", n)
		}
	})
}

func TestLettersReadWell(t *testing.T) {
	e := mail.Event{Device: "Chrome on Windows", Place: "Ranchi, India", When: time.Date(2026, 12, 27, 9, 5, 0, 0, india)}
	far := mail.Event{Device: "Safari on iPhone", When: e.When}
	for name, m := range map[string]mail.Message{
		"welcome": mail.Welcome(mine, "Asha <b>", e), "changed": mail.PasswordChanged(mine, "Asha", e), "in": mail.SignedIn(mine, "Asha", "Password", far),
		"out": mail.SignedOut(mine, "Asha", []mail.Event{e}, e, true), "one": mail.SignedOut(mine, "Asha", []mail.Event{far}, e, false), "many": mail.SignedOut(mine, "Asha", []mail.Event{e, far}, e, false),
		"on": mail.SecondStepOn(mine, "Asha", e), "off": mail.SecondStepOff(mine, "Asha", e), "spares": mail.NewSpares(mine, "Asha", e),
		"added": mail.PasskeyAdded(mine, "Asha", "Windows Hello", e), "removed": mail.PasskeyRemoved(mine, "Asha", "Windows Hello", e), "closed": mail.Closed(mine, "Asha", e), "close": mail.CloseCode(mine, "Asha", "123456", 10),
	} {
		if strings.ContainsAny(m.Text+m.Subject, ";—–") || strings.Contains(m.HTML, "<b>") || !strings.HasPrefix(m.Text, "Hello Asha") || len(m.Subject) > 78 {
			t.Errorf("%s reads %q %q", name, m.Subject, m.Text)
		}
		if name != "close" && !strings.Contains(m.Text, "Time: 27 December 2026, 9:05 am IST") {
			t.Errorf("%s has no time: %q", name, m.Text)
		}
	}
	many := mail.SignedOut(mine, "Asha", []mail.Event{e, far}, e, false)
	if many.Subject != "Signed out of Rokad on 2 devices" || !strings.Contains(many.Text, "Signed out: Chrome on Windows, Ranchi, India\nSigned out: Safari on iPhone\nAsked from: Chrome on Windows, Ranchi, India\n") {
		t.Errorf("the letter about two devices reads %q %q", many.Subject, many.Text)
	}
}
