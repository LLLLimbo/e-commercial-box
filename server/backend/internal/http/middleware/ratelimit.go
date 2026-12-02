package middleware

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
)

// RateLimiter checks whether a request key is within the allowed quota for a window.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

type windowBucket struct {
	count   int
	resetAt time.Time
}

// MemoryRateLimiter is a thread-safe fixed-window RateLimiter.
type MemoryRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]windowBucket
}

func NewMemoryRateLimiter() *MemoryRateLimiter {
	return &MemoryRateLimiter{buckets: make(map[string]windowBucket)}
}

func (l *MemoryRateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	now := time.Now().UTC()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		l.buckets[key] = windowBucket{count: 1, resetAt: now.Add(window)}
		return true, nil
	}
	if b.count >= limit {
		return false, nil
	}
	b.count++
	l.buckets[key] = b
	return true, nil
}

// RateLimit rejects requests exceeding limit within window with HTTP 429 RATE_LIMITED.
func RateLimit(limiter RateLimiter, limit int, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}
		key := c.ClientIP()
		if keyFn != nil {
			if custom := keyFn(c); custom != "" {
				key = custom
			}
		}
		allowed, err := limiter.Allow(c.Request.Context(), key, limit, window)
		if err != nil {
			response.AbortError(c, err)
			return
		}
		if !allowed {
			response.AbortError(c, domain.NewError(domain.CodeRateLimited, http.StatusTooManyRequests, "too many requests"))
			return
		}
		c.Next()
	}
}
