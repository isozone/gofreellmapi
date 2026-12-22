package auth

import (
	"sync"
	"time"
)

// LoginRateLimiter guards the credential endpoints against brute-force attacks.
// It tracks failed attempts per source IP within a sliding window and locks the
// IP out for a cooldown period once the threshold is hit.
type LoginRateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rlEntry // key: source IP
	maxFail int
	window  time.Duration
	coolOff time.Duration
}

type rlEntry struct {
	failures  []time.Time
	lockUntil time.Time // zero = not locked
}

// NewLoginRateLimiter returns a limiter that trips after maxFail failures
// within window, locking the IP out for coolOff.
func NewLoginRateLimiter(maxFail int, window, coolOff time.Duration) *LoginRateLimiter {
	if maxFail <= 0 {
		maxFail = 5
	}
	if window <= 0 {
		window = 10 * time.Minute
	}
	if coolOff <= 0 {
		coolOff = 15 * time.Minute
	}
	return &LoginRateLimiter{entries: make(map[string]*rlEntry), maxFail: maxFail, window: window, coolOff: coolOff}
}

// Allow reports whether ip may currently attempt login.
func (l *LoginRateLimiter) Allow(ip string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[ip]
	if e == nil || e.lockUntil.IsZero() {
		return true
	}
	return !time.Now().Before(e.lockUntil)
}

// RecordSuccess clears the failure history for ip.
func (l *LoginRateLimiter) RecordSuccess(ip string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, ip)
}

// RecordFailure logs a failed attempt and locks the IP out when the threshold trips.
func (l *LoginRateLimiter) RecordFailure(ip string) {
	if l == nil {
		return
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[ip]
	if e == nil {
		e = &rlEntry{}
		l.entries[ip] = e
	}
	// Prune failures outside the window.
	keep := now.Add(-l.window)
	prune(e.failures, keep)
	e.failures = append(e.failures, now)
	if len(e.failures) >= l.maxFail {
		e.lockUntil = now.Add(l.coolOff)
		e.failures = nil
	}
}

// LockSeconds returns remaining lock-out seconds for ip (0 if not locked).
// Populates the Retry-After header on 429 responses.
func (l *LoginRateLimiter) LockSeconds(ip string) int {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[ip]
	if e == nil || e.lockUntil.IsZero() {
		return 0
	}
	d := int(time.Until(e.lockUntil).Seconds())
	if d < 0 {
		d = 0
	}
	return d
}

func prune(list []time.Time, keep time.Time) []time.Time {
	j := 0
	for i, t := range list {
		if !t.Before(keep) {
			list[j] = t
			j++
			_ = i
		}
	}
	return list[:j]
}

// GC drops expired lock-outs and empty entries; call periodically.
func (l *LoginRateLimiter) GC() {
	if l == nil {
		return
	}
	now := time.Now()
	keep := now.Add(-l.window)
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, e := range l.entries {
		expired := !e.lockUntil.IsZero() && now.After(e.lockUntil)
		e.failures = prune(e.failures, keep)
		if expired || (len(e.failures) == 0 && e.lockUntil.IsZero()) {
			delete(l.entries, ip)
		}
	}
}
