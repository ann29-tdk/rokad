package mail

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"testing"
	"time"

	"rokad/internal/mail/mailtest"
)

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func parts(t *testing.T, raw string) (netmail.Header, []string) {
	t.Helper()
	m, err := netmail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	r := multipart.NewReader(m.Body, params["boundary"])
	for {
		part, err := r.NextRawPart()
		if err == io.EOF {
			return m.Header, out
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(body))
	}
}

func open(t *testing.T, scheme, user, password string, s *mailtest.Server) *SMTP {
	t.Helper()
	address := url.URL{Scheme: scheme, User: url.UserPassword(user, password), Host: s.Addr}
	sender, err := Open(address.String(), "", "Rokad <book@example.com>", quiet())
	if err != nil {
		t.Fatal(err)
	}
	smtp := sender.(*SMTP)
	smtp.Config.RootCAs = s.Roots
	return smtp
}

func TestSMTP(t *testing.T) {
	for scheme, implicit := range map[string]bool{"smtp": false, "smtps": true} {
		t.Run(scheme, func(t *testing.T) {
			s, err := mailtest.Start("post", "p@ss:word/1", implicit)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := open(t, scheme, "post", "p@ss:word/1", s).Send(t.Context(), JoinCode("asha@example.com", "Asha", "042917", 10)); err != nil {
				t.Fatal(err)
			}
			letters := s.Letters()
			if len(letters) != 1 || letters[0].From != "book@example.com" || letters[0].To != "asha@example.com" {
				t.Fatalf("got %+v", letters)
			}
			header, body := parts(t, letters[0].Data)
			if header.Get("Subject") != "042917 is your Rokad code" || header.Get("From") != `"Rokad" <book@example.com>` || header.Get("Date") == "" || header.Get("Message-ID") == "" {
				t.Errorf("header is %v", header)
			}
			if len(body) != 2 || !strings.Contains(body[0], "\r\n042917\r\n") || !strings.Contains(body[1], ">042917<") || !strings.Contains(body[1], "रोकड़") {
				t.Errorf("body is %q", body)
			}
			if err := open(t, scheme, "post", "wrong", s).Send(t.Context(), JoinCode("asha@example.com", "Asha", "1", 10)); err == nil {
				t.Error("a wrong password was accepted")
			}
			if err := open(t, scheme, "post", "p@ss:word/1", s).Send(t.Context(), JoinCode("nobody@example.com", "X", "1", 10)); err == nil {
				t.Error("a refused address gave no error")
			}
		})
	}
}

func TestSMTPChecksCertificates(t *testing.T) {
	s, err := mailtest.Start("post", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sender := open(t, "smtp", "post", "secret", s)
	sender.Config.RootCAs = nil
	if err := sender.Send(t.Context(), JoinCode("a@example.com", "A", "1", 10)); err == nil || len(s.Letters()) != 0 {
		t.Fatal("mail went to a server with an unknown certificate")
	}
}

func TestBrevo(t *testing.T) {
	var got map[string]any
	var key string
	answer := http.StatusCreated
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("api-key")
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(answer)
		io.WriteString(w, `{"messageId":"1"}`)
	}))
	defer api.Close()
	sender, err := Open("brevo://xkeysib-123", "", "Rokad <book@example.com>", quiet())
	if err != nil {
		t.Fatal(err)
	}
	brevo := sender.(*Brevo)
	brevo.Endpoint = api.URL
	if err := brevo.Send(t.Context(), ResetCode("asha@example.com", "Asha", "700123", 10)); err != nil {
		t.Fatal(err)
	}
	from, to := got["sender"].(map[string]any), got["to"].([]any)[0].(map[string]any)
	if key != "xkeysib-123" || from["email"] != "book@example.com" || from["name"] != "Rokad" || to["email"] != "asha@example.com" || got["subject"] != "700123 is your Rokad password code" {
		t.Errorf("key %q, body %v", key, got)
	}
	answer = http.StatusUnauthorized
	if err := brevo.Send(t.Context(), ResetCode("asha@example.com", "Asha", "1", 10)); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("got %v", err)
	}
}

func TestOpen(t *testing.T) {
	if s, err := Open("", "", "", quiet()); s != nil || err != nil {
		t.Errorf("got %v, %v", s, err)
	}
	for _, bad := range [][2]string{{"http://x", "a@b.co"}, {"smtp://", "a@b.co"}, {"smtp://h:587", "nonsense"}, {"brevo://", "a@b.co"}, {"::", "a@b.co"}} {
		if _, err := Open(bad[0], "", bad[1], quiet()); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	var log bytes.Buffer
	s, _ := Open("log:", "", "", slog.New(slog.NewTextHandler(&log, nil)))
	if s.Send(t.Context(), AlreadyJoined("a@example.com", "A")) != nil || !strings.Contains(log.String(), "already has a cash book") {
		t.Errorf("log is %s", log.String())
	}
}

func TestMailboxAddress(t *testing.T) {
	for _, c := range []struct{ address, password string }{
		{"smtps://you@gmail.com@smtp.gmail.com:465", "abcdefghijklmnop"},
		{"smtps://you@gmail.com@smtp.gmail.com:465", "Abcd efgh ijkl mnop"},
		{"smtps://you@gmail.com@smtp.gmail.com", "abcd\u00a0efgh\u00a0ijkl\u00a0mnop"},
		{"smtps://you@gmail.com:an old one@smtp.gmail.com", "abcd efgh ijkl mnop"},
		{"smtps://you%40gmail.com:abcdefghijklmnop@smtp.gmail.com:465", ""},
		{" smtps://you@gmail.com:abcd efgh ijkl mnop@smtp.gmail.com\n", ""},
	} {
		s, err := Open(c.address, c.password, "", quiet())
		if err != nil {
			t.Errorf("%q gave %v", c, err)
			continue
		}
		got := s.(*SMTP)
		if got.Addr != "smtp.gmail.com:465" || !got.Implicit || got.From.String() != `"Rokad" <you@gmail.com>` {
			t.Errorf("%q gave %+v", c, got)
		}
		_, secret, err := got.Auth.Start(&smtp.ServerInfo{Name: "smtp.gmail.com", TLS: true})
		if err != nil || string(secret) != "\x00you@gmail.com\x00abcdefghijklmnop" {
			t.Errorf("%q signs in with %q, %v", c, secret, err)
		}
	}
	s, err := Open("smtp://post@smtp.example.com:587", "Two Words", "Khata <book@example.com>", quiet())
	if err != nil || s.(*SMTP).From.Address != "book@example.com" {
		t.Fatalf("a chosen sender gave %+v, %v", s, err)
	}
	if _, secret, _ := s.(*SMTP).Auth.Start(&smtp.ServerInfo{Name: "smtp.example.com", TLS: true}); string(secret) != "\x00post\x00Two Words" {
		t.Errorf("another server gets %q", secret)
	}
	if s, err := Open("brevo:", "xkeysib-9", "book@example.com", quiet()); err != nil || s.(*Brevo).Key != "xkeysib-9" {
		t.Errorf("a key of its own gave %+v, %v", s, err)
	}
	for address, missing := range map[string]string{"smtp://apikey:x@smtp.example.com:587": "MAIL_FROM", "brevo://KEY": "MAIL_FROM", "smtps://you@gmail.com@smtp.gmail.com": "MAIL_PASSWORD"} {
		if s, err := Open(address, "", "", quiet()); s != nil || err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("%q without %s gave %v, %v", address, missing, s, err)
		}
	}
}

func TestNamesStayText(t *testing.T) {
	m := JoinCode("a@example.com", `<img src=x onerror=alert(1)>`, "1", 10)
	if strings.Contains(m.HTML, "<img") || !strings.Contains(m.HTML, "&lt;img") {
		t.Error("the name became markup")
	}
	if _, err := Build(&netmail.Address{Address: "a@b.co"}, Message{To: "a@b.co", Subject: "x\r\nBcc: y@z.co"}, m0()); err == nil {
		t.Error("a subject with a line break was accepted")
	}
	if _, err := Build(&netmail.Address{Address: "a@b.co"}, Message{To: "a@b.co\r\nBcc: y@z.co"}, m0()); err == nil {
		t.Error("an address with a line break was accepted")
	}
}

func m0() time.Time { return time.Unix(0, 0) }
