package otp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"
)

const (
	digits    = 6
	period    = 30
	secretLen = 20
	spareLen  = 10
	letters   = "abcdefghjkmnpqrstuvwxyz23456789"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewSecret() string {
	b := make([]byte, secretLen)
	rand.Read(b)
	return b32.EncodeToString(b)
}

func Step(at time.Time) int64 { return at.Unix() / period }

func At(secret string, step int64) (string, error) {
	key, err := b32.DecodeString(secret)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha1.New, key)
	binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	from := sum[len(sum)-1] & 15
	n := binary.BigEndian.Uint32(sum[from:from+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, n%1_000_000), nil
}

func Match(secret, code string, at time.Time) (step int64, ok bool) {
	now := Step(at)
	for _, s := range []int64{now, now - 1, now + 1} {
		want, err := At(secret, s)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}

func Address(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + strings.ReplaceAll(url.QueryEscape(account), "+", "%20")
	return "otpauth://totp/" + label + "?secret=" + secret + "&issuer=" + url.QueryEscape(issuer)
}

func Spares(n int) []string {
	out := make([]string, n)
	most := big.NewInt(int64(len(letters)))
	for i := range out {
		b := make([]byte, spareLen)
		for j := range b {
			at, err := rand.Int(rand.Reader, most)
			if err != nil {
				panic(err)
			}
			b[j] = letters[at.Int64()]
		}
		out[i] = string(b[:spareLen/2]) + "-" + string(b[spareLen/2:])
	}
	return out
}

func Tidy(code string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, strings.ToLower(code))
}

func IsCode(code string) bool {
	return len(code) == digits && strings.Trim(code, "0123456789") == ""
}

func IsSpare(code string) bool {
	return len(code) == spareLen && strings.Trim(code, letters) == ""
}
