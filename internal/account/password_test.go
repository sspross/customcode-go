package account_test

import (
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/account"
)

func TestAPasswordHashVerifiesItsPasswordAndNoOther(t *testing.T) {
	hash, err := account.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	if !strings.HasPrefix(hash, "pbkdf2_sha256$600000$") || strings.Contains(hash, "correct horse") {
		t.Fatalf("hash = %q; want pbkdf2_sha256 with 600000 iterations and no clear text", hash)
	}
	if !account.PasswordMatches(hash, "correct horse battery staple") {
		t.Fatal("the hash refuses its own password")
	}
	if account.PasswordMatches(hash, "correct horse battery stapler") {
		t.Fatal("the hash accepts another password")
	}
}

func TestTwoHashesOfOnePasswordDiffer(t *testing.T) {
	first, err := account.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	second, err := account.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if first == second {
		t.Fatal("two hashes of one password are equal: no salt")
	}
}

func TestAKnownHashVerifies(t *testing.T) {
	const known = "pbkdf2_sha256$1$c2FsdA$Eg+2z/z4syxD5yJSVsT4N6hlSMkszDVICAWYfLcL4Xs"
	if !account.PasswordMatches(known, "password") {
		t.Fatal("the published PBKDF2-HMAC-SHA256 vector for password, salt and 1 iteration does not verify")
	}
}

func TestAMalformedHashMatchesNothing(t *testing.T) {
	for _, malformed := range []string{"", "plain", "pbkdf2_sha256$x$c2FsdA$aGFzaA", "pbkdf2_sha256$0$c2FsdA$aGFzaA", "md5$1$c2FsdA$aGFzaA", "pbkdf2_sha256$1$!$!"} {
		if account.PasswordMatches(malformed, "password") {
			t.Errorf("malformed hash %q matched", malformed)
		}
	}
}
