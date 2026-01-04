package auth

import (
	"testing"
	"time"
)

func TestIssueAndParseUserJWTToken_OK(t *testing.T) {
	t.Parallel()

	secret := []byte("secret")
	token, err := IssueUserJWTToken(secret, 123, "login", time.Hour)
	if err != nil {
		t.Fatalf("IssueUserJWTToken error: %v", err)
	}

	claims, err := ParseUserJWTToken(secret, token)
	if err != nil {
		t.Fatalf("ParseUserJWTToken error: %v", err)
	}

	if claims.Subject != "123" {
		t.Fatalf("subject=%q, want %q", claims.Subject, "123")
	}
	if claims.UserLogin != "login" {
		t.Fatalf("login=%q, want %q", claims.UserLogin, "login")
	}
}

func TestParseUserJWTToken_WrongSecret_Fails(t *testing.T) {
	t.Parallel()

	token, err := IssueUserJWTToken([]byte("secret1"), 1, "x", time.Hour)
	if err != nil {
		t.Fatalf("IssueUserJWTToken error: %v", err)
	}

	_, err = ParseUserJWTToken([]byte("secret2"), token)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
