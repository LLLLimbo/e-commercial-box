package ozon

import (
	"bytes"
	"context"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/router"
)

func TestQueuePriorityFIFOOrderingAndPosition(t *testing.T) {
	db, s3 := setupPGAndS3(t)
	ctx := context.Background()

	userID := uuid.NewString()
	_, err := db.Pool().Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $2, 'hash')`, userID, "138"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("insert test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM projects WHERE user_id = $1`, userID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	aesKey := []byte("0123456789abcdef0123456789abcdef")
	gw := router.NewGateway(router.NewPGStore(db.Pool()), aesKey, router.DefaultCircuitConfig(), http.DefaultClient, nil)
	svc := NewService(db, s3, gw, newTestLedger(20), http.DefaultClient)

	hCnt, dCnt := 1, 0
	proj, err := svc.CreateProject(ctx, userID, CreateProjectInput{
		Name: "Queue Order Proj", OzonProduct: OzonProduct{Title: "Bottle", SaleQuantity: "1 шт"},
		HeroCount: &hCnt, DetailCount: &dCnt,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	baseTime := time.Now().UTC().Add(-time.Minute)
	createRun := func(id string, runType domain.RunType, prio int, offset time.Duration) RunRow {
		ts := baseTime.Add(offset)
		r := RunRow{
			ID: id, ProjectID: proj.ID, UserID: userID, IdempotencyKey: "qtest-" + id,
			RunType: runType, Priority: prio, Status: domain.RunStatusPending, Stage: "QUEUED",
			RuleVersion: OzonRuleVersion, ReservedQuota: 1,
			Checkpoint: RunCheckpoint{WorkflowVersion: 4}, CreatedAt: ts, UpdatedAt: ts,
		}
		if err := svc.repo.CreateRun(ctx, r); err != nil {
			t.Fatalf("CreateRun %s: %v", id, err)
		}
		return r
	}

	rCreate1 := createRun(uuid.NewString(), domain.RunTypeCreate, RunPriorityNormal, 1*time.Second)
	rCreate2 := createRun(uuid.NewString(), domain.RunTypeCreate, RunPriorityNormal, 2*time.Second)
	rRepaint1 := createRun(uuid.NewString(), domain.RunTypeRepaint, RunPriorityHigh, 3*time.Second)
	rRecomp2 := createRun(uuid.NewString(), domain.RunTypeRecompose, RunPriorityHigh, 4*time.Second)

	// Reconciler must NOT expire queued PENDING runs with lease_until IS NULL.
	if _, err := svc.ReconcileOnce(ctx); err != nil {
		t.Fatalf("ReconcileOnce: %v", err)
	}
	for _, id := range []string{rCreate1.ID, rCreate2.ID, rRepaint1.ID, rRecomp2.ID} {
		got, gerr := svc.repo.GetRunByID(ctx, userID, id)
		if gerr != nil || got == nil || got.Status != domain.RunStatusPending || got.LeaseToken != nil {
			t.Fatalf("queued run %s should stay PENDING after ReconcileOnce, got %+v err=%v", id, got, gerr)
		}
	}

	if pos, err := svc.repo.GetQueuePosition(ctx, rRepaint1); err != nil || pos != 1 {
		t.Fatalf("expected rRepaint1 pos=1, got %d err=%v", pos, err)
	}
	if pos, err := svc.repo.GetQueuePosition(ctx, rRecomp2); err != nil || pos != 2 {
		t.Fatalf("expected rRecomp2 pos=2, got %d err=%v", pos, err)
	}
	if pos, err := svc.repo.GetQueuePosition(ctx, rCreate1); err != nil || pos != 3 {
		t.Fatalf("expected rCreate1 pos=3, got %d err=%v", pos, err)
	}
	if pos, err := svc.repo.GetQueuePosition(ctx, rCreate2); err != nil || pos != 4 {
		t.Fatalf("expected rCreate2 pos=4, got %d err=%v", pos, err)
	}

	expectedOrder := []string{rRepaint1.ID, rRecomp2.ID, rCreate1.ID, rCreate2.ID}
	for i, wantID := range expectedOrder {
		claimed, err := svc.repo.ClaimNextPendingRun(ctx, uuid.NewString(), time.Now().UTC().Add(time.Minute))
		if err != nil || claimed == nil {
			t.Fatalf("ClaimNextPendingRun[%d]: claimed=%+v err=%v", i, claimed, err)
		}
		if claimed.ID != wantID {
			t.Fatalf("ClaimNextPendingRun[%d] got %s, want %s", i, claimed.ID, wantID)
		}
	}
}

func TestAsyncRefineConcurrencyLimitsAndBoundedWorkers(t *testing.T) {
	db, s3 := setupPGAndS3(t)
	ctx := context.Background()

	userID := uuid.NewString()
	_, err := db.Pool().Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $2, 'hash')`, userID, "138"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	aesKey := []byte("0123456789abcdef0123456789abcdef")
	encKey, _ := router.EncryptAPIKey(aesKey, "sk-qtest")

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
			var reqObj struct {
				AnchorAssetID string `json:"anchorAssetId"`
			}
			_ = json.Unmarshal([]byte(usrTxt), &reqObj)
			content = mustJSON(map[string]any{
				"name": "Bottle", "category": "drinkware", "uncertainties": []string{},
				"ozonAnalysis": map[string]any{
					"identity":   "insulated bottle",
					"references": []map[string]any{{"assetId": reqObj.AnchorAssetID, "role": "same_product", "reason": "main"}},
					"facts":      []map[string]any{{"id": "f1", "claim": "нержавеющая сталь", "sourceId": reqObj.AnchorAssetID, "kind": "appearance"}},
					"sellingPoints": []map[string]any{
						{"id": "sp1", "category": "usage_scene", "buyerNeed": "Hydration", "feature": "Steel body", "benefit": "Durable daily bottle", "basis": "direct", "factIds": []string{"f1"}, "claimBoundary": "None", "priority": "high"},
					},
				},
			})
		case strings.Contains(usrTxt, "imageOrder"):
			content = mustJSON(map[string]any{
				"observedFrames":   []map[string]any{{"imageKey": "H1", "frame": map[string]any{"subject": "isolated_product", "viewpoint": "frontal", "scale": "whole_product", "action": "static", "layout": "header", "setting": "seamless_studio"}}},
				"referenceAnchors": []map[string]any{{"imageKey": "R1", "detail": "bottle"}},
				"candidates": []map[string]any{
					{"scene": "kitchen", "camera": "oblique", "productPlacement": "in hand", "lighting": "warm", "typography": "side", "preservedConstraints": "keep copy", "shot": map[string]any{"frame": map[string]any{"subject": "person_and_product", "viewpoint": "oblique", "scale": "use_relationship", "action": "active_use", "layout": "side_column", "setting": "indoor_space"}, "composition": "in hand", "fidelity": "bottle", "evidenceImageKeys": []string{"R1"}}},
					{"scene": "desk", "camera": "overhead", "productPlacement": "standing", "lighting": "cool", "typography": "footer", "preservedConstraints": "keep copy", "shot": map[string]any{"frame": map[string]any{"subject": "product_in_context", "viewpoint": "overhead", "scale": "environment", "action": "static", "layout": "footer", "setting": "support_surface"}, "composition": "on desk", "fidelity": "bottle", "evidenceImageKeys": []string{"R1"}}},
				},
			})
		case strings.Contains(sys, "商品规划模型"):
			content = mustJSON(map[string]any{
				"productName": "Bottle", "category": "drinkware", "facts": []string{"f1"}, "missingFields": []any{},
				"sections": []map[string]any{
					{"kind": "HERO", "title": "Main", "objective": "Nordic kitchen table usage scene", "buyerQuestion": "Q", "copy": "Бутылка 1 шт.", "shotRole": "hero_poster", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
					{"kind": "DETAIL", "title": "Detail 1", "objective": "Obj", "buyerQuestion": "Q", "copy": "Сталь", "shotRole": "feature_benefit", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
					{"kind": "DETAIL", "title": "Detail 2", "objective": "Obj", "buyerQuestion": "Q", "copy": "Крышка", "shotRole": "spec_and_contents", "sellingPointIds": []string{"sp1"}, "factIds": []string{"f1"}, "referenceAssetIds": []string{}},
				},
			})
		default:
			content = mustJSON(map[string]any{
				"concept": "studio", "palette": []string{"#FFF"}, "typography": "sans",
				"sections": []map[string]any{
					{"sectionIndex": 0, "expression": "photo", "prompt": "Hero", "textBlocks": []map[string]any{{"text": "Бутылка", "role": "headline"}}},
					{"sectionIndex": 1, "expression": "photo", "prompt": "D1", "textBlocks": []map[string]any{{"text": "Сталь", "role": "label"}}},
					{"sectionIndex": 2, "expression": "photo", "prompt": "D2", "textBlocks": []map[string]any{{"text": "Крышка", "role": "label"}}},
				},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(mustJSON(map[string]any{
			"model":   "gpt-6-luna",
			"choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": content}}},
		})))
	}))
	defer llmSrv.Close()

	img3x4 := makeTestPNG(300, 400, color.RGBA{R: 30, G: 90, B: 180, A: 255})
	var inFlightImg, maxInFlightImg atomic.Int32
	var evoSrv *httptest.Server
	evoSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/upload":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"data":{"file_url":"https://cdn.local/ref.png"}}`))
		case r.URL.Path == "/v1/images/generations":
			cur := inFlightImg.Add(1)
			for {
				prev := maxInFlightImg.Load()
				if cur <= prev || maxInFlightImg.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(60 * time.Millisecond)
			inFlightImg.Add(-1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"evo-q-1"}`))
		case strings.HasPrefix(r.URL.Path, "/v1/tasks/"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"evo-q-1","status":"completed","results":["` + evoSrv.URL + `/img.png"]}`))
		case r.URL.Path == "/img.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(img3x4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer evoSrv.Close()

	llmID, imgID := uuid.NewString(), uuid.NewString()
	_, _ = db.Pool().Exec(ctx, `INSERT INTO ai_providers (id,name,pool_type,protocol,base_url,api_key_encrypted,model_id,priority,weight,max_concurrency,enabled) VALUES ($1,'llm','llm_vision','openai_chat',$2,$3,'gpt-6-luna',1,100,10,true)`, llmID, llmSrv.URL, encKey)
	_, _ = db.Pool().Exec(ctx, `INSERT INTO ai_providers (id,name,pool_type,protocol,base_url,api_key_encrypted,model_id,extra_config,priority,weight,max_concurrency,enabled) VALUES ($1,'img','image_gen','evolink_tasks',$2,$3,'gpt-image-2.5-flare',$4::jsonb,1,100,10,true)`, imgID, evoSrv.URL, encKey, `{"upload_url":"`+evoSrv.URL+`/upload"}`)
	t.Cleanup(func() {
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM provider_call_logs WHERE provider_id IN ($1,$2)`, llmID, imgID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM ai_providers WHERE id IN ($1,$2)`, llmID, imgID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM projects WHERE user_id = $1`, userID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	gw := router.NewGateway(router.NewPGStore(db.Pool()), aesKey, router.DefaultCircuitConfig(), http.DefaultClient, nil)
	ledger := newTestLedger(20)
	// Use Workers=2 to verify bounded concurrency across simultaneous refine runs.
	svc := NewService(db, s3, gw, ledger, http.DefaultClient).WithQueueConfig(QueueConfig{
		Workers: 2, PollInterval: 20 * time.Millisecond, MaxActiveRunsPerUser: 5,
	})
	_ = svc.EnsureSeeded(ctx)

	wCtx, wCancel := context.WithCancel(context.Background())
	svc.StartQueueWorkers(wCtx)
	t.Cleanup(func() {
		wCancel()
		svc.WaitQueueWorkers(5 * time.Second)
	})

	hCnt, dCnt := 1, 2
	proj, err := svc.CreateProject(ctx, userID, CreateProjectInput{
		Name: "Async Refine Proj", OzonProduct: OzonProduct{Title: "Bottle", SaleQuantity: "1 шт"},
		HeroCount: &hCnt, DetailCount: &dCnt,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	upPNG := makeTestPNG(400, 400, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	pre, err := svc.PresignUpload(ctx, userID, proj.ID, PresignUploadInput{
		FileName: "main.png", MimeType: "image/png", FileSize: int64(len(upPNG)), Kind: "source_main",
	})
	if err != nil {
		t.Fatalf("PresignUpload: %v", err)
	}
	putReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, pre.UploadURL, bytes.NewReader(upPNG))
	putReq.Header.Set("Content-Type", "image/png")
	resp, err := http.DefaultClient.Do(putReq)
	if err != nil || resp.StatusCode >= 300 {
		t.Fatalf("PUT failed: %v", err)
	}
	_ = resp.Body.Close()
	if _, err := svc.ConfirmUpload(ctx, userID, proj.ID, ConfirmUploadInput{
		AssetID: pre.AssetID, ObjectKey: pre.ObjectKey, FileName: "main.png", MimeType: "image/png", Kind: "source_main",
	}); err != nil {
		t.Fatalf("ConfirmUpload: %v", err)
	}

	initRun, err := svc.StartRun(ctx, userID, proj.ID, "idem-init-q")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	waitSettled := func(runID string) RunDTO {
		dl := time.Now().Add(8 * time.Second)
		for time.Now().Before(dl) {
			r, _ := svc.GetRun(ctx, userID, proj.ID, runID)
			if r.Status == domain.RunStatusCompleted || r.Status == domain.RunStatusFailed {
				return r
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for run %s", runID)
		return RunDTO{}
	}
	settled := waitSettled(initRun.ID)
	if settled.Status != domain.RunStatusCompleted || len(settled.Images) != 3 {
		t.Fatalf("expected 3 completed images, got %+v", settled)
	}

	// Reset peak counter and enqueue 3 different sections concurrently (Workers=2).
	maxInFlightImg.Store(0)
	r1, err := svc.RepaintSection(ctx, userID, settled.Images[0].SectionID, "brighter", "idem-ref-1")
	if err != nil {
		t.Fatalf("RepaintSection: %v", err)
	}
	if r1.Status != domain.RunStatusPending || r1.TargetSectionID == nil || *r1.TargetSectionID != settled.Images[0].SectionID {
		t.Fatalf("expected immediate PENDING RunDTO for repaint, got %+v", r1)
	}
	// Duplicate refine on the exact same section must return 409 Conflict.
	if _, err := svc.ReplaySection(ctx, userID, settled.Images[0].SectionID, "idem-dup-sec"); !domain.IsCode(err, domain.CodeConflict) {
		t.Fatalf("expected CodeConflict for duplicate section refine, got %v", err)
	}

	r2, err := svc.ReplaySection(ctx, userID, settled.Images[1].SectionID, "idem-ref-2")
	if err != nil {
		t.Fatalf("ReplaySection sec1: %v", err)
	}
	r3, err := svc.ReplaySection(ctx, userID, settled.Images[2].SectionID, "idem-ref-3")
	if err != nil {
		t.Fatalf("ReplaySection sec2: %v", err)
	}

	for _, id := range []string{r1.ID, r2.ID, r3.ID} {
		done := waitSettled(id)
		if done.Status != domain.RunStatusCompleted {
			t.Fatalf("refine run %s did not complete: %+v", id, done)
		}
	}
	if peak := maxInFlightImg.Load(); peak > 2 {
		t.Fatalf("expected max concurrent image calls <= 2 (Workers=2), got %d", peak)
	}

	// Verify per-user active run cap (MaxActiveRunsPerUser = 5) across projects.
	proj2, err := svc.CreateProject(ctx, userID, CreateProjectInput{
		Name: "Quota Cap Proj", OzonProduct: OzonProduct{Title: "Bottle2", SaleQuantity: "1 шт"},
		HeroCount: &hCnt, DetailCount: &dCnt,
	})
	if err != nil {
		t.Fatalf("CreateProject 2: %v", err)
	}
	for i := 0; i < 5; i++ {
		ts := time.Now().UTC()
		if err := svc.repo.CreateRun(ctx, RunRow{
			ID: uuid.NewString(), ProjectID: proj2.ID, UserID: userID, IdempotencyKey: "cap-" + uuid.NewString(),
			RunType: domain.RunTypeCreate, Status: domain.RunStatusWaitingInput, Stage: "WAITING_INPUT",
			RuleVersion: OzonRuleVersion, ReservedQuota: 1, Checkpoint: RunCheckpoint{WorkflowVersion: 4},
			CreatedAt: ts, UpdatedAt: ts,
		}); err != nil {
			t.Fatalf("seed active run %d: %v", i, err)
		}
	}
	if _, err := svc.StartRun(ctx, userID, proj2.ID, "idem-over-cap"); !domain.IsCode(err, domain.CodeConflict) {
		t.Fatalf("expected CodeConflict when exceeding MaxActiveRunsPerUser=5, got %v", err)
	}
}
