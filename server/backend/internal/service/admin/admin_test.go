package admin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/secretbox"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestAES256GCMAPIKeyEncryptionAndMask(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	plain := "sk-live-secret-abcdef1234"
	enc, err := secretbox.Encrypt(key, plain)
	if err != nil {
		t.Fatalf("Encrypt error: %v", err)
	}
	if enc == plain || strings.Contains(enc, plain) {
		t.Fatalf("encrypted output leaked plaintext")
	}
	dec, err := secretbox.Decrypt(key, enc)
	if err != nil || dec != plain {
		t.Fatalf("Decrypt mismatch: got %q err=%v", dec, err)
	}
	if got := secretbox.Mask(plain); got != "sk-****1234" {
		t.Fatalf("unexpected mask: %q", got)
	}
}

func TestAdminServiceIntegrationWithPostgres(t *testing.T) {
	db := openAdminTestDB(t)
	defer db.Close()

	authCfg := config.AuthConfig{
		JWTSecret:        "test-user-jwt-secret-key-32-bytes",
		AdminJWTSecret:   "test-admin-jwt-secret-key-32-bytes",
		RedeemHMACSecret: "test-redeem-hmac-secret-32-bytes!",
	}
	cryptoCfg := config.CryptoConfig{
		AESGCMKey: []byte("0123456789abcdef0123456789abcdef"),
	}

	billingSvc, err := billing.NewService(db, authCfg, middleware.NewMemoryRateLimiter())
	if err != nil {
		t.Fatalf("billing.NewService error: %v", err)
	}
	svc, err := NewService(db, billingSvc, authCfg, cryptoCfg)
	if err != nil {
		t.Fatalf("admin.NewService error: %v", err)
	}

	ctx := context.Background()
	adminUser := "admin_test_" + uuid.NewString()[:8]
	adm, err := svc.EnsureAdmin(ctx, adminUser, "AdminPass123", "super_admin")
	if err != nil {
		t.Fatalf("EnsureAdmin failed: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM admin_audit_logs WHERE admin_id = $1`, adm.ID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM admins WHERE id = $1`, adm.ID)
	}()

	// 1. Login & VerifyAdminToken
	loginRes, err := svc.Login(ctx, AdminLoginRequest{Username: adminUser, Password: "AdminPass123"})
	if err != nil || loginRes.AccessToken == "" {
		t.Fatalf("Admin Login failed: %v", err)
	}
	claims, err := svc.VerifyAdminToken(ctx, loginRes.AccessToken)
	if err != nil || claims.AdminID != adm.ID || claims.Role != "super_admin" {
		t.Fatalf("VerifyAdminToken failed: claims=%+v err=%v", claims, err)
	}

	// 2. Create test user, adjust quota (+25), disable user -> audit logs created
	phone := "13900880001"
	_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, phone)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM generation_runs WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, phone)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM projects WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, phone)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, phone)

	var userID string
	if err := db.Pool().QueryRow(ctx, `
		INSERT INTO users (phone, password_hash, available_quota, frozen_quota, total_generated, status)
		VALUES ($1, 'hash', 0, 0, 0, 'active') RETURNING id::text
	`, phone).Scan(&userID); err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id = $1`, userID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM generation_runs WHERE user_id = $1`, userID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM projects WHERE user_id = $1`, userID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	}()

	// Missing reason rejected
	if _, err := svc.AdjustUserQuota(ctx, adm.ID, userID, QuotaAdjustRequest{DeltaAvailable: 25, Reason: ""}); !domain.IsCode(err, domain.CodeInvalidArgument) {
		t.Fatalf("expected missing reason error, got %v", err)
	}
	adjRes, err := svc.AdjustUserQuota(ctx, adm.ID, userID, QuotaAdjustRequest{
		DeltaAvailable: 25,
		Reason:         "客服手工补偿",
		IdempotencyKey: "adj-test-1",
	})
	if err != nil || adjRes.AvailableQuota != 25 {
		t.Fatalf("AdjustUserQuota failed: res=%+v err=%v", adjRes, err)
	}

	// 3. Reconcile stalled run with frozen quota
	runID := uuid.NewString()
	_, err = billingSvc.Reserve(ctx, billing.ReserveRequest{
		UserID:         userID,
		Amount:         5,
		IdempotencyKey: "reserve:" + runID,
		RefID:          &runID,
	})
	if err != nil {
		t.Fatalf("Reserve failed: %v", err)
	}
	var projID string
	if err := db.Pool().QueryRow(ctx, `
		INSERT INTO projects (user_id, name, hero_count, detail_count, expires_at)
		VALUES ($1, 'Admin Test Proj', 5, 0, now() + interval '7 days') RETURNING id::text
	`, userID).Scan(&projID); err != nil {
		t.Fatalf("insert project failed: %v", err)
	}
	if _, err := db.Pool().Exec(ctx, `
		INSERT INTO generation_runs (id, project_id, user_id, idempotency_key, run_type, status, stage, reserved_quota, deducted_quota)
		VALUES ($1, $2, $3, $4, 'create', 'RUNNING', 'GENERATE', 5, 2)
	`, runID, projID, userID, "run-idem-"+runID); err != nil {
		t.Fatalf("insert generation_run failed: %v", err)
	}

	runsPage, err := svc.ListRuns(ctx, RunQuery{Status: "RUNNING", UserID: userID, Page: 1, PageSize: 10})
	if err != nil || runsPage.Total != 1 {
		t.Fatalf("ListRuns failed: total=%d err=%v", runsPage.Total, err)
	}

	recRes, err := svc.ReconcileRun(ctx, adm.ID, runID, "人工巡检解冻")
	if err != nil || recRes.Status != "PARTIAL" {
		t.Fatalf("ReconcileRun failed: res=%+v err=%v", recRes, err)
	}

	if updUser, err := svc.UpdateUserStatus(ctx, adm.ID, userID, UpdateUserStatusRequest{Status: "disabled", Reason: "违规测试"}); err != nil || updUser.Status != "disabled" {
		t.Fatalf("UpdateUserStatus failed: user=%+v err=%v", updUser, err)
	}

	// 4. Providers CRUD & circuit reset (masked key only)
	prov, err := svc.CreateProvider(ctx, adm.ID, CreateProviderRequest{
		Name:     "OpenAI Test Node",
		PoolType: domain.PoolTypeImageGen,
		Protocol: domain.ProtocolOpenAIImages,
		BaseURL:  "https://api.example.com/v1",
		APIKey:   "sk-very-secret-key-9999",
		ModelID:  "gpt-image-2.5-flare",
		Priority: 1,
	})
	if err != nil {
		t.Fatalf("CreateProvider failed: %v", err)
	}
	defer func() { _ = svc.DeleteProvider(ctx, adm.ID, prov.ID) }()
	if prov.APIKeyMasked != "sk-****9999" {
		t.Fatalf("expected masked api key, got %q", prov.APIKeyMasked)
	}

	metricsStub := &stubProviderMetrics{states: map[string]domain.CircuitState{prov.ID: domain.CircuitOpen}}
	svc.WithProviderMetrics(metricsStub)
	resetProv, err := svc.ResetProviderCircuit(ctx, adm.ID, prov.ID)
	if err != nil || resetProv.CircuitState != domain.CircuitClosed {
		t.Fatalf("ResetProviderCircuit failed: %+v err=%v", resetProv, err)
	}
	if st, _ := metricsStub.GetProviderCircuit(prov.ID); st != domain.CircuitClosed {
		t.Fatalf("expected stub circuit reset to CLOSED, got %s", st)
	}

	// 5. Prompts list, update, preview, reset (Rule V14 defaults & composition stage injection)
	prompts, err := svc.ListPrompts(ctx)
	if err != nil || len(prompts) < 7 {
		t.Fatalf("ListPrompts failed: len=%d err=%v", len(prompts), err)
	}
	var groundingContent string
	for _, p := range prompts {
		if p.Key == "grounding" {
			groundingContent = p.DefaultContent
		}
	}
	if !strings.Contains(groundingContent, "OZON 事实硬底线") {
		t.Fatalf("expected V14 grounding default content, got %q", groundingContent)
	}
	updPrompt, err := svc.UpdatePrompt(ctx, adm.ID, "direction", UpdatePromptRequest{Content: "Custom Direction v2"})
	if err != nil || updPrompt.Content != "Custom Direction v2" {
		t.Fatalf("UpdatePrompt failed: %+v err=%v", updPrompt, err)
	}
	prev, err := svc.PreviewPrompt(ctx, PromptPreviewRequest{Key: "direction", Mode: "composition"})
	if err != nil || !strings.Contains(prev.AssembledPrompt, "Custom Direction v2") || len(prev.Sections) != 2 || !strings.Contains(prev.AssembledPrompt, "Rule V14") {
		t.Fatalf("PreviewPrompt failed: %+v err=%v", prev, err)
	}
	rstPrompt, err := svc.ResetPrompt(ctx, adm.ID, "direction")
	if err != nil || rstPrompt.Content != rstPrompt.DefaultContent {
		t.Fatalf("ResetPrompt failed: %+v err=%v", rstPrompt, err)
	}

	// 6. Dashboard stats & Audit logs
	stats, err := svc.GetDashboardStats(ctx)
	if err != nil || stats.TodayNewUsers == 0 || len(stats.Trend7d) != 7 {
		t.Fatalf("GetDashboardStats failed: %+v err=%v", stats, err)
	}
	logs, err := svc.ListAuditLogs(ctx, AuditLogQuery{Page: 1, PageSize: 20})
	if err != nil || logs.Total < 5 {
		t.Fatalf("ListAuditLogs expected >=5 logs, got total=%d err=%v", logs.Total, err)
	}
}

func openAdminTestDB(t *testing.T) *pg.DB {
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

type stubProviderMetrics struct {
	states map[string]domain.CircuitState
}

func (s *stubProviderMetrics) GetProviderCircuit(providerID string) (domain.CircuitState, *time.Time) {
	if st, ok := s.states[providerID]; ok {
		return st, nil
	}
	return domain.CircuitClosed, nil
}

func (s *stubProviderMetrics) ResetProviderCircuit(providerID string) {
	s.states[providerID] = domain.CircuitClosed
}

func (s *stubProviderMetrics) GetProviderHealth24h(string) (int64, float64) {
	return 0, 100.0
}

type fakeSuspensionSyncer struct {
	calls []struct {
		sub       string
		suspended bool
	}
	err error
}

func (f *fakeSuspensionSyncer) SyncUserSuspended(_ context.Context, logtoSub string, suspended bool) error {
	f.calls = append(f.calls, struct {
		sub       string
		suspended bool
	}{sub: logtoSub, suspended: suspended})
	return f.err
}

func TestUpdateUserStatusSuspensionSync(t *testing.T) {
	db := openAdminTestDB(t)
	defer db.Close()
	ctx := context.Background()

	syncer := &fakeSuspensionSyncer{}
	svc, err := NewService(db, nil, config.AuthConfig{AdminJWTSecret: "test-admin-jwt-secret-16"}, config.CryptoConfig{AESGCMKey: make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	svc.WithSuspensionSyncer(syncer)

	var adminID string
	if err := db.Pool().QueryRow(ctx, `
		INSERT INTO admins (username, password_hash, role, enabled)
		VALUES ($1, '$argon2id$test', 'super_admin', true) RETURNING id::text
	`, "sync-adm-"+uuid.NewString()[:8]).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM admin_audit_logs WHERE admin_id = $1`, adminID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM admins WHERE id = $1`, adminID)
	}()

	ssoSub := "logto-admin-sync-" + uuid.NewString()[:8]
	var ssoUID, legacyUID string
	if err := db.Pool().QueryRow(ctx, `
		INSERT INTO users (phone, logto_sub, password_hash, has_password, status)
		VALUES ($1, $2, '', true, 'active') RETURNING id::text
	`, fmt.Sprintf("137%08d", uuid.New().ID()%100000000), ssoSub).Scan(&ssoUID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool().QueryRow(ctx, `
		INSERT INTO users (phone, password_hash, has_password, status)
		VALUES ($1, '$argon2id$test', true, 'active') RETURNING id::text
	`, fmt.Sprintf("136%08d", uuid.New().ID()%100000000)).Scan(&legacyUID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, ssoUID, legacyUID)
	}()

	// Non-SSO user skips sync.
	if _, err := svc.UpdateUserStatus(ctx, adminID, legacyUID, UpdateUserStatusRequest{Status: "disabled", Reason: "test"}); err != nil {
		t.Fatalf("legacy UpdateUserStatus failed: %v", err)
	}
	if len(syncer.calls) != 0 {
		t.Fatalf("expected no sync call for non-SSO user, got %+v", syncer.calls)
	}

	// SSO disable + enable propagate suspended=true then false.
	if _, err := svc.UpdateUserStatus(ctx, adminID, ssoUID, UpdateUserStatusRequest{Status: "disabled", Reason: "policy"}); err != nil {
		t.Fatalf("SSO disable failed: %v", err)
	}
	if _, err := svc.UpdateUserStatus(ctx, adminID, ssoUID, UpdateUserStatusRequest{Status: "active", Reason: "restore"}); err != nil {
		t.Fatalf("SSO enable failed: %v", err)
	}
	if len(syncer.calls) != 2 || syncer.calls[0].sub != ssoSub || !syncer.calls[0].suspended || syncer.calls[1].suspended {
		t.Fatalf("unexpected sync calls: %+v", syncer.calls)
	}

	// Sync error returns structured 502 while PG commit persists.
	syncer.err = errors.New("logto timeout")
	updated, err := svc.UpdateUserStatus(ctx, adminID, ssoUID, UpdateUserStatusRequest{Status: "disabled", Reason: "sync fail"})
	if err == nil || !domain.IsCode(err, domain.CodeServiceUnavailable) || updated.Status != "disabled" {
		t.Fatalf("expected structured SERVICE_UNAVAILABLE with disabled user, got updated=%+v err=%v", updated, err)
	}
	if got, gErr := svc.GetUserByID(ctx, ssoUID); gErr != nil || got.Status != "disabled" {
		t.Fatalf("expected PG status committed as disabled, got %+v err=%v", got, gErr)
	}
}
