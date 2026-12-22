package auth

import (
	"context"
	"errors"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/store/pg"
)

const (
	maxLoginFailures  = 5
	loginLockDuration = 15 * time.Minute
)

// Service implements SMS verification, registration, multi-device login, and token lifecycle.
type Service struct {
	db            *pg.DB
	tokens        *TokenManager
	smsCfg        config.SMSConfig
	smsSender     SMSSender
	smsStore      *smsMemoryStore
	loginLockout  *middleware.FailLockout
	logtoCfg      config.LogtoConfig
	logtoVerifier LogtoVerifier
	logtoMgmt     LogtoManagement
	legacyEnabled bool
	nowFn         func() time.Time
}

// NewService constructs an auth Service using the provided DB, auth/SMS configs, and SMSSender.
func NewService(db *pg.DB, authCfg config.AuthConfig, smsCfg config.SMSConfig, sender SMSSender) (*Service, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	accessTTL := authCfg.AccessTokenTTL
	if accessTTL <= 0 {
		accessTTL = defaultAccessTokenTTL
	}
	tm, err := NewTokenManager(authCfg.JWTSecret, accessTTL, authCfg.RefreshTokenTTL)
	if err != nil {
		return nil, err
	}
	if sender == nil {
		sender = NewAliyunSMSClient(smsCfg, false)
	}
	return &Service{
		db:            db,
		tokens:        tm,
		smsCfg:        smsCfg,
		smsSender:     sender,
		smsStore:      newSMSMemoryStore(),
		loginLockout:  middleware.NewFailLockout(),
		legacyEnabled: true,
		nowFn:         func() time.Time { return time.Now().UTC() },
	}, nil
}

// WithLogto enables Logto Cloud SSO verification, Management API operations, and legacy auth toggle.
func (s *Service) WithLogto(cfg config.LogtoConfig, verifier LogtoVerifier, mgmt LogtoManagement) *Service {
	s.logtoCfg = cfg
	s.logtoVerifier = verifier
	s.logtoMgmt = mgmt
	s.legacyEnabled = cfg.LegacyAuthEnabled
	return s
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

// VerifyAccessToken validates Logto ES384/RS256 JWTs and (while enabled) legacy HS256 session JWTs.
func (s *Service) VerifyAccessToken(ctx context.Context, token string) (middleware.UserClaims, error) {
	if s.logtoVerifier != nil && isAsymmetricJWT(token) {
		return s.verifyLogtoClaims(ctx, token)
	}
	if !s.legacyEnabled {
		return middleware.UserClaims{}, errors.New("legacy auth disabled")
	}
	claims, err := s.tokens.VerifyAccessToken(ctx, token)
	if err != nil {
		return middleware.UserClaims{}, err
	}
	var active bool
	err = s.db.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM user_sessions us
			JOIN users u ON u.id = us.user_id
			WHERE us.id = $1 AND us.user_id = $2
			  AND us.revoked_at IS NULL AND us.expires_at > $3
			  AND u.status = 'active'
		)
	`, claims.SessionID, claims.UserID, s.now()).Scan(&active)
	if err != nil || !active {
		return middleware.UserClaims{}, errors.New("session revoked or user disabled")
	}
	return claims, nil
}
