package ops

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"e-commercial-box/server/backend/internal/domain"
)

// CreateRelease publishes or drafts a new client release entry.
func (s *Service) CreateRelease(ctx context.Context, req CreateReleaseRequest) (AppRelease, error) {
	rel := AppRelease{
		Platform:           req.Platform,
		Version:            strings.TrimSpace(req.Version),
		MinRequiredVersion: strings.TrimSpace(req.MinRequiredVersion),
		IsForce:            req.IsForce,
		ReleaseNotes:       strings.TrimSpace(req.ReleaseNotes),
		OSSObjectKey:       strings.TrimSpace(req.OSSObjectKey),
		DownloadURL:        strings.TrimSpace(req.DownloadURL),
		Ed25519Signature:   strings.TrimSpace(req.Ed25519Signature),
		Status:             cmp.Or(strings.TrimSpace(req.Status), "published"),
		PublishedAt:        s.now(),
	}
	if err := validateRelease(rel); err != nil {
		return AppRelease{}, err
	}
	err := s.db.Pool().QueryRow(ctx, `
		INSERT INTO app_releases (platform, version, min_required_version, is_force, release_notes, oss_object_key, download_url, ed25519_signature, status, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text, platform, version, min_required_version, is_force, release_notes, oss_object_key, download_url, ed25519_signature, status, published_at
	`, string(rel.Platform), rel.Version, rel.MinRequiredVersion, rel.IsForce, rel.ReleaseNotes, rel.OSSObjectKey, rel.DownloadURL, rel.Ed25519Signature, rel.Status, rel.PublishedAt).Scan(
		&rel.ID, &rel.Platform, &rel.Version, &rel.MinRequiredVersion, &rel.IsForce, &rel.ReleaseNotes, &rel.OSSObjectKey, &rel.DownloadURL, &rel.Ed25519Signature, &rel.Status, &rel.PublishedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return AppRelease{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "release version already exists for this platform")
		}
		return AppRelease{}, err
	}
	return rel, nil
}

// UpdateRelease updates release metadata (e.g. minRequiredVersion, isForce, status).
func (s *Service) UpdateRelease(ctx context.Context, id string, req UpdateReleaseRequest) (AppRelease, error) {
	rel, err := s.GetRelease(ctx, id)
	if err != nil {
		return AppRelease{}, err
	}
	applyReleasePatch(&rel, req)
	if err := validateRelease(rel); err != nil {
		return AppRelease{}, err
	}
	err = s.db.Pool().QueryRow(ctx, `
		UPDATE app_releases
		SET min_required_version = $1, is_force = $2, release_notes = $3, oss_object_key = $4, download_url = $5, ed25519_signature = $6, status = $7
		WHERE id = $8
		RETURNING id::text, platform, version, min_required_version, is_force, release_notes, oss_object_key, download_url, ed25519_signature, status, published_at
	`, rel.MinRequiredVersion, rel.IsForce, rel.ReleaseNotes, rel.OSSObjectKey, rel.DownloadURL, rel.Ed25519Signature, rel.Status, id).Scan(
		&rel.ID, &rel.Platform, &rel.Version, &rel.MinRequiredVersion, &rel.IsForce, &rel.ReleaseNotes, &rel.OSSObjectKey, &rel.DownloadURL, &rel.Ed25519Signature, &rel.Status, &rel.PublishedAt,
	)
	return rel, err
}

// DeleteRelease deletes a release record by ID.
func (s *Service) DeleteRelease(ctx context.Context, id string) error {
	tag, err := s.db.Pool().Exec(ctx, `DELETE FROM app_releases WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "release not found")
	}
	return nil
}

func applyReleasePatch(rel *AppRelease, req UpdateReleaseRequest) {
	if req.MinRequiredVersion != nil {
		rel.MinRequiredVersion = strings.TrimSpace(*req.MinRequiredVersion)
	}
	if req.IsForce != nil {
		rel.IsForce = *req.IsForce
	}
	if req.ReleaseNotes != nil {
		rel.ReleaseNotes = strings.TrimSpace(*req.ReleaseNotes)
	}
	if req.OSSObjectKey != nil {
		rel.OSSObjectKey = strings.TrimSpace(*req.OSSObjectKey)
	}
	if req.DownloadURL != nil {
		rel.DownloadURL = strings.TrimSpace(*req.DownloadURL)
	}
	if req.Ed25519Signature != nil {
		rel.Ed25519Signature = strings.TrimSpace(*req.Ed25519Signature)
	}
	if req.Status != nil {
		rel.Status = strings.TrimSpace(*req.Status)
	}
}

func validateRelease(r AppRelease) error {
	if !domain.IsValidReleasePlatform(string(r.Platform)) {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid release platform")
	}
	if _, err := domain.CompareSemVer(r.Version, "0.0.0"); err != nil {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid version semver")
	}
	if _, err := domain.CompareSemVer(r.MinRequiredVersion, "0.0.0"); err != nil {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid minRequiredVersion semver")
	}
	if r.DownloadURL == "" || r.OSSObjectKey == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "ossObjectKey and downloadUrl are required")
	}
	if !validChannelAssets(r) {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "installer does not match the release channel")
	}
	if r.Status != "draft" && r.Status != "published" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "status must be draft or published")
	}
	if r.Status == "published" && r.Ed25519Signature == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "ed25519Signature is required for published releases")
	}
	return nil
}
