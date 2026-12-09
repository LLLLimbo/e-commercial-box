package clientapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/provider"
	imgprov "e-commercial-box/server/backend/internal/provider/image"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/service/ozon"
	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

type liveLedgerBridge struct {
	b *billing.Service
	a *billing.OzonLedgerAdapter
}

func (l liveLedgerBridge) GetAvailableQuota(ctx context.Context, uid string) (int64, error) {
	sum, err := l.b.GetQuotaSummary(ctx, uid)
	return sum.AvailableQuota, err
}

func (l liveLedgerBridge) Reserve(ctx context.Context, uid, runID string, amt int64, k string) error {
	return l.a.Reserve(ctx, uid, runID, amt, k)
}

func (l liveLedgerBridge) CommitAfterS3(ctx context.Context, uid, runID, assetID, k string) error {
	return l.a.CommitAfterS3(ctx, uid, runID, assetID, k)
}

func (l liveLedgerBridge) Release(ctx context.Context, uid, runID string, amt int64, k, desc string) error {
	return l.a.Release(ctx, uid, runID, amt, k, desc)
}

type liveE2EHarness struct {
	t       *testing.T
	db      *pg.DB
	s3      *storage.S3Adapter
	billing *billing.Service
	ozonSvc *ozon.Service
	engine  *gin.Engine
	userID  string
	outDir  string
}

func TestOzonLiveUpstreamE2E(t *testing.T) {
	if os.Getenv("LIVE_E2E_AI") != "1" {
		t.Skip("LIVE_E2E_AI != 1")
	}
	h := setupLiveE2EHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	// Prepare realistic product source photos via live image model so visual output is genuine.
	baseURL := os.Getenv("AI_OPENAI_BASE_URL")
	apiKey := os.Getenv("AI_OPENAI_API_KEY")
	imgModel := os.Getenv("AI_IMAGE_MODEL")
	imgAdp, err := imgprov.NewAdapter(domain.ProtocolOpenAIImages, baseURL, apiKey, &http.Client{Timeout: 180 * time.Second})
	if err != nil {
		t.Fatalf("imgprov.NewAdapter: %v", err)
	}
	thermosRef := generateLiveSourcePhoto(t, ctx, imgAdp, imgModel,
		"Clean e-commerce studio product photograph of a sleek matte black stainless steel 500ml insulated thermos flask centered on a soft neutral light-gray studio backdrop, soft studio lighting, 3:4 vertical portrait composition, no text, no watermarks",
		filepath.Join(h.outDir, "src_thermos.png"))
	mugRef := generateLiveSourcePhoto(t, ctx, imgAdp, imgModel,
		"Clean e-commerce studio product photograph of a minimalist matte cream ceramic travel mug with silicone lid centered on a soft neutral light-gray studio backdrop, soft studio lighting, 3:4 vertical portrait composition, no text, no watermarks",
		filepath.Join(h.outDir, "src_mug.png"))

	runTag := uuid.NewString()[:8]
	// 1. Single-product run (insulated thermos)
	singleProjID, singleAssets := h.createProjectAndUpload(ctx, ozon.CreateProjectInput{
		Name:          "Live E2E Single Thermos",
		HeroCount:     intPtr(1),
		DetailCount:   intPtr(1),
		UserDirection: "Стиль минимализм, акцент на удержание тепла 12 часов и сталь 304",
		OzonProduct: ozon.OzonProduct{
			Title:        "Термос из нержавеющей стали 500 мл",
			Attributes:   "Пищевая нержавеющая сталь 304, вакуумная изоляция, держит тепло до 12 часов, объем 500 мл, герметичная крышка",
			SaleQuantity: "1 шт.",
		},
	}, []liveUploadSpec{{Name: "thermos.png", Bytes: thermosRef}})
	singleRun := h.analyzeAndRunToCompletion(ctx, singleProjID, "live-single-"+runTag)
	h.verifyRunOutputsAndSave(ctx, "single", singleProjID, singleRun, 2)

	if len(singleAssets) == 0 || len(singleRun.Images) < 2 {
		t.Fatalf("unexpected single run assets/images: %d / %d", len(singleAssets), len(singleRun.Images))
	}

	// 2. Bundle composition run (thermos + mug set)
	bundleProjID, bundleAssets := h.createProjectAndUpload(ctx, ozon.CreateProjectInput{
		Name:          "Live E2E Bundle Set",
		HeroCount:     intPtr(1),
		DetailCount:   intPtr(1),
		UserDirection: "Подарочный набор для напитков: термос и кружка",
		OzonProduct: ozon.OzonProduct{
			Title:        "Набор для напитков: термос 500 мл и кружка 350 мл",
			Attributes:   "В комплекте: термос из стали 304 (500 мл) и керамическая кружка (350 мл), подарочная серия",
			SaleQuantity: "1 набор",
			Composition: &ozon.OzonComposition{
				Kind: "bundle",
				Members: []ozon.OzonMember{
					{ID: "m1", Name: "Термос", Quantity: 1, Unit: "шт."},
					{ID: "m2", Name: "Кружка", Quantity: 1, Unit: "шт."},
				},
			},
		},
	}, []liveUploadSpec{
		{Name: "thermos.png", Bytes: thermosRef},
		{Name: "mug.png", Bytes: mugRef},
	})
	h.patchBundleReferences(bundleProjID, bundleAssets[0], bundleAssets[1])
	bundleRun := h.analyzeAndRunToCompletion(ctx, bundleProjID, "live-bundle-"+runTag)
	h.verifyRunOutputsAndSave(ctx, "bundle", bundleProjID, bundleRun, 2)

	// 3. Hero recompose + Detail repaint on Single-product sections
	heroSecID := singleRun.Images[0].SectionID
	detailSecID := singleRun.Images[1].SectionID
	h.runSectionRefine(ctx, "/api/v1/sections/"+heroSecID+"/recompose",
		"Измени композицию на динамичный ракурс сбоку под углом 30 градусов на каменной поверхности с тёплым утренним светом",
		"live-recompose-"+runTag, "single_hero_recompose.png")
	h.runSectionRefine(ctx, "/api/v1/sections/"+detailSecID+"/repaint",
		"Сделай фон глубже и контрастнее с мягким золотистым контровым светом справа, сохранив термос и текст",
		"live-repaint-"+runTag, "single_detail_repaint.png")

	// 4. Ledger invariant verification: total_redeemed - total_deducted - frozen == available
	h.assertLedgerInvariant(ctx, 20, 6)
}

func setupLiveE2EHarness(t *testing.T) *liveE2EHarness {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	s3Ep := os.Getenv("TEST_S3_ENDPOINT")
	baseURL := os.Getenv("AI_OPENAI_BASE_URL")
	apiKey := os.Getenv("AI_OPENAI_API_KEY")
	textModel := os.Getenv("AI_TEXT_MODEL")
	imgModel := os.Getenv("AI_IMAGE_MODEL")
	if dbURL == "" || s3Ep == "" || baseURL == "" || apiKey == "" || textModel == "" || imgModel == "" {
		t.Fatal("missing required TEST_DATABASE_URL / TEST_S3_ENDPOINT / AI_OPENAI_* env vars")
	}

	outDir := os.Getenv("LIVE_E2E_OUT_DIR")
	if outDir == "" {
		outDir = "/tmp/ozon-live-e2e-out"
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := pg.NewPool(ctx, dbURL, 8, 2, 5*time.Minute)
	if err != nil {
		t.Fatalf("pg.NewPool: %v", err)
	}
	t.Cleanup(db.Close)

	s3, err := storage.NewS3Adapter(ctx, config.StorageConfig{
		Provider:       config.StorageProviderRustFS,
		Endpoint:       s3Ep,
		Region:         envOrDefault("TEST_S3_REGION", "us-east-1"),
		Bucket:         envOrDefault("TEST_S3_BUCKET", "e-commercial-box"),
		AccessKey:      envOrDefault("TEST_S3_ACCESS_KEY", "rustfsadmin"),
		SecretKey:      envOrDefault("TEST_S3_SECRET_KEY", "rustfsadmin"),
		UsePathStyle:   true,
		PresignTTL:     15 * time.Minute,
		MaxUploadBytes: 20 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("NewS3Adapter: %v", err)
	}

	aesKey := []byte("0123456789abcdef0123456789abcdef")
	setupTemporaryLiveProviders(t, ctx, db, aesKey, baseURL, apiKey, textModel, imgModel)

	billingSvc, err := billing.NewService(db, config.AuthConfig{RedeemHMACSecret: "live-e2e-redeem-hmac-secret-1234"}, middleware.NewMemoryRateLimiter())
	if err != nil {
		t.Fatalf("billing.NewService: %v", err)
	}
	userID := seedUserWithRedeemedQuota(t, ctx, db, billingSvc, 20)

	httpClient := &http.Client{Timeout: 240 * time.Second}
	gw := router.NewGateway(router.NewPGStore(db.Pool()), aesKey, router.DefaultCircuitConfig(), httpClient, nil)
	ledger := liveLedgerBridge{b: billingSvc, a: billingSvc.OzonAdapter()}
	ozonSvc := ozon.NewService(db, s3, gw, ledger, httpClient).WithQueueConfig(ozon.QueueConfig{
		Workers: 3, PollInterval: 200 * time.Millisecond, MaxActiveRunsPerUser: 5,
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

	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	authMW := middleware.JWTAuth(staticVerifier{userID: userID})
	idempMW := middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), time.Hour, true)
	NewProjectHandler(ozonSvc, idempMW).RegisterRoutes(v1, authMW)
	NewOzonHandler(ozonSvc, idempMW).RegisterRoutes(v1, authMW)

	return &liveE2EHarness{
		t: t, db: db, s3: s3, billing: billingSvc, ozonSvc: ozonSvc,
		engine: r, userID: userID, outDir: outDir,
	}
}

func setupTemporaryLiveProviders(
	t *testing.T, ctx context.Context, db *pg.DB, aesKey []byte,
	baseURL, apiKey, textModel, imgModel string,
) {
	t.Helper()
	var prevEnabledIDs []string
	rows, err := db.Pool().Query(ctx, `SELECT id::text FROM ai_providers WHERE enabled = true`)
	if err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				prevEnabledIDs = append(prevEnabledIDs, id)
			}
		}
		rows.Close()
	}
	_, _ = db.Pool().Exec(ctx, `UPDATE ai_providers SET enabled = false WHERE enabled = true`)

	encKey, err := router.EncryptAPIKey(aesKey, apiKey)
	if err != nil {
		t.Fatalf("EncryptAPIKey: %v", err)
	}
	txtID, imgID := uuid.NewString(), uuid.NewString()
	_, err = db.Pool().Exec(ctx, `
		INSERT INTO ai_providers (id, name, pool_type, protocol, base_url, api_key_encrypted, model_id, extra_config, priority, weight, max_concurrency, enabled)
		VALUES
			($1, 'live-e2e-text', 'llm_vision', 'openai_chat', $3, $4, $5, '{}'::jsonb, 1, 100, 4, true),
			($2, 'live-e2e-img', 'image_gen', 'openai_images', $3, $4, $6, '{}'::jsonb, 1, 100, 4, true)
	`, txtID, imgID, baseURL, encKey, textModel, imgModel)
	if err != nil {
		t.Fatalf("insert live providers: %v", err)
	}

	t.Cleanup(func() {
		cctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = db.Pool().Exec(cctx, `DELETE FROM provider_call_logs WHERE provider_id IN ($1, $2)`, txtID, imgID)
		_, _ = db.Pool().Exec(cctx, `DELETE FROM ai_providers WHERE id IN ($1, $2)`, txtID, imgID)
		for _, id := range prevEnabledIDs {
			_, _ = db.Pool().Exec(cctx, `UPDATE ai_providers SET enabled = true WHERE id = $1`, id)
		}
	})
}

func seedUserWithRedeemedQuota(t *testing.T, ctx context.Context, db *pg.DB, svc *billing.Service, quota int64) string {
	t.Helper()
	uid := uuid.NewString()
	_, err := db.Pool().Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $2, 'h')`, uid, "137"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("insert live user: %v", err)
	}
	pkg, err := svc.CreatePackage(ctx, billing.CreatePackageRequest{
		Name: "Live E2E Pack " + uid[:6], QuotaAmount: quota, DisplayPriceCents: 9900, Status: "active", SortOrder: 1,
	})
	if err != nil {
		t.Fatalf("CreatePackage: %v", err)
	}
	batch, err := svc.GenerateBatch(ctx, billing.GenerateBatchRequest{
		PackageID: pkg.ID, BatchName: "Live Batch", TotalCount: 1, Count: 1, CreatedBy: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("GenerateBatch: %v", err)
	}
	recs, err := csv.NewReader(strings.NewReader(batch.CSVContent)).ReadAll()
	if err != nil || len(recs) < 2 || len(recs[1]) < 4 {
		t.Fatalf("unexpected CSV: err=%v csv=%s", err, batch.CSVContent)
	}
	code := strings.TrimSpace(recs[1][3])
	if _, err := svc.RedeemCode(ctx, billing.RedeemRequest{
		UserID: uid, DeviceID: "live-e2e-dev", ClientIP: "127.0.0.1", Code: code, IdempotencyKey: "redeem:" + uid,
	}); err != nil {
		t.Fatalf("RedeemCode: %v", err)
	}
	return uid
}

func generateLiveSourcePhoto(t *testing.T, ctx context.Context, adp imgprov.Adapter, model, prompt, savePath string) []byte {
	t.Helper()
	cachePath := filepath.Join("/tmp/ozon-live-e2e-src", filepath.Base(savePath))
	if cached, err := os.ReadFile(cachePath); err == nil && len(cached) > 0 {
		_ = os.WriteFile(savePath, cached, 0o644)
		meta, _ := ozon.InspectImage(cached)
		t.Logf("Source photo loaded from cache: %s (%dx%d, ratioValid=%v)", filepath.Base(savePath), meta.Width, meta.Height, meta.RatioValid)
		return cached
	}
	resp, err := adp.GenerateImage(ctx, provider.ImageRequest{
		Model: model, Prompt: prompt, AspectRatio: "3:4", Quality: "medium", OutputFormat: "png",
	})
	if err != nil {
		t.Fatalf("generate source photo failed: %v", err)
	}
	raw, _, err := imgprov.MaterializeBytes(ctx, &http.Client{Timeout: 60 * time.Second}, resp)
	if err != nil {
		t.Fatalf("materialize source photo: %v", err)
	}
	_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
	_ = os.WriteFile(cachePath, raw, 0o644)
	if err := os.WriteFile(savePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := ozon.InspectImage(raw)
	if err != nil || meta.Width < 300 || meta.Height < 300 {
		t.Fatalf("source photo invalid: meta=%+v err=%v", meta, err)
	}
	t.Logf("Source photo generated: %s (%dx%d, ratioValid=%v)", filepath.Base(savePath), meta.Width, meta.Height, meta.RatioValid)
	return raw
}

type liveUploadSpec struct {
	Name  string
	Bytes []byte
}

func (h *liveE2EHarness) createProjectAndUpload(ctx context.Context, in ozon.CreateProjectInput, files []liveUploadSpec) (string, []string) {
	h.t.Helper()
	body, status := h.doAPI(ctx, http.MethodPost, "/api/v1/projects", "", in)
	if status != http.StatusCreated {
		h.t.Fatalf("createProject status=%d body=%s", status, body)
	}
	var projEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &projEnv); err != nil {
		h.t.Fatal(err)
	}
	projID := projEnv.Data.ID
	var assetIDs []string
	for idx, f := range files {
		kind := "source_main"
		if idx > 0 {
			kind = "source_ref"
		}
		pBody, pStatus := h.doAPI(ctx, http.MethodPost, "/api/v1/projects/"+projID+"/assets/presign-upload", "", map[string]any{
			"fileName": f.Name, "mimeType": "image/png", "fileSize": len(f.Bytes), "kind": kind, "sortOrder": idx,
		})
		if pStatus != http.StatusOK {
			h.t.Fatalf("presign status=%d body=%s", pStatus, pBody)
		}
		var presign struct {
			Data ozon.PresignUploadOutput `json:"data"`
		}
		_ = json.Unmarshal([]byte(pBody), &presign)
		putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, presign.Data.UploadURL, bytes.NewReader(f.Bytes))
		putReq.Header.Set("Content-Type", "image/png")
		putResp, err := http.DefaultClient.Do(putReq)
		if err != nil || putResp.StatusCode >= 300 {
			h.t.Fatalf("PUT to RustFS failed: err=%v resp=%v", err, putResp)
		}
		_ = putResp.Body.Close()

		cBody, cStatus := h.doAPI(ctx, http.MethodPost, "/api/v1/projects/"+projID+"/assets/confirm", "", map[string]any{
			"assetId": presign.Data.AssetID, "objectKey": presign.Data.ObjectKey,
			"fileName": f.Name, "mimeType": "image/png", "kind": kind, "sortOrder": idx,
		})
		if cStatus != http.StatusCreated {
			h.t.Fatalf("confirm upload status=%d body=%s", cStatus, cBody)
		}
		assetIDs = append(assetIDs, presign.Data.AssetID)
	}
	return projID, assetIDs
}

func (h *liveE2EHarness) patchBundleReferences(projID, a1, a2 string) {
	h.t.Helper()
	body, status := h.doAPI(context.Background(), http.MethodPatch, "/api/v1/projects/"+projID, "", map[string]any{
		"ozonReferences": []map[string]any{
			{"assetId": a1, "role": "same_product", "reason": "anchor thermos", "memberIds": []string{"m1"}},
			{"assetId": a2, "role": "bundle_member", "reason": "ceramic mug member", "memberIds": []string{"m2"}},
		},
	})
	if status != http.StatusOK {
		h.t.Fatalf("patch bundle refs status=%d body=%s", status, body)
	}
}

func (h *liveE2EHarness) analyzeAndRunToCompletion(ctx context.Context, projID, idemPrefix string) ozon.RunDTO {
	h.t.Helper()
	aBody, aStatus := h.doAPI(ctx, http.MethodPost, "/api/v1/projects/"+projID+"/analyze", "", map[string]any{})
	if aStatus != http.StatusOK {
		_, directErr := h.ozonSvc.AnalyzeProject(ctx, h.userID, projID)
		h.dumpRecentCallLogs(ctx)
		h.t.Fatalf("analyze status=%d body=%s directErr=%v", aStatus, aBody, directErr)
	}
	assertZeroPromptLeak(h.t, "analyze", aBody)

	rBody, rStatus := h.doAPI(ctx, http.MethodPost, "/api/v1/projects/"+projID+"/runs", idemPrefix+"-run", map[string]any{})
	if rStatus != http.StatusCreated {
		_, directErr := h.ozonSvc.StartRun(ctx, h.userID, projID, idemPrefix+"-direct")
		h.dumpRecentCallLogs(ctx)
		h.t.Fatalf("startRun status=%d body=%s directErr=%v", rStatus, rBody, directErr)
	}
	assertZeroPromptLeak(h.t, "startRun", rBody)
	var startEnv struct {
		Data ozon.RunDTO `json:"data"`
	}
	_ = json.Unmarshal([]byte(rBody), &startEnv)
	runID := startEnv.Data.ID

	go h.watchSSEStream(ctx, projID, runID)

	answeredOnce := false
	deadline := time.Now().Add(6 * time.Minute)
	for time.Now().Before(deadline) {
		gBody, gStatus := h.doAPI(ctx, http.MethodGet, "/api/v1/projects/"+projID+"/runs/"+runID, "", nil)
		if gStatus != http.StatusOK {
			h.t.Fatalf("getRun status=%d body=%s", gStatus, gBody)
		}
		assertZeroPromptLeak(h.t, "getRun", gBody)
		var getEnv struct {
			Data ozon.RunDTO `json:"data"`
		}
		_ = json.Unmarshal([]byte(gBody), &getEnv)
		run := getEnv.Data
		if run.Status == domain.RunStatusWaitingInput && !answeredOnce {
			answeredOnce = true
			ansBody, ansStatus := h.doAPI(ctx, http.MethodPost, "/api/v1/runs/"+runID+"/answers", "", ozon.AnswerInput{
				Answer: "Нержавеющая сталь 304, объем 500 мл, производство соответствует стандарту качества",
			})
			if ansStatus != http.StatusOK {
				h.t.Fatalf("submit answers status=%d body=%s", ansStatus, ansBody)
			}
		} else if run.Status == domain.RunStatusCompleted || run.Status == domain.RunStatusPartial || run.Status == domain.RunStatusFailed || run.Status == domain.RunStatusInterrupted || run.Status == domain.RunStatusCanceled {
			if run.Status != domain.RunStatusCompleted {
				h.t.Fatalf("run ended with status=%s stage=%s errCode=%v errMsg=%v images=%+v",
					run.Status, run.Stage, run.ErrorCode, run.ErrorMessage, run.Images)
			}
			return run
		}
		time.Sleep(2 * time.Second)
	}
	h.t.Fatalf("timed out waiting for run %s completion", runID)
	return ozon.RunDTO{}
}

func (h *liveE2EHarness) watchSSEStream(ctx context.Context, projID, runID string) {
	srv := httptest.NewServer(h.engine)
	defer srv.Close()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/projects/"+projID+"/runs/"+runID+"/events", nil)
	req.Header.Set("Authorization", "Bearer live-e2e-tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data:") {
			for _, kw := range []string{"OZON 商品事实规则", "OZON 事实硬底线", "dispatchedPrompt", "storyboardPrompt", "frozenRules", "Exact copy"} {
				if strings.Contains(line, kw) {
					h.t.Errorf("SSE prompt leak %q in %s", kw, line)
				}
			}
		}
		if strings.Contains(line, `"run_completed"`) {
			return
		}
	}
}

func (h *liveE2EHarness) verifyRunOutputsAndSave(ctx context.Context, prefix, projID string, run ozon.RunDTO, expectedCount int) {
	h.t.Helper()
	if len(run.Images) != expectedCount {
		h.t.Fatalf("%s expected %d images, got %d", prefix, expectedCount, len(run.Images))
	}
	pBody, pStatus := h.doAPI(ctx, http.MethodGet, "/api/v1/projects/"+projID, "", nil)
	if pStatus != http.StatusOK {
		h.t.Fatalf("getProject status=%d body=%s", pStatus, pBody)
	}
	assertZeroPromptLeak(h.t, prefix+"-getProject", pBody)

	var projDetail struct {
		Data ozon.ProjectDetail `json:"data"`
	}
	_ = json.Unmarshal([]byte(pBody), &projDetail)
	for _, sec := range projDetail.Data.Sections {
		if !containsCyrillic(sec.EditableCopy) {
			h.t.Fatalf("%s section %s EditableCopy missing Russian Cyrillic copy: %q", prefix, sec.ID, sec.EditableCopy)
		}
		h.t.Logf("[%s][%s][%s] copy=%q", prefix, sec.ImageRole, sec.Title, sec.EditableCopy)
	}

	for i, im := range run.Images {
		if im.AssetID == nil || !im.RatioValid || im.Width*4 != im.Height*3 {
			h.t.Fatalf("%s image %d invalid 3:4 metadata: %+v", prefix, i, im)
		}
		raw := h.downloadAndCheck3x4(ctx, *im.AssetID)
		outFile := filepath.Join(h.outDir, fmt.Sprintf("%s_%d_%s.png", prefix, i+1, im.ImageRole))
		if err := os.WriteFile(outFile, raw, 0o644); err != nil {
			h.t.Fatal(err)
		}
		h.t.Logf("[%s] Saved %s (%dx%d, 3:4 exact)", prefix, filepath.Base(outFile), im.Width, im.Height)
	}
}

func (h *liveE2EHarness) runSectionRefine(ctx context.Context, path, instruction, idemKey, outName string) {
	h.t.Helper()
	body, status := h.doAPI(ctx, http.MethodPost, path, idemKey, map[string]any{"instruction": instruction})
	if status != http.StatusCreated && status != http.StatusOK {
		h.t.Fatalf("%s status=%d body=%s", path, status, body)
	}
	assertZeroPromptLeak(h.t, outName, body)
	var env struct {
		Data ozon.RunDTO `json:"data"`
	}
	_ = json.Unmarshal([]byte(body), &env)
	run := env.Data
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		if run.Status == domain.RunStatusCompleted {
			break
		}
		if run.Status == domain.RunStatusFailed || run.Status == domain.RunStatusCanceled {
			h.t.Fatalf("%s run failed: %+v", outName, run)
		}
		time.Sleep(1 * time.Second)
		gBody, gStatus := h.doAPI(ctx, http.MethodGet, "/api/v1/projects/"+run.ProjectID+"/runs/"+run.ID, "", nil)
		if gStatus != http.StatusOK {
			h.t.Fatalf("%s getRun status=%d body=%s", outName, gStatus, gBody)
		}
		assertZeroPromptLeak(h.t, outName+"-poll", gBody)
		var gEnv struct {
			Data ozon.RunDTO `json:"data"`
		}
		_ = json.Unmarshal([]byte(gBody), &gEnv)
		run = gEnv.Data
	}
	if run.Status != domain.RunStatusCompleted || len(run.Images) == 0 || run.Images[0].AssetID == nil {
		h.t.Fatalf("%s did not complete: %+v", outName, run)
	}
	im := run.Images[0]
	if !im.RatioValid || im.Width*4 != im.Height*3 {
		h.t.Fatalf("%s invalid 3:4 asset: %+v", outName, im)
	}
	raw := h.downloadAndCheck3x4(ctx, *im.AssetID)
	if err := os.WriteFile(filepath.Join(h.outDir, outName), raw, 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.t.Logf("[refine] Saved %s (%dx%d, 3:4 exact)", outName, im.Width, im.Height)
}

func (h *liveE2EHarness) downloadAndCheck3x4(ctx context.Context, assetID string) []byte {
	h.t.Helper()
	dlBody, dlStatus := h.doAPI(ctx, http.MethodGet, "/api/v1/assets/"+assetID+"/download-url", "", nil)
	if dlStatus != http.StatusOK {
		h.t.Fatalf("download-url status=%d body=%s", dlStatus, dlBody)
	}
	var env struct {
		Data struct {
			DownloadURL string `json:"downloadUrl"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(dlBody), &env)
	resp, err := http.Get(env.Data.DownloadURL)
	if err != nil {
		h.t.Fatalf("GET presigned url: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	meta, err := ozon.InspectImage(raw)
	if err != nil || !meta.RatioValid || meta.Width*4 != meta.Height*3 {
		h.t.Fatalf("downloaded asset %s failed 3:4 check: meta=%+v err=%v", assetID, meta, err)
	}
	return raw
}

func (h *liveE2EHarness) assertLedgerInvariant(ctx context.Context, expectedRedeemed, expectedDeducted int64) {
	h.t.Helper()
	var avail, frozen, totalGen int64
	if err := h.db.Pool().QueryRow(ctx,
		`SELECT available_quota, frozen_quota, total_generated FROM users WHERE id = $1`, h.userID,
	).Scan(&avail, &frozen, &totalGen); err != nil {
		h.t.Fatal(err)
	}
	var redeemed, deducted int64
	if err := h.db.Pool().QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN change_type = 'redeem' THEN delta_available ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN change_type = 'deduct' THEN -delta_frozen ELSE 0 END), 0)
		FROM quota_ledger WHERE user_id = $1
	`, h.userID).Scan(&redeemed, &deducted); err != nil {
		h.t.Fatal(err)
	}
	if redeemed != expectedRedeemed || deducted != expectedDeducted || frozen != 0 || totalGen != expectedDeducted || redeemed-deducted-frozen != avail {
		h.t.Fatalf("ledger invariant failed: redeemed=%d deducted=%d frozen=%d avail=%d totalGen=%d",
			redeemed, deducted, frozen, avail, totalGen)
	}
	h.t.Logf("Ledger invariant verified: total_redeemed(%d) - total_deducted(%d) - frozen(%d) == available(%d)",
		redeemed, deducted, frozen, avail)
}

func (h *liveE2EHarness) doAPI(ctx context.Context, method, path, idemKey string, payload any) (string, int) {
	var bodyReader io.Reader
	if payload != nil {
		raw, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequestWithContext(ctx, method, path, bodyReader)
	req.Header.Set("Authorization", "Bearer live-e2e-tok")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idemKey != "" {
		req.Header.Set(middleware.HeaderIdempotencyKey, idemKey)
	}
	rec := httptest.NewRecorder()
	h.engine.ServeHTTP(rec, req)
	return rec.Body.String(), rec.Code
}

func (h *liveE2EHarness) dumpRecentCallLogs(ctx context.Context) {
	rows, err := h.db.Pool().Query(ctx, `
		SELECT stage, COALESCE(error_code,''), COALESCE(http_status,0), success, latency_ms
		FROM provider_call_logs ORDER BY created_at DESC LIMIT 10
	`)
	if err != nil {
		h.t.Logf("dumpRecentCallLogs query err: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var st, ec string
		var hs, lat int
		var ok bool
		if rows.Scan(&st, &ec, &hs, &ok, &lat) == nil {
			h.t.Logf("call_log stage=%s success=%v http=%d errCode=%s latency=%dms", st, ok, hs, ec, lat)
		}
	}
}

func containsCyrillic(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Cyrillic) {
			return true
		}
	}
	return false
}

func intPtr(v int) *int { return &v }

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
