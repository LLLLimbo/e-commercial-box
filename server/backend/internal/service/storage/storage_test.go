package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
)

func TestStorageKeyBuilders(t *testing.T) {
	up, err := EphemeralUploadKey("u1", "p1", "a1", ".PNG")
	if err != nil {
		t.Fatalf("EphemeralUploadKey error: %v", err)
	}
	if up != "ephemeral/uploads/u1/p1/a1.png" || !IsEphemeralKey(up) || IsPermanentAssetKey(up) {
		t.Fatalf("unexpected upload key: %s", up)
	}

	gen, err := EphemeralGeneratedKey("u1", "p1", "a2", "jpg")
	if err != nil || gen != "ephemeral/generated/u1/p1/a2.jpg" {
		t.Fatalf("unexpected generated key: %s, err=%v", gen, err)
	}

	rel, err := ReleaseAssetKey("windows-x86_64", "1.0.0", "setup.exe")
	if err != nil || rel != "assets/releases/windows-x86_64/1.0.0/setup.exe" || !IsPermanentAssetKey(rel) {
		t.Fatalf("unexpected release key: %s, err=%v", rel, err)
	}

	qr, err := SupportGroupQRKey("g1", "uuid-1")
	if err != nil || qr != "assets/wechat-groups/g1/uuid-1.png" || !IsPermanentAssetKey(qr) {
		t.Fatalf("unexpected qr key: %s, err=%v", qr, err)
	}

	if _, err := EphemeralUploadKey("../u1", "p1", "a1", "png"); err == nil {
		t.Fatalf("expected path traversal rejection")
	}
}

func TestPresignValidationAndPathStyle(t *testing.T) {
	ctx := context.Background()
	rustfsCfg := config.StorageConfig{
		Provider:       config.StorageProviderRustFS,
		Endpoint:       "http://localhost:9000",
		Region:         "us-east-1",
		Bucket:         "e-commercial-box",
		AccessKey:      "rustfsadmin",
		SecretKey:      "rustfsadmin",
		UsePathStyle:   true,
		PresignTTL:     15 * time.Minute,
		MaxUploadBytes: 20 * 1024 * 1024,
	}
	adapter, err := NewS3Adapter(ctx, rustfsCfg)
	if err != nil {
		t.Fatalf("NewS3Adapter error: %v", err)
	}
	if !adapter.UsePathStyle() {
		t.Fatalf("expected UsePathStyle=true for RustFS")
	}

	// Reject > 20MB
	_, err = adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:         "ephemeral/uploads/u1/p1/a1.png",
		ContentType: "image/png",
		FileSize:    20*1024*1024 + 1,
	})
	if !domain.IsCode(err, domain.CodeFileTooLarge) {
		t.Fatalf("expected CodeFileTooLarge, got %v", err)
	}

	// Reject unsupported Content-Type under default image rules
	_, err = adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:         "ephemeral/uploads/u1/p1/a1.txt",
		ContentType: "text/plain",
		FileSize:    128,
	})
	if !domain.IsCode(err, domain.CodeUnsupportedMediaType) {
		t.Fatalf("expected CodeUnsupportedMediaType, got %v", err)
	}

	// Custom binary package limit (300MB) and explicit Content-Type allowlist
	const maxReleaseBytes = 300 * 1024 * 1024
	relPut, err := adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:                 "assets/releases/windows-x86_64/1.0.0/setup.exe",
		ContentType:         "Application/Octet-Stream",
		FileSize:            120 * 1024 * 1024,
		MaxFileSize:         maxReleaseBytes,
		AllowedContentTypes: []string{"application/octet-stream", "application/x-msdownload"},
	})
	if err != nil || relPut.URL == "" {
		t.Fatalf("expected custom binary presign to succeed, got err=%v", err)
	}

	// Custom MaxFileSize rejection (> 300MB)
	_, err = adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:                 "assets/releases/windows-x86_64/1.0.0/setup.exe",
		ContentType:         "application/octet-stream",
		FileSize:            maxReleaseBytes + 1,
		MaxFileSize:         maxReleaseBytes,
		AllowedContentTypes: []string{"application/octet-stream"},
	})
	if !domain.IsCode(err, domain.CodeFileTooLarge) {
		t.Fatalf("expected CodeFileTooLarge for >300MB binary, got %v", err)
	}

	// Reject Content-Type not in custom list
	_, err = adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:                 "assets/releases/windows-x86_64/1.0.0/setup.exe",
		ContentType:         "text/plain",
		FileSize:            1024,
		MaxFileSize:         maxReleaseBytes,
		AllowedContentTypes: []string{"application/octet-stream"},
	})
	if !domain.IsCode(err, domain.CodeUnsupportedMediaType) {
		t.Fatalf("expected CodeUnsupportedMediaType for disallowed custom type, got %v", err)
	}

	// Wildcard */* allows any non-empty Content-Type but rejects empty
	if _, err := adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:                 "assets/releases/macos-aarch64/1.0.0/app.dmg",
		ContentType:         "application/x-apple-diskimage",
		FileSize:            64 * 1024 * 1024,
		MaxFileSize:         maxReleaseBytes,
		AllowedContentTypes: []string{"*/*"},
	}); err != nil {
		t.Fatalf("expected */* wildcard to allow valid non-empty Content-Type, got %v", err)
	}
	if _, err := adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:                 "assets/releases/macos-aarch64/1.0.0/app.dmg",
		ContentType:         "   ",
		FileSize:            1024,
		MaxFileSize:         maxReleaseBytes,
		AllowedContentTypes: []string{"*/*"},
	}); !domain.IsCode(err, domain.CodeUnsupportedMediaType) {
		t.Fatalf("expected */* wildcard to reject empty Content-Type, got %v", err)
	}

	// Verify Aliyun OSS virtual-hosted mode
	ossCfg := rustfsCfg
	ossCfg.Provider = config.StorageProviderAliyunOSS
	ossCfg.Endpoint = "https://oss-cn-hangzhou.aliyuncs.com"
	ossCfg.UsePathStyle = false
	ossAdapter, err := NewS3Adapter(ctx, ossCfg)
	if err != nil {
		t.Fatalf("NewS3Adapter OSS error: %v", err)
	}
	if ossAdapter.UsePathStyle() {
		t.Fatalf("expected UsePathStyle=false for Aliyun OSS")
	}
	getURL, err := ossAdapter.PresignedGetObject(ctx, "assets/wechat-groups/g1/qr.png", 15*time.Minute)
	if err != nil {
		t.Fatalf("OSS presign get error: %v", err)
	}
	if !strings.Contains(getURL, "e-commercial-box.oss-cn-hangzhou.aliyuncs.com") {
		t.Fatalf("expected virtual-hosted OSS URL, got %s", getURL)
	}
}

func TestRustFSS3Integration(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("TEST_S3_ENDPOINT not set")
	}

	bucket := envOrDefault("TEST_S3_BUCKET", "e-commercial-box")
	accessKey := envOrDefault("TEST_S3_ACCESS_KEY", "rustfsadmin")
	secretKey := envOrDefault("TEST_S3_SECRET_KEY", "rustfsadmin")
	region := envOrDefault("TEST_S3_REGION", "us-east-1")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	adapter, err := NewS3Adapter(ctx, config.StorageConfig{
		Provider:       config.StorageProviderRustFS,
		Endpoint:       endpoint,
		Region:         region,
		Bucket:         bucket,
		AccessKey:      accessKey,
		SecretKey:      secretKey,
		UsePathStyle:   true,
		PresignTTL:     15 * time.Minute,
		MaxUploadBytes: 20 * 1024 * 1024,
	})
	if err != nil {
		t.Fatalf("NewS3Adapter failed: %v", err)
	}

	// 1. Verify 7-day ephemeral/ lifecycle rule
	rules, err := adapter.GetBucketLifecycle(ctx)
	if err != nil {
		t.Fatalf("GetBucketLifecycle failed: %v", err)
	}
	found7Day := false
	for _, r := range rules {
		if r.Prefix == PrefixEphemeral && r.Status == "Enabled" && r.ExpirationDays == 7 {
			found7Day = true
			break
		}
	}
	if !found7Day {
		t.Fatalf("expected enabled 7-day lifecycle rule for ephemeral/, got %+v", rules)
	}

	// 2. Presigned PUT upload
	payload := []byte("fake-png-payload-for-integration-test")
	key, err := EphemeralUploadKey("u-test", "p-test", "a-presign", "png")
	if err != nil {
		t.Fatal(err)
	}
	putRes, err := adapter.PresignedPutObject(ctx, PresignPutRequest{
		Key:         key,
		ContentType: "image/png",
		FileSize:    int64(len(payload)),
	})
	if err != nil {
		t.Fatalf("PresignedPutObject failed: %v", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, putRes.URL, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "image/png")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HTTP PUT to presigned URL failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unexpected presigned PUT status: %d", resp.StatusCode)
	}

	// 3. HeadObject & Presigned GET verification
	meta, err := adapter.HeadObject(ctx, key)
	if err != nil {
		t.Fatalf("HeadObject failed: %v", err)
	}
	if meta.Size != int64(len(payload)) {
		t.Fatalf("expected size %d, got %d", len(payload), meta.Size)
	}

	getURL, err := adapter.PresignedGetObject(ctx, key, 15*time.Minute)
	if err != nil {
		t.Fatalf("PresignedGetObject failed: %v", err)
	}
	getResp, err := http.Get(getURL)
	if err != nil {
		t.Fatalf("HTTP GET presigned URL failed: %v", err)
	}
	defer func() { _ = getResp.Body.Close() }()
	gotBytes, err := io.ReadAll(getResp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("presigned GET payload mismatch")
	}

	// 4. Direct PutObject & GetObject
	genKey, err := EphemeralGeneratedKey("u-test", "p-test", "g-direct", "png")
	if err != nil {
		t.Fatal(err)
	}
	putOut, err := adapter.PutObject(ctx, genKey, "image/png", bytes.NewReader(payload), int64(len(payload)))
	if err != nil || putOut.ETag == "" {
		t.Fatalf("PutObject failed: out=%+v err=%v", putOut, err)
	}
	rc, objMeta, err := adapter.GetObject(ctx, genKey)
	if err != nil {
		t.Fatalf("GetObject failed: %v", err)
	}
	_ = rc.Close()
	if objMeta.ETag != putOut.ETag {
		t.Fatalf("expected matching ETag %q, got %q", putOut.ETag, objMeta.ETag)
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
