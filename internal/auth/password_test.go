package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("TestPass1234")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "pbkdf2-sha256$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if !VerifyPassword("TestPass1234", hash) {
		t.Fatal("correct password rejected")
	}
	if VerifyPassword("wrong-password", hash) {
		t.Fatal("wrong password accepted")
	}
	if VerifyPassword("TestPass1234", "garbage") {
		t.Fatal("malformed hash accepted")
	}
}

func TestRandomPassword(t *testing.T) {
	p, err := RandomPassword(16)
	if err != nil {
		t.Fatalf("RandomPassword: %v", err)
	}
	if len(p) != 16 {
		t.Fatalf("len = %d, want 16", len(p))
	}
	if strings.ContainsAny(p, "0O1lI") {
		t.Fatalf("password contains ambiguous characters: %s", p)
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("short password accepted")
	}
	if err := ValidatePassword("long-enough-1"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
}
