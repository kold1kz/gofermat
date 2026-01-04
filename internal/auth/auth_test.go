package auth

import "testing"

func TestHashPasswordAndCheckPassword(t *testing.T) {
	t.Parallel()

	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword returned error: %v", err)
	}
	if hash == "" {
		t.Fatalf("HashPassword returned empty hash")
	}

	if !CheckPassword(hash, "secret123") {
		t.Fatalf("CheckPassword should return true for correct password")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatalf("CheckPassword should return false for wrong password")
	}
}
