package passkey

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"slices"
)

const (
	ES256 = -7
	EdDSA = -8
	RS256 = -257

	present  = 1 << 0
	verified = 1 << 2
	portable = 1 << 3
	synced   = 1 << 4
	hasKey   = 1 << 6
	hasExtra = 1 << 7
)

var Algorithms = []int{ES256, EdDSA, RS256}

var (
	ErrData    = errors.New("the passkey answer is not readable")
	ErrSite    = errors.New("the passkey answer is for another site")
	ErrPerson  = errors.New("the device did not check who is using it")
	ErrKey     = errors.New("this kind of key is not supported")
	ErrProof   = errors.New("the passkey signature is wrong")
	ErrCounter = errors.New("the passkey counter went backwards")
)

var B64 = base64.RawURLEncoding

type Site struct{ Host, Origin string }

type Key struct {
	ID      string
	Public  []byte
	Counter uint32
	Synced  bool
	Maker   string
}

type client struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Origin    string `json:"origin"`
	Framed    bool   `json:"crossOrigin"`
}

func readClient(raw []byte) (c client, err error) {
	if json.Unmarshal(raw, &c) != nil || c.Challenge == "" || len(c.Challenge) > 128 {
		return c, ErrData
	}
	return c, nil
}

func Challenge(clientData []byte) (string, error) {
	c, err := readClient(clientData)
	return c.Challenge, err
}

func (s Site) check(raw []byte, kind, challenge string) error {
	c, err := readClient(raw)
	switch {
	case err != nil:
		return err
	case c.Type != kind || subtle.ConstantTimeCompare([]byte(c.Challenge), []byte(challenge)) != 1:
		return ErrData
	case c.Origin != s.Origin || c.Framed:
		return ErrSite
	}
	return nil
}

type report struct {
	flags   byte
	counter uint32
	maker   []byte
	id      []byte
	public  []byte
}

func (s Site) read(raw []byte, fresh bool) (r report, err error) {
	if len(raw) < 37 {
		return r, ErrData
	}
	host := sha256.Sum256([]byte(s.Host))
	if !bytes.Equal(raw[:32], host[:]) {
		return r, ErrSite
	}
	r.flags, r.counter = raw[32], binary.BigEndian.Uint32(raw[33:37])
	if r.flags&present == 0 || r.flags&verified == 0 {
		return r, ErrPerson
	}
	if r.flags&synced != 0 && r.flags&portable == 0 || fresh != (r.flags&hasKey != 0) {
		return r, ErrData
	}
	rest := raw[37:]
	if fresh {
		if len(rest) < 18 {
			return r, ErrData
		}
		size := int(binary.BigEndian.Uint16(rest[16:18]))
		if size == 0 || size > 1023 || len(rest) < 18+size {
			return r, ErrData
		}
		r.maker, r.id = rest[:16], rest[18:18+size]
		body := rest[18+size:]
		if _, rest, err = decode(body, 0); err != nil {
			return r, ErrData
		}
		r.public = body[:len(body)-len(rest)]
	}
	if r.flags&hasExtra != 0 {
		extra, left, err := decode(rest, 0)
		if _, ok := extra.(map[any]any); !ok || err != nil {
			return r, ErrData
		}
		rest = left
	}
	if len(rest) != 0 {
		return r, ErrData
	}
	return r, nil
}

func Register(site Site, challenge string, clientData, attestation []byte) (Key, error) {
	if err := site.check(clientData, "webauthn.create", challenge); err != nil {
		return Key{}, err
	}
	value, rest, err := decode(attestation, 0)
	whole, ok := value.(map[any]any)
	if err != nil || !ok || len(rest) != 0 {
		return Key{}, ErrData
	}
	raw, ok := whole["authData"].([]byte)
	if !ok {
		return Key{}, ErrData
	}
	r, err := site.read(raw, true)
	if err != nil {
		return Key{}, err
	}
	if _, err := parse(r.public); err != nil {
		return Key{}, err
	}
	return Key{ID: B64.EncodeToString(r.id), Public: slices.Clone(r.public), Counter: r.counter, Synced: r.flags&synced != 0, Maker: hex.EncodeToString(r.maker)}, nil
}

func Verify(site Site, challenge string, k Key, clientData, data, signature []byte) (Key, error) {
	if err := site.check(clientData, "webauthn.get", challenge); err != nil {
		return k, err
	}
	r, err := site.read(data, false)
	if err != nil {
		return k, err
	}
	public, err := parse(k.Public)
	if err != nil {
		return k, err
	}
	sum := sha256.Sum256(clientData)
	if !proves(public, append(slices.Clone(data), sum[:]...), signature) {
		return k, ErrProof
	}
	if (r.counter != 0 || k.Counter != 0) && r.counter <= k.Counter {
		return k, ErrCounter
	}
	k.Counter, k.Synced = r.counter, r.flags&synced != 0
	return k, nil
}

func proves(public crypto.PublicKey, signed, signature []byte) bool {
	sum := sha256.Sum256(signed)
	switch key := public.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(key, sum[:], signature)
	case ed25519.PublicKey:
		return ed25519.Verify(key, signed, signature)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], signature) == nil
	}
	return false
}

func parse(raw []byte) (crypto.PublicKey, error) {
	value, rest, err := decode(raw, 0)
	fields, ok := value.(map[any]any)
	if err != nil || !ok || len(rest) != 0 {
		return nil, ErrData
	}
	whole := func(name int64) int64 { n, _ := fields[name].(int64); return n }
	part := func(name int64) []byte { b, _ := fields[name].([]byte); return b }
	kind, algorithm := whole(1), whole(3)
	switch {
	case kind == 2 && algorithm == ES256 && whole(-1) == 1:
		x, y := part(-2), part(-3)
		if len(x) != 32 || len(y) != 32 {
			return nil, ErrKey
		}
		key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), slices.Concat([]byte{4}, x, y))
		if err != nil {
			return nil, ErrKey
		}
		return key, nil
	case kind == 1 && algorithm == EdDSA && whole(-1) == 6:
		x := part(-2)
		if len(x) != ed25519.PublicKeySize {
			return nil, ErrKey
		}
		return ed25519.PublicKey(x), nil
	case kind == 3 && algorithm == RS256:
		n, e := new(big.Int).SetBytes(part(-1)), new(big.Int).SetBytes(part(-2))
		if n.BitLen() < 2048 || n.BitLen() > 8192 || e.BitLen() > 31 || e.Int64() < 3 || e.Bit(0) == 0 {
			return nil, ErrKey
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	}
	return nil, ErrKey
}
