package ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

func TestReleaseArtifactValidationAndDraftRules(t *testing.T) {
	if _, _, err := validateReleaseArtifactMeta(domain.ReleasePlatformWindowsX64, "1.2.3", "app.txt", 100); !domain.IsCode(err, domain.CodeInvalidArgument) {
		t.Fatalf("expected .txt filename rejection, got %v", err)
	}
	if _, _, err := validateReleaseArtifactMeta(domain.ReleasePlatformMacOSArm64, "1.2.3", "../evil.dmg", 100); !domain.IsCode(err, domain.CodeInvalidArgument) {
		t.Fatalf("expected path traversal rejection, got %v", err)
	}
	if _, _, err := validateReleaseArtifactMeta(domain.ReleasePlatformWindowsX64, "1.2.3", "setup.exe", maxReleaseArtifactBytes+1); !domain.IsCode(err, domain.CodeFileTooLarge) {
		t.Fatalf("expected >300MB rejection, got %v", err)
	}
	key, _, err := validateReleaseArtifactMeta(domain.ReleasePlatformMacOSX64, "1.2.3", "toolbox_1.2.3.app.tar.gz", 1024)
	if err != nil || key != "assets/releases/macos-x86_64/1.2.3/toolbox_1.2.3.app.tar.gz" {
		t.Fatalf("expected valid tar.gz key, got key=%q err=%v", key, err)
	}
	if err := validateRelease(AppRelease{
		Platform:           domain.ReleasePlatformWindowsX64,
		Version:            "1.0.0",
		MinRequiredVersion: "1.0.0",
		OSSObjectKey:       "assets/releases/windows-x86_64/1.0.0/setup.exe",
		DownloadURL:        "oss://assets/releases/windows-x86_64/1.0.0/setup.exe",
		Status:             "draft",
	}); err != nil {
		t.Fatalf("draft release without signature should be valid, got %v", err)
	}
	if err := validateRelease(AppRelease{
		Platform:           domain.ReleasePlatformWindowsX64,
		Version:            "1.0.0",
		MinRequiredVersion: "1.0.0",
		OSSObjectKey:       "assets/releases/windows-x86_64/1.0.0/setup.exe",
		DownloadURL:        "oss://assets/releases/windows-x86_64/1.0.0/setup.exe",
		Status:             "published",
	}); !domain.IsCode(err, domain.CodeInvalidArgument) {
		t.Fatalf("published release without signature must fail, got %v", err)
	}
}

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

	// 4. Release artifact presign, upload, head/download-info, draft->publish, oss:// CheckUpdate presign
	_, _ = db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE platform = 'macos-aarch64' AND version = '9.3.0'`)
	presignRes, err := svc.PresignReleaseUpload(ctx, ReleaseUploadPresignRequest{
		Platform: domain.ReleasePlatformMacOSArm64, Version: "9.3.0", Filename: "toolbox-9.3.0.dmg", FileSize: 2048,
	})
	if err != nil || !strings.HasPrefix(presignRes.ObjectKey, "assets/releases/macos-aarch64/9.3.0/") || presignRes.UploadURL == "" {
		t.Fatalf("PresignReleaseUpload failed: res=%+v err=%v", presignRes, err)
	}

	payload := []byte("mock-dmg-installer-binary-content")
	expectedSum := sha256.Sum256(payload)
	upRes, err := svc.UploadReleaseArtifact(ctx, domain.ReleasePlatformMacOSArm64, "9.3.0", "toolbox-9.3.0.dmg", "application/x-apple-diskimage", bytes.NewReader(payload), int64(len(payload)))
	if err != nil || upRes.SHA256 != hex.EncodeToString(expectedSum[:]) || upRes.DownloadURL != "oss://"+upRes.ObjectKey {
		t.Fatalf("UploadReleaseArtifact failed: res=%+v err=%v", upRes, err)
	}

	// Non-existent object key returns exists=false gracefully
	missingRel, err := svc.CreateRelease(ctx, CreateReleaseRequest{
		Platform: domain.ReleasePlatformMacOSArm64, Version: "9.3.0", MinRequiredVersion: "9.0.0",
		OSSObjectKey: "assets/releases/macos-aarch64/9.3.0/missing.dmg", DownloadURL: "oss://assets/releases/macos-aarch64/9.3.0/missing.dmg", Status: "draft",
	})
	if err != nil {
		t.Fatalf("CreateRelease draft failed: %v", err)
	}
	defer func() { _ = svc.DeleteRelease(ctx, missingRel.ID) }()
	missInfo, err := svc.GetReleaseDownloadInfo(ctx, missingRel.ID)
	if err != nil || missInfo.Exists {
		t.Fatalf("expected exists=false for missing object without error, got info=%+v err=%v", missInfo, err)
	}

	// Update to uploaded key + publish with signature -> GetReleaseDownloadInfo & CheckUpdate presign URL
	sig := "ed25519-sig-9.3.0"
	pubRel, err := svc.UpdateRelease(ctx, missingRel.ID, UpdateReleaseRequest{
		OSSObjectKey: &upRes.ObjectKey, DownloadURL: &upRes.DownloadURL, Ed25519Signature: &sig, Status: ptrStr("published"),
	})
	if err != nil {
		t.Fatalf("UpdateRelease publish failed: %v", err)
	}
	dlInfo, err := svc.GetReleaseDownloadInfo(ctx, pubRel.ID)
	if err != nil || !dlInfo.Exists || dlInfo.FileSize != int64(len(payload)) || !strings.HasPrefix(dlInfo.DownloadURL, "http") {
		t.Fatalf("GetReleaseDownloadInfo failed: info=%+v err=%v", dlInfo, err)
	}
	updMac, hasUpd, err := svc.CheckUpdate(ctx, domain.ReleasePlatformMacOSArm64, "9.1.0")
	if err != nil || !hasUpd || !strings.HasPrefix(updMac.URL, "http") || strings.HasPrefix(updMac.URL, "oss://") {
		t.Fatalf("CheckUpdate expected presigned HTTP URL for oss:// release, got upd=%+v has=%v err=%v", updMac, hasUpd, err)
	}
}

func ptrStr(s string) *string { return &s }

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
