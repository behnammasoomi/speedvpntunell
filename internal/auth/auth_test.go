package auth

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func base64URL(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func TestHashAndVerifyPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	if !VerifyPassword(hash, "correct horse battery") {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Fatal("wrong password accepted")
	}
	hash2, _ := HashPassword("correct horse battery")
	if hash == hash2 {
		t.Fatal("hashes should be salted and differ")
	}
	if VerifyPassword("", "x") || VerifyPassword("pbkdf2-sha256$bogus$aa$bb", "x") {
		t.Fatal("malformed hashes must not verify")
	}
}

func TestRandomPassword(t *testing.T) {
	a, b := RandomPassword(), RandomPassword()
	if len(a) < 16 || a == b {
		t.Fatalf("weak or repeated password: %q %q", a, b)
	}
}

func TestSessionLifecycle(t *testing.T) {
	m := NewManager("unit-test-secret", time.Hour)
	tok, sess, err := m.NewSession("admin")
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if sess.User != "admin" || sess.CSRF == "" || tok == "" {
		t.Fatalf("unexpected session: %+v", sess)
	}
	parsed, err := m.Parse(tok)
	if err != nil || parsed.User != "admin" || parsed.CSRF != sess.CSRF {
		t.Fatalf("Parse: %+v %v", parsed, err)
	}
	// Tampered token must fail.
	if _, err := m.Parse(tok + "x"); err == nil {
		t.Fatal("tampered token accepted")
	}
	// Token signed by a different secret must fail.
	other := NewManager("other-secret", time.Hour)
	if _, err := other.Parse(tok); err == nil {
		t.Fatal("foreign token accepted")
	}
	// Revoked token must fail, and a fresh session must still work.
	m.Revoke(tok)
	if _, err := m.Parse(tok); err == nil {
		t.Fatal("revoked token accepted")
	}
	tok2, _, _ := m.NewSession("admin")
	if _, err := m.Parse(tok2); err != nil {
		t.Fatalf("new session rejected: %v", err)
	}
	// A token signed with the same secret but expired must fail.
	m2 := NewManager("s", time.Hour)
	expired := base64URL(`{"u":"admin","e":1,"c":"x","n":"y"}`) + "." + m2.mac(base64URL(`{"u":"admin","e":1,"c":"x","n":"y"}`))
	if _, err := m2.Parse(expired); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestLoginRateLimit(t *testing.T) {
	m := NewManager("s", time.Hour)
	for i := 0; i < 6; i++ {
		if err := m.CheckLoginRate("1.2.3.4"); err != nil {
			t.Fatalf("unexpected rate limit at attempt %d: %v", i, err)
		}
		m.RecordLoginFailure("1.2.3.4")
	}
	if err := m.CheckLoginRate("1.2.3.4"); err == nil {
		t.Fatal("expected rate limit after 6 failures")
	}
	if err := m.CheckLoginRate("5.6.7.8"); err != nil {
		t.Fatalf("other IP must not be limited: %v", err)
	}
	m.ResetLoginFailures("1.2.3.4")
	if err := m.CheckLoginRate("1.2.3.4"); err != nil {
		t.Fatalf("reset did not clear failures: %v", err)
	}
}

func TestTOTP(t *testing.T) {
	secret := NewTOTPSecret()
	if len(secret) < 16 {
		t.Fatalf("secret too short: %q", secret)
	}
	now := time.Unix(1700000000, 0)
	code, err := TOTPCode(secret, now)
	if err != nil {
		t.Fatalf("TOTPCode: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("code length: %q", code)
	}
	if !VerifyTOTP(secret, code, now) {
		t.Fatal("valid TOTP rejected")
	}
	if !VerifyTOTP(secret, code, now.Add(25*time.Second)) {
		t.Fatal("code within skew window rejected")
	}
	if VerifyTOTP(secret, code, now.Add(5*time.Minute)) {
		t.Fatal("stale TOTP accepted")
	}
	if VerifyTOTP(secret, "000000", now) && code != "000000" {
		t.Fatal("wrong TOTP accepted")
	}
	if VerifyTOTP("not-base32!!", code, now) {
		t.Fatal("invalid secret accepted")
	}
	if _, err := TOTPCode("!!!", now); err == nil {
		t.Fatal("expected error for invalid base32 secret")
	}
}

func TestTOTPURI(t *testing.T) {
	uri := TOTPURI("SpeedVPN", "admin", "ABCDEFGH")
	if !strings.HasPrefix(uri, "otpauth://totp/") {
		t.Fatalf("unexpected URI: %q", uri)
	}
	for _, want := range []string{"secret=ABCDEFGH", "issuer=SpeedVPN", "algorithm=SHA1", "digits=6", "period=30"} {
		if !strings.Contains(uri, want) {
			t.Fatalf("URI missing %q: %s", want, uri)
		}
	}
}
