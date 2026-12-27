package otp

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPublishedCodes(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		got, err := At(secret, Step(time.Unix(at, 0)))
		if err != nil || got != want {
			t.Errorf("at %d the code is %s, want %s, %v", at, got, want, err)
		}
	}
}

func TestMatchAllowsOneStepEitherWay(t *testing.T) {
	secret := NewSecret()
	now := time.Unix(1798357500, 0)
	for shift, want := range map[int64]bool{-3: false, -2: false, -1: true, 0: true, 1: true, 2: false, 3: false} {
		code, err := At(secret, Step(now)+shift)
		if err != nil {
			t.Fatal(err)
		}
		step, ok := Match(secret, code, now)
		if ok != want || ok && step != Step(now)+shift {
			t.Errorf("a code %d steps away gives %v at step %d", shift, ok, step-Step(now))
		}
	}
	for _, junk := range []string{"", "12345", "abcdef", "1234567"} {
		if _, ok := Match(secret, junk, now); ok {
			t.Errorf("%q was accepted", junk)
		}
	}
	if _, ok := Match("not base32!", "123456", now); ok {
		t.Error("a broken secret was accepted")
	}
}

func TestAddress(t *testing.T) {
	u, err := url.Parse(Address("Rokad", "asha+book@example.com", "ABC234"))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/Rokad:asha+book@example.com" || u.Query().Get("secret") != "ABC234" || u.Query().Get("issuer") != "Rokad" {
		t.Errorf("the address is %s", u)
	}
	if text := u.String(); strings.ContainsAny(text, " ") {
		t.Errorf("the address has a space: %q", text)
	}
}

func TestSpares(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Spares(500) {
		if len(s) != spareLen+1 || s[spareLen/2] != '-' {
			t.Fatalf("%q has the wrong shape", s)
		}
		plain := Tidy(" " + strings.ToUpper(s) + " ")
		if !IsSpare(plain) || IsCode(plain) || seen[plain] {
			t.Fatalf("%q does not read back", s)
		}
		seen[plain] = true
	}
	if Tidy("123 456") != "123456" || !IsCode("123456") || IsCode("12345a") || IsSpare("123456") || IsSpare("abcde-fghj") {
		t.Error("codes are told apart wrongly")
	}
}

func TestSecretsDiffer(t *testing.T) {
	a, b := NewSecret(), NewSecret()
	if a == b || len(a) != 32 {
		t.Errorf("secrets are %s and %s", a, b)
	}
}
