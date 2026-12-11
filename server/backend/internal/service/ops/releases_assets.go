package ops

import (
	"cmp"
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
)

const maxReleaseArtifactBytes int64 = 300 * 1024 * 1024

// PresignReleaseUpload issues a 15-minute PUT URL and 1-hour GET URL under assets/releases/.
func (s *Service) PresignReleaseUpload(ctx context.Context, req ReleaseUploadPresignRequest) (ReleaseUploadPresignResult, error) {
	if s.storage == nil {
		return ReleaseUploadPresignResult{}, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "object storage is not configured")
	}
	key, _, err := validateReleaseArtifactMeta(req.Platform, req.Version, req.Filename, req.FileSize)
	if err != nil {
		return ReleaseUploadPresignResult{}, err
	}
	ct := cmp.Or(strings.TrimSpace(req.ContentType), "application/octet-stream")

	putRes, err := s.storage.PresignedPutObject(ctx, storage.PresignPutRequest{
		Key:                 key,
		ContentType:         ct,
		FileSize:            req.FileSize,
		ExpiresIn:           15 * time.Minute,
		MaxFileSize:         maxReleaseArtifactBytes,
		AllowedContentTypes: []string{"*/*"},
	})
	if err != nil {
		return ReleaseUploadPresignResult{}, err
	}
	getURL, err := s.storage.PresignedGetObject(ctx, key, time.Hour)
	if err != nil {
		return ReleaseUploadPresignResult{}, err
	}
	return ReleaseUploadPresignResult{
		ObjectKey:   key,
		UploadURL:   putRes.URL,
		Headers:     putRes.Headers,
		DownloadURL: getURL,
		ExpiresAt:   putRes.ExpiresAt,
	}, nil
}

// UploadReleaseArtifact streams a desktop installer artifact to assets/releases/ while computing SHA-256.
func (s *Service) UploadReleaseArtifact(
	ctx context.Context,
	platform domain.ReleasePlatform,
	version, filename, contentType string,
	body ioReader,
	size int64,
) (ReleaseUploadResult, error) {
	if s.storage == nil {
		return ReleaseUploadResult{}, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "object storage is not configured")
	}
	if body == nil {
		return ReleaseUploadResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "artifact file stream is required")
	}
	key, cleanName, err := validateReleaseArtifactMeta(platform, version, filename, size)
	if err != nil {
		return ReleaseUploadResult{}, err
	}
	tmpFile, shaHex, actualSize, err := stageArtifactToTempFile(body, size)
	if err != nil {
		return ReleaseUploadResult{}, err
	}
	defer func() {
		name := tmpFile.Name()
		_ = tmpFile.Close()
		_ = os.Remove(name)
	}()

	ct := cmp.Or(strings.TrimSpace(contentType), "application/octet-stream")
	putRes, err := s.storage.PutObject(ctx, key, ct, tmpFile, actualSize)
	if err != nil {
		return ReleaseUploadResult{}, err
	}
	return ReleaseUploadResult{
		ObjectKey:   key,
		DownloadURL: "oss://" + key,
		Filename:    cleanName,
		FileSize:    actualSize,
		SHA256:      shaHex,
		ETag:        putRes.ETag,
	}, nil
}

// GetReleaseDownloadInfo checks object existence in storage and issues a 1-hour presigned GET URL.
func (s *Service) GetReleaseDownloadInfo(ctx context.Context, id string) (ReleaseDownloadInfo, error) {
	rel, err := s.GetRelease(ctx, id)
	if err != nil {
		return ReleaseDownloadInfo{}, err
	}
	if s.storage == nil {
		return ReleaseDownloadInfo{}, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "object storage is not configured")
	}
	meta, err := s.storage.HeadObject(ctx, rel.OSSObjectKey)
	if err != nil {
		if isStorageObjectNotFound(err) {
			return ReleaseDownloadInfo{Exists: false, ObjectKey: rel.OSSObjectKey}, nil
		}
		return ReleaseDownloadInfo{}, err
	}
	getURL, err := s.storage.PresignedGetObject(ctx, rel.OSSObjectKey, time.Hour)
	if err != nil {
		return ReleaseDownloadInfo{}, err
	}
	return ReleaseDownloadInfo{
		Exists:      true,
		ObjectKey:   rel.OSSObjectKey,
		DownloadURL: getURL,
		FileSize:    meta.Size,
		ETag:        meta.ETag,
		ContentType: meta.ContentType,
	}, nil
}
