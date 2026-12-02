package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestPasswordArgon2idAndValidation(t *testing.T) {
	if err := ValidateMainlandPhone("13800138000"); err != nil {
		t.Fatalf("expected valid phone, got %v", err)
	}
	if err := ValidateMainlandPhone("12345678901"); !domain.IsCode(err, domain.CodeInvalidArgument) {
		t.Fatalf("expected invalid phone error, got %v", err)
	}
	for _, weak := range []string{"abc123", "onlyletters", "12345678", strings.Repeat("a1", 20)} {
		if err := ValidatePasswordStrength(weak); !domain.IsCode(err, domain.CodeInvalidArgument) {
			t.Fatalf("expected weak password %q to fail, got %v", weak, err)
		}
	}
	if err := ValidatePasswordStrength("Pass1234"); err != nil {
		t.Fatalf("expected strong password to pass, got %v", err)
	}

	hash, err := HashPassword("Pass1234")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("expected argon2id PHC hash, got %s", hash)
	}
	ok, err := VerifyPassword("Pass1234", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verify true, got ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("Wrong1234", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password verify false, got ok=%v err=%v", ok, err)
	}
}

func TestTokenManagerAccessAndRefresh(t *testing.T) {
	tm, err := NewTokenManager("super-secret-jwt-key-123456", 0, 0)
	if err != nil {
		t.Fatalf("NewTokenManager error: %v", err)
	}
	if tm.accessTokenTTL != 2*time.Hour || tm.refreshTokenTTL != 30*24*time.Hour {
		t.Fatalf("expected 2h/30d TTL defaults, got %v/%v", tm.accessTokenTTL, tm.refreshTokenTTL)
	}

	now := time.Now().UTC()
	tok, exp, err := tm.IssueAccessToken(middleware.UserClaims{
		UserID:    "u1",
		SessionID: "s1",
		DeviceID:  "d1",
		Platform:  domain.PlatformWindows,
	}, now)
	if err != nil {
		t.Fatalf("IssueAccessToken error: %v", err)
	}
	if exp.Sub(now) != 2*time.Hour {
		t.Fatalf("expected 2h expiry, got %v", exp.Sub(now))
	}

	claims, err := tm.VerifyAccessToken(context.Background(), tok)
	if err != nil || claims.UserID != "u1" || claims.SessionID != "s1" {
		t.Fatalf("VerifyAccessToken failed: claims=%+v err=%v", claims, err)
	}

	plain, hashHex, err := GenerateRefreshToken()
	if err != nil || plain == "" || len(hashHex) != 64 || hashHex != HashRefreshToken(plain) {
		t.Fatalf("unexpected refresh token generation: plain=%q hash=%q err=%v", plain, hashHex, err)
	}
}

func TestAliyunSMSClientOpenAPIv3AndMockMode(t *testing.T) {
	var gotAuth, gotAction, gotVersion, gotNonce, gotContentHash, gotPhone string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAction = r.Header.Get("x-acs-action")
		gotVersion = r.Header.Get("x-acs-version")
		gotNonce = r.Header.Get("x-acs-signature-nonce")
		gotContentHash = r.Header.Get("x-acs-content-sha256")
		gotPhone = r.URL.Query().Get("PhoneNumbers")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"Code":      "OK",
			"Message":   "OK",
			"RequestId": "req-1",
			"BizId":     "biz-123",
		})
	}))
	defer srv.Close()

	t.Setenv("SMS_MOCK_MODE", "false")
	client := NewAliyunSMSClient(config.SMSConfig{
		Enabled:              true,
		AccessKeyID:          "ak_test",
		AccessKeySecret:      "sk_test",
		SignName:             "熊掌柜",
		RegisterTemplateCode: "SMS_123456",
	}, false).WithEndpoint(srv.URL)

	if err := client.SendCode(context.Background(), "13800138000", "SMS_123456", "654321"); err != nil {
		t.Fatalf("SendCode failed: %v", err)
	}
	if rec := client.LastReceipt(); rec.Code != "OK" || rec.BizID != "biz-123" || rec.RequestID != "req-1" {
		t.Fatalf("unexpected LastReceipt: %+v", rec)
	}
	if !strings.HasPrefix(gotAuth, "ACS3-HMAC-SHA256 Credential=ak_test,SignedHeaders=") || !strings.Contains(gotAuth, ",Signature=") {
		t.Fatalf("unexpected Authorization header: %s", gotAuth)
	}
	if gotAction != "SendSms" || gotVersion != "2017-05-25" || gotNonce == "" || gotContentHash != emptyBodySHA256 || gotPhone != "13800138000" {
		t.Fatalf("unexpected Aliyun OpenAPI v3 headers/query: action=%s ver=%s phone=%s", gotAction, gotVersion, gotPhone)
	}

	mockClient := NewAliyunSMSClient(config.SMSConfig{Enabled: true}, true)
	if err := mockClient.SendCode(context.Background(), "13900139000", "SMS_123456", "112233"); err != nil {
		t.Fatalf("mock SendCode failed: %v", err)
	}
	sent := mockClient.MockSent()
	if len(sent) != 1 || sent[0].Code != "112233" {
		t.Fatalf("expected 1 mock sms record, got %+v", sent)
	}
}

func TestAuthServiceIntegrationWithPostgres(t *testing.T) {
	db := openAuthTestDB(t)
	defer db.Close()

	var mu sync.Mutex
	now := time.Now().UTC().Truncate(time.Second)
	nowFn := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	mockSMS := NewAliyunSMSClient(config.SMSConfig{
		Enabled:              true,
		SignName:             "熊掌柜",
		RegisterTemplateCode: "SMS_REG",
		ResetTemplateCode:    "SMS_RST",
	}, true)

	svc, err := NewService(db, config.AuthConfig{
		JWTSecret:       "test-jwt-secret-key-at-least-32-chars",
		AccessTokenTTL:  2 * time.Hour,
		RefreshTokenTTL: 30 * 24 * time.Hour,
	}, config.SMSConfig{
		Enabled:              true,
		RegisterTemplateCode: "SMS_REG",
		ResetTemplateCode:    "SMS_RST",
	}, mockSMS)
	if err != nil {
		t.Fatalf("NewService error: %v", err)
	}
	svc.SetClock(nowFn)

	ctx := context.Background()
	phone := "13800138111"
	cleanAuthTables(t, db, phone, "13800138222", "13800138333")

	// 1. Send SMS + 60s cooldown check
	if err := svc.SendSMS(ctx, SendSMSRequest{Phone: phone, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.1"}); err != nil {
		t.Fatalf("SendSMS failed: %v", err)
	}
	err = svc.SendSMS(ctx, SendSMSRequest{Phone: phone, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.1"})
	if !domain.IsCode(err, domain.CodeSMSRateLimited) {
		t.Fatalf("expected SMS_RATE_LIMITED within 60s, got %v", err)
	}

	// 2. 5 wrong attempts void the SMS code
	for i := 0; i < 5; i++ {
		_, err = svc.Register(ctx, RegisterRequest{
			Phone:    phone,
			SMSCode:  "000000",
			Password: "Password1",
			DeviceID: "dev-1",
			Platform: domain.PlatformWindows,
		})
		if err == nil {
			t.Fatalf("expected invalid sms error on try %d", i+1)
		}
	}
	validCode := mockSMS.MockSent()[0].Code
	_, err = svc.Register(ctx, RegisterRequest{
		Phone:    phone,
		SMSCode:  validCode,
		Password: "Password1",
		DeviceID: "dev-1",
		Platform: domain.PlatformWindows,
	})
	if err == nil {
		t.Fatalf("expected voided sms code after 5 failed attempts")
	}

	// 3. Re-send after 61s and register with 0 initial quota
	advance(61 * time.Second)
	if err := svc.SendSMS(ctx, SendSMSRequest{Phone: phone, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.1"}); err != nil {
		t.Fatalf("re-send SMS failed: %v", err)
	}
	validCode = mockSMS.MockSent()[1].Code
	regResp, err := svc.Register(ctx, RegisterRequest{
		Phone:      phone,
		SMSCode:    validCode,
		Password:   "Password1",
		DeviceID:   "win-pc-1",
		Platform:   domain.PlatformWindows,
		AppVersion: "1.0.0",
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if regResp.User.AvailableQuota != 0 || regResp.User.FrozenQuota != 0 {
		t.Fatalf("expected zero initial quota, got %+v", regResp.User)
	}

	// Already registered phone cannot request register SMS
	advance(61 * time.Second)
	err = svc.SendSMS(ctx, SendSMSRequest{Phone: phone, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.1"})
	if !domain.IsCode(err, domain.CodeConflict) {
		t.Fatalf("expected conflict for registered phone register SMS, got %v", err)
	}

	// 4. Multi-device login & refresh rotation
	macResp, err := svc.Login(ctx, LoginRequest{
		Phone:      phone,
		Password:   "Password1",
		DeviceID:   "mac-1",
		Platform:   domain.PlatformMacOS,
		AppVersion: "1.0.0",
	})
	if err != nil {
		t.Fatalf("second device login failed: %v", err)
	}
	if _, err := svc.VerifyAccessToken(ctx, regResp.AccessToken); err != nil {
		t.Fatalf("first device token should remain active: %v", err)
	}
	refreshed, err := svc.Refresh(ctx, RefreshRequest{RefreshToken: macResp.RefreshToken})
	if err != nil || refreshed.RefreshToken == macResp.RefreshToken {
		t.Fatalf("expected rotated refresh token, got err=%v", err)
	}
	if _, err := svc.Refresh(ctx, RefreshRequest{RefreshToken: macResp.RefreshToken}); !domain.IsCode(err, domain.CodeUnauthorized) {
		t.Fatalf("expected old refresh token to be rejected, got %v", err)
	}

	// 5. Wrong password 5x locks for 15 minutes
	for i := 0; i < 4; i++ {
		_, err = svc.Login(ctx, LoginRequest{Phone: phone, Password: "WrongPass1", DeviceID: "d", Platform: domain.PlatformWindows})
		if !domain.IsCode(err, domain.CodeUnauthorized) {
			t.Fatalf("expected unauthorized on wrong try %d, got %v", i+1, err)
		}
	}
	_, err = svc.Login(ctx, LoginRequest{Phone: phone, Password: "WrongPass1", DeviceID: "d", Platform: domain.PlatformWindows})
	if !domain.IsCode(err, domain.CodeAccountLocked) {
		t.Fatalf("expected ACCOUNT_LOCKED on 5th wrong try, got %v", err)
	}
	advance(16 * time.Minute)

	// 6. ChangePassword without SMS, then ResetPassword via SMS revoking all sessions
	if err := svc.ChangePassword(ctx, regResp.User.ID, ChangePasswordRequest{OldPassword: "Password1", NewPassword: "Password2"}); err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	if err := svc.SendSMS(ctx, SendSMSRequest{Phone: phone, Purpose: domain.SMSPurposeResetPassword, ClientIP: "10.0.0.1"}); err != nil {
		t.Fatalf("reset SendSMS failed: %v", err)
	}
	resetCode := mockSMS.MockSent()[len(mockSMS.MockSent())-1].Code
	if err := svc.ResetPassword(ctx, ResetPasswordRequest{Phone: phone, SMSCode: resetCode, NewPassword: "Password3"}); err != nil {
		t.Fatalf("ResetPassword failed: %v", err)
	}
	if _, err := svc.VerifyAccessToken(ctx, regResp.AccessToken); err == nil {
		t.Fatalf("expected existing sessions to be revoked after ResetPassword")
	}
	if _, err := svc.Refresh(ctx, RefreshRequest{RefreshToken: refreshed.RefreshToken}); !domain.IsCode(err, domain.CodeUnauthorized) {
		t.Fatalf("expected refresh token revoked after ResetPassword, got %v", err)
	}

	// 7. Login with new password & Logout single session
	login3, err := svc.Login(ctx, LoginRequest{Phone: phone, Password: "Password3", DeviceID: "win-2", Platform: domain.PlatformWindows})
	if err != nil {
		t.Fatalf("login after reset failed: %v", err)
	}
	if err := svc.Logout(ctx, login3.User.ID, login3.SessionID); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.VerifyAccessToken(ctx, login3.AccessToken); err == nil {
		t.Fatalf("expected logged out access token to fail")
	}

	// 8. Daily 10 per phone & hourly 20 per IP checks
	phone2 := "13800138222"
	for i := 0; i < 10; i++ {
		advance(61 * time.Second)
		if err := svc.SendSMS(ctx, SendSMSRequest{Phone: phone2, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.2"}); err != nil {
			t.Fatalf("expected phone2 sms %d to succeed, got %v", i+1, err)
		}
	}
	advance(61 * time.Second)
	err = svc.SendSMS(ctx, SendSMSRequest{Phone: phone2, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.2"})
	if !domain.IsCode(err, domain.CodeSMSRateLimited) {
		t.Fatalf("expected daily phone limit SMS_RATE_LIMITED, got %v", err)
	}

	// 9. Single IP hourly limit (20) & 5-minute SMS expiry
	var ipPhones []string
	for i := 0; i < 20; i++ {
		p := "137000000" + string([]byte{'1' + byte(i/10), '0' + byte(i%10)})
		ipPhones = append(ipPhones, p)
	}
	cleanAuthTables(t, db, ipPhones...)
	defer cleanAuthTables(t, db, ipPhones...)
	for i, p := range ipPhones {
		if err := svc.SendSMS(ctx, SendSMSRequest{Phone: p, Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.99"}); err != nil {
			t.Fatalf("expected IP sms %d to succeed, got %v", i+1, err)
		}
	}
	err = svc.SendSMS(ctx, SendSMSRequest{Phone: "13700000099", Purpose: domain.SMSPurposeRegister, ClientIP: "10.0.0.99"})
	if !domain.IsCode(err, domain.CodeSMSRateLimited) {
		t.Fatalf("expected hourly IP limit SMS_RATE_LIMITED, got %v", err)
	}

	// Verify 5-minute SMS expiration on the first IP phone
	expCode := mockSMS.MockSent()[len(mockSMS.MockSent())-20].Code
	advance(6 * time.Minute)
	if _, err := svc.Register(ctx, RegisterRequest{
		Phone:    ipPhones[0],
		SMSCode:  expCode,
		Password: "Password1",
		DeviceID: "win-exp",
		Platform: domain.PlatformWindows,
	}); err == nil {
		t.Fatalf("expected expired sms code to fail after 5 minutes")
	}
}

func openAuthTestDB(t *testing.T) *pg.DB {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pg.NewPool(ctx, dbURL, 5, 1, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewPool failed: %v", err)
	}
	if _, err := db.RunMigrations(ctx, filepath.Join("..", "..", "..", "migrations")); err != nil {
		db.Close()
		t.Fatalf("RunMigrations failed: %v", err)
	}
	return db
}

func cleanAuthTables(t *testing.T, db *pg.DB, phones ...string) {
	t.Helper()
	ctx := context.Background()
	for _, p := range phones {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM sms_verifications WHERE phone = $1`, p)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, p)
	}
}
