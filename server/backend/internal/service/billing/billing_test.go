package billing

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestRedeemCodeFormatNormalizationAndMask(t *testing.T) {
	seen := make(map[string]struct{}, 500)
	for i := 0; i < 500; i++ {
		formatted, norm, err := GenerateRedeemCode()
		if err != nil {
			t.Fatalf("GenerateRedeemCode error: %v", err)
		}
		if len(norm) != 16 || len(formatted) != 19 {
			t.Fatalf("unexpected lengths: norm=%q fmt=%q", norm, formatted)
		}
		if strings.ContainsAny(norm, "0O1IL") {
			t.Fatalf("ambiguous char found in code %q", norm)
		}
		if _, dup := seen[norm]; dup {
			t.Fatalf("duplicate code generated: %s", norm)
		}
		seen[norm] = struct{}{}

		withSpaces := strings.ToLower(formatted[:4] + " " + formatted[5:9] + "-" + formatted[10:])
		normalized, err := NormalizeCode(withSpaces)
		if err != nil || normalized != norm {
			t.Fatalf("NormalizeCode mismatch: got %q err=%v want %q", normalized, err, norm)
		}

		mask := MaskCode(norm)
		if !strings.HasPrefix(mask, norm[:4]+"-****-****-") || !strings.HasSuffix(mask, norm[12:]) {
			t.Fatalf("unexpected mask: %s", mask)
		}
	}

	if _, err := NormalizeCode("0000-1111-OOOO-LLLL"); !domain.IsCode(err, domain.CodeRedeemInvalidOrUsed) {
		t.Fatalf("expected invalid char rejection, got %v", err)
	}
}

func TestBillingServiceIntegrationAndConcurrencyReconciliation(t *testing.T) {
	db := openBillingTestDB(t)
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

	svc, err := NewService(db, config.AuthConfig{
		RedeemHMACSecret: "test-redeem-hmac-secret-32-bytes!",
	}, middleware.NewMemoryRateLimiter())
	if err != nil {
		t.Fatalf("NewService error: %v", err)
	}
	svc.SetClock(nowFn)

	ctx := context.Background()
	userID := createTestUser(t, db, "13800990001")
	adminID := uuid.NewString()
	defer cleanupBillingTestUser(t, db, userID)

	// 1. Package CRUD
	pkg, err := svc.CreatePackage(ctx, CreatePackageRequest{
		Name:              "测试30张永久包",
		DisplayPriceCents: 1990,
		QuotaAmount:       30,
		SortOrder:         1,
		Remark:            "integration test",
	})
	if err != nil {
		t.Fatalf("CreatePackage error: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_codes WHERE batch_id IN (SELECT id FROM redemption_batches WHERE package_id = $1)`, pkg.ID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_batches WHERE package_id = $1`, pkg.ID)
		_, _ = db.Pool().Exec(ctx, `DELETE FROM packages WHERE id = $1`, pkg.ID)
	}()

	updatedPkg, err := svc.UpdatePackage(ctx, pkg.ID, UpdatePackageRequest{
		Remark: ptr("updated remark"),
	})
	if err != nil || updatedPkg.Remark != "updated remark" {
		t.Fatalf("UpdatePackage error: %v", err)
	}

	// 2. Batch generation (10 codes) + one-time CSV export
	batchRes, err := svc.GenerateBatch(ctx, GenerateBatchRequest{
		PackageID:  pkg.ID,
		BatchName:  "淘宝第一批",
		ChannelTag: "taobao",
		TotalCount: 10,
		CreatedBy:  adminID,
	})
	if err != nil {
		t.Fatalf("GenerateBatch error: %v", err)
	}
	csvBytes, err := svc.TakeBatchCSV(batchRes.ID)
	if err != nil {
		t.Fatalf("TakeBatchCSV error: %v", err)
	}
	if _, err := svc.TakeBatchCSV(batchRes.ID); err == nil {
		t.Fatalf("expected second TakeBatchCSV to fail (one-time export)")
	}
	records, err := csv.NewReader(strings.NewReader(string(csvBytes))).ReadAll()
	if err != nil || len(records) != 11 {
		t.Fatalf("expected 11 CSV rows (header+10 codes), got len=%d err=%v", len(records), err)
	}
	firstCode := records[1][3]
	secondCode := records[2][3]

	// 3. Void single code, check masked listing, check 5-fail lockout
	codes, totalCodes, err := svc.ListBatchCodes(ctx, batchRes.ID, 1, 20)
	if err != nil || totalCodes != 10 || len(codes) != 10 {
		t.Fatalf("ListBatchCodes failed: total=%d len=%d err=%v", totalCodes, len(codes), err)
	}
	if !strings.Contains(codes[0].CodeMask, "-****-****-") {
		t.Fatalf("expected masked code, got %q", codes[0].CodeMask)
	}

	// 5 failed redemption attempts lock user for 15 minutes
	for i := 0; i < 4; i++ {
		_, err = svc.RedeemCode(ctx, RedeemRequest{
			UserID:         userID,
			DeviceID:       "dev-1",
			ClientIP:       "10.1.1.1",
			Code:           "AAAA-BBBB-CCCC-DDDD",
			IdempotencyKey: fmt.Sprintf("bad-redeem-%d", i),
		})
		if !domain.IsCode(err, domain.CodeRedeemInvalidOrUsed) {
			t.Fatalf("expected REDEEM_INVALID_OR_USED on attempt %d, got %v", i+1, err)
		}
	}
	_, err = svc.RedeemCode(ctx, RedeemRequest{
		UserID:         userID,
		DeviceID:       "dev-1",
		ClientIP:       "10.1.1.1",
		Code:           "AAAA-BBBB-CCCC-DDDD",
		IdempotencyKey: "bad-redeem-4",
	})
	if !domain.IsCode(err, domain.CodeAccountLocked) {
		t.Fatalf("expected ACCOUNT_LOCKED on 5th failed redeem, got %v", err)
	}
	advance(16 * time.Minute)

	// 4. Idempotent redeem of valid code (lowercase + spaces)
	redeemKey := "redeem-valid-1"
	res1, err := svc.RedeemCode(ctx, RedeemRequest{
		UserID:         userID,
		DeviceID:       "win-1",
		ClientIP:       "10.1.1.1",
		Code:           strings.ToLower(strings.ReplaceAll(firstCode, "-", " ")),
		IdempotencyKey: redeemKey,
	})
	if err != nil || res1.AddedQuota != 30 || res1.AvailableQuota != 30 {
		t.Fatalf("RedeemCode failed: res=%+v err=%v", res1, err)
	}
	res2, err := svc.RedeemCode(ctx, RedeemRequest{
		UserID:         userID,
		DeviceID:       "win-1",
		ClientIP:       "10.1.1.1",
		Code:           firstCode,
		IdempotencyKey: redeemKey,
	})
	if err != nil || res2.AvailableQuota != 30 {
		t.Fatalf("idempotent retry should return same 30 quota: res=%+v err=%v", res2, err)
	}

	// Void batch prevents redeeming remaining unused codes
	if err := svc.VoidBatch(ctx, batchRes.ID); err != nil {
		t.Fatalf("VoidBatch failed: %v", err)
	}
	_, err = svc.RedeemCode(ctx, RedeemRequest{
		UserID:         userID,
		DeviceID:       "win-1",
		ClientIP:       "10.1.1.2",
		Code:           secondCode,
		IdempotencyKey: "redeem-voided-batch",
	})
	if !domain.IsCode(err, domain.CodeRedeemInvalidOrUsed) {
		t.Fatalf("expected voided batch code rejection, got %v", err)
	}

	// 5. Concurrent Reserve / CommitAfterS3 / Release contention test + reconciliation invariant
	// User currently has 30 available quota. Launch 40 concurrent 1-quota reserves (30 succeed, 10 fail with QUOTA_INSUFFICIENT).
	var wg sync.WaitGroup
	var reserveSuccess int64
	var reserveMu sync.Mutex
	successKeys := make([]string, 0, 30)

	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			key := fmt.Sprintf("reserve:run-%d", idx)
			_, rErr := svc.Reserve(ctx, ReserveRequest{
				UserID:         userID,
				Amount:         1,
				IdempotencyKey: key,
				Description:    "concurrent reserve",
			})
			if rErr == nil {
				reserveMu.Lock()
				reserveSuccess++
				successKeys = append(successKeys, key)
				reserveMu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	if reserveSuccess != 30 {
		t.Fatalf("expected exactly 30 successful 1-quota reserves out of 40 concurrent calls, got %d", reserveSuccess)
	}

	// Commit 20 and Release 10 concurrently
	for i, k := range successKeys {
		wg.Add(1)
		go func(idx int, key string) {
			defer wg.Done()
			if idx < 20 {
				if _, cErr := svc.CommitAfterS3(ctx, CommitRequest{
					UserID:         userID,
					Amount:         1,
					IdempotencyKey: "commit:" + key,
				}); cErr != nil {
					t.Errorf("CommitAfterS3 failed: %v", cErr)
				}
			} else {
				if _, relErr := svc.Release(ctx, ReleaseRequest{
					UserID:         userID,
					Amount:         1,
					IdempotencyKey: "release:" + key,
				}); relErr != nil {
					t.Errorf("Release failed: %v", relErr)
				}
			}
		}(i, k)
	}
	wg.Wait()

	summary, err := svc.GetQuotaSummary(ctx, userID)
	if err != nil {
		t.Fatalf("GetQuotaSummary failed: %v", err)
	}
	if summary.AvailableQuota != 10 || summary.FrozenQuota != 0 || summary.TotalGenerated != 20 {
		t.Fatalf("unexpected final quota summary: %+v", summary)
	}

	report, err := svc.ComputeReconciliation(ctx, userID)
	if err != nil {
		t.Fatalf("ComputeReconciliation failed: %v", err)
	}
	if !report.Balanced || report.TotalCredited != 30 || report.TotalDeducted != 20 || report.CurrentAvail != 10 {
		t.Fatalf("reconciliation invariant violated: %+v", report)
	}

	// 6. OzonLedgerAdapter roundtrip (Reserve -> CommitAfterS3 + Release)
	adapter := svc.OzonAdapter()
	runID := uuid.NewString()
	assetID := uuid.NewString()
	if err := adapter.Reserve(ctx, userID, runID, 2, "adapter-res:"+runID); err != nil {
		t.Fatalf("adapter.Reserve failed: %v", err)
	}
	if err := adapter.CommitAfterS3(ctx, userID, runID, assetID, "adapter-commit:"+runID); err != nil {
		t.Fatalf("adapter.CommitAfterS3 failed: %v", err)
	}
	if err := adapter.Release(ctx, userID, runID, 1, "adapter-rel:"+runID, "failed slot"); err != nil {
		t.Fatalf("adapter.Release failed: %v", err)
	}
	finalReport, err := svc.ComputeReconciliation(ctx, userID)
	if err != nil || !finalReport.Balanced || finalReport.CurrentAvail != 9 || finalReport.TotalDeducted != 21 {
		t.Fatalf("post-adapter reconciliation failed: report=%+v err=%v", finalReport, err)
	}
}

func openBillingTestDB(t *testing.T) *pg.DB {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pg.NewPool(ctx, dbURL, 10, 2, 5*time.Minute)
	if err != nil {
		t.Fatalf("NewPool failed: %v", err)
	}
	if _, err := db.RunMigrations(ctx, filepath.Join("..", "..", "..", "migrations")); err != nil {
		db.Close()
		t.Fatalf("RunMigrations failed: %v", err)
	}
	return db
}

func createTestUser(t *testing.T, db *pg.DB, phone string) string {
	t.Helper()
	ctx := context.Background()
	_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id IN (SELECT id FROM users WHERE phone = $1)`, phone)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE phone = $1`, phone)
	var id string
	err := db.Pool().QueryRow(ctx, `
		INSERT INTO users (phone, password_hash, available_quota, frozen_quota, total_generated, status)
		VALUES ($1, 'hash', 0, 0, 0, 'active')
		RETURNING id::text
	`, phone).Scan(&id)
	if err != nil {
		t.Fatalf("createTestUser failed: %v", err)
	}
	return id
}

func cleanupBillingTestUser(t *testing.T, db *pg.DB, userID string) {
	t.Helper()
	ctx := context.Background()
	_, _ = db.Pool().Exec(ctx, `DELETE FROM quota_ledger WHERE user_id = $1`, userID)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM redemption_codes WHERE redeemed_by = $1`, userID)
	_, _ = db.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
}

func ptr[T any](v T) *T {
	return &v
}
