package config

import (
	"strings"
	"testing"
	"time"
)

func validBaseEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":       "postgres://ozon:pass@localhost:5432/ozon_studio?sslmode=disable",
		"S3_PROVIDER":        "rustfs",
		"S3_ENDPOINT":        "http://localhost:9000",
		"S3_BUCKET":          "e-commercial-box",
		"S3_ACCESS_KEY":      "rustfsadmin",
		"S3_SECRET_KEY":      "rustfsadmin",
		"JWT_SECRET":         "0123456789abcdef",
		"ADMIN_JWT_SECRET":   "fedcba9876543210",
		"REDEEM_HMAC_SECRET": "redeem-secret-12345",
		"AES_GCM_KEY":        strings.Repeat("ab", 32),
	}
}

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoadFromEnvValidRustFSDefaults(t *testing.T) {
	cfg, err := LoadFromEnv(mapLookup(validBaseEnv()))
	if err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	if !cfg.Storage.UsePathStyle {
		t.Fatalf("expected rustfs default UsePathStyle=true")
	}
	if cfg.Storage.PresignTTL != 15*time.Minute {
		t.Fatalf("expected 15m presign ttl, got %v", cfg.Storage.PresignTTL)
	}
	if cfg.Storage.MaxUploadBytes != 20*1024*1024 {
		t.Fatalf("expected 20MB max upload, got %d", cfg.Storage.MaxUploadBytes)
	}
	if len(cfg.Crypto.AESGCMKey) != 32 {
		t.Fatalf("expected 32-byte AES key, got %d", len(cfg.Crypto.AESGCMKey))
	}
	if cfg.Queue.Workers != 3 || cfg.Queue.PollInterval != time.Second || cfg.Queue.MaxActiveRunsPerUser != 5 {
		t.Fatalf("unexpected queue defaults: %+v", cfg.Queue)
	}
}

func TestLoadFromEnvAliyunOSSDefaults(t *testing.T) {
	env := validBaseEnv()
	env["S3_PROVIDER"] = "aliyun_oss"
	env["S3_ENDPOINT"] = "https://oss-cn-hangzhou.aliyuncs.com"
	cfg, err := LoadFromEnv(mapLookup(env))
	if err != nil {
		t.Fatalf("expected valid aliyun oss config, got %v", err)
	}
	if cfg.Storage.UsePathStyle {
		t.Fatalf("expected aliyun_oss default UsePathStyle=false (virtual-hosted)")
	}
}

func TestLoadFromEnvValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{"missing db", func(m map[string]string) { delete(m, "DATABASE_URL") }},
		{"bad provider", func(m map[string]string) { m["S3_PROVIDER"] = "invalid" }},
		{"short jwt", func(m map[string]string) { m["JWT_SECRET"] = "short" }},
		{"bad aes key", func(m map[string]string) { m["AES_GCM_KEY"] = "not-32-bytes" }},
		{"sms enabled missing fields", func(m map[string]string) { m["SMS_ENABLED"] = "true" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := validBaseEnv()
			tc.mutate(env)
			if _, err := LoadFromEnv(mapLookup(env)); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}
