package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

type smsAttemptError struct {
	id           string
	nextAttempts int
	voided       bool
}

func (e *smsAttemptError) Error() string {
	return "invalid sms code"
}

func (s *Service) verifySMSWithAttemptPersist(ctx context.Context, phone string, purpose domain.SMSPurpose, code string) error {
	err := s.verifyAndConsumeSMS(ctx, phone, purpose, code)
	var attemptErr *smsAttemptError
	if errors.As(err, &attemptErr) {
		now := s.now()
		if attemptErr.voided {
			_, _ = s.db.Pool().Exec(ctx, `UPDATE sms_verifications SET attempts = $1, consumed_at = $2 WHERE id = $3`, attemptErr.nextAttempts, now, attemptErr.id)
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "验证码连续错误次数过多已作废，请重新获取")
		}
		_, _ = s.db.Pool().Exec(ctx, `UPDATE sms_verifications SET attempts = $1 WHERE id = $2`, attemptErr.nextAttempts, attemptErr.id)
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "短信验证码错误")
	}
	return err
}

func (s *Service) verifyAndConsumeSMS(ctx context.Context, phone string, purpose domain.SMSPurpose, code string) error {
	trimmedCode := strings.TrimSpace(code)
	if len(trimmedCode) != 6 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "验证码格式不正确")
	}
	now := s.now()
	expectedHash := hashSMSCode(phone, purpose, trimmedCode)

	return s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var (
			id        string
			codeHash  string
			attempts  int
			expiresAt time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT id::text, code_hash, attempts, expires_at
			FROM sms_verifications
			WHERE phone = $1 AND purpose = $2 AND consumed_at IS NULL
			ORDER BY created_at DESC
			LIMIT 1
			FOR UPDATE
		`, phone, string(purpose)).Scan(&id, &codeHash, &attempts, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "请先获取短信验证码")
		}
		if err != nil {
			return fmt.Errorf("query sms verification: %w", err)
		}
		if !now.Before(expiresAt) || attempts >= smsMaxAttempts {
			_, _ = tx.Exec(ctx, `UPDATE sms_verifications SET consumed_at = $1 WHERE id = $2`, now, id)
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "验证码已过期或失效，请重新获取")
		}
		if subtle.ConstantTimeCompare([]byte(codeHash), []byte(expectedHash)) != 1 {
			nextAttempts := attempts + 1
			return &smsAttemptError{id: id, nextAttempts: nextAttempts, voided: nextAttempts >= smsMaxAttempts}
		}
		_, err = tx.Exec(ctx, `UPDATE sms_verifications SET consumed_at = $1 WHERE id = $2`, now, id)
		return err
	})
}
