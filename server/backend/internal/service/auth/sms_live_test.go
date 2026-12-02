package auth

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
)

// TestAliyunSMSLiveSendIntegration sends one real register verification SMS when LIVE_E2E_SMS=1.
// Leaves the sms_verifications row in PostgreSQL so the recipient can optionally complete registration.
func TestAliyunSMSLiveSendIntegration(t *testing.T) {
	if os.Getenv("LIVE_E2E_SMS") != "1" {
		t.Skip("LIVE_E2E_SMS != 1")
	}

	phone := strings.TrimSpace(os.Getenv("LIVE_SMS_PHONE"))
	if phone == "" {
		t.Fatal("LIVE_SMS_PHONE is required when LIVE_E2E_SMS=1")
	}

	db := openAuthTestDB(t)
	defer db.Close()

	smsCfg := config.SMSConfig{
		Enabled:              true,
		AccessKeyID:          strings.TrimSpace(os.Getenv("ALIYUN_ACCESS_KEY_ID")),
		AccessKeySecret:      strings.TrimSpace(os.Getenv("ALIYUN_ACCESS_KEY_SECRET")),
		SignName:             strings.TrimSpace(os.Getenv("ALIYUN_SMS_SIGN_NAME")),
		RegisterTemplateCode: strings.TrimSpace(os.Getenv("ALIYUN_SMS_REGISTER_TEMPLATE_CODE")),
		ResetTemplateCode:    strings.TrimSpace(os.Getenv("ALIYUN_SMS_RESET_TEMPLATE_CODE")),
	}
	if err := smsCfg.Validate(); err != nil {
		t.Fatalf("invalid live SMS config: %v", err)
	}

	client := NewAliyunSMSClient(smsCfg, false)
	svc, err := NewService(db, config.AuthConfig{
		JWTSecret:       "live-sms-test-jwt-secret-key-32b",
		AccessTokenTTL:  2 * time.Hour,
		RefreshTokenTTL: 30 * 24 * time.Hour,
	}, smsCfg, client)
	if err != nil {
		t.Fatalf("NewService error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := svc.SendSMS(ctx, SendSMSRequest{
		Phone:    phone,
		Purpose:  domain.SMSPurposeRegister,
		ClientIP: "127.0.0.1",
	}); err != nil {
		t.Fatalf("live SendSMS failed: %v", err)
	}

	receipt := client.LastReceipt()
	if receipt.Code != "OK" || receipt.BizID == "" {
		t.Fatalf("expected Aliyun SMS Code=OK and non-empty BizId, got %+v", receipt)
	}
	t.Logf("Aliyun SMS dispatched: Code=%s BizId=%s RequestId=%s", receipt.Code, receipt.BizID, receipt.RequestID)
}
