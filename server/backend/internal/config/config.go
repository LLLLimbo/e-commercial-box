package config

import (
	"os"
	"strings"
	"time"
)

const (
	StorageProviderRustFS    = "rustfs"
	StorageProviderAliyunOSS = "aliyun_oss"

	defaultHTTPAddr       = ":8080"
	defaultMigrationsDir  = "migrations"
	defaultPresignTTL     = 15 * time.Minute
	defaultMaxUploadBytes = 20 * 1024 * 1024
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	App     AppConfig
	DB      DBConfig
	Storage StorageConfig
	Auth    AuthConfig
	Crypto  CryptoConfig
	SMS     SMSConfig
	Logto   LogtoConfig
	Queue   QueueConfig
}

type QueueConfig struct {
	Workers              int
	PollInterval         time.Duration
	MaxActiveRunsPerUser int
}

type AppConfig struct {
	Env                string
	HTTPAddr           string
	MigrationsDir      string
	AutoMigrate        bool
	CORSAllowedOrigins []string
}

type DBConfig struct {
	DatabaseURL     string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
}

type StorageConfig struct {
	Provider       string
	Endpoint       string
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
	UsePathStyle   bool
	PresignTTL     time.Duration
	MaxUploadBytes int64
}

type AuthConfig struct {
	JWTSecret        string
	AdminJWTSecret   string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	RedeemHMACSecret string
}

type CryptoConfig struct {
	AESGCMKey []byte
}

type SMSConfig struct {
	Enabled              bool
	AccessKeyID          string
	AccessKeySecret      string
	SignName             string
	RegisterTemplateCode string
	ResetTemplateCode    string
}

// Load reads configuration from process environment variables and validates it.
func Load() (Config, error) {
	return LoadFromEnv(os.LookupEnv)
}

// LoadFromEnv loads configuration using the supplied lookup function and validates it.
func LoadFromEnv(lookup func(string) (string, bool)) (Config, error) {
	var cfg Config
	cfg.App = loadAppConfig(lookup)
	cfg.DB = loadDBConfig(lookup)
	cfg.Storage = loadStorageConfig(lookup)
	cfg.Auth = loadAuthConfig(lookup)

	aesKey, err := parseAESKey(getEnv(lookup, "AES_GCM_KEY", ""))
	if err != nil {
		return Config{}, err
	}
	cfg.Crypto = CryptoConfig{AESGCMKey: aesKey}
	cfg.SMS = loadSMSConfig(lookup)
	cfg.Logto = loadLogtoConfig(lookup)
	cfg.Queue = loadQueueConfig(lookup)

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func loadAppConfig(lookup func(string) (string, bool)) AppConfig {
	originsRaw := getEnv(lookup, "CORS_ALLOWED_ORIGINS", "*")
	var origins []string
	for _, item := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return AppConfig{
		Env:                getEnv(lookup, "APP_ENV", "development"),
		HTTPAddr:           getEnv(lookup, "HTTP_ADDR", defaultHTTPAddr),
		MigrationsDir:      getEnv(lookup, "MIGRATIONS_DIR", defaultMigrationsDir),
		AutoMigrate:        getBoolEnv(lookup, "AUTO_MIGRATE", true),
		CORSAllowedOrigins: origins,
	}
}

func loadDBConfig(lookup func(string) (string, bool)) DBConfig {
	return DBConfig{
		DatabaseURL:     getEnv(lookup, "DATABASE_URL", ""),
		MaxConns:        int32(getIntEnv(lookup, "DB_MAX_CONNS", 20)),
		MinConns:        int32(getIntEnv(lookup, "DB_MIN_CONNS", 2)),
		MaxConnLifetime: getDurationEnv(lookup, "DB_MAX_CONN_LIFETIME", 30*time.Minute),
	}
}

func loadStorageConfig(lookup func(string) (string, bool)) StorageConfig {
	provider := strings.ToLower(getEnv(lookup, "S3_PROVIDER", StorageProviderRustFS))
	defaultPathStyle := provider == StorageProviderRustFS
	endpoint := firstNonEmpty(lookup, "S3_ENDPOINT", "ALIYUN_OSS_S3_ENDPOINT")
	region := firstNonEmpty(lookup, "S3_REGION", "ALIYUN_OSS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	return StorageConfig{
		Provider:       provider,
		Endpoint:       endpoint,
		PublicEndpoint: getEnv(lookup, "S3_PUBLIC_ENDPOINT", ""),
		Region:         region,
		Bucket:         firstNonEmpty(lookup, "S3_BUCKET", "ALIYUN_OSS_BUCKET"),
		AccessKey:      firstNonEmpty(lookup, "S3_ACCESS_KEY", "ALIYUN_ACCESS_KEY_ID"),
		SecretKey:      firstNonEmpty(lookup, "S3_SECRET_KEY", "ALIYUN_ACCESS_KEY_SECRET"),
		UsePathStyle:   getBoolEnv(lookup, "S3_USE_PATH_STYLE", defaultPathStyle),
		PresignTTL:     getDurationEnv(lookup, "S3_PRESIGN_TTL", defaultPresignTTL),
		MaxUploadBytes: int64(getIntEnv(lookup, "S3_MAX_UPLOAD_BYTES", defaultMaxUploadBytes)),
	}
}

func loadAuthConfig(lookup func(string) (string, bool)) AuthConfig {
	return AuthConfig{
		JWTSecret:        getEnv(lookup, "JWT_SECRET", ""),
		AdminJWTSecret:   getEnv(lookup, "ADMIN_JWT_SECRET", ""),
		AccessTokenTTL:   getDurationEnv(lookup, "JWT_ACCESS_TTL", 15*time.Minute),
		RefreshTokenTTL:  getDurationEnv(lookup, "JWT_REFRESH_TTL", 30*24*time.Hour),
		RedeemHMACSecret: getEnv(lookup, "REDEEM_HMAC_SECRET", ""),
	}
}

func loadSMSConfig(lookup func(string) (string, bool)) SMSConfig {
	ak := firstNonEmpty(lookup, "SMS_ACCESS_KEY_ID", "ALIYUN_ACCESS_KEY_ID")
	sk := firstNonEmpty(lookup, "SMS_ACCESS_KEY_SECRET", "ALIYUN_ACCESS_KEY_SECRET")
	return SMSConfig{
		Enabled:              getBoolEnv(lookup, "SMS_ENABLED", ak != "" && sk != ""),
		AccessKeyID:          ak,
		AccessKeySecret:      sk,
		SignName:             firstNonEmpty(lookup, "SMS_SIGN_NAME", "ALIYUN_SMS_SIGN_NAME"),
		RegisterTemplateCode: firstNonEmpty(lookup, "SMS_REGISTER_TEMPLATE_CODE", "ALIYUN_SMS_REGISTER_TEMPLATE_CODE"),
		ResetTemplateCode:    firstNonEmpty(lookup, "SMS_RESET_TEMPLATE_CODE", "ALIYUN_SMS_RESET_TEMPLATE_CODE"),
	}
}

func loadQueueConfig(lookup func(string) (string, bool)) QueueConfig {
	workers := getIntEnv(lookup, "QUEUE_WORKERS", 3)
	if workers < 1 {
		workers = 1
	}
	poll := getDurationEnv(lookup, "QUEUE_POLL_INTERVAL", time.Second)
	if poll < 100*time.Millisecond {
		poll = 100 * time.Millisecond
	}
	maxActive := getIntEnv(lookup, "QUEUE_MAX_ACTIVE_PER_USER", 5)
	if maxActive < 1 {
		maxActive = 1
	}
	return QueueConfig{
		Workers:              workers,
		PollInterval:         poll,
		MaxActiveRunsPerUser: maxActive,
	}
}
