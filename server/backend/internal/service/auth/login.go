package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
)

// Register creates a new user account with zero initial quota after verifying an SMS code.
func (s *Service) Register(ctx context.Context, req RegisterRequest) (AuthResponse, error) {
	phone := strings.TrimSpace(req.Phone)
	if err := ValidateMainlandPhone(phone); err != nil {
		return AuthResponse{}, err
	}
	if err := ValidatePasswordStrength(req.Password); err != nil {
		return AuthResponse{}, err
	}
	platform, deviceID, appVer, err := validateDeviceInput(req.Platform, req.DeviceID, req.AppVersion)
	if err != nil {
		return AuthResponse{}, err
	}
	if err := s.verifySMSWithAttemptPersist(ctx, phone, domain.SMSPurposeRegister, req.SMSCode); err != nil {
		return AuthResponse{}, err
	}

	pwHash, err := HashPassword(req.Password)
	if err != nil {
		return AuthResponse{}, err
	}
	refreshPlain, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return AuthResponse{}, err
	}

	now := s.now()
	var profile UserProfile
	var sessionID string
	err = s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO users (phone, password_hash, available_quota, frozen_quota, total_generated, status, created_at, updated_at)
			VALUES ($1, $2, 0, 0, 0, 'active', $3, $3)
			RETURNING id::text, phone, available_quota, frozen_quota, total_generated, status
		`, phone, pwHash, now).Scan(
			&profile.ID, &profile.Phone, &profile.AvailableQuota, &profile.FrozenQuota, &profile.TotalGenerated, &profile.Status,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewError(domain.CodeConflict, http.StatusConflict, "该手机号已注册")
			}
			return fmt.Errorf("create user: %w", err)
		}
		return tx.QueryRow(ctx, `
			INSERT INTO user_sessions (user_id, refresh_token_hash, device_id, platform, app_version, last_seen_at, expires_at, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $6)
			RETURNING id::text
		`, profile.ID, refreshHash, deviceID, string(platform), appVer, now, now.Add(s.tokens.refreshTokenTTL)).Scan(&sessionID)
	})
	if err != nil {
		return AuthResponse{}, err
	}
	return s.buildAuthResponse(profile, sessionID, deviceID, platform, refreshPlain, now)
}

// Login authenticates a user by phone and password, creating a device session and enforcing 5-try lockout.
func (s *Service) Login(ctx context.Context, req LoginRequest) (AuthResponse, error) {
	phone := strings.TrimSpace(req.Phone)
	if err := ValidateMainlandPhone(phone); err != nil {
		return AuthResponse{}, err
	}
	platform, deviceID, appVer, err := validateDeviceInput(req.Platform, req.DeviceID, req.AppVersion)
	if err != nil {
		return AuthResponse{}, err
	}

	profile, pwHash, err := s.fetchLoginUser(ctx, phone)
	if err != nil {
		return AuthResponse{}, err
	}
	now := s.now()
	if profile.Status != string(domain.UserStatusActive) {
		return AuthResponse{}, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "账号已被禁用")
	}
	if s.loginLockout.Check(profile.ID, now) {
		return AuthResponse{}, domain.ErrAccountLocked("密码连续错误次数过多，账号已临时锁定15分钟")
	}

	ok, err := VerifyPassword(req.Password, pwHash)
	if err != nil || !ok {
		if s.loginLockout.RecordFailure(profile.ID, maxLoginFailures, loginLockDuration, now) {
			return AuthResponse{}, domain.ErrAccountLocked("密码连续错误5次，账号已锁定15分钟")
		}
		return AuthResponse{}, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "手机号或密码错误")
	}
	s.loginLockout.Reset(profile.ID)
	return s.createLoginSession(ctx, profile, deviceID, platform, appVer, now)
}

func (s *Service) fetchLoginUser(ctx context.Context, phone string) (UserProfile, string, error) {
	var (
		profile UserProfile
		pwHash  string
	)
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, phone, COALESCE(password_hash, ''), available_quota, frozen_quota, total_generated, status
		FROM users WHERE phone = $1
	`, phone).Scan(&profile.ID, &profile.Phone, &pwHash, &profile.AvailableQuota, &profile.FrozenQuota, &profile.TotalGenerated, &profile.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserProfile{}, "", domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "手机号或密码错误")
	}
	if err != nil {
		return UserProfile{}, "", fmt.Errorf("query user login: %w", err)
	}
	return profile, pwHash, nil
}

func (s *Service) createLoginSession(ctx context.Context, profile UserProfile, deviceID string, platform domain.Platform, appVer string, now time.Time) (AuthResponse, error) {
	refreshPlain, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return AuthResponse{}, err
	}
	var sessionID string
	err = s.db.Pool().QueryRow(ctx, `
		INSERT INTO user_sessions (user_id, refresh_token_hash, device_id, platform, app_version, last_seen_at, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $6)
		RETURNING id::text
	`, profile.ID, refreshHash, deviceID, string(platform), appVer, now, now.Add(s.tokens.refreshTokenTTL)).Scan(&sessionID)
	if err != nil {
		return AuthResponse{}, err
	}
	return s.buildAuthResponse(profile, sessionID, deviceID, platform, refreshPlain, now)
}

func (s *Service) buildAuthResponse(profile UserProfile, sessionID, deviceID string, platform domain.Platform, refreshPlain string, now time.Time) (AuthResponse, error) {
	accessToken, accessExp, err := s.tokens.IssueAccessToken(middleware.UserClaims{
		UserID:    profile.ID,
		SessionID: sessionID,
		DeviceID:  deviceID,
		Platform:  platform,
	}, now)
	if err != nil {
		return AuthResponse{}, err
	}
	return AuthResponse{
		AccessToken:      accessToken,
		AccessExpiresAt:  accessExp,
		RefreshToken:     refreshPlain,
		RefreshExpiresAt: now.Add(s.tokens.refreshTokenTTL),
		SessionID:        sessionID,
		User:             profile,
	}, nil
}

func validateDeviceInput(platform domain.Platform, deviceID, appVersion string) (domain.Platform, string, string, error) {
	p := domain.Platform(strings.ToLower(strings.TrimSpace(string(platform))))
	if p != domain.PlatformWindows && p != domain.PlatformMacOS {
		return "", "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "platform must be windows or macos")
	}
	did := strings.TrimSpace(deviceID)
	if did == "" || len(did) > 128 {
		return "", "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "deviceId is required")
	}
	ver := strings.TrimSpace(appVersion)
	if ver == "" {
		ver = "1.0.0"
	}
	return p, did, ver, nil
}
