package passkey_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"rokad/internal/passkey"
	"rokad/internal/passkey/passkeytest"
)

var site = passkey.Site{Host: "rokad.example", Origin: "https://rokad.example"}

const challenge = "c29tZSByYW5kb20gYnl0ZXMgZm9yIGEgdGVzdA"

func enrol(t *testing.T, d *passkeytest.Device) passkey.Key {
	t.Helper()
	clientData, attestation := d.Create(site, challenge)
	k, err := passkey.Register(site, challenge, clientData, attestation)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEveryKindOfKey(t *testing.T) {
	for _, algorithm := range passkey.Algorithms {
		d := passkeytest.New(algorithm)
		k := enrol(t, d)
		if k.ID != passkey.B64.EncodeToString(d.ID) || !bytes.Equal(k.Public, d.Public()) || k.Synced || k.Maker != strings.Repeat("0", 32) {
			t.Fatalf("%d was kept as %+v", algorithm, k)
		}
		for range 3 {
			clientData, data, signature := d.Get(site, challenge)
			next, err := passkey.Verify(site, challenge, k, clientData, data, signature)
			if err != nil || next.Counter != d.Counter {
				t.Fatalf("%d gives %+v, %v", algorithm, next, err)
			}
			if _, err := passkey.Verify(site, challenge, next, clientData, data, signature); !errors.Is(err, passkey.ErrCounter) {
				t.Errorf("%d: the same answer worked twice, %v", algorithm, err)
			}
			for i, spoil := range [][]byte{clientData, data, signature} {
				last := len(spoil) - 1
				spoil[last] ^= 1
				if _, err := passkey.Verify(site, challenge, k, clientData, data, signature); err == nil {
					t.Errorf("%d: part %d was changed and still accepted", algorithm, i)
				}
				spoil[last] ^= 1
			}
			k = next
		}
		other := passkeytest.New(algorithm)
		clientData, data, signature := other.Get(site, challenge)
		if _, err := passkey.Verify(site, challenge, k, clientData, data, signature); !errors.Is(err, passkey.ErrProof) {
			t.Errorf("%d: another key was accepted, %v", algorithm, err)
		}
	}
}

func TestRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		change func(d *passkeytest.Device)
		want   error
	}{
		"another site":             {func(d *passkeytest.Device) { d.Origin = "https://rokad.example.evil" }, passkey.ErrSite},
		"plain http":               {func(d *passkeytest.Device) { d.Origin = "http://rokad.example" }, passkey.ErrSite},
		"another host":             {func(d *passkeytest.Device) { d.Host = "evil.example" }, passkey.ErrSite},
		"inside a frame":           {func(d *passkeytest.Device) { d.Framed = true }, passkey.ErrSite},
		"the other ceremony":       {func(d *passkeytest.Device) { d.Kind = "payment.get" }, passkey.ErrData},
		"nobody there":             {func(d *passkeytest.Device) { d.Flags = 4 }, passkey.ErrPerson},
		"nobody checked":           {func(d *passkeytest.Device) { d.Flags = 1 }, passkey.ErrPerson},
		"synced but not able":      {func(d *passkeytest.Device) { d.Flags = 1 | 4 | 16 }, passkey.ErrData},
		"extensions not a map":     {func(d *passkeytest.Device) { d.Extra = passkeytest.Item("x") }, passkey.ErrData},
		"something after the data": {func(d *passkeytest.Device) { d.Extra = append(passkeytest.Map("credProps", true), 0) }, passkey.ErrData},
	} {
		d := passkeytest.New(passkey.ES256)
		k := enrol(t, d)
		c.change(d)
		clientData, data, signature := d.Get(site, challenge)
		if _, err := passkey.Verify(site, challenge, k, clientData, data, signature); !errors.Is(err, c.want) {
			t.Errorf("signing in, %s: got %v, want %v", name, err, c.want)
		}
		fresh := passkeytest.New(passkey.ES256)
		c.change(fresh)
		clientData, attestation := fresh.Create(site, challenge)
		if _, err := passkey.Register(site, challenge, clientData, attestation); !errors.Is(err, c.want) {
			t.Errorf("adding, %s: got %v, want %v", name, err, c.want)
		}
	}
	d := passkeytest.New(passkey.ES256)
	k := enrol(t, d)
	clientData, data, signature := d.Get(site, challenge)
	if _, err := passkey.Verify(site, "another challenge", k, clientData, data, signature); !errors.Is(err, passkey.ErrData) {
		t.Errorf("another challenge gives %v", err)
	}
	if _, err := passkey.Challenge([]byte("{")); err == nil {
		t.Error("broken client data was read")
	}
	if got, err := passkey.Challenge(clientData); err != nil || got != challenge {
		t.Errorf("the challenge reads as %q, %v", got, err)
	}
}

func TestExtensionsAndSyncedKeys(t *testing.T) {
	d := passkeytest.New(passkey.ES256)
	d.Flags = 1 | 4 | 8 | 16
	d.Extra = passkeytest.Map("credProtect", 2)
	k := enrol(t, d)
	if !k.Synced {
		t.Error("a synced key is not marked")
	}
	d.Counter = ^uint32(0)
	k.Counter = 0
	clientData, data, signature := d.Get(site, challenge)
	if next, err := passkey.Verify(site, challenge, k, clientData, data, signature); err != nil || next.Counter != 0 || !next.Synced {
		t.Errorf("a key without a counter gives %+v, %v", next, err)
	}
}

func TestBadKeys(t *testing.T) {
	good := passkeytest.New(passkey.ES256)
	x := bytes.Repeat([]byte{7}, 32)
	for name, public := range map[string][]byte{
		"a point off the curve": passkeytest.Map(1, 2, 3, passkey.ES256, -1, 1, -2, x, -3, x),
		"a short point":         passkeytest.Map(1, 2, 3, passkey.ES256, -1, 1, -2, x[:31], -3, x),
		"another curve":         passkeytest.Map(1, 2, 3, passkey.ES256, -1, 2, -2, x, -3, x),
		"another algorithm":     passkeytest.Map(1, 2, 3, -36, -1, 1, -2, x, -3, x),
		"a small RSA key":       passkeytest.Map(1, 3, 3, passkey.RS256, -1, bytes.Repeat([]byte{255}, 128), -2, []byte{1, 0, 1}),
		"an even exponent":      passkeytest.Map(1, 3, 3, passkey.RS256, -1, bytes.Repeat([]byte{255}, 256), -2, []byte{2}),
		"a short Ed25519 key":   passkeytest.Map(1, 1, 3, passkey.EdDSA, -1, 6, -2, x[:30]),
		"nothing":               passkeytest.Map(),
	} {
		clientData, attestation := good.Create(site, challenge)
		attestation = bytes.Replace(attestation, good.Public(), public, 1)
		at := bytes.Index(attestation, []byte("authData")) + len("authData")
		body := attestation[at:]
		size := len(body) - headLen(body)
		fixed := append(bytes.Clone(attestation[:at]), passkeytest.Item(body[len(body)-size:])...)
		if _, err := passkey.Register(site, challenge, clientData, fixed); !errors.Is(err, passkey.ErrKey) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func headLen(b []byte) int { return map[byte]int{24: 2, 25: 3, 26: 5}[b[0]&31] }

func FuzzRegister(f *testing.F) {
	clientData, attestation := passkeytest.New(passkey.ES256).Create(site, challenge)
	f.Add(clientData, attestation)
	f.Add([]byte("{}"), passkeytest.Map("fmt", "none", "authData", []byte("short")))
	f.Add(clientData, []byte{0xbf, 0xff})
	f.Add(clientData, bytes.Repeat([]byte{0x81}, 64))
	f.Fuzz(func(t *testing.T, clientData, attestation []byte) {
		k, err := passkey.Register(site, challenge, clientData, attestation)
		if err == nil && (k.ID == "" || len(k.Public) == 0) {
			t.Fatalf("an empty key was kept: %+v", k)
		}
	})
}

func FuzzVerify(f *testing.F) {
	d := passkeytest.New(passkey.ES256)
	clientData, attestation := d.Create(site, challenge)
	k, err := passkey.Register(site, challenge, clientData, attestation)
	if err != nil {
		f.Fatal(err)
	}
	clientData, data, signature := d.Get(site, challenge)
	f.Add(clientData, data, signature)
	f.Fuzz(func(t *testing.T, a, b, c []byte) {
		if _, err := passkey.Verify(site, challenge, k, a, b, c); err == nil && !(bytes.Equal(a, clientData) && bytes.Equal(b, data)) {
			t.Fatal("a changed answer was accepted")
		}
	})
}
