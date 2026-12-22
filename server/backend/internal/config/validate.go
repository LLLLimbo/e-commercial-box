package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Validate checks required fields and invariants.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DB.DatabaseURL) == "" {
		return errors.New("DATABASE_URL is required")
	}
	if err := c.Storage.Validate(); err != nil {
		return err
	}
	if err := c.Auth.Validate(); err != nil {
		return err
	}
	if len(c.Crypto.AESGCMKey) != 32 {
		return errors.New("AES_GCM_KEY must decode to 32 bytes for AES-256-GCM")
	}
	if err := c.Logto.ValidateForEnv(c.App.Env); err != nil {
		return err
	}
	return c.SMS.Validate()
}

// Validate checks object storage configuration fields.
func (s StorageConfig) Validate() error {
	if s.Provider != StorageProviderRustFS && s.Provider != StorageProviderAliyunOSS {
		return fmt.Errorf("unsupported S3_PROVIDER %q", s.Provider)
	}
	if strings.TrimSpace(s.Endpoint) == "" {
		return errors.New("S3_ENDPOINT is required")
	}
	if strings.TrimSpace(s.Bucket) == "" {
		return errors.New("S3_BUCKET is required")
	}
	if strings.TrimSpace(s.AccessKey) == "" || strings.TrimSpace(s.SecretKey) == "" {
		return errors.New("S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	if s.PresignTTL <= 0 || s.MaxUploadBytes <= 0 {
		return errors.New("S3_PRESIGN_TTL and S3_MAX_UPLOAD_BYTES must be positive")
	}
	return nil
}

// Validate checks authentication secret lengths.
func (a AuthConfig) Validate() error {
	for name, val := range map[string]string{
		"JWT_SECRET":         a.JWTSecret,
		"ADMIN_JWT_SECRET":   a.AdminJWTSecret,
		"REDEEM_HMAC_SECRET": a.RedeemHMACSecret,
	} {
		if len(val) < 16 {
			return fmt.Errorf("%s must be at least 16 characters", name)
		}
	}
	return nil
}

// Validate checks SMS credentials when SMS sending is enabled.
func (s SMSConfig) Validate() error {
	if !s.Enabled {
		return nil
	}
	if s.AccessKeyID == "" || s.AccessKeySecret == "" || s.SignName == "" || s.RegisterTemplateCode == "" {
		return errors.New("SMS credentials and template config are required when SMS_ENABLED=true")
	}
	return nil
}

func parseAESKey(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("AES_GCM_KEY is required")
	}
	if len(trimmed) == 64 {
		decoded, err := hex.DecodeString(trimmed)
		if err != nil {
			return nil, fmt.Errorf("invalid hex AES_GCM_KEY: %w", err)
		}
		return decoded, nil
	}
	if len(trimmed) == 32 {
		return []byte(trimmed), nil
	}
	return nil, errors.New("AES_GCM_KEY must be 64 hex chars or 32 raw bytes")
}
