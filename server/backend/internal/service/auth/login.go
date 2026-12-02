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

	profile, pwHash, failCount, lockedUntil, err := s.fetchLoginUser(ctx, phone)
	if err != nil {
		return AuthResponse{}, err
	}
	now := s.now()
	if profile.Status != string(domain.UserStatusActive) {
		return AuthResponse{}, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "账号已被禁用")
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return AuthResponse{}, domain.ErrAccountLocked("密码连续错误次数过多，账号已临时锁定15分钟")
	}

	ok, err := VerifyPassword(req.Password, pwHash)
	if err != nil || !ok {
		return AuthResponse{}, s.recordLoginFailure(ctx, profile.ID, failCount, lockedUntil, now)
	}
	return s.createLoginSession(ctx, profile, deviceID, platform, appVer, now)
}

func (s *Service) fetchLoginUser(ctx context.Context, phone string) (UserProfile, string, int, *time.Time, error) {
	var (
		profile     UserProfile
		pwHash      string
		failCount   int
		lockedUntil *time.Time
	)
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, phone, password_hash, available_quota, frozen_quota, total_generated, status, login_fail_count, login_locked_until
		FROM users WHERE phone = $1
	`, phone).Scan(&profile.ID, &profile.Phone, &pwHash, &profile.AvailableQuota, &profile.FrozenQuota, &profile.TotalGenerated, &profile.Status, &failCount, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserProfile{}, "", 0, nil, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "手机号或密码错误")
	}
	if err != nil {
		return UserProfile{}, "", 0, nil, fmt.Errorf("query user login: %w", err)
	}
	return profile, pwHash, failCount, lockedUntil, nil
}

func (s *Service) createLoginSession(ctx context.Context, profile UserProfile, deviceID string, platform domain.Platform, appVer string, now time.Time) (AuthResponse, error) {
	refreshPlain, refreshHash, err := GenerateRefreshToken()
	if err != nil {
		return AuthResponse{}, err
	}
	var sessionID string
	err = s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE users SET login_fail_count = 0, login_locked_until = NULL, updated_at = $1 WHERE id = $2
		`, now, profile.ID); err != nil {
			return err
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

func (s *Service) recordLoginFailure(ctx context.Context, userID string, prevCount int, lockedUntil *time.Time, now time.Time) error {
	if lockedUntil != nil && !now.Before(*lockedUntil) {
		prevCount = 0
	}
	nextCount := prevCount + 1
	if nextCount >= maxLoginFailures {
		lockUntil := now.Add(loginLockDuration)
		_, _ = s.db.Pool().Exec(ctx, `
			UPDATE users SET login_fail_count = $1, login_locked_until = $2, updated_at = $3 WHERE id = $4
		`, nextCount, lockUntil, now, userID)
		return domain.ErrAccountLocked("密码连续错误5次，账号已锁定15分钟")
	}
	_, _ = s.db.Pool().Exec(ctx, `
		UPDATE users SET login_fail_count = $1, login_locked_until = NULL, updated_at = $2 WHERE id = $3
	`, nextCount, now, userID)
	return domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "手机号或密码错误")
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
