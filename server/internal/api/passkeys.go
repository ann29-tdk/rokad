package api

import (
	"net"
	"strings"
	"time"

	"rokad/internal/auth"
	"rokad/internal/mail"
	"rokad/internal/passkey"
	"rokad/internal/store"
)

const (
	newPasskey = "passkey-new"
	usePasskey = "passkey-use"

	passkeyLife  = 5 * time.Minute
	mostPasskeys = 10
	publicKey    = "public-key"
	needed       = "required"
)

func (s *Server) site(c *call) passkey.Site {
	address := strings.ToLower(c.r.Host)
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	scheme := "http://"
	if s.cfg.Secure {
		scheme = "https://"
	}
	return passkey.Site{Host: host, Origin: scheme + address}
}

type keySite struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type keyPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Label string `json:"displayName"`
}

type keyKind struct {
	Type      string `json:"type"`
	Algorithm int    `json:"alg"`
}

type keyRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type keyChoice struct {
	Resident string `json:"residentKey"`
	Must     bool   `json:"requireResidentKey"`
	Verify   string `json:"userVerification"`
}

type newKeyOut struct {
	Challenge string    `json:"challenge"`
	Site      keySite   `json:"rp"`
	Person    keyPerson `json:"user"`
	Kinds     []keyKind `json:"pubKeyCredParams"`
	Timeout   int64     `json:"timeout"`
	Known     []keyRef  `json:"excludeCredentials"`
	Choice    keyChoice `json:"authenticatorSelection"`
	Proof     string    `json:"attestation"`
}

func askNewPasskey(s *Server, c *call, in proofIn) (out newKeyOut, err error) {
	if err := s.owner(c, in); err != nil {
		return out, err
	}
	known, err := s.store.Passkeys(c.r.Context(), c.user.ID)
	if err != nil {
		return out, err
	}
	if len(known) >= mostPasskeys {
		return out, store.ErrPasskeys
	}
	out = newKeyOut{
		Challenge: auth.NewToken(),
		Site:      keySite{s.site(c).Host, issuer},
		Person:    keyPerson{passkey.B64.EncodeToString([]byte(c.user.ID)), c.user.Email, c.user.Name},
		Kinds:     make([]keyKind, len(passkey.Algorithms)),
		Timeout:   passkeyLife.Milliseconds(),
		Known:     make([]keyRef, len(known)),
		Choice:    keyChoice{needed, true, needed},
		Proof:     "none",
	}
	for i, algorithm := range passkey.Algorithms {
		out.Kinds[i] = keyKind{publicKey, algorithm}
	}
	for i, k := range known {
		out.Known[i] = keyRef{publicKey, k.Credential}
	}
	_, err = s.keep(c, out.Challenge, store.Ticket{Purpose: newPasskey, User: c.user.ID}, passkeyLife)
	return out, err
}

func bytesIn(field, text string, most int, p *problems) []byte {
	data, err := passkey.B64.DecodeString(strings.TrimRight(text, "="))
	if err != nil || len(data) == 0 || len(data) > most {
		p.add(field, "This value is not valid.")
	}
	return data
}

type newKeyIn struct {
	Client      string `json:"client_data"`
	Attestation string `json:"attestation"`
	client      []byte
	attestation []byte
}

func (in *newKeyIn) check(p *problems) {
	in.client = bytesIn("client_data", in.Client, 4*kilobyte, p)
	in.attestation = bytesIn("attestation", in.Attestation, 32*kilobyte, p)
}

func (s *Server) challenged(c *call, client []byte, purpose string) (string, store.Ticket, error) {
	challenge, err := passkey.Challenge(client)
	if err != nil {
		return "", store.Ticket{}, errCodeStart
	}
	t, err := s.store.TakeTicket(c.r.Context(), auth.Digest(challenge), purpose)
	return challenge, t, nothing(err, errCodeStart)
}

func addPasskey(s *Server, c *call, in newKeyIn) (store.Passkey, error) {
	challenge, t, err := s.challenged(c, in.client, newPasskey)
	if err != nil {
		return store.Passkey{}, err
	}
	if t.User != c.user.ID {
		return store.Passkey{}, errCodeStart
	}
	key, err := passkey.Register(s.site(c), challenge, in.client, in.attestation)
	if err != nil {
		s.log.Warn("a new passkey was refused", "reason", err.Error())
		return store.Passkey{}, errNewPasskey
	}
	name := passkey.Maker(key.Maker)
	if name == "" {
		name = c.device
	}
	return s.store.AddPasskey(c.r.Context(), c.user.ID, store.Passkey{
		Name: name, Synced: key.Synced, Credential: key.ID, Public: passkey.B64.EncodeToString(key.Public), Counter: int64(key.Counter),
	}, mostPasskeys, s.letter(c, c.user, mail.PasskeyAdded(c.user.Email, c.user.Name, name, s.event(c)))...)
}

func removePasskey(s *Server, c *call, in idPath) (none, error) {
	return none{}, s.store.RemovePasskey(c.r.Context(), c.user.ID, in.ID, func(k store.Passkey) []mail.Message {
		return s.letter(c, c.user, mail.PasskeyRemoved(c.user.Email, c.user.Name, k.Name, s.event(c)))
	})
}

type useKeyOut struct {
	Challenge string   `json:"challenge"`
	Site      string   `json:"rpId"`
	Allowed   []keyRef `json:"allowCredentials"`
	Verify    string   `json:"userVerification"`
	Timeout   int64    `json:"timeout"`
}

func askPasskey(s *Server, c *call, _ none) (useKeyOut, error) {
	if err := s.asks.take(c.r.Context(), c.ip); err != nil {
		return useKeyOut{}, err
	}
	out := useKeyOut{auth.NewToken(), s.site(c).Host, []keyRef{}, needed, passkeyLife.Milliseconds()}
	_, err := s.keep(c, out.Challenge, store.Ticket{Purpose: usePasskey}, passkeyLife)
	return out, err
}

type useKeyIn struct {
	ID        string `json:"id"`
	Client    string `json:"client_data"`
	Data      string `json:"authenticator_data"`
	Signature string `json:"signature"`
	Person    string `json:"user_handle"`
	client    []byte
	data      []byte
	signature []byte
}

func (in *useKeyIn) check(p *problems) {
	in.client = bytesIn("client_data", in.Client, 4*kilobyte, p)
	in.data = bytesIn("authenticator_data", in.Data, 4*kilobyte, p)
	in.signature = bytesIn("signature", in.Signature, 2*kilobyte, p)
	bytesIn("id", in.ID, 1023, p)
	if len(in.Person) > 128 {
		p.add("user_handle", "This value is not valid.")
	}
}

func signInPasskey(s *Server, c *call, in useKeyIn) (store.User, error) {
	ctx := c.r.Context()
	if err := s.tries.take(ctx, "ip:"+c.ip); err != nil {
		return store.User{}, err
	}
	challenge, _, err := s.challenged(c, in.client, usePasskey)
	if err != nil {
		return store.User{}, err
	}
	user, known, err := s.store.PasskeyOwner(ctx, in.ID)
	if err != nil {
		return store.User{}, nothing(err, errPasskey)
	}
	if in.Person != "" && in.Person != passkey.B64.EncodeToString([]byte(user.ID)) {
		return store.User{}, errPasskey
	}
	public, err := passkey.B64.DecodeString(known.Public)
	if err != nil {
		return store.User{}, err
	}
	key, err := passkey.Verify(s.site(c), challenge, passkey.Key{Public: public, Counter: uint32(known.Counter)}, in.client, in.data, in.signature)
	if err != nil {
		s.log.Warn("a passkey was refused", "reason", err.Error())
		return store.User{}, errPasskey
	}
	if err := s.store.UsePasskey(ctx, known.ID, known.Counter, int64(key.Counter), key.Synced); err != nil {
		return store.User{}, nothing(err, errPasskey)
	}
	return user, s.begin(c, user, s.opened(c, user, "Passkey, "+known.Name)...)
}
