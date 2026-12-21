package clientapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/ozon"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestActiveRunsScopedAndSanitized(t *testing.T) {
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pg.NewPool(ctx, os.Getenv("TEST_DATABASE_URL"), 3, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	me, other := uuid.NewString(), uuid.NewString()
	project, removed, theirs := uuid.NewString(), uuid.NewString(), uuid.NewString()
	defer exec("DELETE FROM users WHERE id IN ($1,$2)", me, other)
	defer exec("DELETE FROM projects WHERE user_id IN ($1,$2)", me, other)
	for _, id := range []string{me, other} {
		exec(`INSERT INTO users(id,phone,password_hash) VALUES ($1,$2,'example')`, id, "139"+id[:8])
	}
	for id, owner := range map[string]string{project: me, removed: me, theirs: other} {
		exec(`INSERT INTO projects(id,user_id,name,expires_at) VALUES ($1,$2,'耳机',now()+interval '7 days')`, id, owner)
		exec(`INSERT INTO generation_runs(project_id,user_id,idempotency_key,run_type,status,checkpoint)
			SELECT $1,$2,gen_random_uuid()::text,'create',s,'{"prompt":"SECRET_DIRECTION_MARKER"}'
			FROM unnest(ARRAY['PENDING','RUNNING','WAITING_INPUT','WAITING_PROMPTS','COMPLETED',
				'PARTIAL','FAILED','INTERRUPTED','CANCELED']) s`, id, owner)
	}
	exec("UPDATE projects SET deleted_at=now() WHERE id=$1", removed)
	exec("UPDATE generation_runs SET idempotency_key=project_id::text WHERE status='COMPLETED' AND project_id IN ($1,$2,$3)", project, removed, theirs)
	svc := ozon.NewService(db, nil, nil, nil, nil)
	r := gin.New()
	NewOzonHandler(svc, nil).RegisterRoutes(r.Group("/api/v1"), middleware.JWTAuth(staticVerifier{userID: me}))
	checkActiveRoute(t, r, project)
	for _, key := range []string{project, removed, theirs, "unknown"} {
		checkLookup(t, r, key, key == project)
	}
}

func checkLookup(t *testing.T, r http.Handler, key string, found bool) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/runs/lookup", nil)
	req.Header.Set("Authorization", "Bearer test")
	req.Header.Set(middleware.HeaderIdempotencyKey, key)
	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, req)
	assertZeroPromptLeak(t, "lookup", resp.Body.String())
	var result struct {
		Data struct {
			Item *ozon.RunDTO `json:"item"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil || resp.Code != 200 {
		t.Fatalf("lookup: %d %s", resp.Code, resp.Body)
	}
	item := result.Data.Item
	if (item != nil) != found || (item != nil && (item.ProjectID != key || item.Status != "COMPLETED")) {
		t.Fatalf("lookup result mismatch: %+v", item)
	}
}

func checkActiveRoute(t *testing.T, r http.Handler, project string) {
	t.Helper()
	get := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/runs/active", nil)
		req.Header.Set("Authorization", token)
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, req)
		return resp
	}
	if resp := get(""); resp.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated query got %d", resp.Code)
	}
	resp := get("Bearer test")
	assertZeroPromptLeak(t, "active runs", resp.Body.String())
	var result struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil || resp.Code != 200 {
		t.Fatalf("active query: %d %s", resp.Code, resp.Body)
	}
	want := map[string]bool{"PENDING": true, "RUNNING": true, "WAITING_INPUT": true, "WAITING_PROMPTS": true}
	for _, item := range result.Data.Items {
		status, _ := item["status"].(string)
		if !want[status] || item["projectId"] != project || item["runId"] == nil || item["runType"] != "create" ||
			item["updatedAt"] == nil || item["checkpoint"] != nil || item["userId"] != nil {
			t.Fatalf("unexpected item: %v", item)
		}
		delete(want, status)
	}
	if len(want) > 0 {
		t.Fatalf("missing statuses %v", want)
	}
}
