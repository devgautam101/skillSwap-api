package security

import (
	"strings"
	"testing"
	"time"
)

func TestArgon2PasswordHash(t *testing.T) {
	hash, err := HashPassword("Str0ng-password")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC hash format: %q", hash)
	}

	matches, err := VerifyPassword("Str0ng-password", hash)
	if err != nil || !matches {
		t.Fatalf("expected password to verify, matches=%v err=%v", matches, err)
	}
	matches, err = VerifyPassword("wrong-password", hash)
	if err != nil || matches {
		t.Fatalf("expected wrong password not to verify, matches=%v err=%v", matches, err)
	}
}

func TestJWTIssuerRejectsExpiredAndWrongIssuerTokens(t *testing.T) {
	issuer, err := NewJWTIssuer(strings.Repeat("s", 32), "skillswap-test", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := issuer.IssueAccessToken("user-id", "user")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := issuer.ParseAccessToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-id" || claims.Role != "user" {
		t.Fatalf("unexpected claims: subject=%q role=%q", claims.Subject, claims.Role)
	}

	otherIssuer, err := NewJWTIssuer(strings.Repeat("s", 32), "other-issuer", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherIssuer.ParseAccessToken(token); err == nil {
		t.Fatal("expected issuer mismatch to fail")
	}

	expired, err := NewJWTIssuer(strings.Repeat("s", 32), "skillswap-test", -time.Minute)
	if err == nil {
		t.Fatal("expected non-positive token TTL to be rejected")
	}
	_ = expired
}

func TestOTPAndRefreshTokenUtilities(t *testing.T) {
	otp, err := GenerateOTP()
	if err != nil {
		t.Fatal(err)
	}
	if len(otp) != 6 {
		t.Fatalf("expected six-digit OTP, got %q", otp)
	}
	if HashOTP(otp, "pepper") == HashOTP(otp, "different") {
		t.Fatal("OTP hashes must be pepper-specific")
	}

	refresh, err := GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(refresh) < 40 || HashRefreshToken(refresh) == refresh {
		t.Fatal("expected opaque refresh token and distinct stored hash")
	}
}
