package ozon

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
)

// PresignUpload validates 7-day gate, 20MB file limit, and 300MB project limit, returning a 15-min Presigned PUT URL.
func (s *Service) PresignUpload(ctx context.Context, userID, projectID string, in PresignUploadInput) (PresignUploadOutput, error) {
	p, err := s.requireEditableProject(ctx, userID, projectID)
	if err != nil {
		return PresignUploadOutput{}, err
	}
	if in.FileSize <= 0 || in.FileSize > maxSingleFileBytes {
		return PresignUploadOutput{}, domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, "file size must be between 1 byte and 20MB")
	}
	totalBytes, err := s.repo.TotalProjectAssetBytes(ctx, p.ID)
	if err != nil {
		return PresignUploadOutput{}, err
	}
	if totalBytes+in.FileSize > maxProjectBytes {
		return PresignUploadOutput{}, domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, "project total asset size exceeds 300MB limit")
	}
	assetID := uuid.NewString()
	key, err := storage.EphemeralUploadKey(userID, p.ID, assetID, extFromFileOrMime(in.FileName, in.MimeType))
	if err != nil {
		return PresignUploadOutput{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}
	res, err := s.storage.PresignedPutObject(ctx, storage.PresignPutRequest{
		Key: key, ContentType: in.MimeType, FileSize: in.FileSize,
	})
	if err != nil {
		return PresignUploadOutput{}, err
	}
	return PresignUploadOutput{
		AssetID: assetID, ObjectKey: key, UploadURL: res.URL, Headers: res.Headers, ExpiresAt: res.ExpiresAt,
	}, nil
}

// ConfirmUpload verifies the uploaded object in S3, measures dimensions/SHA256, and anchors identity_hash.
func (s *Service) ConfirmUpload(ctx context.Context, userID, projectID string, in ConfirmUploadInput) (AssetDTO, error) {
	p, err := s.requireEditableProject(ctx, userID, projectID)
	if err != nil {
		return AssetDTO{}, err
	}
	if !strings.HasPrefix(in.ObjectKey, storage.PrefixEphemeralUploads+userID+"/"+p.ID+"/") {
		return AssetDTO{}, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "invalid asset object key")
	}
	raw, etag, err := s.readUploadedObject(ctx, in.ObjectKey)
	if err != nil {
		return AssetDTO{}, err
	}
	imgMeta, err := InspectImage(raw)
	if err != nil {
		return AssetDTO{}, domain.NewError(domain.CodeUnsupportedMediaType, http.StatusBadRequest, "invalid image file")
	}
	kind := resolveUploadAssetKind(in.Kind)
	asset := AssetRow{
		ID: in.AssetID, ProjectID: p.ID, UserID: userID, Kind: kind, SortOrder: in.SortOrder,
		VersionNumber: 1, IsActive: true, FileName: in.FileName, ObjectKey: in.ObjectKey,
		ETag: etag, SHA256: imgMeta.SHA256, MimeType: imgMeta.MimeType, FileSize: int64(len(raw)),
		Width: imgMeta.Width, Height: imgMeta.Height, RatioValid: imgMeta.RatioValid,
		PublicMeta: map[string]any{"kind": kind}, ExpiresAt: p.ExpiresAt, CreatedAt: s.nowFn().UTC(),
	}
	if err := s.repo.CreateAsset(ctx, asset); err != nil {
		return AssetDTO{}, err
	}
	if kind == string(domain.AssetKindSourceMain) || p.IdentityHash == "" {
		_ = s.repo.SetProjectIdentityHash(ctx, p.ID, imgMeta.SHA256)
	}
	return toAssetDTO(asset), nil
}

func (s *Service) readUploadedObject(ctx context.Context, key string) ([]byte, string, error) {
	rc, objMeta, err := s.storage.GetObject(ctx, key)
	if err != nil {
		return nil, "", domain.NewError(domain.CodeNotFound, http.StatusBadRequest, "uploaded object not found in cloud storage")
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(io.LimitReader(rc, maxSingleFileBytes+1))
	if err != nil || int64(len(raw)) > maxSingleFileBytes {
		return nil, "", domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, "uploaded file exceeds 20MB limit")
	}
	return raw, objMeta.ETag, nil
}

func resolveUploadAssetKind(k string) string {
	if k == string(domain.AssetKindSourceMain) {
		return k
	}
	return string(domain.AssetKindSourceRef)
}

// GetAssetDownloadURL issues a 15-min Presigned GET URL if the asset has not expired (410 otherwise).
func (s *Service) GetAssetDownloadURL(ctx context.Context, userID, assetID string) (string, error) {
	asset, err := s.repo.GetAssetByID(ctx, userID, assetID)
	if err != nil {
		return "", err
	}
	if asset == nil {
		return "", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "asset not found")
	}
	if !s.nowFn().UTC().Before(asset.ExpiresAt) {
		return "", domain.ErrAssetExpiredFromCloud()
	}
	return s.storage.PresignedGetObject(ctx, asset.ObjectKey, 15*time.Minute)
}
