package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

// SetInitialPassword lets a first-time phone-OTP SSO user create a password without an old password.
// It atomically claims has_password=true before calling Logto so concurrent requests cannot race.
func (s *Service) SetInitialPassword(ctx context.Context, userID, newPassword string) error {
	if err := ValidatePasswordStrength(newPassword); err != nil {
		return err
	}
	if s.logtoMgmt == nil {
		return domain.NewError(domain.CodeForbidden, http.StatusForbidden, "当前账号暂不支持设置密码")
	}
	pwHash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	now := s.now()
	logtoSub, err := s.claimInitialPasswordSlot(ctx, userID, now)
	if err != nil {
		return err
	}
	remote, err := s.logtoMgmt.GetUser(ctx, logtoSub)
	if err != nil {
		s.releaseInitialPasswordSlot(ctx, userID)
		return fmt.Errorf("fetch logto user before set password: %w", err)
	}
	if remote.HasPassword {
		return domain.NewError(domain.CodePasswordAlreadySet, http.StatusConflict, "已设置过密码，请使用修改密码功能")
	}
	if err := s.logtoMgmt.UpdatePassword(ctx, logtoSub, newPassword); err != nil {
		s.releaseInitialPasswordSlot(ctx, userID)
		return err
	}
	s.syncLocalPasswordHash(ctx, userID, pwHash, now)
	return nil
}

func (s *Service) claimInitialPasswordSlot(ctx context.Context, userID string, now time.Time) (string, error) {
	var logtoSub *string
	err := s.db.Pool().QueryRow(ctx, `
		UPDATE users SET has_password = true, updated_at = $1
		WHERE id = $2 AND has_password = false AND logto_sub IS NOT NULL AND logto_sub <> ''
		RETURNING logto_sub
	`, now, userID).Scan(&logtoSub)
	if err == nil && logtoSub != nil && *logtoSub != "" {
		return *logtoSub, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var hasPassword bool
	err = s.db.Pool().QueryRow(ctx, `SELECT logto_sub, has_password FROM users WHERE id = $1`, userID).Scan(&logtoSub, &hasPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "用户不存在")
	}
	if err != nil {
		return "", err
	}
	if logtoSub == nil || *logtoSub == "" {
		return "", domain.NewError(domain.CodeForbidden, http.StatusForbidden, "当前账号暂不支持设置密码")
	}
	return "", domain.NewError(domain.CodePasswordAlreadySet, http.StatusConflict, "已设置过密码，请使用修改密码功能")
}

func (s *Service) releaseInitialPasswordSlot(ctx context.Context, userID string) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.Pool().Exec(rctx, `UPDATE users SET has_password = false, updated_at = $1 WHERE id = $2`, s.now(), userID); err != nil {
		log.Printf("release initial password slot failed: user=%s err=%v", userID, err)
	}
}

func (s *Service) syncLocalPasswordHash(ctx context.Context, userID, pwHash string, now time.Time) {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.Pool().Exec(sctx, `UPDATE users SET password_hash = $1, has_password = true, updated_at = $2 WHERE id = $3`, pwHash, now, userID); err != nil {
		log.Printf("sync local password hash after initial set failed: user=%s err=%v", userID, err)
	}
}

func (s *Service) changePasswordSSO(ctx context.Context, userID, logtoSub string, req ChangePasswordRequest) error {
	if s.logtoMgmt == nil {
		return domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "identity management unavailable")
	}
	if req.OldPassword == "" {
		return domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "原密码不正确")
	}
	now := s.now()
	if s.loginLockout.Check(userID, now) {
		return domain.ErrAccountLocked("原密码连续错误次数过多，账号已临时锁定15分钟")
	}
	ok, err := s.logtoMgmt.VerifyPassword(ctx, logtoSub, req.OldPassword)
	if err != nil {
		return err
	}
	if !ok {
		if s.loginLockout.RecordFailure(userID, maxLoginFailures, loginLockDuration, now) {
			return domain.ErrAccountLocked("原密码连续错误5次，账号已锁定15分钟")
		}
		return domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "原密码不正确")
	}
	s.loginLockout.Reset(userID)
	pwHash, err := HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	if err := s.logtoMgmt.UpdatePassword(ctx, logtoSub, req.NewPassword); err != nil {
		return err
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err = s.db.Pool().Exec(sctx, `UPDATE users SET password_hash = $1, has_password = true, updated_at = $2 WHERE id = $3`, pwHash, now, userID)
	return err
}
