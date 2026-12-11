package ops

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
)

// GetRelease fetches a single release by ID.
func (s *Service) GetRelease(ctx context.Context, id string) (AppRelease, error) {
	var rel AppRelease
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, platform, version, min_required_version, is_force, release_notes, oss_object_key, download_url, ed25519_signature, status, published_at
		FROM app_releases WHERE id = $1
	`, id).Scan(&rel.ID, &rel.Platform, &rel.Version, &rel.MinRequiredVersion, &rel.IsForce, &rel.ReleaseNotes, &rel.OSSObjectKey, &rel.DownloadURL, &rel.Ed25519Signature, &rel.Status, &rel.PublishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AppRelease{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "release not found")
	}
	return rel, err
}

// ListReleases lists all app releases ordered by published_at desc.
func (s *Service) ListReleases(ctx context.Context, platformFilter string) ([]AppRelease, error) {
	query := `
		SELECT id::text, platform, version, min_required_version, is_force, release_notes, oss_object_key, download_url, ed25519_signature, status, published_at
		FROM app_releases`
	var args []any
	if strings.TrimSpace(platformFilter) != "" {
		query += ` WHERE platform = $1`
		args = append(args, strings.TrimSpace(platformFilter))
	}
	query += ` ORDER BY published_at DESC`

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AppRelease, 0)
	for rows.Next() {
		var r AppRelease
		if err := rows.Scan(&r.ID, &r.Platform, &r.Version, &r.MinRequiredVersion, &r.IsForce, &r.ReleaseNotes, &r.OSSObjectKey, &r.DownloadURL, &r.Ed25519Signature, &r.Status, &r.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MinRequiredVersion implements middleware.VersionPolicyProvider using the highest SemVer published release.
func (s *Service) MinRequiredVersion(ctx context.Context, platform domain.ReleasePlatform) (string, error) {
	latest, found, err := s.latestPublishedRelease(ctx, platform)
	if err != nil || !found {
		return "", err
	}
	return latest.MinRequiredVersion, nil
}

// CheckUpdate returns Tauri v2 updater JSON when a newer published version exists for platform.
func (s *Service) CheckUpdate(ctx context.Context, platform domain.ReleasePlatform, currentVersion string) (*TauriUpdateResponse, bool, error) {
	platform = domain.NormalizeReleasePlatform(string(platform))
	if !domain.IsValidReleasePlatform(string(platform)) {
		return nil, false, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid platform")
	}
	if _, err := domain.CompareSemVer(currentVersion, "0.0.0"); err != nil {
		return nil, false, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid currentVersion semver")
	}

	latest, found, err := s.latestPublishedRelease(ctx, platform)
	if err != nil || !found {
		return nil, false, err
	}
	cmpLatest, err := domain.CompareSemVer(latest.Version, currentVersion)
	if err != nil || cmpLatest <= 0 {
		return nil, false, nil
	}
	cmpMin, err := domain.CompareSemVer(currentVersion, latest.MinRequiredVersion)
	isForce := latest.IsForce || (err == nil && cmpMin < 0)

	downloadURL := latest.DownloadURL
	if s.shouldPresignReleaseURL(latest) {
		presigned, presignErr := s.storage.PresignedGetObject(ctx, latest.OSSObjectKey, time.Hour)
		if presignErr != nil {
			return nil, false, presignErr
		}
		downloadURL = presigned
	}

	return &TauriUpdateResponse{
		Version:            latest.Version,
		Notes:              latest.ReleaseNotes,
		PubDate:            latest.PublishedAt.UTC().Format(time.RFC3339),
		URL:                downloadURL,
		Signature:          latest.Ed25519Signature,
		IsForce:            isForce,
		MinRequiredVersion: latest.MinRequiredVersion,
	}, true, nil
}

func (s *Service) shouldPresignReleaseURL(rel AppRelease) bool {
	if s.storage == nil || !storage.IsPermanentAssetKey(rel.OSSObjectKey) {
		return false
	}
	return rel.DownloadURL == "" || strings.HasPrefix(rel.DownloadURL, "oss://") || rel.DownloadURL == rel.OSSObjectKey
}

func (s *Service) latestPublishedRelease(ctx context.Context, platform domain.ReleasePlatform) (AppRelease, bool, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT id::text, platform, version, min_required_version, is_force, release_notes, oss_object_key, download_url, ed25519_signature, status, published_at
		FROM app_releases
		WHERE platform = $1 AND status = 'published'
	`, string(platform))
	if err != nil {
		return AppRelease{}, false, err
	}
	defer rows.Close()

	var best AppRelease
	var hasBest bool
	for rows.Next() {
		var r AppRelease
		if err := rows.Scan(&r.ID, &r.Platform, &r.Version, &r.MinRequiredVersion, &r.IsForce, &r.ReleaseNotes, &r.OSSObjectKey, &r.DownloadURL, &r.Ed25519Signature, &r.Status, &r.PublishedAt); err != nil {
			return AppRelease{}, false, err
		}
		if !hasBest {
			best = r
			hasBest = true
			continue
		}
		if cmp, cmpErr := domain.CompareSemVer(r.Version, best.Version); cmpErr == nil && cmp > 0 {
			best = r
		}
	}
	return best, hasBest, rows.Err()
}
