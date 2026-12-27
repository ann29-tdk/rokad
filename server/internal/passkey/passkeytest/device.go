package passkeytest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"slices"

	"rokad/internal/passkey"
)

type Device struct {
	Algorithm int
	ID        []byte
	Counter   uint32
	Flags     byte
	Kind      string
	Host      string
	Origin    string
	Framed    bool
	Extra     []byte
	key       crypto.Signer
}

func New(algorithm int) *Device {
	d := &Device{Algorithm: algorithm, ID: make([]byte, 32), Flags: 1 | 4}
	rand.Read(d.ID)
	var err error
	switch algorithm {
	case passkey.RS256:
		d.key, err = rsa.GenerateKey(rand.Reader, 2048)
	case passkey.EdDSA:
		_, d.key, err = ed25519.GenerateKey(rand.Reader)
	default:
		d.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		panic(err)
	}
	return d
}

func (d *Device) Create(site passkey.Site, challenge string) (clientData, attestation []byte) {
	data := d.data(site, 1<<6)
	data = append(data, make([]byte, 16)...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(d.ID)))
	data = append(data, d.ID...)
	data = append(data, d.Public()...)
	data = append(data, d.Extra...)
	return d.client(site, "webauthn.create", challenge), Map("fmt", "none", "attStmt", Raw(Map()), "authData", data)
}

func (d *Device) Get(site passkey.Site, challenge string) (clientData, data, signature []byte) {
	d.Counter++
	clientData = d.client(site, "webauthn.get", challenge)
	data = append(d.data(site, 0), d.Extra...)
	sum := sha256.Sum256(clientData)
	signed := slices.Concat(data, sum[:])
	hash := crypto.SHA256
	if d.Algorithm == passkey.EdDSA {
		hash = 0
	} else {
		digest := sha256.Sum256(signed)
		signed = digest[:]
	}
	signature, err := d.key.Sign(rand.Reader, signed, hash)
	if err != nil {
		panic(err)
	}
	return clientData, data, signature
}

func (d *Device) client(site passkey.Site, kind, challenge string) []byte {
	if d.Kind != "" {
		kind = d.Kind
	}
	origin := site.Origin
	if d.Origin != "" {
		origin = d.Origin
	}
	raw, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": origin, "crossOrigin": d.Framed})
	return raw
}

func (d *Device) data(site passkey.Site, more byte) []byte {
	host := site.Host
	if d.Host != "" {
		host = d.Host
	}
	if len(d.Extra) > 0 {
		more |= 1 << 7
	}
	sum := sha256.Sum256([]byte(host))
	return binary.BigEndian.AppendUint32(append(sum[:], d.Flags|more), d.Counter)
}

func (d *Device) Public() []byte {
	switch key := d.key.Public().(type) {
	case *ecdsa.PublicKey:
		point, _ := key.Bytes()
		return Map(1, 2, 3, passkey.ES256, -1, 1, -2, point[1:33], -3, point[33:])
	case ed25519.PublicKey:
		return Map(1, 1, 3, passkey.EdDSA, -1, 6, -2, []byte(key))
	case *rsa.PublicKey:
		return Map(1, 3, 3, passkey.RS256, -1, key.N.Bytes(), -2, big.NewInt(int64(key.E)).Bytes())
	}
	return nil
}

type Raw []byte

func Map(pairs ...any) []byte {
	out := head(5, uint64(len(pairs)/2))
	for _, v := range pairs {
		out = append(out, Item(v)...)
	}
	return out
}

func Item(v any) []byte {
	switch x := v.(type) {
	case int:
		if x < 0 {
			return head(1, uint64(-1-x))
		}
		return head(0, uint64(x))
	case string:
		return append(head(3, uint64(len(x))), x...)
	case []byte:
		return append(head(2, uint64(len(x))), x...)
	case bool:
		if x {
			return []byte{0xf5}
		}
		return []byte{0xf4}
	case Raw:
		return x
	}
	panic("unknown kind")
}

func head(kind byte, n uint64) []byte {
	kind <<= 5
	switch {
	case n < 24:
		return []byte{kind | byte(n)}
	case n < 1<<8:
		return []byte{kind | 24, byte(n)}
	case n < 1<<16:
		return binary.BigEndian.AppendUint16([]byte{kind | 25}, uint16(n))
	case n < 1<<32:
		return binary.BigEndian.AppendUint32([]byte{kind | 26}, uint32(n))
	}
	return binary.BigEndian.AppendUint64([]byte{kind | 27}, n)
}
