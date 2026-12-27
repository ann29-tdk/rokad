package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	"rokad/internal/auth"
	"rokad/internal/mail"
	"rokad/internal/otp"
	"rokad/internal/store"
)

const (
	second = "second"
	app    = "app"

	issuer     = "Rokad"
	appLife    = 30 * time.Minute
	appTries   = 10
	spareCodes = 10
	byApp      = "Password and authenticator app"
)

func (s *Server) askSecond(c *call, user store.User, password string) (enterOut, error) {
	token := auth.NewToken()
	_, err := s.keep(c, token, store.Ticket{Purpose: second, User: user.ID, Password: password}, codeLife)
	return enterOut{Second: &token}, err
}

type secondIn struct {
	Ticket string `json:"ticket"`
	Code   string `json:"code"`
}

func (in *secondIn) check(p *problems) {
	in.Code = otp.Tidy(in.Code)
	if !otp.IsCode(in.Code) && !otp.IsSpare(in.Code) {
		p.add("code", "Enter the 6 digits from the app, or a backup code.")
	}
	checkTicket(in.Ticket, p)
}

func finishSignIn(s *Server, c *call, in secondIn) (store.User, error) {
	ctx := c.r.Context()
	if err := s.tries.take(ctx, "ip:"+c.ip); err != nil {
		return store.User{}, err
	}
	t, err := s.try(ctx, in.Ticket, second, codeTries)
	if err != nil {
		return store.User{}, startAgain(err)
	}
	user, err := s.store.User(ctx, t.User)
	if errors.Is(err, store.ErrNotFound) || err == nil && user.Secret == "" {
		return store.User{}, errCodeStart
	}
	if err != nil {
		return store.User{}, err
	}
	if err := s.guesses.check(ctx, user.ID); err != nil {
		return store.User{}, err
	}
	how, err := s.prove(ctx, user, in.Code)
	if errors.Is(err, errNoProof) {
		if err := s.guesses.take(ctx, user.ID); err != nil {
			return store.User{}, err
		}
		return store.User{}, startAgain(wrongCode(codeTries - t.Attempts))
	}
	if err != nil {
		return store.User{}, err
	}
	if err := s.guesses.clear(ctx, user.ID); err != nil {
		return store.User{}, err
	}
	if err := s.spend(ctx, in.Ticket); err != nil {
		return store.User{}, err
	}
	if t.Password != "" {
		return user, s.replacePassword(c, user, t.Password)
	}
	return user, s.begin(c, user, s.opened(c, user, how)...)
}

var errNoProof = errors.New("the code does not match")

func startAgain(err error) error {
	if errors.Is(err, errCodeGone) {
		return errCodeStart
	}
	return err
}

func (s *Server) prove(ctx context.Context, user store.User, code string) (how string, err error) {
	if otp.IsSpare(code) {
		if err := s.store.UseSpare(ctx, user.ID, spareDigest(user.ID, code)); err != nil {
			return "", nothing(err, errNoProof)
		}
		left, err := s.store.SparesLeft(ctx, user.ID)
		return fmt.Sprintf("Password and a backup code, %d left", left), err
	}
	step, ok := otp.Match(user.Secret, code, s.now())
	if !ok {
		return "", errNoProof
	}
	return byApp, nothing(s.store.UseStep(ctx, user.ID, step), badCode("This code was already used. Wait for the next one."))
}

func nothing(err, instead error) error {
	if errors.Is(err, store.ErrNotFound) {
		return instead
	}
	return err
}

func spareDigest(user, code string) string { return auth.Digest(user + ":" + code) }

func newSpares(user string) (codes, digests []string) {
	codes = otp.Spares(spareCodes)
	digests = make([]string, len(codes))
	for i, code := range codes {
		digests[i] = spareDigest(user, otp.Tidy(code))
	}
	return codes, digests
}

type proofIn struct {
	Password string `json:"password"`
}

func (in *proofIn) check(p *problems) {
	if in.Password == "" || len(in.Password) > 200 {
		p.add("password", "Enter your password.")
	}
}

func (s *Server) owner(c *call, in proofIn) error {
	if c.user.Sample {
		return errSampleOnly
	}
	return s.confirm(c, "password", in.Password)
}

type securityOut struct {
	App      bool            `json:"app"`
	Spares   int             `json:"backup_codes"`
	Passkeys []store.Passkey `json:"passkeys"`
}

func readSecurity(s *Server, c *call, _ none) (out securityOut, err error) {
	ctx := c.r.Context()
	if out.Passkeys, err = s.store.Passkeys(ctx, c.user.ID); err != nil {
		return out, err
	}
	out.App = c.user.Secret != ""
	out.Spares, err = s.store.SparesLeft(ctx, c.user.ID)
	return out, err
}

type appOut struct {
	Ticket    string `json:"ticket"`
	Secret    string `json:"secret"`
	Address   string `json:"address"`
	ExpiresAt int64  `json:"expires_at"`
}

func startApp(s *Server, c *call, in proofIn) (appOut, error) {
	if err := s.owner(c, in); err != nil {
		return appOut{}, err
	}
	if c.user.Secret != "" {
		return appOut{}, store.ErrOn
	}
	token, secret := auth.NewToken(), otp.NewSecret()
	expires, err := s.keep(c, token, store.Ticket{Purpose: app, User: c.user.ID, Secret: secret}, appLife)
	return appOut{token, secret, otp.Address(issuer, c.user.Email, secret), expires}, err
}

type appIn struct {
	Ticket string `json:"ticket"`
	Code   string `json:"code"`
}

func (in *appIn) check(p *problems) {
	in.Code = otp.Tidy(in.Code)
	if !otp.IsCode(in.Code) {
		p.add("code", "Enter the 6 digits that the app shows for Rokad.")
	}
	checkTicket(in.Ticket, p)
}

type sparesOut struct {
	Codes []string `json:"codes"`
}

func confirmApp(s *Server, c *call, in appIn) (sparesOut, error) {
	ctx := c.r.Context()
	t, err := s.try(ctx, in.Ticket, app, appTries)
	if err != nil {
		return sparesOut{}, startAgain(err)
	}
	if t.User != c.user.ID {
		return sparesOut{}, errCodeStart
	}
	step, ok := otp.Match(t.Secret, in.Code, s.now())
	if !ok {
		return sparesOut{}, startAgain(wrongCode(appTries - t.Attempts))
	}
	if err := s.spend(ctx, in.Ticket); err != nil {
		return sparesOut{}, err
	}
	codes, digests := newSpares(c.user.ID)
	return sparesOut{codes}, s.store.TurnOnSecond(ctx, c.user.ID, t.Secret, step, digests, s.letter(c, c.user, mail.SecondStepOn(c.user.Email, c.user.Name, s.event(c)))...)
}

func stopApp(s *Server, c *call, in proofIn) (none, error) {
	if err := s.owner(c, in); err != nil {
		return none{}, err
	}
	return none{}, s.store.TurnOffSecond(c.r.Context(), c.user.ID, s.letter(c, c.user, mail.SecondStepOff(c.user.Email, c.user.Name, s.event(c)))...)
}

func renewSpares(s *Server, c *call, in proofIn) (sparesOut, error) {
	if err := s.owner(c, in); err != nil {
		return sparesOut{}, err
	}
	if c.user.Secret == "" {
		return sparesOut{}, store.ErrOff
	}
	codes, digests := newSpares(c.user.ID)
	return sparesOut{codes}, s.store.ReplaceSpares(c.r.Context(), c.user.ID, digests, s.letter(c, c.user, mail.NewSpares(c.user.Email, c.user.Name, s.event(c)))...)
}
