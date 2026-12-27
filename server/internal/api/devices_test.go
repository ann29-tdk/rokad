package api

import (
	"strings"
	"testing"
	"time"
)

func TestDevices(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		laptop, stranger := l.laptop().join("asha"), l.phone().join("ravi")
		l.clock.add(time.Minute)
		phone := l.phone()
		phone.signIn("asha")
		a := laptop.get("/api/devices")
		if a.size("devices") != 2 {
			t.Fatalf("devices are %s", a.Raw)
		}
		a.wants("devices.0.device", "Chrome on Windows", "devices.0.place", "Ranchi, India", "devices.0.here", true, "devices.0.since", int(l.clock.Now().Add(-time.Minute).UnixMilli()))
		a.wants("devices.1.device", "Chrome on Android", "devices.1.place", "New Delhi, India", "devices.1.here", false)
		if strings.Contains(string(a.Raw), "digest") {
			t.Error("the answer shows how sessions are stored")
		}
		id, own := a.str("devices.1.id"), a.str("devices.0.id")
		stranger.send("DELETE", "/api/devices/"+id, nil).fails(404, "not_found")
		stranger.get("/api/devices").wants("devices.0.here", true)

		laptop.send("DELETE", "/api/devices/"+id, nil).is(204)
		phone.isOut()
		laptop.send("DELETE", "/api/devices/"+id, nil).fails(404, "not_found")
		letter := l.lastLetter(mine, "Signed out of Rokad on Chrome on Android")
		if !strings.Contains(letter.Text, "Signed out: Chrome on Android, New Delhi, India\nAsked from: Chrome on Windows, Ranchi, India\n") {
			t.Errorf("the letter says %q", letter.Text)
		}

		done := laptop.send("DELETE", "/api/devices/"+own, nil).is(204)
		if !strings.Contains(done.Header.Get("Set-Cookie"), "Max-Age=0") {
			t.Errorf("the cookie stays: %q", done.Header.Get("Set-Cookie"))
		}
		laptop.isOut()
		l.lastLetter(mine, "Signed out of Rokad on Chrome on Windows")
	})
}

func TestSignOutOthers(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		laptop := l.laptop().join("asha")
		laptop.post("/api/sign-out-others", nil).is(204)
		before := len(l.titles(mine))
		one, two := l.phone(), l.client()
		one.signIn("asha")
		two.signIn("asha")
		laptop.post("/api/sign-out-others", nil).is(204)
		one.isOut()
		two.isOut()
		laptop.get("/api/slips")
		if after := l.titles(mine)[before:]; len(after) != 3 || after[2] != "Signed out of Rokad on 2 devices" {
			t.Errorf("the letters are %q", after)
		}
	})
}

func TestDeviceFollowsItsOwner(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		c := l.phone().join("asha")
		c.city = "Pune"
		c.get("/api/devices").wants("devices.0.place", "New Delhi, India")
		l.clock.add(2 * time.Hour)
		c.get("/api/devices").wants("devices.0.place", "Pune, India", "devices.0.seen", int(l.clock.Now().UnixMilli()))
		if _, err := l.app.store.DB().Exec("UPDATE sessions SET id = '', device = '', place = ''"); err != nil {
			t.Fatal(err)
		}
		a := c.get("/api/devices").wants("devices.0.device", "Chrome on Android", "devices.0.place", "Pune, India")
		if a.str("devices.0.id") == "" {
			t.Error("an older session has no name to sign it out by")
		}
		other := l.client()
		other.signIn("asha")
		if _, err := l.app.store.DB().Exec("UPDATE sessions SET device = '' WHERE id <> $1", a.str("devices.0.id")); err != nil {
			t.Fatal(err)
		}
		all := c.get("/api/devices")
		if !strings.Contains(string(all.Raw), unnamed) {
			t.Errorf("an older session is shown as %s", all.Raw)
		}
		c.post("/api/sign-out-others", nil).is(204)
		l.lastLetter(mine, "Signed out of Rokad on "+unnamed)
	})
}

func TestPlacesAreOnlyTrustedOnVercel(t *testing.T) {
	each(t, func(t *testing.T, l *lab) {
		l.laptop().join("asha").get("/api/devices").wants("devices.0.place", "", "devices.0.device", "Chrome on Windows")
		if text := l.lastLetter(mine, "Your Rokad account is open").Text; strings.Contains(text, "Place:") || strings.Contains(text, "town nearby") {
			t.Errorf("the letter made up a place: %q", text)
		}
	}, func(c *Config) { c.Places = false })
}
