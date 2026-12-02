package ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

func TestOpsServiceIntegrationWithPostgresAndRustFS(t *testing.T) {
	db := openOpsTestDB(t)
	defer db.Close()

	objStore := openOpsTestStorage(t)
	svc, err := NewService(db, objStore)
	if err != nil {
		t.Fatalf("NewService error: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	svc.SetClock(func() time.Time { return now })
	ctx := context.Background()

	// 1. Announcements CRUD & active window query
	activeAnn, err := svc.CreateAnnouncement(ctx, CreateAnnouncementRequest{
		Title:       "系统升级通知",
		BodyMD:      "今晚 **23:00** 例行维护",
		Level:       "warning",
		DisplayMode: "modal",
		IsPinned:    true,
		StartsAt:    now.Add(-1 * time.Hour),
		EndsAt:      now.Add(24 * time.Hour),
		Status:      "published",
	})
	if err != nil {
		t.Fatalf("CreateAnnouncement failed: %v", err)
	}
	expiredAnn, err := svc.CreateAnnouncement(ctx, CreateAnnouncementRequest{
		Title:       "已过期公告",
		BodyMD:      "old",
		Level:       "info",
		DisplayMode: "inbox",
		StartsAt:    now.Add(-48 * time.Hour),
		EndsAt:      now.Add(-24 * time.Hour),
		Status:      "published",
	})
	if err != nil {
		t.Fatalf("CreateAnnouncement expired failed: %v", err)
	}
	defer func() {
		_ = svc.DeleteAnnouncement(ctx, activeAnn.ID)
		_ = svc.DeleteAnnouncement(ctx, expiredAnn.ID)
	}()

	activeList, err := svc.ListActiveAnnouncements(ctx)
	if err != nil {
		t.Fatalf("ListActiveAnnouncements failed: %v", err)
	}
	foundActive, foundExpired := false, false
	for _, a := range activeList {
		if a.ID == activeAnn.ID {
			foundActive = true
		}
		if a.ID == expiredAnn.ID {
			foundExpired = true
		}
	}
	if !foundActive || foundExpired {
		t.Fatalf("unexpected active announcements filter: foundActive=%v foundExpired=%v", foundActive, foundExpired)
	}

	// 2. App releases + Tauri v2 Updater JSON + SemVer comparison + isForce
	_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE platform = 'windows-x86_64' AND version IN ('9.1.0', '9.2.0')`)
	rel1, err := svc.CreateRelease(ctx, CreateReleaseRequest{
		Platform:           domain.ReleasePlatformWindowsX64,
		Version:            "9.1.0",
		MinRequiredVersion: "9.0.0",
		IsForce:            false,
		ReleaseNotes:       "Initial 9.1",
		OSSObjectKey:       "assets/releases/windows-x86_64/9.1.0/setup.exe",
		DownloadURL:        "https://oss.example.com/setup-9.1.0.exe",
		Ed25519Signature:   "sig-9.1.0",
		Status:             "published",
	})
	if err != nil {
		t.Fatalf("CreateRelease 9.1.0 failed: %v", err)
	}
	rel2, err := svc.CreateRelease(ctx, CreateReleaseRequest{
		Platform:           domain.ReleasePlatformWindowsX64,
		Version:            "9.2.0",
		MinRequiredVersion: "9.1.0",
		IsForce:            false,
		ReleaseNotes:       "Feature 9.2",
		OSSObjectKey:       "assets/releases/windows-x86_64/9.2.0/setup.exe",
		DownloadURL:        "https://oss.example.com/setup-9.2.0.exe",
		Ed25519Signature:   "sig-9.2.0",
		Status:             "published",
	})
	if err != nil {
		t.Fatalf("CreateRelease 9.2.0 failed: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE id IN ($1, $2)`, rel1.ID, rel2.ID)
	}()

	minVer, err := svc.MinRequiredVersion(ctx, domain.ReleasePlatformWindowsX64)
	if err != nil || minVer != "9.1.0" {
		t.Fatalf("expected MinRequiredVersion 9.1.0, got %q err=%v", minVer, err)
	}

	updForce, hasUpd, err := svc.CheckUpdate(ctx, domain.ReleasePlatformWindowsX64, "9.0.5")
	if err != nil || !hasUpd || updForce.Version != "9.2.0" || !updForce.IsForce {
		t.Fatalf("expected forced update to 9.2.0 from 9.0.5, got upd=%+v has=%v err=%v", updForce, hasUpd, err)
	}

	updOpt, hasUpd, err := svc.CheckUpdate(ctx, domain.ReleasePlatformWindowsX64, "9.1.0")
	if err != nil || !hasUpd || updOpt.Version != "9.2.0" || updOpt.IsForce {
		t.Fatalf("expected optional update to 9.2.0 from 9.1.0, got upd=%+v has=%v err=%v", updOpt, hasUpd, err)
	}

	_, hasUpd, err = svc.CheckUpdate(ctx, domain.ReleasePlatformWindowsX64, "9.2.0")
	if err != nil || hasUpd {
		t.Fatalf("expected no update for latest 9.2.0, got has=%v err=%v", hasUpd, err)
	}

	// 3. Support group QR upload to permanent prefix + CRUD
	qrBytes := []byte("\x89PNG\r\n\x1a\nfake-qr-image-bytes")
	qrRes, err := svc.UploadSupportGroupQR(ctx, "group-ozon-1", "image/png", qrBytes)
	if err != nil {
		t.Fatalf("UploadSupportGroupQR failed: %v", err)
	}
	if !strings.HasPrefix(qrRes.ObjectKey, storage.PrefixAssetsWechatGroups) || storage.IsEphemeralKey(qrRes.ObjectKey) {
		t.Fatalf("QR must live in permanent assets/wechat-groups/, got %s", qrRes.ObjectKey)
	}

	sg, err := svc.CreateSupportGroup(ctx, CreateSupportGroupRequest{
		Name:        "Ozon 卖家交流 1 群",
		Tag:         "官方售后",
		Description: "工作日 9:30-21:00 在线答疑",
		JoinStatus:  "open",
		QRObjectKey: qrRes.ObjectKey,
		QRPublicURL: qrRes.PublicURL,
		SortOrder:   1,
	})
	if err != nil {
		t.Fatalf("CreateSupportGroup failed: %v", err)
	}
	defer func() { _ = svc.DeleteSupportGroup(ctx, sg.ID) }()

	enabledGroups, err := svc.ListEnabledSupportGroups(ctx)
	if err != nil || len(enabledGroups) == 0 {
		t.Fatalf("ListEnabledSupportGroups failed: len=%d err=%v", len(enabledGroups), err)
	}
}

func openOpsTestDB(t *testing.T) *pg.DB {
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

func openOpsTestStorage(t *testing.T) storage.ObjectStorage {
	t.Helper()
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT not set")
	}
	bucket := envDefault("TEST_S3_BUCKET", "e-commercial-box")
	ak := envDefault("TEST_S3_ACCESS_KEY", "rustfsadmin")
	sk := envDefault("TEST_S3_SECRET_KEY", "rustfsadmin")
	region := envDefault("TEST_S3_REGION", "us-east-1")
	adapter, err := storage.NewS3Adapter(context.Background(), config.StorageConfig{
		Provider:       config.StorageProviderRustFS,
		Endpoint:       endpoint,
		Region:         region,
		Bucket:         bucket,
		AccessKey:      ak,
		SecretKey:      sk,
		UsePathStyle:   true,
		PresignTTL:     15 * time.Minute,
		MaxUploadBytes: 20 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("NewS3Adapter failed: %v", err)
	}
	return adapter
}

func envDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
