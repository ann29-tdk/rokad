package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	mathrand "math/rand/v2"
	"net/http"
	netmail "net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"rokad/internal/auth"
	"rokad/internal/mail"
	"rokad/internal/sample"
	"rokad/internal/store"
)

const (
	join  = "join"
	reset = "reset"

	codeLife     = 10 * time.Minute
	codeTries    = 5
	codeSends    = 5
	codeCooldown = 45 * time.Second
	hourlyMails  = 6
	sampleLife   = 24 * time.Hour
)

func (s *Server) cookie() string {
	if s.cfg.Secure {
		return "__Host-rokad"
	}
	return "rokad"
}

func (s *Server) setCookie(c *call, token string, life time.Duration) {
	seconds := int(life.Seconds())
	if token == "" {
		seconds = -1
	}
	http.SetCookie(c.w, &http.Cookie{Name: s.cookie(), Value: token, Path: "/", MaxAge: seconds, HttpOnly: true, Secure: s.cfg.Secure, SameSite: http.SameSiteLaxMode})
}

func (s *Server) identify(c *call, open bool) error {
	cookie, err := c.r.Cookie(s.cookie())
	if err != nil || cookie.Value == "" || len(cookie.Value) > 128 {
		if open {
			return nil
		}
		return errSignedOut
	}
	digest := auth.Digest(cookie.Value)
	user, renewed, err := s.store.SessionUser(c.r.Context(), digest, sessionLife, sessionStep)
	if errors.Is(err, store.ErrNotFound) {
		if open {
			return nil
		}
		s.setCookie(c, "", 0)
		return errSignedOut
	}
	if err != nil {
		return err
	}
	if renewed {
		s.setCookie(c, cookie.Value, sessionLife)
	}
	c.user, c.digest = user, digest
	return nil
}

func (s *Server) begin(c *call, user store.User) error {
	token := auth.NewToken()
	life := sessionLife
	if user.Sample {
		life = sampleLife
	}
	if err := s.store.StartSession(c.r.Context(), auth.Digest(token), user.ID, life); err != nil {
		return err
	}
	if c.digest != "" {
		if err := s.store.EndSession(c.r.Context(), c.digest); err != nil {
			return err
		}
	}
	s.setCookie(c, token, life)
	return nil
}

func (s *Server) hash(ctx context.Context, work func()) error {
	select {
	case s.hashing <- struct{}{}:
		defer func() { <-s.hashing }()
		work()
		return nil
	case <-ctx.Done():
		return errBusy
	}
}

func (s *Server) newHash(ctx context.Context, password string) (hash string, err error) {
	if busy := s.hash(ctx, func() { hash, err = auth.HashPassword(password) }); busy != nil {
		return "", busy
	}
	return hash, err
}

func (s *Server) matches(ctx context.Context, stored, password string) (ok bool, err error) {
	err = s.hash(ctx, func() { ok = auth.CheckPassword(stored, password) })
	return ok, err
}

type startOut struct {
	User        *store.User `json:"user"`
	Signups     bool        `json:"signups"`
	Samples     bool        `json:"samples"`
	VerifyEmail bool        `json:"verify_email"`
	Mail        bool        `json:"mail"`
	Version     string      `json:"version"`
	Today       string      `json:"today"`
}

func start(s *Server, c *call, _ none) (startOut, error) {
	out := startOut{Signups: s.cfg.Signups, Samples: s.cfg.Samples, VerifyEmail: s.cfg.VerifyEmail, Mail: s.cfg.Mail != nil, Version: s.cfg.Version, Today: c.today.String()}
	if c.user.ID != "" {
		out.User = &c.user
	}
	return out, nil
}

type health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

func healthy(s *Server, c *call, _ none) (health, error) {
	ctx, cancel := context.WithTimeout(c.r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.log.Error("database is not answering", "error", err.Error())
		return health{}, errBusy
	}
	return health{"ok", s.cfg.Version}, nil
}

func tidyEmail(email string, p *problems) string {
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := netmail.ParseAddress(email)
	local, domain, _ := strings.Cut(email, "@")
	if err != nil || parsed.Address != email || len(email) > 254 || local == "" || !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".") || strings.ContainsAny(email, " <>\"") {
		p.add("email", "Enter an email like name@example.com.")
	}
	return email
}

func tidyName(field, name string, p *problems) string {
	name = clean(name)
	if n := utf8.RuneCountInString(name); n == 0 {
		p.add(field, "Enter a name.")
	} else if n > 60 {
		p.add(field, "Keep the name under 60 letters.")
	}
	return name
}

func clean(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == utf8.RuneError
	}), " ")
}

var weak = strings.Fields(`password password1 password123 passw0rd 12345678 123456789 1234567890 123123123 87654321 11111111 00000000
qwertyui qwertyuiop qwerty123 asdfghjkl 1q2w3e4r iloveyou sunshine princess football baseball superman batman123 letmein1
welcome1 welcome123 admin123 india123 bharat123 mumbai123 krishna1 krishna123 ganesh123 sachin123 abcd1234 abc12345 test1234`)

func checkPassword(password, email string, p *problems) {
	low := strings.ToLower(password)
	switch {
	case utf8.RuneCountInString(password) < 8:
		p.add("password", "Use at least 8 characters.")
	case len(password) > 200:
		p.add("password", "Keep the password under 200 characters.")
	case slices.Contains(weak, low) || strings.Count(low, low[:1]) == len(low):
		p.add("password", "This password is too common. Try a short sentence.")
	case email != "" && low == email:
		p.add("password", "Do not use your email as the password.")
	}
}

type signInIn struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (in *signInIn) check(p *problems) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || len(in.Email) > 254 {
		p.add("email", "Enter your email.")
	}
	if in.Password == "" || len(in.Password) > 200 {
		p.add("password", "Enter your password.")
	}
}

func signIn(s *Server, c *call, in signInIn) (store.User, error) {
	if err := s.tries.take(c.r.Context(), "ip:"+c.ip); err != nil {
		return store.User{}, err
	}
	if err := s.misses.check(c.r.Context(), in.Email); err != nil {
		return store.User{}, err
	}
	user, err := s.store.UserByEmail(c.r.Context(), in.Email)
	known := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.User{}, err
	}
	stored := s.decoy
	if known {
		stored = user.Password
	}
	ok, err := s.matches(c.r.Context(), stored, in.Password)
	if err != nil {
		return store.User{}, err
	}
	if !ok || !known {
		if err := s.misses.take(c.r.Context(), in.Email); err != nil {
			return store.User{}, err
		}
		return store.User{}, errWrongLogin
	}
	if err := s.misses.clear(c.r.Context(), in.Email); err != nil {
		return store.User{}, err
	}
	return user, s.begin(c, user)
}

func signOut(s *Server, c *call, _ none) (none, error) {
	s.setCookie(c, "", 0)
	return none{}, s.store.EndSession(c.r.Context(), c.digest)
}

func signOutOthers(s *Server, c *call, _ none) (none, error) {
	return none{}, s.store.EndOtherSessions(c.r.Context(), c.user.ID, c.digest)
}

type joinIn struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (in *joinIn) check(p *problems) {
	in.Name = tidyName("name", in.Name, p)
	in.Email = tidyEmail(in.Email, p)
	checkPassword(in.Password, in.Email, p)
}

type ticketOut struct {
	User      *store.User `json:"user"`
	Ticket    *string     `json:"ticket"`
	Email     string      `json:"email"`
	ExpiresAt int64       `json:"expires_at"`
	ResendAt  int64       `json:"resend_at"`
}

func newCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n)
}

func seal(ticket, code string) string {
	mac := hmac.New(sha256.New, []byte(ticket))
	mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) mayMail(c *call, email string) error {
	if err := s.mails.take(c.r.Context(), c.ip); err != nil {
		return err
	}
	n, err := s.store.MailsSince(c.r.Context(), email, s.now().Add(-time.Hour).UnixMilli())
	if err != nil {
		return err
	}
	if n >= hourlyMails {
		return tooMany(int(time.Hour.Seconds()))
	}
	return nil
}

func (s *Server) issue(c *call, t store.Ticket) (token, code string, out ticketOut, err error) {
	token, code = auth.NewToken(), newCode()
	now := s.now()
	t.Digest, t.Code, t.ExpiresAt = auth.Digest(token), seal(token, code), now.Add(codeLife).UnixMilli()
	out = ticketOut{Ticket: &token, Email: t.Email, ExpiresAt: t.ExpiresAt, ResendAt: now.Add(codeCooldown).UnixMilli()}
	return token, code, out, s.store.AddTicket(c.r.Context(), t)
}

func (s *Server) send(ctx context.Context, m mail.Message) error {
	if s.cfg.Mail == nil {
		return errMail
	}
	if err := s.cfg.Mail.Send(ctx, m); err != nil {
		s.log.Error("mail failed", "error", err.Error())
		return errMail
	}
	return nil
}

func (s *Server) sendQuietly(ctx context.Context, known bool, m mail.Message) {
	switch {
	case s.cfg.AwaitMail && known:
		start := time.Now()
		if s.send(ctx, m) == nil {
			s.pace.Store(int64(time.Since(start)))
		}
	case s.cfg.AwaitMail:
		pace := max(s.pace.Load(), int64(time.Millisecond))
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(pace*3/4 + mathrand.Int64N(pace/2+1))):
		}
	case known:
		s.letters.Go(func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			s.send(ctx, m)
		})
	}
}

const codeMinutes = int(codeLife / time.Minute)

func joinStart(s *Server, c *call, in joinIn) (ticketOut, error) {
	if !s.cfg.Signups {
		return ticketOut{}, errClosed
	}
	ctx := c.r.Context()
	if err := s.tries.take(c.r.Context(), "ip:"+c.ip); err != nil {
		return ticketOut{}, err
	}
	hash, err := s.newHash(ctx, in.Password)
	if err != nil {
		return ticketOut{}, err
	}
	if !s.cfg.VerifyEmail {
		user, err := s.store.CreateUser(ctx, store.User{Email: in.Email, Name: in.Name, Password: hash})
		if errors.Is(err, store.ErrTaken) {
			return ticketOut{}, emailTaken()
		}
		if err != nil {
			return ticketOut{}, err
		}
		return ticketOut{User: &user, Email: user.Email}, s.begin(c, user)
	}
	if err := s.mayMail(c, in.Email); err != nil {
		return ticketOut{}, err
	}
	old, err := s.store.UserByEmail(ctx, in.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return ticketOut{}, err
	}
	fresh := err != nil
	token, code, out, err := s.issue(c, store.Ticket{Purpose: join, Email: in.Email, Name: in.Name, Password: hash, Live: fresh})
	if err != nil {
		return ticketOut{}, err
	}
	letter := mail.JoinCode(in.Email, in.Name, code, codeMinutes)
	if !fresh {
		letter = mail.AlreadyJoined(in.Email, old.Name)
	}
	if err := s.send(ctx, letter); err != nil {
		s.store.DropTicket(ctx, auth.Digest(token))
		return ticketOut{}, err
	}
	return out, nil
}

func emailTaken() *apiError {
	const message = "This email already has an account. Sign in instead."
	return &apiError{Status: http.StatusConflict, Code: "email_taken", Message: message, Fields: map[string]string{"email": message}}
}

type codeIn struct {
	Ticket string `json:"ticket"`
	Code   string `json:"code"`
}

func (in *codeIn) check(p *problems) {
	in.Code = tidyCode(in.Code, p)
	if in.Ticket == "" || len(in.Ticket) > 128 {
		p.add("ticket", "Start again.")
	}
}

func tidyCode(code string, p *problems) string {
	code = strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, code)
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		p.add("code", "Enter the 6 digits from the email.")
	}
	return code
}

func (s *Server) redeem(ctx context.Context, ticket, purpose, code string) (store.Ticket, error) {
	digest := auth.Digest(ticket)
	t, err := s.store.TryTicket(ctx, digest, purpose, codeTries)
	if errors.Is(err, store.ErrNotFound) {
		if _, err := s.store.Ticket(ctx, digest, purpose); errors.Is(err, store.ErrNotFound) {
			return t, errCodeStart
		}
		return t, errCodeGone
	}
	if err != nil {
		return t, err
	}
	if !hmac.Equal([]byte(t.Code), []byte(seal(ticket, code))) || !t.Live {
		left := codeTries - t.Attempts
		if left <= 0 {
			return t, errCodeGone
		}
		tries := fmt.Sprintf("That code is not right. %d tries left.", left)
		if left == 1 {
			tries = "That code is not right. 1 try left."
		}
		return t, &apiError{Status: http.StatusUnprocessableEntity, Code: "wrong_code", Message: tries, Fields: map[string]string{"code": tries}}
	}
	if err := s.store.DropTicket(ctx, digest); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return t, errCodeStart
		}
		return t, err
	}
	return t, nil
}

func joinConfirm(s *Server, c *call, in codeIn) (store.User, error) {
	ctx := c.r.Context()
	if err := s.tries.take(c.r.Context(), "ip:"+c.ip); err != nil {
		return store.User{}, err
	}
	t, err := s.redeem(ctx, in.Ticket, join, in.Code)
	if err != nil {
		return store.User{}, err
	}
	user, err := s.store.CreateUser(ctx, store.User{Email: t.Email, Name: t.Name, Password: t.Password})
	if errors.Is(err, store.ErrTaken) {
		return store.User{}, emailTaken()
	}
	if err != nil {
		return store.User{}, err
	}
	return user, s.begin(c, user)
}

type ticketIn struct {
	Ticket string `json:"ticket"`
}

func (in *ticketIn) check(p *problems) {
	if in.Ticket == "" || len(in.Ticket) > 128 {
		p.add("ticket", "Start again.")
	}
}

func resend(purpose string) func(s *Server, c *call, in ticketIn) (ticketOut, error) {
	return func(s *Server, c *call, in ticketIn) (ticketOut, error) {
		ctx := c.r.Context()
		digest := auth.Digest(in.Ticket)
		now := s.now()
		old, err := s.store.Ticket(ctx, digest, purpose)
		if errors.Is(err, store.ErrNotFound) {
			return ticketOut{}, errCodeStart
		}
		if err != nil {
			return ticketOut{}, err
		}
		if wait := time.UnixMilli(old.SentAt).Add(codeCooldown).Sub(now); wait > 0 {
			return ticketOut{}, tooMany(int(wait.Seconds()) + 1)
		}
		if err := s.mayMail(c, old.Email); err != nil {
			return ticketOut{}, err
		}
		code := newCode()
		t, err := s.store.RenewTicket(ctx, digest, purpose, seal(in.Ticket, code), now.Add(codeLife).UnixMilli(), now.Add(-codeCooldown).UnixMilli(), codeSends)
		if errors.Is(err, store.ErrNotFound) {
			return ticketOut{}, errCodeStart
		}
		if err != nil {
			return ticketOut{}, err
		}
		switch {
		case purpose == reset:
			s.sendQuietly(ctx, t.Live, mail.ResetCode(t.Email, t.Name, code, codeMinutes))
		case purpose == join && t.Live:
			err = s.send(ctx, mail.JoinCode(t.Email, t.Name, code, codeMinutes))
		case purpose == join:
			err = s.send(ctx, mail.AlreadyJoined(t.Email, t.Name))
		}
		return ticketOut{Ticket: &in.Ticket, Email: t.Email, ExpiresAt: t.ExpiresAt, ResendAt: now.Add(codeCooldown).UnixMilli()}, err
	}
}

type forgotIn struct {
	Email string `json:"email"`
}

func (in *forgotIn) check(p *problems) { in.Email = tidyEmail(in.Email, p) }

func forgot(s *Server, c *call, in forgotIn) (ticketOut, error) {
	ctx := c.r.Context()
	if s.cfg.Mail == nil {
		return ticketOut{}, errMail
	}
	if err := s.mayMail(c, in.Email); err != nil {
		return ticketOut{}, err
	}
	user, err := s.store.UserByEmail(ctx, in.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return ticketOut{}, err
	}
	known := err == nil
	_, code, out, err := s.issue(c, store.Ticket{Purpose: reset, Email: in.Email, Name: user.Name, Live: known})
	if err != nil {
		return ticketOut{}, err
	}
	s.sendQuietly(ctx, known, mail.ResetCode(in.Email, user.Name, code, codeMinutes))
	return out, nil
}

type resetIn struct {
	Ticket   string `json:"ticket"`
	Code     string `json:"code"`
	Password string `json:"password"`
}

func (in *resetIn) check(p *problems) {
	in.Code = tidyCode(in.Code, p)
	if in.Ticket == "" || len(in.Ticket) > 128 {
		p.add("ticket", "Start again.")
	}
	checkPassword(in.Password, "", p)
}

func resetPassword(s *Server, c *call, in resetIn) (store.User, error) {
	ctx := c.r.Context()
	if err := s.tries.take(c.r.Context(), "ip:"+c.ip); err != nil {
		return store.User{}, err
	}
	hash, err := s.newHash(ctx, in.Password)
	if err != nil {
		return store.User{}, err
	}
	t, err := s.redeem(ctx, in.Ticket, reset, in.Code)
	if err != nil {
		return store.User{}, err
	}
	user, err := s.store.UserByEmail(ctx, t.Email)
	if err != nil {
		return store.User{}, err
	}
	if err := s.store.SetPassword(ctx, user.ID, hash, ""); err != nil {
		return store.User{}, err
	}
	if err := s.misses.clear(ctx, user.Email); err != nil {
		return store.User{}, err
	}
	return user, s.begin(c, user)
}

type profileIn struct {
	Name   *string `json:"name"`
	Payday *int    `json:"payday"`
	Theme  *string `json:"theme"`
}

func (in *profileIn) check(p *problems) {
	if in.Name != nil {
		*in.Name = tidyName("name", *in.Name, p)
	}
	if in.Payday != nil && (*in.Payday < 1 || *in.Payday > 28) {
		p.add("payday", "Choose a day from 1 to 28.")
	}
	if in.Theme != nil && !slices.Contains([]string{"system", "light", "dark"}, *in.Theme) {
		p.add("theme", "Choose system, light or dark.")
	}
}

func editProfile(s *Server, c *call, in profileIn) (store.User, error) {
	into(in.Name, &c.user.Name)
	into(in.Payday, &c.user.Payday)
	into(in.Theme, &c.user.Theme)
	defer s.forget(c)
	return c.user, s.store.SaveProfile(c.r.Context(), c.user)
}

type passwordIn struct {
	Current  string `json:"current"`
	Password string `json:"password"`
}

func (in *passwordIn) check(p *problems) {
	if in.Current == "" || len(in.Current) > 200 {
		p.add("current", "Enter your current password.")
	}
	checkPassword(in.Password, "", p)
}

func (s *Server) confirm(c *call, field, password string) error {
	if err := s.misses.check(c.r.Context(), c.user.ID); err != nil {
		return err
	}
	ok, err := s.matches(c.r.Context(), c.user.Password, password)
	if err != nil {
		return err
	}
	if !ok {
		if err := s.misses.take(c.r.Context(), c.user.ID); err != nil {
			return err
		}
		return invalid(map[string]string{field: "This is not your current password."})
	}
	return s.misses.clear(c.r.Context(), c.user.ID)
}

func changePassword(s *Server, c *call, in passwordIn) (none, error) {
	if c.user.Sample {
		return none{}, errSampleOnly
	}
	if err := s.confirm(c, "current", in.Current); err != nil {
		return none{}, err
	}
	hash, err := s.newHash(c.r.Context(), in.Password)
	if err != nil {
		return none{}, err
	}
	return none{}, s.store.SetPassword(c.r.Context(), c.user.ID, hash, c.digest)
}

type closeIn struct {
	Password string `json:"password"`
}

func closeAccount(s *Server, c *call, in closeIn) (none, error) {
	if !c.user.Sample {
		if err := s.confirm(c, "password", in.Password); err != nil {
			return none{}, err
		}
	}
	if err := s.store.DeleteUser(c.r.Context(), c.user.ID); err != nil {
		return none{}, err
	}
	s.setCookie(c, "", 0)
	return none{}, nil
}

func openSample(s *Server, c *call, _ none) (store.User, error) {
	if !s.cfg.Samples {
		return store.User{}, errNoSamples
	}
	if err := s.samples.take(c.r.Context(), c.ip); err != nil {
		return store.User{}, err
	}
	expires := s.now().Add(sampleLife).UnixMilli()
	user, err := s.store.CreateSample(c.r.Context(), store.User{ExpiresAt: &expires, Password: "none"}, sample.Book(c.today))
	if err != nil {
		return store.User{}, err
	}
	return user, s.begin(c, user)
}
