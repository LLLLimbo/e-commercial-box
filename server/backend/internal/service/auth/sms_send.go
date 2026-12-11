package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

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
	if err := s.smsStore.CheckRateLimits(phone, clientIP, now); err != nil {
		return err
	}

	code, err := generate6DigitCode()
	if err != nil {
		return fmt.Errorf("generate sms code: %w", err)
	}
	codeHash := hashSMSCode(phone, req.Purpose, code)
	recordID := s.smsStore.Save(phone, req.Purpose, codeHash, clientIP, now.Add(smsCodeTTL), now)

	tplCode := s.smsTemplateForPurpose(req.Purpose)
	if err := s.smsSender.SendCode(ctx, phone, tplCode, code); err != nil {
		s.smsStore.Delete(recordID)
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

func (s *Service) verifySMSWithAttemptPersist(_ context.Context, phone string, purpose domain.SMSPurpose, code string) error {
	trimmedCode := strings.TrimSpace(code)
	if len(trimmedCode) != 6 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "验证码格式不正确")
	}
	expectedHash := hashSMSCode(phone, purpose, trimmedCode)
	return s.smsStore.VerifyAndConsume(phone, purpose, expectedHash, smsMaxAttempts, s.now())
}
