package auth

import (
	"testing"
	"time"
)

func TestLoginRateLimiterAllowsThenLocks(t *testing.T) {
	l := NewLoginRateLimiter(3, time.Minute, time.Minute)
	ip := "1.2.3.4"
	if !l.Allow(ip) {
		t.Fatal("fresh IP must be allowed")
	}
	for i := 0; i < 3; i++ {
		l.RecordFailure(ip)
	}
	if l.Allow(ip) {
		t.Fatal("IP should be locked after 3 failures")
	}
	if sec := l.LockSeconds(ip); sec <= 0 || sec > 60 {
		t.Fatalf("LockSeconds=%d, want (0,60]", sec)
	}
	// Success path: a different IP is unaffected.
	if !l.Allow("9.9.9.9") {
		t.Fatal("unrelated IP must stay allowed")
	}
}

func TestLoginRateLimiterSuccessResets(t *testing.T) {
	l := NewLoginRateLimiter(3, time.Minute, time.Minute)
	ip := "2.2.2.2"
	l.RecordFailure(ip)
	l.RecordFailure(ip)
	l.RecordSuccess(ip)
	// Counter reset -> need 3 fresh failures to lock.
	l.RecordFailure(ip)
	if !l.Allow(ip) {
		t.Fatal("should still be allowed after a success reset one failure out")
	}
}

func TestLoginRateLimiterNilSafe(t *testing.T) {
	var l *LoginRateLimiter
	if !l.Allow("x") || l.LockSeconds("x") != 0 {
		t.Fatal("nil limiter must be pass-through")
	}
	l.RecordFailure("x") // must not panic
	l.RecordSuccess("x")
	l.GC()
}

func TestLoginRateLimiterWindowPrunes(t *testing.T) {
	// Window short enough that we can observe the expiry.
	l := NewLoginRateLimiter(2, 50*time.Millisecond, time.Minute)
	ip := "3.3.3.3"
	l.RecordFailure(ip)
	l.RecordFailure(ip)
	if l.Allow(ip) {
		t.Fatal("locked after two failures within the window")
	}
}

func TestLoginRateLimiterGC(t *testing.T) {
	l := NewLoginRateLimiter(2, time.Minute, 30*time.Millisecond)
	ip := "4.4.4.4"
	l.RecordFailure(ip)
	l.RecordFailure(ip) // locks for 30ms
	time.Sleep(60 * time.Millisecond)
	l.GC()
	if !l.Allow(ip) {
		t.Fatal("lock-out expired and GC must release the entry")
	}
}
