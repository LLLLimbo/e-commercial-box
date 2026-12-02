package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"e-commercial-box/server/backend/internal/config"
	"e-commercial-box/server/backend/internal/domain"
)

var defaultAllowedImageTypes = map[string]struct{}{
	"image/jpeg": {},
	"image/png":  {},
	"image/webp": {},
}

type PresignPutRequest struct {
	Key         string
	ContentType string
	FileSize    int64
	ExpiresIn   time.Duration
}

type PresignPutResult struct {
	URL       string
	Headers   map[string]string
	ExpiresAt time.Time
}

type PutResult struct {
	ETag string
}

type ObjectMeta struct {
	Key         string
	ETag        string
	ContentType string
	Size        int64
}

type LifecycleRule struct {
	ID             string
	Prefix         string
	Status         string
	ExpirationDays int32
}

// ObjectStorage defines S3-compatible operations shared across RustFS and Aliyun OSS.
type ObjectStorage interface {
	PresignedPutObject(ctx context.Context, req PresignPutRequest) (PresignPutResult, error)
	PresignedGetObject(ctx context.Context, key string, expiresIn time.Duration) (string, error)
	PutObject(ctx context.Context, key string, contentType string, body io.Reader, size int64) (PutResult, error)
	GetObject(ctx context.Context, key string) (io.ReadCloser, ObjectMeta, error)
	HeadObject(ctx context.Context, key string) (ObjectMeta, error)
	GetBucketLifecycle(ctx context.Context) ([]LifecycleRule, error)
}

// S3Adapter implements ObjectStorage using aws-sdk-go-v2/service/s3.
type S3Adapter struct {
	client         *s3.Client
	presignClient  *s3.PresignClient
	bucket         string
	presignTTL     time.Duration
	maxUploadBytes int64
	usePathStyle   bool
}

// NewS3Adapter builds an S3Adapter configured for RustFS (UsePathStyle=true) or Aliyun OSS (Virtual-Hosted).
func NewS3Adapter(ctx context.Context, cfg config.StorageConfig) (*S3Adapter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	internalClient, err := buildS3Client(ctx, cfg, cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("create internal s3 client: %w", err)
	}

	presignSource := internalClient
	if pub := strings.TrimSpace(cfg.PublicEndpoint); pub != "" && pub != cfg.Endpoint {
		presignSource, err = buildS3Client(ctx, cfg, pub)
		if err != nil {
			return nil, fmt.Errorf("create public presign s3 client: %w", err)
		}
	}

	return &S3Adapter{
		client:         internalClient,
		presignClient:  s3.NewPresignClient(presignSource),
		bucket:         cfg.Bucket,
		presignTTL:     cfg.PresignTTL,
		maxUploadBytes: cfg.MaxUploadBytes,
		usePathStyle:   cfg.UsePathStyle,
	}, nil
}

func buildS3Client(ctx context.Context, cfg config.StorageConfig, endpoint string) (*s3.Client, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(
		ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")),
		awsconfig.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
		awsconfig.WithResponseChecksumValidation(aws.ResponseChecksumValidationWhenRequired),
	)
	if err != nil {
		return nil, err
	}
	return s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = cfg.UsePathStyle
	}), nil
}

// UsePathStyle reports whether path-style addressing is enabled on the underlying S3 client.
func (a *S3Adapter) UsePathStyle() bool {
	return a.usePathStyle
}

// PresignedPutObject issues a time-limited PUT URL constrained by Content-Type and <= 20MB file size.
func (a *S3Adapter) PresignedPutObject(ctx context.Context, req PresignPutRequest) (PresignPutResult, error) {
	if err := a.validateUploadRequest(req); err != nil {
		return PresignPutResult{}, err
	}
	ttl := req.ExpiresIn
	if ttl <= 0 {
		ttl = a.presignTTL
	}

	input := &s3.PutObjectInput{
		Bucket:        aws.String(a.bucket),
		Key:           aws.String(req.Key),
		ContentType:   aws.String(req.ContentType),
		ContentLength: aws.Int64(req.FileSize),
	}
	presigned, err := a.presignClient.PresignPutObject(ctx, input, s3.WithPresignExpires(ttl))
	if err != nil {
		return PresignPutResult{}, fmt.Errorf("presign put object: %w", err)
	}

	return PresignPutResult{
		URL: presigned.URL,
		Headers: map[string]string{
			"Content-Type": req.ContentType,
		},
		ExpiresAt: time.Now().UTC().Add(ttl),
	}, nil
}

// PresignedGetObject issues a time-limited GET URL for an object key.
func (a *S3Adapter) PresignedGetObject(ctx context.Context, key string, expiresIn time.Duration) (string, error) {
	if strings.TrimSpace(key) == "" {
		return "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "object key is required")
	}
	ttl := expiresIn
	if ttl <= 0 {
		ttl = a.presignTTL
	}
	presigned, err := a.presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(a.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("presign get object: %w", err)
	}
	return presigned.URL, nil
}

// PutObject uploads object bytes directly from the backend and returns its normalized ETag.
func (a *S3Adapter) PutObject(ctx context.Context, key string, contentType string, body io.Reader, size int64) (PutResult, error) {
	if strings.TrimSpace(key) == "" {
		return PutResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "object key is required")
	}
	input := &s3.PutObjectInput{
		Bucket:      aws.String(a.bucket),
		Key:         aws.String(key),
		Body:        body,
		ContentType: aws.String(contentType),
	}
	if size > 0 {
		input.ContentLength = aws.Int64(size)
	}
	out, err := a.client.PutObject(ctx, input)
	if err != nil {
		return PutResult{}, fmt.Errorf("put object %q: %w", key, err)
	}
	return PutResult{ETag: strings.Trim(aws.ToString(out.ETag), `"`)}, nil
}

// GetObject retrieves an object stream and metadata. Caller must close the returned reader.
func (a *S3Adapter) GetObject(ctx context.Context, key string) (io.ReadCloser, ObjectMeta, error) {
	out, err := a.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(a.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, ObjectMeta{}, fmt.Errorf("get object %q: %w", key, err)
	}
	meta := ObjectMeta{
		Key:         key,
		ETag:        strings.Trim(aws.ToString(out.ETag), `"`),
		ContentType: aws.ToString(out.ContentType),
		Size:        aws.ToInt64(out.ContentLength),
	}
	return out.Body, meta, nil
}

// HeadObject inspects object metadata without downloading its payload.
func (a *S3Adapter) HeadObject(ctx context.Context, key string) (ObjectMeta, error) {
	out, err := a.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(a.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return ObjectMeta{}, fmt.Errorf("head object %q: %w", key, err)
	}
	return ObjectMeta{
		Key:         key,
		ETag:        strings.Trim(aws.ToString(out.ETag), `"`),
		ContentType: aws.ToString(out.ContentType),
		Size:        aws.ToInt64(out.ContentLength),
	}, nil
}

// GetBucketLifecycle returns configured lifecycle rules on the target bucket.
func (a *S3Adapter) GetBucketLifecycle(ctx context.Context) ([]LifecycleRule, error) {
	out, err := a.client.GetBucketLifecycleConfiguration(ctx, &s3.GetBucketLifecycleConfigurationInput{
		Bucket: aws.String(a.bucket),
	})
	if err != nil {
		return nil, fmt.Errorf("get bucket lifecycle: %w", err)
	}
	rules := make([]LifecycleRule, 0, len(out.Rules))
	for _, r := range out.Rules {
		var prefix string
		if r.Filter != nil {
			prefix = aws.ToString(r.Filter.Prefix)
		}
		var days int32
		if r.Expiration != nil {
			days = aws.ToInt32(r.Expiration.Days)
		}
		rules = append(rules, LifecycleRule{
			ID:             aws.ToString(r.ID),
			Prefix:         prefix,
			Status:         string(r.Status),
			ExpirationDays: days,
		})
	}
	return rules, nil
}

func (a *S3Adapter) validateUploadRequest(req PresignPutRequest) error {
	if strings.TrimSpace(req.Key) == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "object key is required")
	}
	if req.FileSize <= 0 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "file size must be positive")
	}
	if req.FileSize > a.maxUploadBytes {
		return domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, fmt.Sprintf("file size exceeds limit of %d bytes", a.maxUploadBytes))
	}
	ct := strings.ToLower(strings.TrimSpace(req.ContentType))
	if _, ok := defaultAllowedImageTypes[ct]; !ok {
		return domain.NewError(domain.CodeUnsupportedMediaType, http.StatusBadRequest, fmt.Sprintf("unsupported content type %q", req.ContentType))
	}
	return nil
}
