package api

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestScanToSignIn(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		phone := l.phone().join("asha")
		phone.turnOnApp()
		laptop := l.laptop()
		a := laptop.post("/api/scan", nil).is(201)
		key, code, number := a.str("key"), a.str("code"), a.num("number")
		laptop.post("/api/scan/check", object2{"key": key}).is(200).wants("state", "waiting", "user", nil)
		laptop.post("/api/scan/open", object2{"code": code}).fails(401, "signed_out")

		ask := phone.post("/api/scan/open", object2{"code": code}).is(200).wants("device", "Chrome on Windows", "place", "Ranchi, India")
		var choices []int
		for _, v := range ask.at("choices").([]any) {
			choices = append(choices, int(v.(float64)))
		}
		if len(choices) != 3 || !slices.Contains(choices, number) || !slices.IsSorted(choices) || choices[0] < 10 || choices[2] > 99 || choices[0] == choices[1] || choices[1] == choices[2] {
			t.Errorf("the choices are %v, the number is %d", choices, number)
		}
		laptop.post("/api/scan/check", object2{"key": key}).is(200).wants("state", "seen")
		phone.post("/api/scan/open", object2{"code": code}).is(200)
		phone.post("/api/scan/answer", object2{"code": code, "number": number}).is(200).wants("allowed", true)
		phone.post("/api/scan/answer", object2{"code": code, "number": number}).fails(410, "scan_gone")
		l.phone().post("/api/scan/check", object2{"key": code}).is(200).wants("state", "gone", "user", nil)

		in := laptop.post("/api/scan/check", object2{"key": key}).is(200).wants("state", "approved", "user.name", "asha")
		if in.Header.Get("Set-Cookie") == "" {
			t.Fatal("no session was opened")
		}
		laptop.get("/api/slips")
		if text := l.lastLetter(mine, "New sign-in to Rokad on Chrome on Windows").Text; !strings.Contains(text, "Opened with: A device that was already signed in") {
			t.Errorf("the letter says %q", text)
		}
		l.client().post("/api/scan/check", object2{"key": key}).is(200).wants("state", "gone")
		if n := phone.get("/api/devices").size("devices"); n != 2 {
			t.Errorf("%d devices are signed in", n)
		}
	})
}

func TestScanRefusals(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		phone, laptop := l.phone().join("asha"), l.laptop()
		a := laptop.post("/api/scan", nil).is(201)
		phone.post("/api/scan/answer", object2{"code": a.str("code"), "number": 0}).is(200).wants("allowed", false)
		laptop.post("/api/scan/check", object2{"key": a.str("key")}).is(200).wants("state", "refused", "user", nil)
		phone.post("/api/scan/answer", object2{"code": a.str("code"), "number": a.num("number")}).fails(410, "scan_gone")
		phone.post("/api/scan/open", object2{"code": a.str("code")}).fails(410, "scan_gone")
		laptop.isOut()

		a = laptop.post("/api/scan", nil).is(201)
		l.clock.add(scanLife + time.Second)
		laptop.post("/api/scan/check", object2{"key": a.str("key")}).is(200).wants("state", "gone")
		phone.post("/api/scan/open", object2{"code": a.str("code")}).fails(410, "scan_gone")
		phone.post("/api/scan/answer", object2{"code": a.str("code"), "number": a.num("number")}).fails(410, "scan_gone")

		a = laptop.post("/api/scan", nil).is(201)
		phone.post("/api/scan/answer", object2{"code": a.str("code"), "number": a.num("number")}).is(200)
		l.clock.add(scanLife + time.Second)
		laptop.post("/api/scan/check", object2{"key": a.str("key")}).is(200).wants("state", "gone")

		phone.post("/api/scan/open", object2{"code": ""}).fails(422, "invalid", "code")
		phone.post("/api/scan/open", object2{"code": "unknown"}).fails(410, "scan_gone")
		phone.post("/api/scan/answer", object2{"code": strings.Repeat("x", 100), "number": 1}).fails(422, "invalid", "code")
		laptop.post("/api/scan/check", object2{"key": ""}).fails(422, "invalid", "key")

		sample := l.client()
		sample.post("/api/sample", nil).is(201)
		a = laptop.post("/api/scan", nil).is(201)
		sample.post("/api/scan/open", object2{"code": a.str("code")}).fails(403, "sample_account")
		sample.post("/api/scan/answer", object2{"code": a.str("code"), "number": a.num("number")}).fails(403, "sample_account")

		phone.post("/api/scan/answer", object2{"code": a.str("code"), "number": a.num("number")}).is(200)
		phone.post("/api/me/close", object2{"ticket": phone.post("/api/me/close/code", nil).is(202).str("ticket"), "code": l.lastCode()}).is(204)
		laptop.post("/api/scan/check", object2{"key": a.str("key")}).is(200).wants("state", "gone")
		laptop.isOut()

		l.clock.add(2 * time.Hour)
		if err := l.app.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		var left int
		if err := l.app.store.DB().QueryRow("SELECT COUNT(*) FROM scans").Scan(&left); err != nil || left != 0 {
			t.Errorf("%d old requests stay, %v", left, err)
		}
	})
}

func TestOneScanOpensOneSession(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		phone := l.phone().join("asha")
		a := l.laptop().post("/api/scan", nil).is(201)
		phone.post("/api/scan/answer", object2{"code": a.str("code"), "number": a.num("number")}).is(200)
		done := make(chan string, 6)
		for range cap(done) {
			go func() { done <- l.client().post("/api/scan/check", object2{"key": a.str("key")}).str("state") }()
		}
		opened := 0
		for range cap(done) {
			if <-done == "approved" {
				opened++
			}
		}
		if opened != 1 {
			t.Errorf("one scan opened %d sessions", opened)
		}
	})
}
