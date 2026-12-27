package api

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"rokad/internal/passkey"
	"rokad/internal/passkey/passkeytest"
)

func (l *lab) site() passkey.Site {
	u, _ := url.Parse(l.http.URL)
	return passkey.Site{Host: u.Hostname(), Origin: l.http.URL}
}

func (c *client) addPasskey(d *passkeytest.Device) *answer {
	c.l.t.Helper()
	ask := c.post("/api/passkeys/new", object2{"password": pass}).is(200)
	client, attestation := d.Create(c.l.site(), ask.str("challenge"))
	return c.post("/api/passkeys", object2{"client_data": passkey.B64.EncodeToString(client), "attestation": passkey.B64.EncodeToString(attestation)})
}

func (c *client) usePasskey(d *passkeytest.Device, person string) *answer {
	c.l.t.Helper()
	return c.answerPasskey(d, person, c.post("/api/sign-in/passkey", nil).is(200).str("challenge"))
}

func (c *client) answerPasskey(d *passkeytest.Device, person, challenge string) *answer {
	c.l.t.Helper()
	client, data, signature := d.Get(c.l.site(), challenge)
	return c.post("/api/sign-in/passkey/confirm", object2{
		"id": passkey.B64.EncodeToString(d.ID), "client_data": passkey.B64.EncodeToString(client), "authenticator_data": passkey.B64.EncodeToString(data), "signature": passkey.B64.EncodeToString(signature), "user_handle": person,
	})
}

func TestPasskeys(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.laptop().join("asha")
		secret, _ := c.turnOnApp()
		if secret == "" {
			t.Fatal("the app is not on")
		}
		c.post("/api/passkeys/new", object2{"password": "wrong"}).fails(422, "invalid", "password")
		ask := c.post("/api/passkeys/new", object2{"password": pass}).is(200)
		ask.wants("rp.id", "127.0.0.1", "rp.name", "Rokad", "user.name", mine, "user.displayName", "asha", "attestation", "none", "authenticatorSelection.userVerification", "required", "authenticatorSelection.residentKey", "required", "pubKeyCredParams.0.alg", passkey.ES256)
		person := ask.str("user.id")
		for _, algorithm := range passkey.Algorithms {
			d := passkeytest.New(algorithm)
			added := c.addPasskey(d).is(201).wants("name", "Chrome on Windows", "synced", false, "used_at", nil)
			l.lastLetter(mine, "A passkey was added to your Rokad account")
			other := l.phone()
			other.usePasskey(d, person).is(200).wants("name", "asha")
			other.get("/api/slips")
			if text := l.lastLetter(mine, "New sign-in to Rokad on Chrome on Android").Text; !strings.Contains(text, "Opened with: Passkey, Chrome on Windows") {
				t.Errorf("the letter says %q", text)
			}
			other.usePasskey(d, "").is(200)
			if list := c.get("/api/security"); list.at("passkeys.0.used_at") == nil || strings.Contains(string(list.Raw), "public") {
				t.Errorf("the list is %s", list.Raw)
			}
			c.send("DELETE", "/api/passkeys/"+added.str("id"), nil).is(204)
			l.lastLetter(mine, "A passkey was removed from your Rokad account")
			l.phone().usePasskey(d, person).fails(401, "wrong_passkey")
			c.send("DELETE", "/api/passkeys/"+added.str("id"), nil).fails(404, "not_found")
		}
	})
}

func TestPasskeyRefusals(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		asha, ravi := l.join("asha"), l.join("ravi")
		d := passkeytest.New(passkey.ES256)
		asha.addPasskey(d).is(201)
		asha.addPasskey(d).fails(409, "passkey_known")
		ravi.addPasskey(d).fails(409, "passkey_known")

		ask := asha.post("/api/passkeys/new", object2{"password": pass}).is(200)
		if ask.size("excludeCredentials") != 1 || ask.str("excludeCredentials.0.id") != passkey.B64.EncodeToString(d.ID) {
			t.Errorf("known passkeys are %s", ask.Raw)
		}
		stranger := ravi.post("/api/passkeys/new", object2{"password": pass}).is(200).str("user.id")
		c := l.client()
		c.usePasskey(d, stranger).fails(401, "wrong_passkey")
		c.usePasskey(passkeytest.New(passkey.ES256), "").fails(401, "wrong_passkey")
		d.Origin = "https://rokad.evil"
		c.usePasskey(d, "").fails(401, "wrong_passkey")
		d.Origin = ""
		d.Counter = 1
		c.usePasskey(d, "").is(200)
		d.Counter = 0
		c.usePasskey(d, "").fails(401, "wrong_passkey")
		d.Counter = 5

		challenge := c.post("/api/sign-in/passkey", nil).is(200).str("challenge")
		l.client().answerPasskey(d, "", challenge).is(200)
		l.client().answerPasskey(d, "", challenge).fails(410, "start_again")
		challenge = c.post("/api/sign-in/passkey", nil).is(200).str("challenge")
		l.clock.add(passkeyLife + time.Second)
		c.answerPasskey(d, "", challenge).fails(410, "start_again")
		c.answerPasskey(d, "", "made up").fails(410, "start_again")

		fresh := passkeytest.New(passkey.ES256)
		mixed := asha.post("/api/passkeys/new", object2{"password": pass}).is(200).str("challenge")
		c.answerPasskey(d, "", mixed).fails(410, "start_again")
		client, attestation := fresh.Create(l.site(), mixed)
		body := object2{"client_data": passkey.B64.EncodeToString(client), "attestation": passkey.B64.EncodeToString(attestation)}
		ravi.post("/api/passkeys", body).fails(410, "start_again")
		asha.post("/api/passkeys", body).fails(410, "start_again")

		fresh.Host = "rokad.evil"
		asha.addPasskey(fresh).fails(422, "bad_passkey")
		fresh.Host, fresh.Flags = "", 1
		asha.addPasskey(fresh).fails(422, "bad_passkey")

		asha.post("/api/passkeys", object2{"client_data": "%%", "attestation": ""}).fails(422, "invalid", "client_data", "attestation")
		asha.post("/api/passkeys", object2{"client_data": "e30", "attestation": "e30"}).fails(410, "start_again")
		c.post("/api/sign-in/passkey/confirm", object2{"id": "", "client_data": "", "authenticator_data": "", "signature": "", "user_handle": strings.Repeat("x", 200)}).fails(422, "invalid", "id", "client_data", "authenticator_data", "signature", "user_handle")
	})
}

func TestPasskeyRoom(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.join("asha")
		early := c.post("/api/passkeys/new", object2{"password": pass}).is(200).str("challenge")
		for range mostPasskeys {
			c.addPasskey(passkeytest.New(passkey.ES256)).is(201)
		}
		c.post("/api/passkeys/new", object2{"password": pass}).fails(409, "passkeys_full")
		client, attestation := passkeytest.New(passkey.ES256).Create(l.site(), early)
		c.post("/api/passkeys", object2{"client_data": passkey.B64.EncodeToString(client), "attestation": passkey.B64.EncodeToString(attestation)}).fails(409, "passkeys_full")
		if n := c.get("/api/security").size("passkeys"); n != mostPasskeys {
			t.Errorf("%d passkeys are kept", n)
		}
	})
}

func TestQuestionsAreLimited(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.client()
		for range 30 {
			c.post("/api/sign-in/passkey", nil).is(200)
			c.post("/api/scan", nil).is(201)
		}
		c.post("/api/sign-in/passkey", nil).fails(429, "too_many")
		c.post("/api/scan", nil).fails(429, "too_many")
	})
}
