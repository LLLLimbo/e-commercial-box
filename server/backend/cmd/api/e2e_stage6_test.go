package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/admin"
	"e-commercial-box/server/backend/internal/service/auth"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/service/ops"
	"e-commercial-box/server/backend/internal/service/ozon"
	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

type captureSMSSender struct {
	mu    sync.Mutex
	codes map[string]string
}

func (s *captureSMSSender) SendCode(_ context.Context, phone, _ string, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.codes == nil {
		s.codes = make(map[string]string)
	}
	s.codes[phone] = code
	return nil
}

func (s *captureSMSSender) lastCode(phone string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.codes[phone]
}

type e2eEnv struct {
	db       *pg.DB
	s3       *storage.S3Adapter
	router   *gin.Engine
	sms      *captureSMSSender
	billing  *billing.Service
	ozonSvc  *ozon.Service
	adminSvc *admin.Service
	opsSvc   *ops.Service
	aesKey   []byte
}

func setupStage6E2E(t *testing.T) *e2eEnv {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	s3Ep := os.Getenv("TEST_S3_ENDPOINT")
	if dbURL == "" || s3Ep == "" {
		t.Skip("TEST_DATABASE_URL or TEST_S3_ENDPOINT not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := pg.NewPool(ctx, dbURL, 12, 2, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(db.Close)

	if _, err := db.RunMigrations(ctx, "../../migrations"); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	s3Adapter, err := storage.NewS3Adapter(ctx, config.StorageConfig{
		Provider:       config.StorageProviderRustFS,
		Endpoint:       s3Ep,
		Region:         envOr("TEST_S3_REGION", "us-east-1"),
		Bucket:         envOr("TEST_S3_BUCKET", "e-commercial-box"),
		AccessKey:      envOr("TEST_S3_ACCESS_KEY", "rustfsadmin"),
		SecretKey:      envOr("TEST_S3_SECRET_KEY", "rustfsadmin"),
		UsePathStyle:   true,
		PresignTTL:     15 * time.Minute,
		MaxUploadBytes: 20 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("NewS3Adapter: %v", err)
	}

	authCfg := config.AuthConfig{
		JWTSecret:        "stage6-e2e-user-jwt-secret-key",
		AdminJWTSecret:   "stage6-e2e-admin-jwt-secret-key",
		AccessTokenTTL:   2 * time.Hour,
		RefreshTokenTTL:  24 * time.Hour,
		RedeemHMACSecret: "stage6-e2e-redeem-hmac-secret",
	}
	aesKey := []byte("0123456789abcdef0123456789abcdef")
	cryptoCfg := config.CryptoConfig{AESGCMKey: aesKey}

	sms := &captureSMSSender{}
	authSvc, err := auth.NewService(db, authCfg, config.SMSConfig{Enabled: false}, sms)
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	billingSvc, err := billing.NewService(db, authCfg, middleware.NewMemoryRateLimiter())
	if err != nil {
		t.Fatalf("billing.NewService: %v", err)
	}
	opsSvc, err := ops.NewService(db, s3Adapter)
	if err != nil {
		t.Fatalf("ops.NewService: %v", err)
	}
	adminSvc, err := admin.NewService(db, billingSvc, authCfg, cryptoCfg)
	if err != nil {
		t.Fatalf("admin.NewService: %v", err)
	}

	gw := router.NewGateway(
		router.NewPGStore(db.Pool()),
		aesKey,
		router.DefaultCircuitConfig(),
		&http.Client{Timeout: 80 * time.Millisecond},
		nil,
	)
	ledger := ozonLedgerBridge{billing: billingSvc, adapter: billingSvc.OzonAdapter()}
	ozonSvc := ozon.NewService(db, s3Adapter, gw, ledger, &http.Client{Timeout: 80 * time.Millisecond}).WithQueueConfig(ozon.QueueConfig{
		Workers: 2, PollInterval: 20 * time.Millisecond, MaxActiveRunsPerUser: 5,
	})
	if err := ozonSvc.EnsureSeeded(ctx); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}
	wCtx, wCancel := context.WithCancel(context.Background())
	ozonSvc.StartQueueWorkers(wCtx)
	t.Cleanup(func() {
		wCancel()
		ozonSvc.WaitQueueWorkers(5 * time.Second)
	})

	engine := buildAppRouter(appServices{
		Mode:    gin.TestMode,
		DB:      db,
		Auth:    authSvc,
		Billing: billingSvc,
		Ops:     opsSvc,
		Admin:   adminSvc,
		Ozon:    ozonSvc,
	})

	return &e2eEnv{
		db:       db,
		s3:       s3Adapter,
		router:   engine,
		sms:      sms,
		billing:  billingSvc,
		ozonSvc:  ozonSvc,
		adminSvc: adminSvc,
		opsSvc:   opsSvc,
		aesKey:   aesKey,
	}
}

func TestStage6FullContainerizedE2E(t *testing.T) {
	env := setupStage6E2E(t)
	ctx := context.Background()

	// 1. Register user (initial quota = 0) and verify 402 ZERO_QUOTA_BLOCKED
	phone := fmt.Sprintf("139%08d", time.Now().UnixNano()%100000000)
	doJSON(t, env.router, http.MethodPost, "/api/v1/auth/sms/send", "", "", map[string]any{
		"phone": phone, "purpose": "register",
	}, http.StatusOK)

	regBody := doJSON(t, env.router, http.MethodPost, "/api/v1/auth/register", "", "", map[string]any{
		"phone": phone, "smsCode": env.sms.lastCode(phone), "password": "Password123",
		"deviceId": "dev-stage6", "platform": "windows", "appVersion": "1.0.0",
	}, http.StatusCreated)
	var regData struct {
		AccessToken string `json:"accessToken"`
		User        struct {
			ID             string `json:"id"`
			AvailableQuota int64  `json:"availableQuota"`
		} `json:"user"`
	}
	mustDecodeData(t, regBody, &regData)
	if regData.User.AvailableQuota != 0 {
		t.Fatalf("expected initial quota 0, got %d", regData.User.AvailableQuota)
	}
	userToken, userID := regData.AccessToken, regData.User.ID

	projBody := doJSON(t, env.router, http.MethodPost, "/api/v1/projects", userToken, "", map[string]any{
		"name": "E2E Mug", "heroCount": 1, "detailCount": 1,
		"ozonProduct": map[string]any{"title": "Термокружка 500 мл", "attributes": "нержавеющая сталь", "saleQuantity": "1 шт"},
	}, http.StatusCreated)
	var projData struct {
		ID string `json:"id"`
	}
	mustDecodeData(t, projBody, &projData)
	projectID := projData.ID

	srcPNG := makeE2EPNG(400, 400, color.RGBA{R: 20, G: 30, B: 40, A: 255})
	presignBody := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/assets/presign-upload", userToken, "", map[string]any{
		"fileName": "main.png", "mimeType": "image/png", "fileSize": len(srcPNG), "kind": "source_main",
	}, http.StatusOK)
	var presignData struct {
		AssetID   string `json:"assetId"`
		ObjectKey string `json:"objectKey"`
		UploadURL string `json:"uploadUrl"`
	}
	mustDecodeData(t, presignBody, &presignData)
	putPresigned(t, presignData.UploadURL, "image/png", srcPNG)
	doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/assets/confirm", userToken, "", map[string]any{
		"assetId": presignData.AssetID, "objectKey": presignData.ObjectKey, "fileName": "main.png", "kind": "source_main", "sortOrder": 0,
	}, http.StatusCreated)

	zeroErr := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusPaymentRequired)
	assertEnvelopeCode(t, zeroErr, domain.CodeZeroQuotaBlocked)

	// 2. Admin creates package, batch, exports CSV, user redeems idempotently
	adminUser := "adm_" + uuid.NewString()[:8]
	if _, err := env.adminSvc.EnsureAdmin(ctx, adminUser, "AdminPass123!", "super_admin"); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	admLoginBody := doJSON(t, env.router, http.MethodPost, "/admin/api/v1/auth/login", "", "", map[string]any{
		"username": adminUser, "password": "AdminPass123!",
	}, http.StatusOK)
	var admLogin struct {
		AccessToken string `json:"accessToken"`
	}
	mustDecodeData(t, admLoginBody, &admLogin)
	adminToken := admLogin.AccessToken

	pkgBody := doJSON(t, env.router, http.MethodPost, "/admin/api/v1/packages", adminToken, "", map[string]any{
		"name": "Stage6 20Pack", "displayPriceCents": 1990, "quotaAmount": 20, "status": "active",
	}, http.StatusCreated)
	var pkgData struct {
		ID string `json:"id"`
	}
	mustDecodeData(t, pkgBody, &pkgData)

	batchBody := doJSON(t, env.router, http.MethodPost, "/admin/api/v1/redemption-batches", adminToken, "", map[string]any{
		"packageId": pkgData.ID, "batchName": "stage6-batch", "channelTag": "e2e", "totalCount": 2,
	}, http.StatusCreated)
	var batchData struct {
		ID string `json:"id"`
	}
	mustDecodeData(t, batchBody, &batchData)

	csvText := doRaw(t, env.router, http.MethodGet, "/admin/api/v1/redemption-batches/"+batchData.ID+"/export", adminToken, http.StatusOK)
	code := firstCodeFromCSV(t, csvText)

	redeemKey := "redeem-" + uuid.NewString()
	r1 := doJSON(t, env.router, http.MethodPost, "/api/v1/quota/redeem", userToken, redeemKey, map[string]any{
		"code": code, "deviceId": "dev-stage6",
	}, http.StatusOK)
	r2 := doJSON(t, env.router, http.MethodPost, "/api/v1/quota/redeem", userToken, redeemKey, map[string]any{
		"code": code, "deviceId": "dev-stage6",
	}, http.StatusOK)
	if !bytes.Equal(r1, r2) {
		t.Fatalf("expected idempotent redeem replay to match: %s vs %s", r1, r2)
	}

	// 3. Mock upstreams (429 failover + circuit breaker + uncertain timeout recovery)
	llm429, llmOK, evoSrv, slowPoll, imgPostCount := startMockUpstreams(t)
	defer llm429.Close()
	defer llmOK.Close()
	defer evoSrv.Close()

	encKey, _ := router.EncryptAPIKey(env.aesKey, "sk-stage6")
	p429ID, pOKID, pImgID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, p := range []struct {
		id, pool, proto, url, model, extra string
		prio                               int
	}{
		{p429ID, "llm_vision", "openai_chat", llm429.URL, "gpt-6-luna", `{}`, 1},
		{pOKID, "llm_vision", "openai_chat", llmOK.URL, "gpt-6-luna", `{}`, 2},
		{pImgID, "image_gen", "evolink_tasks", evoSrv.URL, "gpt-image-2.5-flare", `{"upload_url":"` + evoSrv.URL + `/upload"}`, 1},
	} {
		if _, err := env.db.Pool().Exec(ctx,
			`INSERT INTO ai_providers (id, name, pool_type, protocol, base_url, api_key_encrypted, model_id, extra_config, priority, weight, max_concurrency, enabled)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,100,10,true)`,
			p.id, "e2e-"+p.id[:6], p.pool, p.proto, p.url, encKey, p.model, p.extra, p.prio,
		); err != nil {
			t.Fatalf("insert provider: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = env.db.Pool().Exec(context.Background(), `DELETE FROM provider_call_logs WHERE provider_id IN ($1,$2,$3)`, p429ID, pOKID, pImgID)
		_, _ = env.db.Pool().Exec(context.Background(), `DELETE FROM ai_providers WHERE id IN ($1,$2,$3)`, p429ID, pOKID, pImgID)
	})

	analyzeBody := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusOK)

	runBody := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/runs", userToken, "run-"+uuid.NewString(), nil, http.StatusCreated)
	var runData struct {
		ID string `json:"id"`
	}
	mustDecodeData(t, runBody, &runData)

	waitRunSettled(t, env.router, userToken, projectID, runData.ID)
	postsBeforeReconcile := imgPostCount.Load()
	slowPoll.Store(false)
	_, _ = env.db.Pool().Exec(ctx, `UPDATE generation_runs SET lease_until = now() - interval '1 minute', status = 'RUNNING' WHERE id = $1`, runData.ID)
	if _, err := env.ozonSvc.ReconcileOnce(ctx); err != nil {
		t.Fatalf("ReconcileOnce: %v", err)
	}
	if imgPostCount.Load() != postsBeforeReconcile {
		t.Fatalf("uncertain task re-POSTed! before=%d after=%d", postsBeforeReconcile, imgPostCount.Load())
	}

	runDetailBody := doJSON(t, env.router, http.MethodGet, "/api/v1/projects/"+projectID+"/runs/"+runData.ID, userToken, "", nil, http.StatusOK)
	projDetailBody := doJSON(t, env.router, http.MethodGet, "/api/v1/projects/"+projectID, userToken, "", nil, http.StatusOK)
	var projDetail struct {
		Sections []struct {
			ID             string  `json:"id"`
			CurrentAssetID *string `json:"currentAssetId"`
		} `json:"sections"`
	}
	mustDecodeData(t, projDetailBody, &projDetail)
	if len(projDetail.Sections) < 1 || projDetail.Sections[0].CurrentAssetID == nil {
		t.Fatalf("expected completed section with active asset, got sections=%+v run=%s", projDetail.Sections, runDetailBody)
	}
	generatedAssetID := *projDetail.Sections[0].CurrentAssetID
	firstSectionID := projDetail.Sections[0].ID

	// Verify 3-reanalyze limit (403 REANALYZE_LIMIT_EXCEEDED) and 10-call circuit breaker OPEN
	for range 3 {
		_ = doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusOK)
	}
	reanalyzeLimitErr := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusForbidden)
	assertEnvelopeCode(t, reanalyzeLimitErr, domain.CodeReanalyzeLimitExceeded)

	_, _ = env.db.Pool().Exec(ctx, `UPDATE projects SET reanalyze_count = 0 WHERE id = $1`, projectID)
	for range 3 {
		_ = doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusOK)
	}
	_, _ = env.db.Pool().Exec(ctx, `UPDATE projects SET reanalyze_count = 0 WHERE id = $1`, projectID)
	for range 3 {
		_ = doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusOK)
	}
	var circuitState string
	_ = env.db.Pool().QueryRow(ctx, `SELECT circuit_state FROM ai_providers WHERE id = $1`, p429ID).Scan(&circuitState)
	if circuitState != "OPEN" {
		t.Fatalf("expected p429ID circuit_state OPEN, got %s", circuitState)
	}

	doJSON(t, env.router, http.MethodGet, "/api/v1/assets/"+generatedAssetID+"/download-url", userToken, "", nil, http.StatusOK)

	// 4. Concurrent quota contention & ledger invariant check (simultaneous barrier before release)
	adapter := env.billing.OzonAdapter()
	var wgReserve, wgCleanup sync.WaitGroup
	var reservedOK, quotaInsuff atomic.Int32
	for i := range 10 {
		wgReserve.Add(1)
		wgCleanup.Add(1)
		go func(idx int) {
			defer wgCleanup.Done()
			rID := uuid.NewString()
			err := adapter.Reserve(ctx, userID, rID, 3, "stress-res-"+rID)
			wgReserve.Done()
			wgReserve.Wait()
			if err != nil {
				if domain.IsCode(err, domain.CodeQuotaInsufficient) {
					quotaInsuff.Add(1)
				}
				return
			}
			reservedOK.Add(1)
			if idx%2 == 0 {
				_ = adapter.CommitAfterS3(ctx, userID, rID, uuid.NewString(), "stress-ded-"+rID)
				_ = adapter.Release(ctx, userID, rID, 2, "stress-rel-"+rID, "release unused")
			} else {
				_ = adapter.Release(ctx, userID, rID, 3, "stress-rel-"+rID, "cancel all")
			}
		}(i)
	}
	wgCleanup.Wait()
	if reservedOK.Load() != 6 || quotaInsuff.Load() != 4 {
		t.Fatalf("expected 6 reserves + 4 QUOTA_INSUFFICIENT out of 18 quota, got reserved=%d insuff=%d", reservedOK.Load(), quotaInsuff.Load())
	}
	assertLedgerIdentity(t, env, userID)

	// 5. 7-day expiry enforcement: 403 PROJECT_READONLY_EXPIRED & 410 ASSET_EXPIRED_FROM_CLOUD
	_, _ = env.db.Pool().Exec(ctx, `UPDATE projects SET expires_at = now() - interval '1 hour' WHERE id = $1`, projectID)
	_, _ = env.db.Pool().Exec(ctx, `UPDATE project_assets SET expires_at = now() - interval '1 hour' WHERE id = $1`, generatedAssetID)

	expAnalyze := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/analyze", userToken, "", nil, http.StatusForbidden)
	assertEnvelopeCode(t, expAnalyze, domain.CodeProjectReadonlyExpired)
	expClone := doJSON(t, env.router, http.MethodPost, "/api/v1/projects/"+projectID+"/clone", userToken, "clone-"+uuid.NewString(), nil, http.StatusForbidden)
	assertEnvelopeCode(t, expClone, domain.CodeProjectReadonlyExpired)
	expRecomp := doJSON(t, env.router, http.MethodPost, "/api/v1/sections/"+firstSectionID+"/recompose", userToken, "rec-"+uuid.NewString(), map[string]any{}, http.StatusForbidden)
	assertEnvelopeCode(t, expRecomp, domain.CodeProjectReadonlyExpired)
	expDL := doJSON(t, env.router, http.MethodGet, "/api/v1/assets/"+generatedAssetID+"/download-url", userToken, "", nil, http.StatusGone)
	assertEnvelopeCode(t, expDL, domain.CodeAssetExpiredFromCloud)

	// 6. ClientVersionGate 426 check
	relBody := doJSON(t, env.router, http.MethodPost, "/admin/api/v1/releases", adminToken, "", map[string]any{
		"platform": "windows-x86_64", "version": "2.0.0", "minRequiredVersion": "2.0.0",
		"isForce": true, "releaseNotes": "Mandatory security update",
		"ossObjectKey": "assets/releases/windows-x86_64/2.0.0/setup.exe",
		"downloadUrl": "https://oss.example.com/setup.exe", "ed25519Signature": "sig-placeholder", "status": "published",
	}, http.StatusCreated)
	var relData struct {
		ID string `json:"id"`
	}
	mustDecodeData(t, relBody, &relData)
	t.Cleanup(func() {
		_, _ = env.db.Pool().Exec(context.Background(), `DELETE FROM app_releases WHERE id = $1`, relData.ID)
	})

	req426, _ := http.NewRequest(http.MethodGet, "/api/v1/quota/summary", nil)
	req426.Header.Set("Authorization", "Bearer "+userToken)
	req426.Header.Set(middleware.HeaderClientPlatform, "windows-x86_64")
	req426.Header.Set(middleware.HeaderClientVersion, "1.0.0")
	w426 := httptest.NewRecorder()
	env.router.ServeHTTP(w426, req426)
	if w426.Code != http.StatusUpgradeRequired {
		t.Fatalf("expected 426, got %d body=%s", w426.Code, w426.Body.String())
	}
	assertEnvelopeCode(t, w426.Body.Bytes(), domain.CodeClientUpgradeRequired)

	reqUpd, _ := http.NewRequest(http.MethodGet, "/api/v1/app/update/windows-x86_64/1.0.0", nil)
	reqUpd.Header.Set(middleware.HeaderClientPlatform, "windows-x86_64")
	reqUpd.Header.Set(middleware.HeaderClientVersion, "1.0.0")
	wUpd := httptest.NewRecorder()
	env.router.ServeHTTP(wUpd, reqUpd)
	if wUpd.Code != http.StatusOK {
		t.Fatalf("expected 200 on update route, got %d", wUpd.Code)
	}

	// 7. Security scan across client responses
	quotaBody := doJSON(t, env.router, http.MethodGet, "/api/v1/quota/summary", userToken, "", nil, http.StatusOK)
	ledgerBody := doJSON(t, env.router, http.MethodGet, "/api/v1/quota/ledger", userToken, "", nil, http.StatusOK)
	annBody := doJSON(t, env.router, http.MethodGet, "/api/v1/announcements", userToken, "", nil, http.StatusOK)
	grpBody := doJSON(t, env.router, http.MethodGet, "/api/v1/support-groups", userToken, "", nil, http.StatusOK)

	assertZeroPromptAndZeroPayment(t, analyzeBody, runDetailBody, projDetailBody, quotaBody, ledgerBody, annBody, grpBody)
}

func assertLedgerIdentity(t *testing.T, env *e2eEnv, userID string) {
	t.Helper()
	var credited, deducted, avail, frozen int64
	err := env.db.Pool().QueryRow(context.Background(), `
		SELECT
			COALESCE(SUM(CASE WHEN change_type IN ('redeem','admin_adjust') THEN delta_available ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN change_type = 'deduct' THEN -delta_frozen ELSE 0 END), 0)
		FROM quota_ledger WHERE user_id = $1
	`, userID).Scan(&credited, &deducted)
	if err != nil {
		t.Fatalf("query ledger sum: %v", err)
	}
	if err := env.db.Pool().QueryRow(context.Background(), `SELECT available_quota, frozen_quota FROM users WHERE id = $1`, userID).Scan(&avail, &frozen); err != nil {
		t.Fatalf("query user quota: %v", err)
	}
	if credited-deducted-frozen != avail {
		t.Fatalf("ledger identity violated: credited(%d) - deducted(%d) - frozen(%d) != available(%d)", credited, deducted, frozen, avail)
	}
}

func assertZeroPromptAndZeroPayment(t *testing.T, bodies ...[]byte) {
	t.Helper()
	forbidden := []string{
		"storyboardPrompt", "dispatchedPrompt", "frozenRules", "dispatched_prompt", "storyboard_prompt",
		"Rule V13", "Rule V14", "OZON 事实硬底线", "商品规划模型", "Hero studio shot", "Lid closeup",
		"alipay", "wechatPay", "stripe", "checkoutUrl", "buyUrl", "payUrl",
	}
	for _, raw := range bodies {
		s := string(raw)
		for _, kw := range forbidden {
			if strings.Contains(s, kw) {
				t.Fatalf("security assertion failed: client response leaked forbidden token %q in %s", kw, s)
			}
		}
	}
}

func startMockUpstreams(t *testing.T) (llm429, llmOK, evoSrv *httptest.Server, slowPoll *atomic.Bool, imgPostCount *atomic.Int32) {
	t.Helper()
	llm429 = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limit"}}`))
	}))

	llmOK = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)
		sys, _ := msgs[0].(map[string]any)["content"].(string)
		usr, _ := msgs[1].(map[string]any)["content"].([]any)
		usrTxt, _ := usr[0].(map[string]any)["text"].(string)

		w.Header().Set("Content-Type", "application/json")
		var content string
		switch {
		case strings.Contains(usrTxt, "anchorAssetId"):
			var reqObj struct{ AnchorAssetID string `json:"anchorAssetId"` }
			_ = json.Unmarshal([]byte(usrTxt), &reqObj)
			content = toJSON(map[string]any{
				"name": "Термокружка", "category": "drinkware", "uncertainties": []string{},
				"ozonAnalysis": map[string]any{
					"identity":   "insulated steel mug",
					"references": []map[string]any{{"assetId": reqObj.AnchorAssetID, "role": "same_product", "reason": "main"}},
					"facts":      []map[string]any{{"id": "f1", "claim": "матовый корпус", "sourceId": reqObj.AnchorAssetID, "kind": "appearance"}},
					"sellingPoints": []map[string]any{
						{"id": "sp1", "category": "usage_scene", "buyerNeed": "Warm drink", "feature": "Steel body", "benefit": "Keeps coffee hot", "basis": "direct", "factIds": []string{"f1"}, "claimBoundary": "None", "priority": "high"},
					},
				},
			})
		case strings.Contains(sys, "商品规划模型"):
			content = toJSON(map[string]any{
				"productName": "Термокружка", "category": "drinkware", "facts": []string{"f1"}, "missingFields": []any{},
				"sections": []map[string]any{
					{"kind": "HERO", "title": "Главная", "objective": "Nordic kitchen table usage scene", "buyerQuestion": "Зачем?", "copy": "Термокружка\n500 мл", "shotRole": "hero_poster", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
					{"kind": "DETAIL", "title": "Детали", "objective": "Показать крышку", "buyerQuestion": "Удобно?", "copy": "Герметичная крышка", "shotRole": "feature_benefit", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
				},
			})
		default:
			content = toJSON(map[string]any{
				"concept": "clean studio", "palette": []string{"#FFFFFF", "#111111"}, "typography": "sans",
				"sections": []map[string]any{
					{"sectionIndex": 0, "expression": "photo", "prompt": "Hero studio shot", "textBlocks": []map[string]any{{"text": "Термокружка", "role": "headline"}}},
					{"sectionIndex": 1, "expression": "annotation", "prompt": "Lid closeup", "textBlocks": []map[string]any{{"text": "Герметично", "role": "label"}}},
				},
			})
		}
		_, _ = w.Write([]byte(toJSON(map[string]any{
			"model":   "gpt-6-luna",
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": content}}},
		})))
	}))

	img3x4 := makeE2EPNG(300, 400, color.RGBA{R: 50, G: 120, B: 200, A: 255})
	slowPoll = &atomic.Bool{}
	slowPoll.Store(true)
	imgPostCount = &atomic.Int32{}

	evoSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/upload":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"data":{"file_url":"https://cdn.local/ref.png"}}`))
		case r.URL.Path == "/v1/images/generations":
			n := imgPostCount.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"evo-job-` + string(rune('0'+n)) + `"}`))
		case strings.HasPrefix(r.URL.Path, "/v1/tasks/"):
			id := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
			w.Header().Set("Content-Type", "application/json")
			if id == "evo-job-1" && slowPoll.Load() {
				time.Sleep(150 * time.Millisecond)
				_, _ = w.Write([]byte(`{"id":"` + id + `","status":"processing"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"` + id + `","status":"completed","results":["` + evoSrv.URL + `/img.png"]}`))
		case r.URL.Path == "/img.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(img3x4)
		default:
			http.NotFound(w, r)
		}
	}))
	return
}

func waitRunSettled(t *testing.T, r *gin.Engine, token, projectID, runID string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		body := doJSON(t, r, http.MethodGet, "/api/v1/projects/"+projectID+"/runs/"+runID, token, "", nil, http.StatusOK)
		var out struct {
			Status string `json:"status"`
		}
		mustDecodeData(t, body, &out)
		if out.Status != "PENDING" && out.Status != "RUNNING" {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("run %s did not settle within timeout", runID)
}

func doJSON(t *testing.T, r *gin.Engine, method, path, token, idemKey string, body any, wantCode int) []byte {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idemKey != "" {
		req.Header.Set(middleware.HeaderIdempotencyKey, idemKey)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantCode {
		t.Fatalf("%s %s expected HTTP %d, got %d body=%s", method, path, wantCode, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}

func doRaw(t *testing.T, r *gin.Engine, method, path, token string, wantCode int) string {
	t.Helper()
	req, _ := http.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != wantCode {
		t.Fatalf("%s %s expected HTTP %d, got %d body=%s", method, path, wantCode, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func mustDecodeData(t *testing.T, raw []byte, dst any) {
	t.Helper()
	var env struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v raw=%s", err, raw)
	}
	if err := json.Unmarshal(env.Data, dst); err != nil {
		t.Fatalf("decode data: %v data=%s", err, env.Data)
	}
}

func assertEnvelopeCode(t *testing.T, raw []byte, want string) {
	t.Helper()
	var env response.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if env.Code != want {
		t.Fatalf("expected error code %q, got %q (body=%s)", want, env.Code, raw)
	}
}

func firstCodeFromCSV(t *testing.T, csvText string) string {
	t.Helper()
	records, err := csv.NewReader(strings.NewReader(strings.TrimSpace(csvText))).ReadAll()
	if err != nil || len(records) < 2 || len(records[1]) < 4 {
		t.Fatalf("expected CSV header + rows with >=4 cols, err=%v got=%q", err, csvText)
	}
	return strings.TrimSpace(records[1][3])
}

func putPresigned(t *testing.T, url, ct string, data []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", ct)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("presigned PUT failed: %d", resp.StatusCode)
	}
}

func makeE2EPNG(w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func envOr(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}
