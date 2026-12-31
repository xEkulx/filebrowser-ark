package fbhttp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLoginRateLimiter(t *testing.T) {
	limiter := newLoginRateLimiter(3, 5*time.Minute, 10*time.Minute)
	ip := "203.0.113.42"

	allowed, _ := limiter.Check(ip)
	require.True(t, allowed)

	limiter.RecordFailure(ip)
	limiter.RecordFailure(ip)
	allowed, _ = limiter.Check(ip)
	require.True(t, allowed)

	// 3rd failure triggers lockout
	limiter.RecordFailure(ip)
	allowed, retryAfter := limiter.Check(ip)
	require.False(t, allowed)
	require.Greater(t, retryAfter, 0)

	// Different IP is unaffected
	otherAllowed, _ := limiter.Check("198.51.100.7")
	require.True(t, otherAllowed)

	// Success resets state
	limiter.RecordSuccess(ip)
	allowed, _ = limiter.Check(ip)
	require.True(t, allowed)
}
