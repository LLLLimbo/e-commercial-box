package ozon

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

type testLedger struct {
	mu        sync.Mutex
	available int64
	frozen    int64
	deducted  int64
	keys      map[string]bool
}

func newTestLedger(initial int64) *testLedger {
	return &testLedger{available: initial, keys: make(map[string]bool)}
}

func (l *testLedger) GetAvailableQuota(_ context.Context, _ string) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.available, nil
}

func (l *testLedger) Reserve(_ context.Context, _, _ string, amount int64, idemKey string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keys[idemKey] {
		return nil
	}
	if l.available < amount {
		return domain.ErrQuotaInsufficient(amount, l.available)
	}
	l.keys[idemKey] = true
	l.available -= amount
	l.frozen += amount
	return nil
}

func (l *testLedger) CommitAfterS3(_ context.Context, _, _, _ string, idemKey string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keys[idemKey] {
		return nil
	}
	l.keys[idemKey] = true
	l.frozen--
	l.deducted++
	return nil
}

func (l *testLedger) Release(_ context.Context, _, _ string, amount int64, idemKey, _ string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keys[idemKey] {
		return nil
	}
	l.keys[idemKey] = true
	l.frozen -= amount
	l.available += amount
	return nil
}

func setupPGAndS3(t *testing.T) (*pg.DB, storage.ObjectStorage) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	s3Ep := os.Getenv("TEST_S3_ENDPOINT")
	if dbURL == "" || s3Ep == "" {
		t.Skip("TEST_DATABASE_URL or TEST_S3_ENDPOINT not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pg.NewPool(ctx, dbURL, 6, 1, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(db.Close)

	s3Adapter, err := storage.NewS3Adapter(ctx, config.StorageConfig{
		Provider:       config.StorageProviderRustFS,
		Endpoint:       s3Ep,
		Region:         "us-east-1",
		Bucket:         "e-commercial-box",
		AccessKey:      "rustfsadmin",
		SecretKey:      "rustfsadmin",
		UsePathStyle:   true,
		PresignTTL:     15 * time.Minute,
		MaxUploadBytes: 20 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("NewS3Adapter: %v", err)
	}
	return db, s3Adapter
}

func TestOzonEndToEndPG17RustFSFailoverUncertainAnd7DayGate(t *testing.T) {
	db, s3 := setupPGAndS3(t)
	ctx := context.Background()

	userID := uuid.NewString()
	phone := "139" + uuid.NewString()[:8]
	_, err := db.Pool().Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $2, 'hash')`, userID, phone)
	if err != nil {
		t.Fatalf("insert test user: %v", err)
	}

	aesKey := []byte("0123456789abcdef0123456789abcdef")
	encKey, _ := router.EncryptAPIKey(aesKey, "sk-mock")

	// Mock LLM server (returns 429 on primary once, succeeds on backup)
	var llm429Calls, llmOKCalls atomic.Int32
	llm429Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llm429Calls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limit"}}`))
	}))
	defer llm429Srv.Close()

	llmOKSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llmOKCalls.Add(1)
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
			var reqObj struct {
				AnchorAssetID string `json:"anchorAssetId"`
			}
			_ = json.Unmarshal([]byte(usrTxt), &reqObj)
			content = mustJSON(map[string]any{
				"name": "Термокружка", "category": "drinkware", "uncertainties": []string{},
				"ozonAnalysis": map[string]any{
					"identity":   "black insulated mug",
					"references": []map[string]any{{"assetId": reqObj.AnchorAssetID, "role": "same_product", "reason": "main"}},
					"facts":      []map[string]any{{"id": "f1", "claim": "матовый корпус", "sourceId": reqObj.AnchorAssetID, "kind": "appearance"}},
					"sellingPoints": []map[string]any{
						{"id": "sp1", "category": "usage_scene", "buyerNeed": "Hot coffee on desk", "feature": "Insulated matte body", "benefit": "Keeps drink warm at work", "basis": "direct", "factIds": []string{"f1"}, "claimBoundary": "No exact hours", "priority": "high"},
					},
				},
			})
		case strings.Contains(usrTxt, "imageOrder"):
			content = mustJSON(map[string]any{
				"observedFrames":   []map[string]any{{"imageKey": "H1", "frame": map[string]any{"subject": "isolated_product", "viewpoint": "frontal", "scale": "whole_product", "action": "static", "layout": "header", "setting": "seamless_studio"}}},
				"referenceAnchors": []map[string]any{{"imageKey": "R1", "detail": "matte mug"}},
				"candidates": []map[string]any{
					{"scene": "kitchen table", "camera": "oblique", "productPlacement": "in hand", "lighting": "warm", "typography": "side", "preservedConstraints": "keep copy", "shot": map[string]any{"frame": map[string]any{"subject": "person_and_product", "viewpoint": "oblique", "scale": "use_relationship", "action": "active_use", "layout": "side_column", "setting": "indoor_space"}, "composition": "in hand", "fidelity": "matte mug", "evidenceImageKeys": []string{"R1"}}},
					{"scene": "desk", "camera": "overhead", "productPlacement": "standing", "lighting": "cool", "typography": "footer", "preservedConstraints": "keep copy", "shot": map[string]any{"frame": map[string]any{"subject": "product_in_context", "viewpoint": "overhead", "scale": "environment", "action": "static", "layout": "footer", "setting": "support_surface"}, "composition": "on desk", "fidelity": "matte mug", "evidenceImageKeys": []string{"R1"}}},
				},
			})
		case strings.Contains(sys, "商品规划模型"):
			content = mustJSON(map[string]any{
				"productName": "Термокружка", "category": "drinkware", "facts": []string{"f1"}, "missingFields": []any{},
				"sections": []map[string]any{
					{"kind": "HERO", "title": "Главная", "objective": "Nordic kitchen table usage scene with mug in hand", "buyerQuestion": "Зачем?", "copy": "Термокружка\n500 мл", "shotRole": "hero_poster", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
					{"kind": "DETAIL", "title": "Детали", "objective": "Показать крышку", "buyerQuestion": "Удобно?", "copy": "Герметичная крышка", "shotRole": "feature_benefit", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
				},
			})
		default:
			content = mustJSON(map[string]any{
				"concept": "clean studio", "palette": []string{"#FFFFFF", "#111111"}, "typography": "sans",
				"sections": []map[string]any{
					{"sectionIndex": 0, "expression": "photo", "prompt": "Hero studio shot", "textBlocks": []map[string]any{{"text": "Термокружка", "role": "headline"}}},
					{"sectionIndex": 1, "expression": "annotation", "prompt": "Lid closeup", "textBlocks": []map[string]any{{"text": "Герметично", "role": "label"}}},
				},
			})
		}
		_, _ = w.Write([]byte(mustJSON(map[string]any{
			"model":   "gpt-6-luna",
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": content}}},
		})))
	}))
	defer llmOKSrv.Close()

	// Mock Evolink Image server: first poll times out (uncertain), then reconciler polls GET only and gets completed 3:4 PNG
	img3x4 := makeTestPNG(300, 400, color.RGBA{R: 50, G: 120, B: 200, A: 255})
	var imgPostCount, imgGetCount atomic.Int32
	var slowPoll atomic.Bool
	slowPoll.Store(true)

	var evoSrv *httptest.Server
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
			imgGetCount.Add(1)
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
	defer evoSrv.Close()

	p1ID, p2ID, imgPID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, row := range []struct {
		id, pool, proto, url, model, extra string
		prio                               int
	}{
		{p1ID, "llm_vision", "openai_chat", llm429Srv.URL, "gpt-6-luna", `{}`, 1},
		{p2ID, "llm_vision", "openai_chat", llmOKSrv.URL, "gpt-6-luna", `{}`, 2},
		{imgPID, "image_gen", "evolink_tasks", evoSrv.URL, "gpt-image-2.5-flare", `{"upload_url":"` + evoSrv.URL + `/upload"}`, 1},
	} {
		_, err := db.Pool().Exec(ctx,
			`INSERT INTO ai_providers (id, name, pool_type, protocol, base_url, api_key_encrypted, model_id, extra_config, priority, weight, max_concurrency, enabled)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,100,10,true)`,
			row.id, "test-"+row.id[:6], row.pool, row.proto, row.url, encKey, row.model, row.extra, row.prio,
		)
		if err != nil {
			t.Fatalf("insert provider: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM provider_call_logs WHERE provider_id IN ($1,$2,$3)`, p1ID, p2ID, imgPID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM ai_providers WHERE id IN ($1,$2,$3)`, p1ID, p2ID, imgPID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM projects WHERE user_id = $1`, userID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	gw := router.NewGateway(router.NewPGStore(db.Pool()), aesKey, router.DefaultCircuitConfig(), &http.Client{Timeout: 80 * time.Millisecond}, nil)
	ledger := newTestLedger(0)
	svc := NewService(db, s3, gw, ledger, &http.Client{Timeout: 5 * time.Second}).WithQueueConfig(QueueConfig{
		Workers: 2, PollInterval: 20 * time.Millisecond, MaxActiveRunsPerUser: 5,
	})
	if err := svc.EnsureSeeded(ctx); err != nil {
		t.Fatalf("EnsureSeeded: %v", err)
	}
	wCtx, wCancel := context.WithCancel(context.Background())
	svc.StartQueueWorkers(wCtx)
	t.Cleanup(func() {
		wCancel()
		svc.WaitQueueWorkers(5 * time.Second)
	})

	now := time.Now().UTC()
	svc.WithNow(func() time.Time { return now })

	// 1. Create Project + Upload to RustFS + Confirm
	hCnt, dCnt := 1, 1
	proj, err := svc.CreateProject(ctx, userID, CreateProjectInput{
		Name: "Mug", OzonProduct: OzonProduct{Title: "Термокружка", SaleQuantity: "1 шт"},
		HeroCount: &hCnt, DetailCount: &dCnt, AdvancedMode: true,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	upPNG := makeTestPNG(400, 400, color.RGBA{R: 255, A: 255})
	presign, err := svc.PresignUpload(ctx, userID, proj.ID, PresignUploadInput{
		FileName: "main.png", MimeType: "image/png", FileSize: int64(len(upPNG)), Kind: "source_main",
	})
	if err != nil {
		t.Fatalf("PresignUpload: %v", err)
	}
	putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, presign.UploadURL, bytes.NewReader(upPNG))
	putReq.Header.Set("Content-Type", "image/png")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil || putResp.StatusCode >= 300 {
		t.Fatalf("RustFS presigned PUT failed: %v", err)
	}
	_ = putResp.Body.Close()
	if _, err := svc.ConfirmUpload(ctx, userID, proj.ID, ConfirmUploadInput{
		AssetID: presign.AssetID, ObjectKey: presign.ObjectKey, FileName: "main.png", MimeType: "image/png", Kind: "source_main",
	}); err != nil {
		t.Fatalf("ConfirmUpload: %v", err)
	}

	// 2. Analyze blocked at 0 quota (402 ZERO_QUOTA_BLOCKED)
	if _, err := svc.AnalyzeProject(ctx, userID, proj.ID); !domain.IsCode(err, domain.CodeZeroQuotaBlocked) {
		t.Fatalf("expected ZERO_QUOTA_BLOCKED, got %v", err)
	}
	ledger.mu.Lock()
	ledger.available = 10
	ledger.mu.Unlock()

	// Analyze succeeds (429 failover from p1 -> p2!) and enforces <=3 reanalyzes
	if _, err := svc.AnalyzeProject(ctx, userID, proj.ID); err != nil {
		t.Fatalf("initial AnalyzeProject failed: %v", err)
	}
	if llm429Calls.Load() == 0 || llmOKCalls.Load() == 0 {
		t.Fatalf("expected 429 failover from p1 to p2, got p1=%d p2=%d", llm429Calls.Load(), llmOKCalls.Load())
	}
	for i := 0; i < 3; i++ {
		if _, err := svc.AnalyzeProject(ctx, userID, proj.ID); err != nil {
			t.Fatalf("reanalyze %d failed: %v", i+1, err)
		}
	}
	if _, err := svc.AnalyzeProject(ctx, userID, proj.ID); !domain.IsCode(err, domain.CodeReanalyzeLimitExceeded) {
		t.Fatalf("expected REANALYZE_LIMIT_EXCEEDED on 4th reanalyze, got %v", err)
	}

	// 3. Advanced mode StartRun -> pauses at WAITING_PROMPTS
	run, err := svc.StartRun(ctx, userID, proj.ID, "idem-run-1")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r, _ := svc.GetRun(ctx, userID, proj.ID, run.ID)
		if r.Status == domain.RunStatusWaitingPrompts {
			run = r
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if run.Status != domain.RunStatusWaitingPrompts || len(run.Sections) != 2 {
		t.Fatalf("expected WAITING_PROMPTS with 2 sections, got status=%s secs=%d", run.Status, len(run.Sections))
	}

	// ConfirmCopy -> GENERATE runs -> slot 0 times out uncertain with evo-job-1, slot 1 succeeds
	if _, err := svc.ConfirmCopy(ctx, userID, run.ID, ConfirmCopyInput{
		Pages: []ConfirmCopyPageInput{
			{SectionID: run.Sections[0].ID, EditableCopy: "Термокружка\n1 шт"},
			{SectionID: run.Sections[1].ID, EditableCopy: "Герметично"},
		},
	}); err != nil {
		t.Fatalf("ConfirmCopy: %v", err)
	}
	deadline = time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		r, _ := svc.GetRun(ctx, userID, proj.ID, run.ID)
		if r.Status == domain.RunStatusPartial || r.Status == domain.RunStatusCompleted {
			run = r
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if run.Status != domain.RunStatusPartial || run.DeductedQuota != 1 {
		t.Fatalf("expected PARTIAL with 1 committed and 1 uncertain, got status=%s deducted=%d", run.Status, run.DeductedQuota)
	}

	// 4. Simulate expired lease + Lease Reconciler recovering evo-job-1 WITHOUT re-POSTing
	slowPoll.Store(false)
	postsBeforeReconcile := imgPostCount.Load()
	_, _ = db.Pool().Exec(ctx, `UPDATE generation_runs SET status='RUNNING', lease_until = now() - interval '5 seconds' WHERE id = $1`, run.ID)
	reconciled, err := svc.ReconcileOnce(ctx)
	if err != nil || reconciled != 1 {
		t.Fatalf("ReconcileOnce: count=%d err=%v", reconciled, err)
	}
	if imgPostCount.Load() != postsBeforeReconcile {
		t.Fatalf("reconciler MUST NOT re-POST uncertain task! before=%d after=%d", postsBeforeReconcile, imgPostCount.Load())
	}
	finalRun, _ := svc.GetRun(ctx, userID, proj.ID, run.ID)
	if finalRun.Status != domain.RunStatusCompleted || finalRun.DeductedQuota != 2 || ledger.deducted != 2 || ledger.frozen != 0 {
		t.Fatalf("expected COMPLETED with 2 deducted & 0 frozen, got run=%+v ledger=(deducted=%d frozen=%d)", finalRun, ledger.deducted, ledger.frozen)
	}

	// 4.5 Test Recompose, Repaint, ActivateVersion, and Clone (history avoidance) before 7-day expiry
	waitRunDone := func(runID string) RunDTO {
		dl := time.Now().Add(6 * time.Second)
		for time.Now().Before(dl) {
			r, gerr := svc.GetRun(ctx, userID, proj.ID, runID)
			if gerr == nil && (r.Status == domain.RunStatusCompleted || r.Status == domain.RunStatusFailed || r.Status == domain.RunStatusPartial) {
				return r
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for refine run %s", runID)
		return RunDTO{}
	}
	recompRun, err := svc.RecomposeHeroSection(ctx, userID, finalRun.Images[0].SectionID, "close up", "idem-recomp-1")
	if err != nil {
		t.Fatalf("RecomposeHeroSection: %v", err)
	}
	if res := waitRunDone(recompRun.ID); res.Status != domain.RunStatusCompleted {
		t.Fatalf("RecomposeHeroSection run failed: %+v", res)
	}
	repaintRun, err := svc.RepaintSection(ctx, userID, finalRun.Images[0].SectionID, "remove cup shadow", "idem-repaint-1")
	if err != nil {
		t.Fatalf("RepaintSection: %v", err)
	}
	if res := waitRunDone(repaintRun.ID); res.Status != domain.RunStatusCompleted {
		t.Fatalf("RepaintSection run failed: %+v", res)
	}
	if _, err := svc.ActivateSectionVersion(ctx, userID, finalRun.Images[0].SectionID, *finalRun.Images[0].AssetID); err != nil {
		t.Fatalf("ActivateSectionVersion: %v", err)
	}
	cloned, err := svc.CloneProject(ctx, userID, proj.ID)
	if err != nil || cloned.ID == proj.ID || len(cloned.Assets) == 0 {
		t.Fatalf("CloneProject failed: cloned=%+v err=%v", cloned, err)
	}
	projRow, err := svc.repo.GetProject(ctx, userID, proj.ID)
	if err != nil || projRow == nil || projRow.IdentityHash == "" {
		t.Fatalf("expected non-empty identity_hash on project row: %+v err=%v", projRow, err)
	}
	history, err := svc.repo.FindRecentCompleteStoryboards(ctx, userID, projRow.IdentityHash, 5)
	if err != nil || len(history) == 0 {
		t.Fatalf("expected identity_hash history storyboard, got len=%d err=%v", len(history), err)
	}

	// 5. Verify 7-day read-only gate & 410 asset expiry
	svc.WithNow(func() time.Time { return now.Add(8 * 24 * time.Hour) })
	if _, err := svc.AnalyzeProject(ctx, userID, proj.ID); !domain.IsCode(err, domain.CodeProjectReadonlyExpired) {
		t.Fatalf("expected PROJECT_READONLY_EXPIRED on Analyze after 7d, got %v", err)
	}
	if _, err := svc.CloneProject(ctx, userID, proj.ID); !domain.IsCode(err, domain.CodeProjectReadonlyExpired) {
		t.Fatalf("expected PROJECT_READONLY_EXPIRED on Clone after 7d, got %v", err)
	}
	if _, err := svc.ReplaySection(ctx, userID, finalRun.Images[0].SectionID, "idem-replay-expired"); !domain.IsCode(err, domain.CodeProjectReadonlyExpired) {
		t.Fatalf("expected PROJECT_READONLY_EXPIRED on Replay after 7d, got %v", err)
	}
	if _, err := svc.GetAssetDownloadURL(ctx, userID, *finalRun.Images[0].AssetID); !domain.IsCode(err, domain.CodeAssetExpiredFromCloud) {
		t.Fatalf("expected ASSET_EXPIRED_FROM_CLOUD after 7d, got %v", err)
	}
	_ = base64.StdEncoding
}

func TestV14RepairLoopTriggeredOnceAndRecordsResidualWarnings(t *testing.T) {
	db, s3 := setupPGAndS3(t)
	ctx := context.Background()

	userID := uuid.NewString()
	_, err := db.Pool().Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $2, 'hash')`, userID, "137"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("insert test user: %v", err)
	}
	aesKey := []byte("0123456789abcdef0123456789abcdef")
	encKey, _ := router.EncryptAPIKey(aesKey, "sk-mock")

	var planCalls, planRepairCalls, dirCalls, dirRepairCalls atomic.Int32
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msgs, _ := body["messages"].([]any)
		sys, _ := msgs[0].(map[string]any)["content"].(string)
		usr, _ := msgs[1].(map[string]any)["content"].([]any)
		usrTxt, _ := usr[0].(map[string]any)["text"].(string)

		var content string
		switch {
		case strings.Contains(usrTxt, "anchorAssetId"):
			var reqObj struct{ AnchorAssetID string `json:"anchorAssetId"` }
			_ = json.Unmarshal([]byte(usrTxt), &reqObj)
			content = mustJSON(map[string]any{
				"name": "Кружка", "category": "drinkware", "uncertainties": []string{},
				"ozonAnalysis": map[string]any{
					"identity":      "mug",
					"references":    []map[string]any{{"assetId": reqObj.AnchorAssetID, "role": "same_product", "reason": "main"}},
					"facts":         []map[string]any{{"id": "f1", "claim": "матовый корпус", "sourceId": reqObj.AnchorAssetID, "kind": "appearance"}},
					"sellingPoints": []map[string]any{{"id": "sp1", "category": "usage_scene", "buyerNeed": "N", "feature": "F", "benefit": "B", "basis": "direct", "factIds": []string{"f1"}, "claimBoundary": "C", "priority": "high"}},
				},
			})
		case strings.Contains(usrTxt, "Fix all v14 plan validation issues"):
			planRepairCalls.Add(1)
			// Return repaired hero_poster, but leave 1 residual warning (still missing usage scene cue)
			content = mustJSON(map[string]any{
				"productName": "Кружка", "category": "drinkware", "facts": []string{"f1"}, "missingFields": []any{},
				"sections": []map[string]any{
					{"kind": "HERO", "title": "Главная", "objective": "Показать кружку крупно", "buyerQuestion": "Зачем?", "copy": "Кружка", "shotRole": "hero_poster", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
				},
			})
		case strings.Contains(sys, "商品规划模型"):
			planCalls.Add(1)
			// Deliberately wrong shotRole to trigger PLAN_REPAIR once
			content = mustJSON(map[string]any{
				"productName": "Кружка", "category": "drinkware", "facts": []string{"f1"}, "missingFields": []any{},
				"sections": []map[string]any{
					{"kind": "HERO", "title": "Главная", "objective": "白底静物", "buyerQuestion": "Зачем?", "copy": "Кружка", "shotRole": "detail_closeup", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
				},
			})
		case strings.Contains(usrTxt, "Fix all v14 storyboard direction issues"):
			dirRepairCalls.Add(1)
			content = mustJSON(map[string]any{
				"concept": "nordic", "palette": []string{"#FFF"}, "typography": "sans",
				"sections": []map[string]any{
					{"sectionIndex": 0, "expression": "photo", "prompt": "Nordic kitchen scene", "textBlocks": []map[string]any{{"text": "Кружка", "role": "headline"}}},
				},
			})
		default:
			dirCalls.Add(1)
			// Deliberately >3 hero textBlocks to trigger ART_DIRECTION_REPAIR once
			content = mustJSON(map[string]any{
				"concept": "nordic", "palette": []string{"#FFF"}, "typography": "sans",
				"sections": []map[string]any{
					{"sectionIndex": 0, "expression": "photo", "prompt": "Nordic kitchen scene", "textBlocks": []map[string]any{{"text": "1"}, {"text": "2"}, {"text": "3"}, {"text": "4"}}},
				},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(mustJSON(map[string]any{
			"model": "gpt-6-luna", "choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": content}}},
		})))
	}))
	defer llmSrv.Close()

	llmID := uuid.NewString()
	_, _ = db.Pool().Exec(ctx, `INSERT INTO ai_providers (id,name,pool_type,protocol,base_url,api_key_encrypted,model_id,priority,weight,max_concurrency,enabled) VALUES ($1,'llm-rep','llm_vision','openai_chat',$2,$3,'gpt-6-luna',1,100,10,true)`, llmID, llmSrv.URL, encKey)
	t.Cleanup(func() {
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM provider_call_logs WHERE provider_id=$1`, llmID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM ai_providers WHERE id=$1`, llmID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM projects WHERE user_id=$1`, userID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
	})

	gw := router.NewGateway(router.NewPGStore(db.Pool()), aesKey, router.DefaultCircuitConfig(), http.DefaultClient, nil)
	svc := NewService(db, s3, gw, newTestLedger(10), http.DefaultClient)
	_ = svc.EnsureSeeded(ctx)

	heroCnt, detailCnt := 1, 0
	proj, err := svc.CreateProject(ctx, userID, CreateProjectInput{
		Name: "Mug V14", OzonProduct: OzonProduct{Title: "Кружка", SaleQuantity: "1 шт"},
		HeroCount: &heroCnt, DetailCount: &detailCnt, AdvancedMode: true,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	upPNG := makeTestPNG(400, 400, color.RGBA{R: 255, A: 255})
	presign, err := svc.PresignUpload(ctx, userID, proj.ID, PresignUploadInput{
		FileName: "main.png", MimeType: "image/png", FileSize: int64(len(upPNG)), Kind: "source_main",
	})
	if err != nil {
		t.Fatalf("PresignUpload: %v", err)
	}
	putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, presign.UploadURL, bytes.NewReader(upPNG))
	putReq.Header.Set("Content-Type", "image/png")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil || putResp.StatusCode >= 300 {
		t.Fatalf("RustFS presigned PUT failed: %v", err)
	}
	_ = putResp.Body.Close()
	if _, err := svc.ConfirmUpload(ctx, userID, proj.ID, ConfirmUploadInput{
		AssetID: presign.AssetID, ObjectKey: presign.ObjectKey, FileName: "main.png", MimeType: "image/png", Kind: "source_main",
	}); err != nil {
		t.Fatalf("ConfirmUpload: %v", err)
	}

	run, err := svc.StartRun(ctx, userID, proj.ID, "idem-v14-repair-"+uuid.NewString())
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	svc.processNextQueuedRun(ctx)
	gotRun, err := svc.GetRun(ctx, userID, proj.ID, run.ID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if planCalls.Load() != 1 || planRepairCalls.Load() != 1 || dirCalls.Load() != 1 || dirRepairCalls.Load() != 1 {
		t.Fatalf("expected single repair attempt each, got plan=%d/%d dir=%d/%d", planCalls.Load(), planRepairCalls.Load(), dirCalls.Load(), dirRepairCalls.Load())
	}
	if gotRun.Status != domain.RunStatusWaitingPrompts || len(gotRun.ContentWarnings) == 0 {
		t.Fatalf("expected WAITING_PROMPTS with residual ContentWarnings, got status=%s warnings=%v", gotRun.Status, gotRun.ContentWarnings)
	}
}
