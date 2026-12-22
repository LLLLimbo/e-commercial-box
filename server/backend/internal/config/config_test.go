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

func TestLoadFromEnvLogtoModes(t *testing.T) {
	t.Run("free plan id_token mode defaults", func(t *testing.T) {
		env := validBaseEnv()
		env["LOGTO_ENABLED"] = "true"
		env["LOGTO_ENDPOINT"] = "https://prod.example.logto.app/"
		env["LOGTO_DESKTOP_CLIENT_ID"] = "desktop-client-1"
		env["LOGTO_ALLOWED_CLIENT_IDS"] = "web-client-2,desktop-client-1"
		cfg, err := LoadFromEnv(mapLookup(env))
		if err != nil {
			t.Fatalf("expected valid logto config, got %v", err)
		}
		if cfg.Logto.Issuer != "https://prod.example.logto.app/oidc" || cfg.Logto.JWKSURL != "https://prod.example.logto.app/oidc/jwks" {
			t.Fatalf("unexpected derived endpoints: %+v", cfg.Logto)
		}
		if cfg.Logto.TokenUse() != TokenUseIDToken {
			t.Fatalf("expected id_token mode, got %s", cfg.Logto.TokenUse())
		}
		if len(cfg.Logto.AllowedClientIDs) != 2 || !cfg.Logto.LegacyAuthEnabled {
			t.Fatalf("unexpected allowed/legacy fields: %+v", cfg.Logto)
		}
		if len(cfg.Logto.RedirectPorts) != 5 || cfg.Logto.RedirectPorts[0] != 41731 {
			t.Fatalf("unexpected default redirect ports: %+v", cfg.Logto.RedirectPorts)
		}
	})

	t.Run("pro api resource access_token mode", func(t *testing.T) {
		env := validBaseEnv()
		env["LOGTO_ENABLED"] = "true"
		env["LOGTO_ENDPOINT"] = "https://dev.example.logto.app"
		env["LOGTO_DESKTOP_CLIENT_ID"] = "desktop-dev"
		env["LOGTO_API_RESOURCE"] = "https://dev.ecommercialbox.xzg.info/api"
		env["AUTH_LEGACY_ENABLED"] = "false"
		cfg, err := LoadFromEnv(mapLookup(env))
		if err != nil {
			t.Fatalf("expected valid pro logto config, got %v", err)
		}
		if cfg.Logto.TokenUse() != TokenUseAccessToken || cfg.Logto.LegacyAuthEnabled {
			t.Fatalf("unexpected pro mode flags: %+v", cfg.Logto)
		}
	})

	t.Run("validation rejects incomplete or unsafe logto config", func(t *testing.T) {
		cases := []map[string]string{
			{"LOGTO_ENABLED": "true"},
			{"LOGTO_ENABLED": "true", "LOGTO_ENDPOINT": "https://dev.example.logto.app", "LOGTO_DESKTOP_CLIENT_ID": "c", "LOGTO_M2M_APP_ID": "only-id"},
			{"LOGTO_ENABLED": "false", "AUTH_LEGACY_ENABLED": "false"},
			{"APP_ENV": "production", "LOGTO_ENABLED": "true", "LOGTO_ENDPOINT": "http://dev.example.logto.app", "LOGTO_DESKTOP_CLIENT_ID": "c"},
		}
		for _, extra := range cases {
			env := validBaseEnv()
			for k, v := range extra {
				env[k] = v
			}
			if _, err := LoadFromEnv(mapLookup(env)); err == nil {
				t.Fatalf("expected validation error for %+v", extra)
			}
		}
	})
}
