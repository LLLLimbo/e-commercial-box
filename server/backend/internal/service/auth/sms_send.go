package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

const (
	smsCodeTTL       = 5 * time.Minute
	smsCooldown      = 60 * time.Second
	smsMaxPhoneDaily = 10
	smsMaxIPHourly   = 20
	smsMaxAttempts   = 5
)

// SendSMS validates rate limits, persists a 6-digit verification code, and dispatches via Aliyun SMS.
func (s *Service) SendSMS(ctx context.Context, req SendSMSRequest) error {
	phone := strings.TrimSpace(req.Phone)
	if err := ValidateMainlandPhone(phone); err != nil {
		return err
	}
	if req.Purpose != domain.SMSPurposeRegister && req.Purpose != domain.SMSPurposeResetPassword {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid sms purpose")
	}
	clientIP := normalizeClientIP(req.ClientIP)
	now := s.now()

	if err := s.checkSMSAccountEligibility(ctx, phone, req.Purpose); err != nil {
		return err
	}
	if err := s.checkSMSRateLimits(ctx, phone, clientIP, now); err != nil {
		return err
	}

	code, err := generate6DigitCode()
	if err != nil {
		return fmt.Errorf("generate sms code: %w", err)
	}
	codeHash := hashSMSCode(phone, req.Purpose, code)

	var recordID string
	err = s.db.Pool().QueryRow(ctx, `
		INSERT INTO sms_verifications (phone, purpose, code_hash, client_ip, attempts, expires_at, created_at)
		VALUES ($1, $2, $3, $4::inet, 0, $5, $6)
		RETURNING id::text
	`, phone, string(req.Purpose), codeHash, clientIP, now.Add(smsCodeTTL), now).Scan(&recordID)
	if err != nil {
		return fmt.Errorf("insert sms verification: %w", err)
	}

	tplCode := s.smsTemplateForPurpose(req.Purpose)
	if err := s.smsSender.SendCode(ctx, phone, tplCode, code); err != nil {
		_, _ = s.db.Pool().Exec(ctx, `DELETE FROM sms_verifications WHERE id = $1`, recordID)
		return domain.WrapError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "failed to send sms verification code", err)
	}
	return nil
}

func (s *Service) checkSMSAccountEligibility(ctx context.Context, phone string, purpose domain.SMSPurpose) error {
	var exists bool
	if err := s.db.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE phone = $1)`, phone).Scan(&exists); err != nil {
		return fmt.Errorf("check user existence: %w", err)
	}
	if purpose == domain.SMSPurposeRegister && exists {
		return domain.NewError(domain.CodeConflict, http.StatusConflict, "该手机号已注册，请直接登录或找回密码")
	}
	if purpose == domain.SMSPurposeResetPassword && !exists {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "该手机号未注册")
	}
	return nil
}

func (s *Service) checkSMSRateLimits(ctx context.Context, phone, clientIP string, now time.Time) error {
	var lastCreatedAt time.Time
	err := s.db.Pool().QueryRow(ctx, `
		SELECT created_at FROM sms_verifications
		WHERE phone = $1
		ORDER BY created_at DESC LIMIT 1
	`, phone).Scan(&lastCreatedAt)
	if err == nil && now.Sub(lastCreatedAt) < smsCooldown {
		return domain.ErrSMSRateLimited("请60秒后再试")
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check sms cooldown: %w", err)
	}

	var dailyCount int
	if err := s.db.Pool().QueryRow(ctx, `
		SELECT count(*) FROM sms_verifications
		WHERE phone = $1 AND created_at >= $2
	`, phone, now.Add(-24*time.Hour)).Scan(&dailyCount); err != nil {
		return fmt.Errorf("check sms daily limit: %w", err)
	}
	if dailyCount >= smsMaxPhoneDaily {
		return domain.ErrSMSRateLimited("该手机号今日短信发送次数已达上限")
	}

	var ipCount int
	if err := s.db.Pool().QueryRow(ctx, `
		SELECT count(*) FROM sms_verifications
		WHERE client_ip = $1::inet AND created_at >= $2
	`, clientIP, now.Add(-1*time.Hour)).Scan(&ipCount); err != nil {
		return fmt.Errorf("check sms ip limit: %w", err)
	}
	if ipCount >= smsMaxIPHourly {
		return domain.ErrSMSRateLimited("当前IP请求短信过于频繁，请稍后再试")
	}
	return nil
}

func (s *Service) smsTemplateForPurpose(purpose domain.SMSPurpose) string {
	if purpose == domain.SMSPurposeResetPassword && strings.TrimSpace(s.smsCfg.ResetTemplateCode) != "" {
		return s.smsCfg.ResetTemplateCode
	}
	return s.smsCfg.RegisterTemplateCode
}

func generate6DigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func hashSMSCode(phone string, purpose domain.SMSPurpose, code string) string {
	return sha256Hex([]byte(phone + ":" + string(purpose) + ":" + code))
}

func normalizeClientIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "127.0.0.1"
	}
	return trimmed
}
