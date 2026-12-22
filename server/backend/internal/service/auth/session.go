package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

// Refresh rotates a valid refresh token and issues a new access/refresh pair.
func (s *Service) Refresh(ctx context.Context, req RefreshRequest) (AuthResponse, error) {
	rawToken := strings.TrimSpace(req.RefreshToken)
	if rawToken == "" {
		return AuthResponse{}, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "refreshToken is required")
	}
	tokenHash := HashRefreshToken(rawToken)
	newPlain, newHash, err := GenerateRefreshToken()
	if err != nil {
		return AuthResponse{}, err
	}
	now := s.now()

	var (
		sessionID string
		deviceID  string
		platform  string
		appVer    string
		expiresAt time.Time
		revokedAt *time.Time
		profile   UserProfile
	)
	err = s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT s.id::text, s.device_id, s.platform, s.app_version, s.expires_at, s.revoked_at,
			       u.id::text, u.phone, u.available_quota, u.frozen_quota, u.total_generated, u.status
			FROM user_sessions s
			JOIN users u ON u.id = s.user_id
			WHERE s.refresh_token_hash = $1
			FOR UPDATE
		`, tokenHash).Scan(
			&sessionID, &deviceID, &platform, &appVer, &expiresAt, &revokedAt,
			&profile.ID, &profile.Phone, &profile.AvailableQuota, &profile.FrozenQuota, &profile.TotalGenerated, &profile.Status,
		)
		if errors.Is(err, pgx.ErrNoRows) || revokedAt != nil || !now.Before(expiresAt) {
			return domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "invalid or expired refresh token")
		}
		if err != nil {
			return err
		}
		if profile.Status != string(domain.UserStatusActive) {
			return domain.NewError(domain.CodeForbidden, http.StatusForbidden, "账号已被禁用")
		}
		if v := strings.TrimSpace(req.AppVersion); v != "" {
			appVer = v
		}
		_, err = tx.Exec(ctx, `
			UPDATE user_sessions
			SET refresh_token_hash = $1, app_version = $2, last_seen_at = $3, expires_at = $4
			WHERE id = $5
		`, newHash, appVer, now, now.Add(s.tokens.refreshTokenTTL), sessionID)
		return err
	})
	if err != nil {
		return AuthResponse{}, err
	}
	return s.buildAuthResponse(profile, sessionID, deviceID, domain.Platform(platform), newPlain, now)
}

// ChangePassword updates password for an authenticated user (via Logto Management API for SSO users).
func (s *Service) ChangePassword(ctx context.Context, userID string, req ChangePasswordRequest) error {
	if err := ValidatePasswordStrength(req.NewPassword); err != nil {
		return err
	}
	var pwHash string
	var logtoSub *string
	err := s.db.Pool().QueryRow(ctx, `SELECT COALESCE(password_hash, ''), logto_sub FROM users WHERE id = $1`, userID).Scan(&pwHash, &logtoSub)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "用户不存在")
	}
	if err != nil {
		return err
	}
	if logtoSub != nil && *logtoSub != "" {
		return s.changePasswordSSO(ctx, userID, *logtoSub, req)
	}
	ok, err := VerifyPassword(req.OldPassword, pwHash)
	if err != nil || !ok {
		return domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "原密码不正确")
	}
	newHash, err := HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	_, err = s.db.Pool().Exec(ctx, `UPDATE users SET password_hash = $1, has_password = true, updated_at = $2 WHERE id = $3`, newHash, s.now(), userID)
	return err
}

// ResetPassword resets a user's password via SMS code and revokes all active device sessions.
func (s *Service) ResetPassword(ctx context.Context, req ResetPasswordRequest) error {
	phone := strings.TrimSpace(req.Phone)
	if err := ValidateMainlandPhone(phone); err != nil {
		return err
	}
	if err := ValidatePasswordStrength(req.NewPassword); err != nil {
		return err
	}
	if err := s.verifySMSWithAttemptPersist(ctx, phone, domain.SMSPurposeResetPassword, req.SMSCode); err != nil {
		return err
	}
	newHash, err := HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	now := s.now()
	var resetUserID string
	err = s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx, `
			UPDATE users
			SET password_hash = $1, updated_at = $2
			WHERE phone = $3
			RETURNING id::text
		`, newHash, now, phone).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "该手机号未注册")
		}
		if err != nil {
			return err
		}
		resetUserID = userID
		_, err = tx.Exec(ctx, `
			UPDATE user_sessions SET revoked_at = $1 WHERE user_id = $2 AND revoked_at IS NULL
		`, now, userID)
		return err
	})
	if err == nil && resetUserID != "" {
		s.loginLockout.Reset(resetUserID)
	}
	return err
}

// Logout revokes the current device session (no-op for stateless Logto SSO sessions).
func (s *Service) Logout(ctx context.Context, userID, sessionID string) error {
	if strings.HasPrefix(sessionID, "logto:") {
		return nil
	}
	_, err := s.db.Pool().Exec(ctx, `
		UPDATE user_sessions SET revoked_at = $1 WHERE id = $2 AND user_id = $3 AND revoked_at IS NULL
	`, s.now(), sessionID, userID)
	return err
}
