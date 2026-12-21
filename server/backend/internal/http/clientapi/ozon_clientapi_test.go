package clientapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/secretbox"
	"e-commercial-box/server/backend/internal/service/ozon"
	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

type staticVerifier struct{ userID string }

func (v staticVerifier) VerifyAccessToken(_ context.Context, _ string) (middleware.UserClaims, error) {
	return middleware.UserClaims{UserID: v.userID, SessionID: "s1", DeviceID: "d1", Platform: domain.PlatformWindows}, nil
}

type mockLedger struct{ avail int64 }

func (l *mockLedger) GetAvailableQuota(_ context.Context, _ string) (int64, error) {
	return l.avail, nil
}
func (l *mockLedger) Reserve(_ context.Context, _, _ string, amt int64, _ string) error {
	l.avail -= amt
	return nil
}
func (l *mockLedger) CommitAfterS3(_ context.Context, _, _, _, _ string) error { return nil }
func (l *mockLedger) Release(_ context.Context, _, _ string, amt int64, _, _ string) error {
	l.avail += amt
	return nil
}

func makePNGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 80, B: 160, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func assertZeroPromptLeak(t *testing.T, label string, body string) {
	t.Helper()
	forbidden := []string{
		"OZON 商品事实规则",
		"OZON 事实硬底线",
		"Rule V14",
		"SECRET_GROUNDING_MARKER",
		"SECRET_DIRECTION_MARKER",
		"SECRET_IMAGE_MARKER",
		"PRODUCT FACTS AND OUTPUT BOUNDARIES",
		"dispatchedPrompt",
		"storyboardPrompt",
		"frozenRules",
		"Exact copy below",
	}
	for _, kw := range forbidden {
		if strings.Contains(body, kw) {
			t.Fatalf("PROMPT LEAK DETECTED in %s: found %q in payload:\n%s", label, kw, body)
		}
	}
}

func newOzonClientFixture(t *testing.T) (*gin.Engine, *ozon.Service, string, []byte) {
	t.Helper()
	db, s3 := openClientTestDeps(t)
	t.Cleanup(db.Close)
	if s3 == nil {
		t.Skip("TEST_S3_ENDPOINT not set")
	}
	ctx := t.Context()
	userID := uuid.NewString()
	_, _ = db.Pool().Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $2, 'h')`, userID, "138"+uuid.NewString()[:8])

	t.Cleanup(func() {
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM projects WHERE user_id=$1`, userID)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID)
	})

	svc, imgBytes := startOzonFixture(t, db, s3, &mockLedger{avail: 10})
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	authMW := middleware.JWTAuth(staticVerifier{userID: userID})
	NewProjectHandler(svc, nil).RegisterRoutes(v1, authMW)
	NewOzonHandler(svc, nil).RegisterRoutes(v1, authMW)

	return r, svc, userID, imgBytes
}

func startOzonFixture(t *testing.T, db *pg.DB, s3 storage.ObjectStorage, ledger ozon.QuotaLedger) (*ozon.Service, []byte) {
	t.Helper()
	ctx := t.Context()
	aesKey := []byte("0123456789abcdef0123456789abcdef")
	encKey, _ := secretbox.Encrypt(aesKey, "sk")
	imgBytes := makePNGBytes(300, 400)
	var evoSrv *httptest.Server
	evoSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			msgs, _ := body["messages"].([]any)
			sys, _ := msgs[0].(map[string]any)["content"].(string)
			usr, _ := msgs[1].(map[string]any)["content"].([]any)
			usrTxt, _ := usr[0].(map[string]any)["text"].(string)
			var content string
			if strings.Contains(usrTxt, "anchorAssetId") {
				var reqObj struct {
					AnchorAssetID string `json:"anchorAssetId"`
				}
				_ = json.Unmarshal([]byte(usrTxt), &reqObj)
				content = `{"name":"Bottle","category":"bottle","uncertainties":[],"ozonAnalysis":{"identity":"glass bottle","references":[{"assetId":"` + reqObj.AnchorAssetID + `","role":"same_product","reason":"ok"}],"facts":[{"id":"f1","claim":"прозрачное стекло","sourceId":"` + reqObj.AnchorAssetID + `","kind":"material"}],"sellingPoints":[{"id":"sp1","category":"usage_scene","buyerNeed":"Daily hydration","feature":"Glass body","benefit":"Pure taste","basis":"direct","factIds":["f1"],"claimBoundary":"None","priority":"high"}]}}`
			} else if strings.Contains(sys, "商品规划模型") {
				content = `{"productName":"Bottle","category":"bottle","facts":["f1"],"missingFields":[],"sections":[{"kind":"HERO","title":"Главная","objective":"Nordic kitchen table usage scene","buyerQuestion":"Зачем?","copy":"Бутылка 1 шт.","shotRole":"hero_poster","sellingPointIds":["sp1"],"factIds":["f1"],"referenceAssetIds":[]}]}`
			} else {
				content = `{"concept":"minimal","palette":["#FFF","#000"],"typography":"sans","sections":[{"sectionIndex":0,"expression":"photo","prompt":"SECRET_DIRECTION_MARKER studio shot","textBlocks":[{"text":"Бутылка 1 шт.","role":"headline"}]}]}`
			}
			content = fixtureSections(usrTxt, content)
			b, _ := json.Marshal(map[string]any{"model": "gpt-6-luna", "choices": []map[string]any{{"finish_reason": "stop", "message": map[string]any{"content": content}}}})
			_, _ = w.Write(b)
		case r.URL.Path == "/v1/images/generations":
			_, _ = w.Write([]byte(`{"id":"t1"}`))
		case r.URL.Path == "/v1/tasks/t1":
			_, _ = w.Write([]byte(`{"id":"t1","status":"completed","results":["` + evoSrv.URL + `/out.png"]}`))
		case r.URL.Path == "/upload":
			_, _ = w.Write([]byte(`{"success":true,"data":{"file_url":"https://cdn/r.png"}}`))
		case r.URL.Path == "/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(imgBytes)
		}
	}))
	t.Cleanup(evoSrv.Close)

	llmID, imgID := uuid.NewString(), uuid.NewString()
	_, _ = db.Pool().Exec(ctx, `INSERT INTO ai_providers (id,name,pool_type,protocol,base_url,api_key_encrypted,model_id,priority,weight,max_concurrency,enabled) VALUES ($1,'llm','llm_vision','openai_chat',$2,$3,'gpt-6-luna',1,100,5,true)`, llmID, evoSrv.URL, encKey)
	_, _ = db.Pool().Exec(ctx, `INSERT INTO ai_providers (id,name,pool_type,protocol,base_url,api_key_encrypted,model_id,extra_config,priority,weight,max_concurrency,enabled) VALUES ($1,'img','image_gen','evolink_tasks',$2,$3,'gpt-image-2.5-flare',$4::jsonb,1,100,5,true)`, imgID, evoSrv.URL, encKey, `{"upload_url":"`+evoSrv.URL+`/upload"}`)
	gw := router.NewGateway(router.NewPGStore(db.Pool()), aesKey, router.DefaultCircuitConfig(), http.DefaultClient, nil)
	svc := ozon.NewService(db, s3, gw, ledger, http.DefaultClient).WithQueueConfig(ozon.QueueConfig{
		Workers: 2, PollInterval: 20 * time.Millisecond, MaxActiveRunsPerUser: 5,
	})
	_ = svc.EnsureSeeded(ctx)
	wCtx, wCancel := context.WithCancel(context.Background())
	svc.StartQueueWorkers(wCtx)
	t.Cleanup(func() {
		wCancel()
		svc.WaitQueueWorkers(5 * time.Second)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM ai_providers WHERE id IN ($1,$2)`, llmID, imgID)
	})
	return svc, imgBytes
}

func TestClientAPIZeroPromptLeakAnd7DayGate(t *testing.T) {
	r, svc, userID, imgBytes := newOzonClientFixture(t)
	ctx := t.Context()
	doReq := func(method, path, body, idem string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("Content-Type", "application/json")
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	// Create Project + Upload + Confirm
	cw := doReq("POST", "/projects", `{"name":"Bottle","ozonProduct":{"title":"Bottle","saleQuantity":"1 шт"},"heroCount":1,"detailCount":0,"advancedMode":true}`, "")
	if cw.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", cw.Code, cw.Body.String())
	}
	assertZeroPromptLeak(t, "POST /projects", cw.Body.String())
	var createEnv struct {
		Data ozon.ProjectDetail `json:"data"`
	}
	_ = json.Unmarshal(cw.Body.Bytes(), &createEnv)
	pid := createEnv.Data.ID

	pw := doReq("POST", "/projects/"+pid+"/assets/presign-upload", `{"fileName":"a.png","mimeType":"image/png","fileSize":`+jsonNum(len(imgBytes))+`,"kind":"source_main"}`, "")
	var preEnv struct {
		Data ozon.PresignUploadOutput `json:"data"`
	}
	_ = json.Unmarshal(pw.Body.Bytes(), &preEnv)
	putReq, _ := http.NewRequest(http.MethodPut, preEnv.Data.UploadURL, bytes.NewReader(imgBytes))
	putReq.Header.Set("Content-Type", "image/png")
	_, _ = http.DefaultClient.Do(putReq)
	confW := doReq("POST", "/projects/"+pid+"/assets/confirm", `{"assetId":"`+preEnv.Data.AssetID+`","objectKey":"`+preEnv.Data.ObjectKey+`","fileName":"a.png","mimeType":"image/png","kind":"source_main"}`, "")
	if confW.Code != http.StatusCreated {
		t.Fatalf("confirm asset: %d %s", confW.Code, confW.Body.String())
	}

	// Start Run -> wait WAITING_PROMPTS -> check GET /projects/:id & GET /runs/:id zero leak
	rw := doReq("POST", "/projects/"+pid+"/runs", `{}`, "idem-http-"+uuid.NewString())
	if rw.Code != http.StatusCreated {
		_, directErr := svc.StartRun(ctx, userID, pid, "idem-http-diag-"+uuid.NewString())
		t.Fatalf("start run: %d %s (directErr=%v)", rw.Code, rw.Body.String(), directErr)
	}
	assertZeroPromptLeak(t, "POST /runs", rw.Body.String())
	var runEnv struct {
		Data ozon.RunDTO `json:"data"`
	}
	_ = json.Unmarshal(rw.Body.Bytes(), &runEnv)
	runID := runEnv.Data.ID

	var secID string
	for i := 0; i < 60; i++ {
		gwResp := doReq("GET", "/projects/"+pid+"/runs/"+runID, "", "")
		assertZeroPromptLeak(t, "GET /runs/:id", gwResp.Body.String())
		_ = json.Unmarshal(gwResp.Body.Bytes(), &runEnv)
		if runEnv.Data.Status == domain.RunStatusWaitingPrompts {
			secID = runEnv.Data.Sections[0].ID
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if secID == "" {
		t.Fatalf("did not reach WAITING_PROMPTS, last=%+v", runEnv.Data)
	}

	// Confirm copy -> complete -> scan GET /projects/:id and GET /runs/:id
	ccw := doReq("POST", "/runs/"+runID+"/confirm-copy", `{"pages":[{"sectionId":"`+secID+`","editableCopy":"Бутылка 1 шт.","userOverrideNote":"bright"}]}`, "")
	if ccw.Code != http.StatusOK {
		t.Fatalf("confirm-copy: %d %s", ccw.Code, ccw.Body.String())
	}
	assertZeroPromptLeak(t, "POST /confirm-copy", ccw.Body.String())

	for i := 0; i < 80; i++ {
		gwResp := doReq("GET", "/projects/"+pid+"/runs/"+runID, "", "")
		assertZeroPromptLeak(t, "GET /runs/:id completed", gwResp.Body.String())
		_ = json.Unmarshal(gwResp.Body.Bytes(), &runEnv)
		if runEnv.Data.Status == domain.RunStatusCompleted {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if runEnv.Data.Status != domain.RunStatusCompleted {
		t.Fatalf("expected COMPLETED, got %+v", runEnv.Data)
	}

	projGet := doReq("GET", "/projects/"+pid, "", "")
	assertZeroPromptLeak(t, "GET /projects/:id", projGet.Body.String())

	// 7-day read-only gate via HTTP
	svc.WithNow(func() time.Time { return time.Now().UTC().Add(8 * 24 * time.Hour) })
	expW := doReq("POST", "/sections/"+secID+"/replay", `{}`, "idem-exp-1")
	if expW.Code != http.StatusForbidden || !strings.Contains(expW.Body.String(), domain.CodeProjectReadonlyExpired) {
		t.Fatalf("expected 403 PROJECT_READONLY_EXPIRED, got %d %s", expW.Code, expW.Body.String())
	}
}

func jsonNum(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// Keep the fake planner and art director aligned with the actual request size.
func fixtureSections(request, response string) string {
	type slot struct{ Kind string }
	var input struct {
		SectionSlots         []slot
		Context              struct{ SectionSlots []slot }
		ExpectedSectionCount int
	}
	if json.Unmarshal([]byte(request), &input) != nil {
		return response
	}
	slots := input.SectionSlots
	if len(slots) == 0 {
		slots = input.Context.SectionSlots
	}
	count := max(len(slots), input.ExpectedSectionCount)
	if count <= 1 {
		return response
	}
	var result map[string]any
	if json.Unmarshal([]byte(response), &result) != nil {
		return response
	}
	sections, ok := result["sections"].([]any)
	if !ok || len(sections) != 1 {
		return response
	}
	template := sections[0].(map[string]any)
	roles := []string{"usage_scene", "feature_benefit", "spec_and_contents", "detail_closeup"}
	for i := 1; i < count; i++ {
		next := maps.Clone(template)
		if i < len(slots) {
			next["kind"] = slots[i].Kind
			next["shotRole"] = roles[(i-1)%len(roles)]
		} else {
			next["sectionIndex"] = i
		}
		sections = append(sections, next)
	}
	result["sections"] = sections
	b, _ := json.Marshal(result)
	return string(b)
}
