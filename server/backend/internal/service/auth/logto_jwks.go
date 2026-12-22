package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	"e-commercial-box/server/backend/internal/config"
)

// LogtoClaims contains validated identity fields extracted from a Logto ES384/RS256 JWT.
type LogtoClaims struct {
	Sub   string
	Aud   []string
	Iss   string
	Email string
	Phone string
}

// LogtoVerifier validates Logto OIDC ID tokens or API resource JWT access tokens.
type LogtoVerifier interface {
	Verify(ctx context.Context, token string) (LogtoClaims, error)
}

// JWKSLogtoVerifier verifies Logto JWTs locally against a remote JWKS endpoint.
type JWKSLogtoVerifier struct {
	issuer           string
	apiResource      string
	allowedClientIDs map[string]struct{}
	jwks             keyfunc.Keyfunc
	nowFn            func() time.Time
}

// NewJWKSLogtoVerifier creates a JWKS-backed verifier that refreshes keys automatically until ctx is canceled.
func NewJWKSLogtoVerifier(ctx context.Context, cfg config.LogtoConfig) (*JWKSLogtoVerifier, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	kf, err := keyfunc.NewDefaultCtx(ctx, []string{cfg.JWKSURL})
	if err != nil {
		return nil, fmt.Errorf("init logto jwks: %w", err)
	}
	return newJWKSLogtoVerifierWithKeyfunc(cfg, kf), nil
}

// NewJWKSLogtoVerifierWithKeyfunc builds a verifier around a caller-supplied Keyfunc (useful for tests).
func newJWKSLogtoVerifierWithKeyfunc(cfg config.LogtoConfig, kf keyfunc.Keyfunc) *JWKSLogtoVerifier {
	allowed := make(map[string]struct{})
	for _, id := range cfg.EffectiveAllowedClientIDs() {
		allowed[id] = struct{}{}
	}
	return &JWKSLogtoVerifier{
		issuer:           strings.TrimRight(cfg.Issuer, "/"),
		apiResource:      strings.TrimSpace(cfg.APIResource),
		allowedClientIDs: allowed,
		jwks:             kf,
		nowFn:            func() time.Time { return time.Now().UTC() },
	}
}

// SetClock overrides time verification for deterministic tests.
func (v *JWKSLogtoVerifier) SetClock(fn func() time.Time) {
	if fn != nil {
		v.nowFn = fn
	}
}

// Verify validates signature algorithm (ES384/RS256 only), issuer, audience, and expiration.
func (v *JWKSLogtoVerifier) Verify(_ context.Context, rawToken string) (LogtoClaims, error) {
	if v == nil || v.jwks == nil {
		return LogtoClaims{}, errors.New("logto verifier is not initialized")
	}
	mc := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(
		strings.TrimSpace(rawToken),
		mc,
		v.jwks.Keyfunc,
		jwt.WithValidMethods([]string{jwt.SigningMethodES384.Alg(), jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(v.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(func() time.Time { return v.nowFn().UTC() }),
	)
	if err != nil || !parsed.Valid {
		if err != nil {
			return LogtoClaims{}, err
		}
		return LogtoClaims{}, errors.New("invalid logto token")
	}
	audList, err := mc.GetAudience()
	if err != nil || !v.matchAudience(audList) {
		return LogtoClaims{}, errors.New("logto token audience mismatch")
	}
	sub, err := mc.GetSubject()
	if err != nil || strings.TrimSpace(sub) == "" {
		return LogtoClaims{}, errors.New("logto token missing sub claim")
	}
	claims := LogtoClaims{Sub: strings.TrimSpace(sub), Aud: audList, Iss: v.issuer}
	if phone, ok := mc["phone_number"].(string); ok {
		claims.Phone = strings.TrimSpace(phone)
	}
	return claims, nil
}

func (v *JWKSLogtoVerifier) matchAudience(audList []string) bool {
	if len(audList) == 0 {
		return false
	}
	if v.apiResource != "" {
		for _, aud := range audList {
			if aud == v.apiResource {
				return true
			}
		}
		return false
	}
	for _, aud := range audList {
		if _, ok := v.allowedClientIDs[aud]; ok {
			return true
		}
	}
	return false
}

// isAsymmetricJWT inspects only the unverified JOSE header to pick between Logto and legacy verifiers.
func isAsymmetricJWT(rawToken string) bool {
	tok, _, err := jwt.NewParser().ParseUnverified(strings.TrimSpace(rawToken), jwt.MapClaims{})
	if err != nil || tok == nil || tok.Method == nil {
		return false
	}
	alg := tok.Method.Alg()
	return alg == jwt.SigningMethodES384.Alg() || alg == jwt.SigningMethodRS256.Alg()
}
