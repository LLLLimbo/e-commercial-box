package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
)

const (
	defaultAccessTokenTTL  = 2 * time.Hour
	defaultRefreshTokenTTL = 30 * 24 * time.Hour
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type userTokenPayload struct {
	Sub       string `json:"sub"`
	SessionID string `json:"sid"`
	DeviceID  string `json:"did"`
	Platform  string `json:"plt"`
	Iat       int64  `json:"iat"`
	Exp       int64  `json:"exp"`
}

// TokenManager issues and verifies HS256 access tokens and random refresh tokens.
type TokenManager struct {
	userSecret      []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

// NewTokenManager constructs a TokenManager with 2h access TTL and 30d refresh TTL defaults.
func NewTokenManager(secret string, accessTTL, refreshTTL time.Duration) (*TokenManager, error) {
	if len(secret) < 16 {
		return nil, errors.New("JWT secret must be at least 16 characters")
	}
	if accessTTL <= 0 {
		accessTTL = defaultAccessTokenTTL
	}
	if refreshTTL <= 0 {
		refreshTTL = defaultRefreshTokenTTL
	}
	return &TokenManager{
		userSecret:      []byte(secret),
		accessTokenTTL:  accessTTL,
		refreshTokenTTL: refreshTTL,
	}, nil
}

// IssueAccessToken creates a signed HS256 JWT for a client user session.
func (m *TokenManager) IssueAccessToken(claims middleware.UserClaims, now time.Time) (string, time.Time, error) {
	exp := now.UTC().Add(m.accessTokenTTL)
	payload := userTokenPayload{
		Sub:       claims.UserID,
		SessionID: claims.SessionID,
		DeviceID:  claims.DeviceID,
		Platform:  string(claims.Platform),
		Iat:       now.UTC().Unix(),
		Exp:       exp.Unix(),
	}
	tok, err := SignHS256JWT(m.userSecret, payload)
	if err != nil {
		return "", time.Time{}, err
	}
	return tok, exp, nil
}

// VerifyAccessToken validates signature, algorithm, and expiration of a client JWT.
func (m *TokenManager) VerifyAccessToken(_ context.Context, token string) (middleware.UserClaims, error) {
	var payload userTokenPayload
	if err := VerifyHS256JWT(m.userSecret, token, time.Now().UTC(), &payload); err != nil {
		return middleware.UserClaims{}, err
	}
	if payload.Sub == "" || payload.SessionID == "" {
		return middleware.UserClaims{}, errors.New("missing required user claims")
	}
	return middleware.UserClaims{
		UserID:    payload.Sub,
		SessionID: payload.SessionID,
		DeviceID:  payload.DeviceID,
		Platform:  domain.Platform(payload.Platform),
	}, nil
}

// GenerateRefreshToken produces a cryptographically random opaque token and its SHA256 hex digest.
func GenerateRefreshToken() (plain string, hashHex string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	plain = base64.RawURLEncoding.EncodeToString(buf)
	return plain, HashRefreshToken(plain), nil
}

// HashRefreshToken computes the lowercase hex SHA256 digest of a refresh token.
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SignHS256JWT encodes and signs any JSON-serializable claims payload with HS256.
func SignHS256JWT(secret []byte, claims any) (string, error) {
	hdrBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	sig := computeHMACSHA256(secret, []byte(signingInput))
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// VerifyHS256JWT validates an HS256 JWT and decodes its claims into out.
func VerifyHS256JWT(secret []byte, token string, now time.Time, out any) error {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return errors.New("invalid jwt structure")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return errors.New("invalid jwt header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "HS256" {
		return errors.New("unsupported jwt algorithm")
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return errors.New("invalid jwt signature encoding")
	}
	expectedSig := computeHMACSHA256(secret, []byte(parts[0]+"."+parts[1]))
	if !hmac.Equal(sigBytes, expectedSig) {
		return errors.New("invalid jwt signature")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return errors.New("invalid jwt payload encoding")
	}
	var expCheck struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payloadBytes, &expCheck); err != nil {
		return errors.New("invalid jwt claims")
	}
	if expCheck.Exp <= now.Unix() {
		return errors.New("token expired")
	}
	return json.Unmarshal(payloadBytes, out)
}

func computeHMACSHA256(secret, data []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}
