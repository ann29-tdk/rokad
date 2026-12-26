package auth

import (
	"strings"
	"testing"
)

func TestPassword(t *testing.T) {
	hash, err := HashPassword("chai at the bus stand")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$600000$") {
		t.Fatalf("got %s", hash)
	}
	if !CheckPassword(hash, "chai at the bus stand") {
		t.Error("the right password was refused")
	}
	for _, wrong := range []string{"", "Chai at the bus stand", "chai at the bus stand "} {
		if CheckPassword(hash, wrong) {
			t.Errorf("%q was accepted", wrong)
		}
	}
	other, _ := HashPassword("chai at the bus stand")
	if other == hash {
		t.Error("two hashes of one password are the same")
	}
	for _, broken := range []string{"", "none", "pbkdf2-sha256$x$a$b", "pbkdf2-sha256$0$YQ$YQ", "pbkdf2-sha256$99999999999$YQ$YQ", "md5$1$YQ$YQ", "pbkdf2-sha256$1$!$YQ", "pbkdf2-sha256$1$YQ$YQ"} {
		if CheckPassword(broken, "anything") {
			t.Errorf("stored value %q was accepted", broken)
		}
	}
}

func TestTokens(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		token := NewToken()
		if len(token) != 43 || seen[token] {
			t.Fatalf("bad token %q", token)
		}
		seen[token] = true
	}
	if Digest("a") == Digest("b") || len(Digest("a")) != 64 {
		t.Error("digest is wrong")
	}
}
