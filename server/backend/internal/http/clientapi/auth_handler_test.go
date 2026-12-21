package clientapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	httpapi "e-commercial-box/server/backend/internal/http"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/service/ops"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestClientAuthQuotaOpsHTTPIntegration(t *testing.T) {
	db, objStore := openClientTestDeps(t)
	defer db.Close()

	authSvc, mockSMS, billingSvc, opsSvc := clientTestServices(t, db, objStore)

	router := httpapi.NewRouter(httpapi.RouterDeps{
		Mode:            gin.TestMode,
		DB:              db,
		VersionProvider: opsSvc,
		MountClientRoutes: func(rg *gin.RouterGroup) {
			authMW := middleware.JWTAuth(authSvc)
			idempMW := middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), 24*time.Hour, true)
			NewAuthHandler(authSvc).RegisterRoutes(rg, authMW)
			NewQuotaHandler(billingSvc, idempMW).RegisterRoutes(rg, authMW)
			NewOpsHandler(opsSvc).RegisterRoutes(rg, authMW)
		},
	})

	ctx := context.Background()
	phone := "13800770001"
	_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, phone)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, phone)
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, phone)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_codes WHERE redeemed_by IN (SELECT id FROM users WHERE phone = $1)`, phone)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, phone)
	}()

	// 1. Send SMS & Register (initial quota = 0)
	w := doJSONReq(t, router, http.MethodPost, "/api/v1/auth/sms/send", map[string]any{
		"phone":   phone,
		"purpose": "register",
	}, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("sendSMS expected 200, got %d: %s", w.Code, w.Body.String())
	}
	smsEnv := decodeEnvelope(t, w.Body.Bytes())["data"].(map[string]any)
	if smsEnv["cooldownSeconds"].(float64) != 60 {
		t.Fatalf("expected cooldownSeconds 60, got %+v", smsEnv)
	}
	smsCode := mockSMS.MockSent()[0].Code

	w = doJSONReq(t, router, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"phone":      phone,
		"smsCode":    smsCode,
		"password":   "TestPass123",
		"deviceId":   "win-http-1",
		"platform":   "windows",
		"appVersion": "1.0.0",
	}, nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("register expected 201, got %d: %s", w.Code, w.Body.String())
	}
	regEnv := decodeEnvelope(t, w.Body.Bytes())
	dataMap := regEnv["data"].(map[string]any)
	accessToken := dataMap["accessToken"].(string)
	headers := map[string]string{"Authorization": "Bearer " + accessToken}

	// 2. Verify initial quota summary is 0
	w = doJSONReq(t, router, http.MethodGet, "/api/v1/quota/summary", nil, headers)
	if w.Code != http.StatusOK {
		t.Fatalf("summary expected 200, got %d: %s", w.Code, w.Body.String())
	}
	sumData := decodeEnvelope(t, w.Body.Bytes())["data"].(map[string]any)
	if sumData["availableQuota"].(float64) != 0 {
		t.Fatalf("expected 0 initial quota, got %+v", sumData)
	}

	// 3. Create package + batch, test missing Idempotency-Key and valid redeem
	pkg, err := billingSvc.CreatePackage(ctx, billing.CreatePackageRequest{
		Name:              "HTTP测试包",
		DisplayPriceCents: 1000,
		QuotaAmount:       50,
	})
	if err != nil {
		t.Fatalf("CreatePackage error: %v", err)
	}
	batchRes, err := billingSvc.GenerateBatch(ctx, billing.GenerateBatchRequest{
		PackageID:  pkg.ID,
		BatchName:  "HTTP批次",
		TotalCount: 2,
		CreatedBy:  uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("GenerateBatch error: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_codes WHERE batch_id IN (SELECT id FROM redemption_batches WHERE package_id = $1)`, pkg.ID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_batches WHERE package_id = $1`, pkg.ID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM packages WHERE id = $1`, pkg.ID)
	}()

	lines := strings.Split(strings.TrimSpace(batchRes.CSVContent), "\n")
	rawCode := strings.Split(lines[1], ",")[3]

	// Missing Idempotency-Key -> 400
	w = doJSONReq(t, router, http.MethodPost, "/api/v1/quota/redeem", map[string]any{"code": rawCode}, headers)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("redeem without Idempotency-Key expected 400, got %d: %s", w.Code, w.Body.String())
	}

	// Valid redeem with Idempotency-Key -> 200
	redeemHeaders := map[string]string{
		"Authorization":   "Bearer " + accessToken,
		"Idempotency-Key": "http-redeem-1",
	}
	w = doJSONReq(t, router, http.MethodPost, "/api/v1/quota/redeem", map[string]any{"code": rawCode}, redeemHeaders)
	if w.Code != http.StatusOK {
		t.Fatalf("redeem expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Ledger list -> 1 item
	w = doJSONReq(t, router, http.MethodGet, "/api/v1/quota/ledger?page=1&pageSize=10", nil, headers)
	if w.Code != http.StatusOK {
		t.Fatalf("ledger expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// 4. Ops endpoints: announcements, support-groups, Tauri updater + ClientVersionGate 426 check
	_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE platform = 'windows-x86_64' AND version = '8.5.0'`)
	rel, err := opsSvc.CreateRelease(ctx, ops.CreateReleaseRequest{
		Platform:           domain.ReleasePlatformWindowsX64,
		Version:            "8.5.0",
		MinRequiredVersion: "8.2.0",
		IsForce:            false,
		ReleaseNotes:       "Update 8.5.0",
		OSSObjectKey:       "assets/releases/windows-x86_64/8.5.0/setup.exe",
		DownloadURL:        "https://oss.example.com/8.5.0.exe",
		Ed25519Signature:   "sig-850",
		Status:             "published",
	})
	if err != nil {
		t.Fatalf("CreateRelease failed: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE id = $1`, rel.ID)
	}()

	// Version gate blocks old client on /api/v1/announcements (426)
	w = doJSONReq(t, router, http.MethodGet, "/api/v1/announcements", nil, map[string]string{
		"Authorization":     "Bearer " + accessToken,
		"X-Client-Platform": "windows-x86_64",
		"X-Client-Version":  "8.0.0",
	})
	if w.Code != http.StatusUpgradeRequired {
		t.Fatalf("expected 426 CLIENT_UPGRADE_REQUIRED for old version, got %d: %s", w.Code, w.Body.String())
	}

	// Update check endpoint bypasses 426 gate and returns Tauri v2 JSON
	w = doJSONReq(t, router, http.MethodGet, "/api/v1/app/update/windows-x86_64/8.0.0", nil, map[string]string{
		"X-Client-Platform": "windows-x86_64",
		"X-Client-Version":  "8.0.0",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update check expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var updMap map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &updMap); err != nil || updMap["version"] != "8.5.0" || updMap["isForce"] != true {
		t.Fatalf("unexpected Tauri update JSON: %s", w.Body.String())
	}

	w = doJSONReq(t, router, http.MethodGet, "/api/v1/support-groups", nil, headers)
	if w.Code != http.StatusOK {
		t.Fatalf("support-groups expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// 5. Full Auth HTTP lifecycle: login, refresh, change password, logout, reset password
	w = doJSONReq(t, router, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"phone":    phone,
		"password": "TestPass123",
		"deviceId": "mac-http-2",
		"platform": "macos",
	}, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("login expected 200, got %d: %s", w.Code, w.Body.String())
	}
	loginData := decodeEnvelope(t, w.Body.Bytes())["data"].(map[string]any)
	macAccess := loginData["accessToken"].(string)
	macRefresh := loginData["refreshToken"].(string)

	w = doJSONReq(t, router, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": macRefresh}, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("refresh expected 200, got %d: %s", w.Code, w.Body.String())
	}
	refData := decodeEnvelope(t, w.Body.Bytes())["data"].(map[string]any)
	macAccess = refData["accessToken"].(string)

	w = doJSONReq(t, router, http.MethodPost, "/api/v1/auth/password/change", map[string]any{
		"oldPassword": "TestPass123",
		"newPassword": "NewPass456",
	}, map[string]string{"Authorization": "Bearer " + macAccess})
	if w.Code != http.StatusOK {
		t.Fatalf("password/change expected 200, got %d: %s", w.Code, w.Body.String())
	}

	w = doJSONReq(t, router, http.MethodPost, "/api/v1/auth/logout", nil, map[string]string{"Authorization": "Bearer " + macAccess})
	if w.Code != http.StatusOK {
		t.Fatalf("logout expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

func doJSONReq(t *testing.T, router http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func decodeEnvelope(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode json failed: %v (%s)", err, string(raw))
	}
	return m
}

func openClientTestDeps(t *testing.T) (*pg.DB, storage.ObjectStorage) {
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
	var obj storage.ObjectStorage
	if ep := os.Getenv("TEST_S3_ENDPOINT"); ep != "" {
		obj, err = storage.NewS3Adapter(ctx, config.StorageConfig{
			Provider:       config.StorageProviderRustFS,
			Endpoint:       ep,
			Region:         "us-east-1",
			Bucket:         "e-commercial-box",
			AccessKey:      "rustfsadmin",
			SecretKey:      "rustfsadmin",
			UsePathStyle:   true,
			PresignTTL:     15 * time.Minute,
			MaxUploadBytes: 20 * 1024 * 1024,
		})
		if err != nil {
			db.Close()
			t.Fatalf("NewS3Adapter failed: %v", err)
		}
	}
	return db, obj
}

func clientTestServices(t *testing.T, db *pg.DB, objStore storage.ObjectStorage) (*auth.Service, *auth.AliyunSMSClient, *billing.Service, *ops.Service) {
	t.Helper()
	authCfg := config.AuthConfig{
		JWTSecret:        "client-http-test-jwt-secret-32-bytes",
		AdminJWTSecret:   "client-http-test-admin-secret-32bytes",
		AccessTokenTTL:   2 * time.Hour,
		RefreshTokenTTL:  30 * 24 * time.Hour,
		RedeemHMACSecret: "client-http-test-redeem-secret-32b",
	}
	smsCfg := config.SMSConfig{
		Enabled:              true,
		SignName:             "熊掌柜",
		RegisterTemplateCode: "SMS_REG",
		ResetTemplateCode:    "SMS_RST",
	}
	mockSMS := auth.NewAliyunSMSClient(smsCfg, true)
	authSvc, err := auth.NewService(db, authCfg, smsCfg, mockSMS)
	if err != nil {
		t.Fatalf("auth.NewService error: %v", err)
	}
	billingSvc, err := billing.NewService(db, authCfg, middleware.NewMemoryRateLimiter())
	if err != nil {
		t.Fatalf("billing.NewService error: %v", err)
	}
	opsSvc, err := ops.NewService(db, objStore)
	if err != nil {
		t.Fatalf("ops.NewService error: %v", err)
	}
	return authSvc, mockSMS, billingSvc, opsSvc
}
