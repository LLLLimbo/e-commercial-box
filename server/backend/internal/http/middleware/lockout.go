package middleware

import (
	"sync"
	"time"
)

type lockoutEntry struct {
	failCount   int
	lockedUntil time.Time
}

// FailLockout tracks consecutive failures in memory and enforces temporary lockouts.
type FailLockout struct {
	mu      sync.Mutex
	entries map[string]lockoutEntry
}

// NewFailLockout creates a thread-safe in-memory lockout tracker.
func NewFailLockout() *FailLockout {
	return &FailLockout{entries: make(map[string]lockoutEntry)}
}

// Check returns true if key is currently locked at now. Expired lockouts are cleared.
func (l *FailLockout) Check(key string, now time.Time) bool {
	if l == nil || key == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ent, ok := l.entries[key]
	if !ok {
		return false
	}
	if !ent.lockedUntil.IsZero() {
		if now.Before(ent.lockedUntil) {
			return true
		}
		delete(l.entries, key)
	}
	return false
}

// RecordFailure increments failure count and locks key for lockDuration once maxFails is reached.
func (l *FailLockout) RecordFailure(key string, maxFails int, lockDuration time.Duration, now time.Time) bool {
	if l == nil || key == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ent := l.entries[key]
	if !ent.lockedUntil.IsZero() && !now.Before(ent.lockedUntil) {
		ent = lockoutEntry{}
	}
	ent.failCount++
	if ent.failCount >= maxFails {
		ent.lockedUntil = now.Add(lockDuration)
		l.entries[key] = ent
		return true
	}
	ent.lockedUntil = time.Time{}
	l.entries[key] = ent
	return false
}

// Reset clears any accumulated failure state for key.
func (l *FailLockout) Reset(key string) {
	if l == nil || key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}
