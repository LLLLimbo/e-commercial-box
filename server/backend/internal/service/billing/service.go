package billing

import (
	"errors"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/store/pg"
)

// Service implements permanent packages, redemption codes, and the two-phase quota ledger.
type Service struct {
	db            *pg.DB
	redeemSecret  []byte
	ipLimiter     middleware.RateLimiter
	redeemLockout *middleware.FailLockout
	csvStore      *oneTimeCSVStore
	nowFn         func() time.Time
}

// NewService constructs a billing Service with HMAC secret and IP rate limiter.
func NewService(db *pg.DB, authCfg config.AuthConfig, ipLimiter middleware.RateLimiter) (*Service, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	if len(authCfg.RedeemHMACSecret) < 16 {
		return nil, errors.New("REDEEM_HMAC_SECRET must be at least 16 characters")
	}
	if ipLimiter == nil {
		ipLimiter = middleware.NewMemoryRateLimiter()
	}
	return &Service{
		db:            db,
		redeemSecret:  []byte(authCfg.RedeemHMACSecret),
		ipLimiter:     ipLimiter,
		redeemLockout: middleware.NewFailLockout(),
		csvStore:      newOneTimeCSVStore(),
		nowFn:         func() time.Time { return time.Now().UTC() },
	}, nil
}

// SetClock overrides the internal clock for deterministic testing.
func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.nowFn = fn
	}
}

func (s *Service) now() time.Time {
	return s.nowFn().UTC()
}
