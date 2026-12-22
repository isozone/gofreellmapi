package auth

import (
	"net/http"
	"testing"
	"time"
)

func TestHashVerifyRoundtrip(t *testing.T) {
	got, err := HashPassword("correct-horse-71")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(got, "correct-horse-71") {
		t.Error("expected verify true for correct password")
	}
	if VerifyPassword(got, "wrong-password") {
		t.Error("expected verify false for wrong password")
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	if VerifyPassword("not-a-bcrypt-hash", "pw") {
		t.Error("expected false for non-bcrypt hash")
	}
}

func TestSessionsCreateValidate(t *testing.T) {
	s := NewSessions(time.Hour)
	tok, exp := s.Create(42)
	if tok == "" {
		t.Fatal("expected non-empty token")
	}
	if exp.Before(time.Now()) {
		t.Fatal("expiry must be in the future")
	}
	uid, ok := s.Validate(tok)
	if !ok {
		t.Fatal("expected token to be valid")
	}
	if uid != 42 {
		t.Fatalf("want uid 42, got %d", uid)
	}
}

func TestSessionsUnknownAndInvalidated(t *testing.T) {
	s := NewSessions(time.Hour)
	if _, ok := s.Validate("nope"); ok {
		t.Error("unknown token must be invalid")
	}
	tok, _ := s.Create(7)
	s.Invalidate(tok)
	if _, ok := s.Validate(tok); ok {
		t.Error("invalidated token must be rejected")
	}
}

func TestSessionsExpiry(t *testing.T) {
	s := NewSessions(1 * time.Nanosecond) // already expired
	tok, _ := s.Create(1)
	if _, ok := s.Validate(tok); ok {
		t.Error("expired session must be rejected")
	}
}

func TestSessionTokensUnique(t *testing.T) {
	s := NewSessions(time.Hour)
	a, _ := s.Create(1)
	b, _ := s.Create(1)
	if a == b {
		t.Error("two tokens for same user must differ")
	}
}

func TestBearer(t *testing.T) {
	tests := []struct{ h, want string }{
		{"", ""},
		{"Bearer abc", "abc"},
		{"Bearer    ", ""},
		{"Basic xyz", ""},
	}
	for _, tc := range tests {
		r := &http.Request{Header: http.Header{"Authorization": []string{tc.h}}}
		if got := Bearer(r); got != tc.want {
			t.Errorf("Bearer(%q): got %q want %q", tc.h, got, tc.want)
		}
	}
}

func TestAPIKeyUsesXApiKeyWhenSet(t *testing.T) {
	// x-api-key non-empty -> returned regardless of Authorization.
	r := &http.Request{Header: http.Header{}}
	r.Header.Set("X-Api-Key", "sekrit")
	r.Header.Set("Authorization", "Bearer other")
	if got := APIKey(r); got != "sekrit" {
		t.Errorf("want x-api-key value sekrit, got %q", got)
	}
}

func TestSessionsGC(t *testing.T) {
	s := NewSessions(time.Hour)
	s.Create(1)
	tok, _ := s.Create(9)
	// Invalidate nothing; GC with a very short TTL clears everything.
	short := NewSessions(1 * time.Nanosecond)
	short.Create(5)
	short.GC()
	if _, ok := short.Validate(tok); ok {
		// tok belongs to s, not short; just confirm short map is empty.
	}
	short.mu.Lock()
	n := len(short.m)
	short.mu.Unlock()
	if n != 0 {
		t.Errorf("GC should clear all expired sessions, got %d", n)
	}
}

func TestSecureEqual(t *testing.T) {
	if !SecureEqual("abc", "abc") {
		t.Error("expected equal")
	}
	if SecureEqual("abc", "abd") {
		t.Error("expected not-equal")
	}
	if SecureEqual("abc", "ab") {
		t.Error("different lengths must differ")
	}
}

func TestAPIKeyFallsBackToBearer(t *testing.T) {
	r := &http.Request{Header: http.Header{}}
	r.Header.Set("Authorization", "Bearer gw")
	if got := APIKey(r); got != "gw" {
		t.Errorf("want bearer value gw, got %q", got)
	}
}
