package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"rokad/internal/auth"
	"rokad/internal/store"
)

func TestSettings(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"VERIFY_EMAIL": "off"}, ""},
		{map[string]string{"MAIL_URL": "log:"}, ""},
		{map[string]string{}, "sign-up codes need MAIL_URL"},
		{map[string]string{"VERIFY_EMAIL": "maybe"}, "VERIFY_EMAIL must be on or off"},
		{map[string]string{"VERIFY_EMAIL": "off", "TRUSTED_HOPS": "-1"}, "TRUSTED_HOPS must be a whole number"},
		{map[string]string{"VERIFY_EMAIL": "off", "TZ_NAME": "Mars/Base"}, "unknown time zone"},
		{map[string]string{"MAIL_URL": "ftp://x"}, "use smtp, smtps or brevo"},
	} {
		t.Run(c.want, func(t *testing.T) {
			for _, name := range []string{"VERIFY_EMAIL", "MAIL_URL", "MAIL_PASSWORD", "MAIL_FROM", "TRUSTED_HOPS", "TZ_NAME", "SIGNUPS"} {
				t.Setenv(name, c.env[name])
			}
			_, err := settings(log)
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
	t.Run("paused between visits", func(t *testing.T) {
		t.Setenv("VERCEL", "1")
		t.Setenv("VERCEL_GIT_COMMIT_SHA", "0123456789abcdef")
		cfg, err := settings(log)
		if err != nil || cfg.VerifyEmail || !cfg.AwaitMail || !cfg.Places || cfg.Hops != 1 || cfg.Version != "0123456" {
			t.Errorf("without a mail key got %+v, %v", cfg, err)
		}
		for address, on := range map[string]bool{"log:": true, "smtps://you@gmail.com:x@smtp.gmail.com": true, "smtps://you@gmail.com@smtp.gmail.com": false, "smtps://": false, "my password": false, "smtp://apikey:x@smtp.example.com": false} {
			t.Setenv("MAIL_URL", address)
			if cfg, err = settings(log); err != nil || cfg.VerifyEmail != on || (cfg.Mail != nil) != on {
				t.Errorf("with the mail address %q got %+v, %v", address, cfg, err)
			}
		}
		t.Setenv("MAIL_URL", "smtps://you@gmail.com@smtp.gmail.com")
		t.Setenv("MAIL_PASSWORD", "abcd efgh ijkl mnop")
		if cfg, err = settings(log); err != nil || !cfg.VerifyEmail || cfg.Mail == nil {
			t.Errorf("with a password of its own got %+v, %v", cfg, err)
		}
		t.Setenv("VERIFY_EMAIL", "on")
		t.Setenv("MAIL_URL", "my password")
		if _, err = settings(log); err == nil {
			t.Error("codes were asked for without a way to send them")
		}
	})
	t.Setenv("VERIFY_EMAIL", "off")
	t.Setenv("SIGNUPS", "closed")
	t.Setenv("ORIGINS", "https://a.example,https://b.example")
	cfg, err := settings(log)
	if err != nil || cfg.Signups || cfg.Places || !cfg.Secure || !cfg.Samples || cfg.Zone.String() != "Asia/Kolkata" || len(cfg.Origins) != 2 {
		t.Errorf("got %+v, %v", cfg, err)
	}
}

func TestCommands(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"openapi"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	var doc struct{ OpenAPI string }
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.OpenAPI != "3.1.0" {
		t.Errorf("got %v, %v", doc, err)
	}
	if err := run([]string{"dance"}, nil, &out); err == nil {
		t.Error("an unknown command was accepted")
	}
	t.Setenv("PORT", "1")
	if err := run([]string{"health"}, nil, &out); err == nil {
		t.Error("health passed without a server")
	}
}

func TestFilesAreRefusedWhereTheyDoNotLast(t *testing.T) {
	t.Setenv("VERCEL", "1")
	t.Setenv("DATABASE_URL", filepath.Join(t.TempDir(), "book.db"))
	if _, _, err := database(t.Context()); err == nil || !strings.Contains(err.Error(), "must be a Postgres address") {
		t.Errorf("got %v", err)
	}
}

func TestPasswd(t *testing.T) {
	auth.Rounds = 2
	t.Setenv("DATABASE_URL", filepath.Join(t.TempDir(), "sub", "book.db"))
	st, kind, err := database(t.Context())
	if err != nil || kind != "sqlite" {
		t.Fatalf("got %s, %v", kind, err)
	}
	if _, err := st.CreateUser(t.Context(), store.User{Email: "asha@example.com", Name: "Asha", Password: "none"}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	var out bytes.Buffer
	for text, bad := range map[string]bool{"short\n": true, "a long new password\n": false} {
		if err := run([]string{"passwd", "Asha@example.com"}, strings.NewReader(text), &out); (err != nil) != bad {
			t.Errorf("%q gave %v", text, err)
		}
	}
	if err := run([]string{"passwd", "nobody@example.com"}, strings.NewReader("a long new password\n"), &out); err == nil {
		t.Error("an unknown email was accepted")
	}
	if err := run([]string{"passwd"}, nil, &out); err == nil {
		t.Error("a missing email was accepted")
	}
	st, _, _ = database(t.Context())
	defer st.Close()
	u, err := st.UserByEmail(t.Context(), "asha@example.com")
	if err != nil || !auth.CheckPassword(u.Password, "a long new password") {
		t.Errorf("the password did not change, %v", err)
	}
}

func TestUnlock(t *testing.T) {
	t.Setenv("DATABASE_URL", filepath.Join(t.TempDir(), "book.db"))
	st, _, err := database(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	user, err := st.CreateUser(t.Context(), store.User{Email: "asha@example.com", Name: "Asha", Password: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.TurnOnSecond(t.Context(), user.ID, "SECRET", 1, []string{"one", "two"}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"unlock", "Asha@Example.com"}, nil, &out); err != nil || !strings.Contains(out.String(), "The authenticator app is off.") {
		t.Errorf("got %q, %v", out.String(), err)
	}
	user, err = st.User(t.Context(), user.ID)
	left, _ := st.SparesLeft(t.Context(), user.ID)
	if err != nil || user.Secret != "" || left != 0 {
		t.Errorf("the account is still locked: %+v, %d codes, %v", user, left, err)
	}
	for _, args := range [][]string{{"unlock"}, {"unlock", "nobody@example.com"}, {"unlock", "asha@example.com"}} {
		if err := run(args, nil, &out); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
}
