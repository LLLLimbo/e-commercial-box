package ops

import (
	"bytes"
	"cmp"
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
)

const maxQRImageBytes = 5 * 1024 * 1024

// ListSupportGroups returns all support groups for admin configuration.
func (s *Service) ListSupportGroups(ctx context.Context) ([]SupportGroup, error) {
	return s.querySupportGroups(ctx, false)
}

// ListEnabledSupportGroups returns enabled support groups with fresh presigned URLs for clients.
func (s *Service) ListEnabledSupportGroups(ctx context.Context) ([]SupportGroup, error) {
	groups, err := s.querySupportGroups(ctx, true)
	if err != nil {
		return nil, err
	}
	if s.storage == nil {
		return groups, nil
	}
	for i := range groups {
		if storage.IsPermanentAssetKey(groups[i].QRObjectKey) {
			if url, presignErr := s.storage.PresignedGetObject(ctx, groups[i].QRObjectKey, time.Hour); presignErr == nil {
				groups[i].QRPublicURL = url
			}
		}
	}
	return groups, nil
}

// UploadSupportGroupQR stores a QR code image under the permanent assets/wechat-groups/ prefix.
func (s *Service) UploadSupportGroupQR(ctx context.Context, groupID, contentType string, data []byte) (QRUploadResult, error) {
	if s.storage == nil {
		return QRUploadResult{}, domain.NewError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "object storage is not configured")
	}
	if len(data) == 0 {
		return QRUploadResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "qr image file is empty")
	}
	if len(data) > maxQRImageBytes {
		return QRUploadResult{}, domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, "qr image exceeds 5MB limit")
	}
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		return QRUploadResult{}, domain.NewError(domain.CodeUnsupportedMediaType, http.StatusBadRequest, "unsupported qr image type")
	}
	gid := cmp.Or(strings.TrimSpace(groupID), "shared")
	key, err := storage.SupportGroupQRKey(gid, uuid.NewString())
	if err != nil {
		return QRUploadResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}
	putRes, err := s.storage.PutObject(ctx, key, ct, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return QRUploadResult{}, err
	}
	url, err := s.storage.PresignedGetObject(ctx, key, time.Hour)
	if err != nil {
		return QRUploadResult{}, err
	}
	return QRUploadResult{ObjectKey: key, PublicURL: url, ETag: putRes.ETag}, nil
}

func (s *Service) querySupportGroups(ctx context.Context, enabledOnly bool) ([]SupportGroup, error) {
	query := `
		SELECT id::text, name, tag, description, join_status, qr_object_key, qr_public_url, sort_order, enabled, updated_at
		FROM support_groups`
	if enabledOnly {
		query += ` WHERE enabled = true`
	}
	query += ` ORDER BY sort_order ASC, updated_at DESC`
	rows, err := s.db.Pool().Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SupportGroup, 0)
	for rows.Next() {
		var g SupportGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Tag, &g.Description, &g.JoinStatus, &g.QRObjectKey, &g.QRPublicURL, &g.SortOrder, &g.Enabled, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
