package fbhttp

import (
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/tomasen/realip"
)

const (
	defaultMaxLoginAttempts = 5
	defaultAttemptWindow    = 15 * time.Minute
	defaultLockoutDuration  = 15 * time.Minute
	maxTrackedIPs           = 10000
)

type loginAttemptRecord struct {
	failures    int
	firstFailed time.Time
	lockedUntil time.Time
}

// loginRateLimiter protects authentication endpoints from brute-force attacks
// by tracking failed attempts per client IP and temporarily locking out IPs
// that exceed maxAttempts within window.
type loginRateLimiter struct {
	mu          sync.Mutex
	records     map[string]*loginAttemptRecord
	maxAttempts int
	window      time.Duration
	lockout     time.Duration
	lastCleanup time.Time
}

func newLoginRateLimiter(maxAttempts int, window, lockout time.Duration) *loginRateLimiter {
	return &loginRateLimiter{
		records:     make(map[string]*loginAttemptRecord),
		maxAttempts: maxAttempts,
		window:      window,
		lockout:     lockout,
		lastCleanup: time.Now(),
	}
}

var authLimiter = newLoginRateLimiter(
	defaultMaxLoginAttempts,
	defaultAttemptWindow,
	defaultLockoutDuration,
)

func clientIPFromRequest(r *http.Request) string {
	if ip := realip.FromRequest(r); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Check returns (allowed, retryAfterSeconds).
func (l *loginRateLimiter) Check(ip string) (bool, int) {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.maybeCleanupLocked(now)

	rec, ok := l.records[ip]
	if !ok {
		return true, 0
	}

	if now.Before(rec.lockedUntil) {
		retryAfter := int(time.Until(rec.lockedUntil).Seconds()) + 1
		if retryAfter < 1 {
			retryAfter = 1
		}
		return false, retryAfter
	}

	// Reset expired window.
	if !rec.firstFailed.IsZero() && now.Sub(rec.firstFailed) > l.window {
		delete(l.records, ip)
		return true, 0
	}

	return true, 0
}

// RecordFailure increments the failure count for ip and locks it if threshold is met.
func (l *loginRateLimiter) RecordFailure(ip string) {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.maybeCleanupLocked(now)

	// Guard against memory exhaustion under distributed attacks.
	if len(l.records) >= maxTrackedIPs {
		for k, v := range l.records {
			if now.After(v.lockedUntil) && now.Sub(v.firstFailed) > l.window {
				delete(l.records, k)
			}
		}
		// If still full, evict oldest non-locked entries.
		if len(l.records) >= maxTrackedIPs {
			for k, v := range l.records {
				if now.After(v.lockedUntil) {
					delete(l.records, k)
					if len(l.records) < maxTrackedIPs/2 {
						break
					}
				}
			}
		}
	}

	rec, ok := l.records[ip]
	if !ok || now.Sub(rec.firstFailed) > l.window {
		rec = &loginAttemptRecord{
			failures:    1,
			firstFailed: now,
		}
		l.records[ip] = rec
	} else {
		rec.failures++
	}

	if rec.failures >= l.maxAttempts {
		rec.lockedUntil = now.Add(l.lockout)
	}
}

// RecordSuccess clears any recorded failures for ip.
func (l *loginRateLimiter) RecordSuccess(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.records, ip)
}

func (l *loginRateLimiter) maybeCleanupLocked(now time.Time) {
	if now.Sub(l.lastCleanup) < 5*time.Minute {
		return
	}
	l.lastCleanup = now
	for ip, rec := range l.records {
		if now.After(rec.lockedUntil) && now.Sub(rec.firstFailed) > l.window {
			delete(l.records, ip)
		}
	}
}

func writeRateLimitExceeded(w http.ResponseWriter, retryAfter int) (int, error) {
	w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
	return http.StatusTooManyRequests, fmt.Errorf("too many authentication attempts; try again in %d seconds", retryAfter)
}
