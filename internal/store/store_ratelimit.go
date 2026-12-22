package store

import (
	"sync"
	"time"
)

// RateLimitTracker tracks per-key RPM/RPD/TPM/TPD counters in-memory.
type RateLimitTracker struct {
	mu       sync.Mutex
	counters map[int64]*keyRateCounters
}

type keyRateCounters struct {
	mu        sync.Mutex
	reqTimes  []int64
	tpmUsed   int64
	tpdUsed   int64
	rpdCount  int64
	lastPrune time.Time
	dayStart  time.Time
}

func NewRateLimitTracker() *RateLimitTracker {
	return &RateLimitTracker{counters: map[int64]*keyRateCounters{}}
}

func (t *RateLimitTracker) RecordRequest(keyID int64, tokensUsed int) {
	if keyID <= 0 {
		return
	}
	kc := t.ensure(keyID)
	now := time.Now()
	kc.mu.Lock()
	kc.prune(now)
	kc.reqTimes = append(kc.reqTimes, now.Unix())
	kc.tpmUsed += int64(tokensUsed)
	kc.tpdUsed += int64(tokensUsed)
	kc.rpdCount++
	kc.mu.Unlock()
}

func (t *RateLimitTracker) OverRPM(keyID int64, rpmLimit int) bool {
	if keyID <= 0 || rpmLimit <= 0 {
		return false
	}
	kc := t.ensure(keyID)
	kc.mu.Lock()
	kc.prune(time.Now())
	n := len(kc.reqTimes)
	kc.mu.Unlock()
	return n > rpmLimit
}

func (t *RateLimitTracker) OverTPM(keyID int64, tpmLimit int) bool {
	if keyID <= 0 || tpmLimit <= 0 {
		return false
	}
	kc := t.ensure(keyID)
	kc.mu.Lock()
	kc.prune(time.Now())
	u := kc.tpmUsed
	kc.mu.Unlock()
	return int(u) > tpmLimit
}

func (t *RateLimitTracker) OverRPD(keyID int64, rpdLimit int) bool {
	if keyID <= 0 || rpdLimit <= 0 {
		return false
	}
	kc := t.ensure(keyID)
	kc.mu.Lock()
	kc.prune(time.Now())
	c := kc.rpdCount
	kc.mu.Unlock()
	return int(c) > rpdLimit
}

func (t *RateLimitTracker) OverTPD(keyID int64, tpdLimit int) bool {
	if keyID <= 0 || tpdLimit <= 0 {
		return false
	}
	kc := t.ensure(keyID)
	kc.mu.Lock()
	kc.prune(time.Now())
	u := kc.tpdUsed
	kc.mu.Unlock()
	return int(u) > tpdLimit
}

type KeyRateStats struct {
	RPM int   `json:"rpm"`
	RPD int   `json:"rpd"`
	TPM int64 `json:"tpm"`
	TPD int64 `json:"tpd"`
}

// KeyRateLimits returns the configured per-key RPM/RPD/TPM/TPD limits from the
// api_keys table. A limit of 0 means "unlimited". Callers use this to feed the
// OverRPM/OverTPM/OverRPD/OverTPD checks before routing.
func (s *Store) KeyRateLimits(keyID int64) (rpm, rpd, tpm, tpd int, err error) {
	if keyID <= 0 {
		return
	}
	err = s.DB.QueryRow(`SELECT COALESCE(rpm_limit,0),COALESCE(rpd_limit,0),
		COALESCE(tpm_limit,0),COALESCE(tpd_limit,0) FROM api_keys WHERE id=?`, keyID).Scan(&rpm, &rpd, &tpm, &tpd)
	return
}

func (t *RateLimitTracker) Stats(keyID int64) KeyRateStats {
	kc := t.ensure(keyID)
	kc.mu.Lock()
	kc.prune(time.Now())
	s := KeyRateStats{RPM: len(kc.reqTimes), RPD: int(kc.rpdCount), TPM: kc.tpmUsed, TPD: kc.tpdUsed}
	kc.mu.Unlock()
	return s
}

func (t *RateLimitTracker) ensure(keyID int64) *keyRateCounters {
	t.mu.Lock()
	defer t.mu.Unlock()
	kc, ok := t.counters[keyID]
	if !ok {
		now := time.Now()
		midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		kc = &keyRateCounters{lastPrune: now, dayStart: midnight}
		t.counters[keyID] = kc
	}
	return kc
}

func (kc *keyRateCounters) prune(now time.Time) {
	if now.Sub(kc.lastPrune) < 15*time.Second {
		return
	}
	kc.lastPrune = now
	cutoff60 := now.Unix() - 60
	n := 0
	for _, ts := range kc.reqTimes {
		if ts >= cutoff60 {
			kc.reqTimes[n] = ts
			n++
		}
	}
	kc.reqTimes = kc.reqTimes[:n]
	if now.Second() == 0 {
		kc.tpmUsed = 0
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if !midnight.Equal(kc.dayStart) {
		kc.dayStart = midnight
		kc.rpdCount = 0
		kc.tpdUsed = 0
	}
}
