package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func VerifyPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// dummyHash is a valid bcrypt digest used only to equalize the cost of a failed
// login against an unknown account, so response time does not reveal whether an
// email exists (user-enumeration side channel).
const dummyHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

// BurnPasswordCheck performs a throwaway bcrypt comparison. Call it on the
// "user not found" path of a login handler.
func BurnPasswordCheck(pw string) {
	_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(pw))
}

// SecureEqual compares two secrets without leaking their common prefix length.
func SecureEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

type session struct {
	userID int64
	expiry time.Time
}

type Sessions struct {
	mu sync.Mutex
	m  map[string]session
	tt time.Duration
}

func NewSessions(ttl time.Duration) *Sessions {
	return &Sessions{m: map[string]session{}, tt: ttl}
}

func (s *Sessions) Create(userID int64) (string, time.Time) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)
	exp := time.Now().Add(s.tt)
	s.mu.Lock()
	s.m[tok] = session{userID, exp}
	s.mu.Unlock()
	return tok, exp
}

func (s *Sessions) Validate(tok string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[tok]
	if !ok {
		return 0, false
	}
	if time.Now().After(sess.expiry) {
		delete(s.m, tok)
		return 0, false
	}
	return sess.userID, true
}

// GC drops expired sessions so the map does not grow unbounded.
func (s *Sessions) GC() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for tok, sess := range s.m {
		if now.After(sess.expiry) {
			delete(s.m, tok)
		}
	}
}

// Invalidate removes a session (logout).
func (s *Sessions) Invalidate(tok string) {
	s.mu.Lock()
	delete(s.m, tok)
	s.mu.Unlock()
}

// Bearer extracts the "Authorization: Bearer <x>" token.
func Bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// APIKey returns the caller's credential from either the Anthropic-style
// "x-api-key" header or an OpenAI-style "Authorization: Bearer". Lets one
// unified token authenticate every /v1 surface regardless of client dialect.
func APIKey(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("x-api-key")); v != "" {
		return v
	}
	return Bearer(r)
}
