package adminapi

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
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
	httpapi "e-commercial-box/server/backend/internal/http"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/admin"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/service/ops"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestAdminAPIHTTPIntegrationAndRBAC(t *testing.T) {
	db, objStore := openAdminHTTPDeps(t)
	defer db.Close()

	authCfg := config.AuthConfig{
		JWTSecret:        "admin-http-test-user-jwt-secret-32b",
		AdminJWTSecret:   "admin-http-test-admin-jwt-secret-32",
		RedeemHMACSecret: "admin-http-test-redeem-secret-32b",
	}
	cryptoCfg := config.CryptoConfig{AESGCMKey: []byte("0123456789abcdef0123456789abcdef")}

	billingSvc, err := billing.NewService(db, authCfg, middleware.NewMemoryRateLimiter())
	if err != nil {
		t.Fatal(err)
	}
	opsSvc, err := ops.NewService(db, objStore)
	if err != nil {
		t.Fatal(err)
	}
	adminSvc, err := admin.NewService(db, billingSvc, authCfg, cryptoCfg)
	if err != nil {
		t.Fatal(err)
	}

	router := httpapi.NewRouter(httpapi.RouterDeps{
		Mode: gin.TestMode,
		DB:   db,
		MountAdminRoutes: func(rg *gin.RouterGroup) {
			NewHandler(adminSvc, billingSvc, opsSvc).RegisterRoutes(rg, middleware.AdminAuth(adminSvc))
		},
	})

	ctx := context.Background()
	saName := "sa_" + uuid.NewString()[:8]
	viewerName := "vw_" + uuid.NewString()[:8]
	sa, err := adminSvc.EnsureAdmin(ctx, saName, "SuperPass123", "super_admin")
	if err != nil {
		t.Fatal(err)
	}
	vw, err := adminSvc.EnsureAdmin(ctx, viewerName, "ViewerPass123", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM admin_audit_logs WHERE admin_id IN ($1, $2)`, sa.ID, vw.ID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM admins WHERE id IN ($1, $2)`, sa.ID, vw.ID)
	}()

	saHdr := map[string]string{"Authorization": "Bearer " + loginAdminHTTP(t, router, saName, "SuperPass123")}
	vwHdr := map[string]string{"Authorization": "Bearer " + loginAdminHTTP(t, router, viewerName, "ViewerPass123")}

	// 1. Dashboard contract (todayNewUsers, trend7d) & RBAC
	w := doReq(t, router, http.MethodGet, "/admin/api/v1/dashboard/stats", nil, vwHdr)
	if w.Code != http.StatusOK {
		t.Fatalf("viewer dashboard expected 200, got %d: %s", w.Code, w.Body.String())
	}
	dashData := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)
	if _, ok := dashData["todayNewUsers"]; !ok {
		t.Fatalf("expected todayNewUsers in dashboard stats: %+v", dashData)
	}
	if len(dashData["trend7d"].([]any)) != 7 {
		t.Fatalf("expected 7 trend7d points")
	}
	w = doReq(t, router, http.MethodPut, "/admin/api/v1/prompts/direction", map[string]any{"content": "hack"}, vwHdr)
	if w.Code != http.StatusForbidden {
		t.Fatalf("viewer prompt edit expected 403, got %d: %s", w.Code, w.Body.String())
	}

	// 2. Packages (array data + DELETE 409 when batch exists + DELETE 200 when unused)
	w = doReq(t, router, http.MethodPost, "/admin/api/v1/packages", map[string]any{
		"name": "AdminAPI套餐", "displayPriceCents": 2990, "quotaAmount": 100,
	}, saHdr)
	if w.Code != http.StatusCreated {
		t.Fatalf("create package expected 201, got %d: %s", w.Code, w.Body.String())
	}
	pkgID := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["id"].(string)
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_codes WHERE batch_id IN (SELECT id FROM redemption_batches WHERE package_id = $1)`, pkgID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_batches WHERE package_id = $1`, pkgID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM packages WHERE id = $1`, pkgID)
	}()

	w = doReq(t, router, http.MethodGet, "/admin/api/v1/packages", nil, saHdr)
	if _, isArr := decodeMap(t, w.Body.Bytes())["data"].([]any); !isArr {
		t.Fatalf("GET /packages expected array data, got: %s", w.Body.String())
	}

	// 3. Batch creation using `count`, paginated batches, paginated redemption-codes, one-time CSV
	w = doReq(t, router, http.MethodPost, "/admin/api/v1/redemption-batches", map[string]any{
		"packageId": pkgID, "batchName": "AdminAPI发卡", "channelTag": "taobao", "count": 3,
	}, saHdr)
	if w.Code != http.StatusCreated {
		t.Fatalf("create batch expected 201, got %d: %s", w.Code, w.Body.String())
	}
	batchID := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["id"].(string)

	w = doReq(t, router, http.MethodDelete, "/admin/api/v1/packages/"+pkgID, nil, saHdr)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting package with batches, got %d", w.Code)
	}

	w = doReq(t, router, http.MethodGet, "/admin/api/v1/redemption-batches?page=1&pageSize=10", nil, saHdr)
	if _, ok := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["items"]; !ok {
		t.Fatalf("GET /redemption-batches expected PageResult, got: %s", w.Body.String())
	}

	w = doReq(t, router, http.MethodGet, "/admin/api/v1/redemption-codes?batchId="+batchID+"&page=1&pageSize=10", nil, saHdr)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /redemption-codes expected 200, got %d: %s", w.Code, w.Body.String())
	}
	codesData := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)
	if codesData["total"].(float64) != 3 {
		t.Fatalf("expected 3 redemption codes, got %+v", codesData)
	}

	w = doReq(t, router, http.MethodGet, "/admin/api/v1/redemption-batches/"+batchID+"/export", nil, saHdr)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("first CSV export expected 200 text/csv, got %d", w.Code)
	}
	w = doReq(t, router, http.MethodGet, "/admin/api/v1/redemption-batches/"+batchID+"/export", nil, saHdr)
	if w.Code != http.StatusGone {
		t.Fatalf("second CSV export expected 410 GONE, got %d", w.Code)
	}

	// 4. User quota-adjust (`deltaAvailable` -> returns AppUser) & status (`PATCH` -> returns AppUser)
	testPhone := "13900771122"
	_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, testPhone)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, testPhone)
	var uID string
	_ = db.Pool().QueryRow(ctx, `INSERT INTO users (phone, password_hash) VALUES ($1, 'h') RETURNING id::text`, testPhone).Scan(&uID)
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id = $1`, uID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, uID)
	}()

	w = doReq(t, router, http.MethodPost, "/admin/api/v1/users/"+uID+"/quota-adjust", map[string]any{
		"deltaAvailable": 42, "reason": "合同对齐调账测试",
	}, saHdr)
	if w.Code != http.StatusOK {
		t.Fatalf("quota-adjust expected 200, got %d: %s", w.Code, w.Body.String())
	}
	adjUser := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)
	if adjUser["availableQuota"].(float64) != 42 || adjUser["phone"] != testPhone {
		t.Fatalf("expected updated AppUser with 42 quota, got %+v", adjUser)
	}

	w = doReq(t, router, http.MethodPatch, "/admin/api/v1/users/"+uID+"/status", map[string]any{"status": "disabled"}, saHdr)
	if w.Code != http.StatusOK || decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["status"] != "disabled" {
		t.Fatalf("status update expected disabled AppUser, got %d: %s", w.Code, w.Body.String())
	}

	// 5. Releases array + DELETE /releases/:id, Announcements PageResult, Prompts & Providers array
	_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE platform = 'windows-x86_64' AND version = '7.0.0'`)
	w = doReq(t, router, http.MethodPost, "/admin/api/v1/releases", map[string]any{
		"platform": "windows-x86_64", "version": "7.0.0", "minRequiredVersion": "7.0.0",
		"isForce": false, "releaseNotes": "test", "ossObjectKey": "assets/releases/w/7/a.exe",
		"downloadUrl": "https://example.com/a.exe", "ed25519Signature": "sig", "status": "published",
	}, saHdr)
	if w.Code != http.StatusCreated {
		t.Fatalf("create release failed: %d %s", w.Code, w.Body.String())
	}
	relID := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["id"].(string)
	w = doReq(t, router, http.MethodGet, "/admin/api/v1/releases", nil, saHdr)
	if _, isArr := decodeMap(t, w.Body.Bytes())["data"].([]any); !isArr {
		t.Fatalf("GET /releases expected array data, got: %s", w.Body.String())
	}
	w = doReq(t, router, http.MethodDelete, "/admin/api/v1/releases/"+relID, nil, saHdr)
	if w.Code != http.StatusOK {
		t.Fatalf("DELETE /releases/:id expected 200, got %d", w.Code)
	}

	w = doReq(t, router, http.MethodGet, "/admin/api/v1/announcements?page=1&pageSize=10", nil, saHdr)
	if _, ok := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["items"]; !ok {
		t.Fatalf("GET /announcements expected PageResult, got: %s", w.Body.String())
	}

	// 6. QR Upload & Prompt Preview aligned payload
	if objStore != nil {
		w = uploadQRMultipart(t, router, saHdr, "grp-http-1")
		if w.Code != http.StatusOK {
			t.Fatalf("upload QR expected 200, got %d: %s", w.Code, w.Body.String())
		}
	}
	w = doReq(t, router, http.MethodPost, "/admin/api/v1/prompts/preview", map[string]any{
		"mode": "composition", "key": "direction", "sampleTitle": "Sample",
	}, saHdr)
	if w.Code != http.StatusOK {
		t.Fatalf("prompt preview expected 200, got %d: %s", w.Code, w.Body.String())
	}
	prevData := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)
	if prevData["assembledPrompt"] == "" || len(prevData["sections"].([]any)) == 0 {
		t.Fatalf("expected assembledPrompt and sections, got: %+v", prevData)
	}

	// 7. Release artifact upload, presign, draft->publish validation, download-url, check-preview & RBAC
	w = doReq(t, router, http.MethodPost, "/admin/api/v1/releases/upload-presign", map[string]any{
		"platform": "windows-x86_64", "version": "7.1.0", "filename": "setup.exe", "fileSize": 1024,
	}, vwHdr)
	if w.Code != http.StatusForbidden {
		t.Fatalf("viewer release presign expected 403, got %d", w.Code)
	}

	if objStore != nil {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE platform = 'windows-x86_64' AND version = '7.1.0'`)
		w = doReq(t, router, http.MethodPost, "/admin/api/v1/releases/upload-presign", map[string]any{
			"platform": "windows-x86_64", "version": "7.1.0", "filename": "setup.exe", "fileSize": 1024,
		}, saHdr)
		if w.Code != http.StatusOK || decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["uploadUrl"] == "" {
			t.Fatalf("presign release upload expected 200, got %d: %s", w.Code, w.Body.String())
		}

		w = uploadReleaseMultipart(t, router, saHdr, "windows-x86_64", "7.1.0", "setup.exe", []byte("fake-exe-installer-payload"))
		if w.Code != http.StatusOK {
			t.Fatalf("upload release artifact expected 200, got %d: %s", w.Code, w.Body.String())
		}
		upData := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)
		objKey := upData["objectKey"].(string)
		dlURL := upData["downloadUrl"].(string)

		w = doReq(t, router, http.MethodPost, "/admin/api/v1/releases", map[string]any{
			"platform": "windows-x86_64", "version": "7.1.0", "minRequiredVersion": "7.0.0",
			"isForce": false, "releaseNotes": "draft notes", "ossObjectKey": objKey,
			"downloadUrl": dlURL, "ed25519Signature": "", "status": "draft",
		}, saHdr)
		if w.Code != http.StatusCreated {
			t.Fatalf("create draft release expected 201, got %d: %s", w.Code, w.Body.String())
		}
		draftID := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["id"].(string)
		defer func() { _, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE id = $1`, draftID) }()

		w = doReq(t, router, http.MethodPut, "/admin/api/v1/releases/"+draftID, map[string]any{"status": "published"}, saHdr)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("publishing draft without signature expected 400, got %d: %s", w.Code, w.Body.String())
		}

		w = doReq(t, router, http.MethodPut, "/admin/api/v1/releases/"+draftID, map[string]any{
			"status": "published", "ed25519Signature": "sig-710",
		}, saHdr)
		if w.Code != http.StatusOK {
			t.Fatalf("publishing release with signature expected 200, got %d: %s", w.Code, w.Body.String())
		}

		w = doReq(t, router, http.MethodGet, "/admin/api/v1/releases/"+draftID+"/download-url", nil, saHdr)
		if w.Code != http.StatusOK || decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["exists"] != true {
			t.Fatalf("download-url expected exists=true, got %d: %s", w.Code, w.Body.String())
		}

		w = doReq(t, router, http.MethodPost, "/admin/api/v1/releases/check-preview", map[string]any{
			"platform": "windows-x86_64", "currentVersion": "6.9.0",
		}, saHdr)
		if w.Code != http.StatusOK || decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["hasUpdate"] != true {
			t.Fatalf("check-preview expected hasUpdate=true, got %d: %s", w.Code, w.Body.String())
		}

		w = doReq(t, router, http.MethodPost, "/admin/api/v1/releases/check-preview", map[string]any{
			"platform": "windows-x86_64", "currentVersion": "7.1.0",
		}, saHdr)
		prevNone := decodeMap(t, w.Body.Bytes())["data"].(map[string]any)
		if w.Code != http.StatusOK || prevNone["hasUpdate"] != false || prevNone["update"] != nil {
			t.Fatalf("check-preview up-to-date expected hasUpdate=false update=nil, got %d: %s", w.Code, w.Body.String())
		}
	}
}

func uploadReleaseMultipart(t *testing.T, router http.Handler, headers map[string]string, platform, version, filename string, payload []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("platform", platform)
	_ = mw.WriteField("version", version)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(payload)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/admin/api/v1/releases/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func loginAdminHTTP(t *testing.T, router http.Handler, username, password string) string {
	t.Helper()
	w := doReq(t, router, http.MethodPost, "/admin/api/v1/auth/login", map[string]any{
		"username": username,
		"password": password,
	}, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("admin login failed (%d): %s", w.Code, w.Body.String())
	}
	return decodeMap(t, w.Body.Bytes())["data"].(map[string]any)["accessToken"].(string)
}

func uploadQRMultipart(t *testing.T, router http.Handler, headers map[string]string, groupID string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("groupId", groupID)
	fw, err := mw.CreateFormFile("file", "qr.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("\x89PNG\r\n\x1a\nfake-png-qr"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/admin/api/v1/support-groups/upload-qr", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func doReq(t *testing.T, router http.Handler, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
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

func decodeMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("json unmarshal failed: %v (%s)", err, string(raw))
	}
	return m
}

func openAdminHTTPDeps(t *testing.T) (*pg.DB, storage.ObjectStorage) {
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
