package ozon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// CreateAsset inserts a new project_assets record.
func (r *Repo) CreateAsset(ctx context.Context, a AssetRow) error {
	metaJSON, _ := json.Marshal(a.PublicMeta)
	_, err := r.pool.Exec(ctx,
		`INSERT INTO project_assets (
			id, project_id, user_id, section_id, run_id, kind, sort_order, version_number,
			is_active, file_name, object_key, etag, sha256, mime_type, file_size,
			width, height, ratio_valid, public_meta, expires_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`,
		a.ID, a.ProjectID, a.UserID, a.SectionID, a.RunID, a.Kind, a.SortOrder, a.VersionNumber,
		a.IsActive, a.FileName, a.ObjectKey, a.ETag, a.SHA256, a.MimeType, a.FileSize,
		a.Width, a.Height, a.RatioValid, metaJSON, a.ExpiresAt, a.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("create project asset: %w", err)
	}
	return nil
}

// GetAssetByID fetches an asset owned by userID.
func (r *Repo) GetAssetByID(ctx context.Context, userID, assetID string) (*AssetRow, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT a.id, a.project_id, a.user_id, a.section_id, a.run_id, a.kind, a.sort_order, a.version_number,
			a.is_active, a.file_name, a.object_key, a.etag, COALESCE(a.sha256,''), a.mime_type, a.file_size,
			COALESCE(a.width,0), COALESCE(a.height,0), COALESCE(a.ratio_valid,false), a.public_meta, a.expires_at, a.created_at
		 FROM project_assets a
		 JOIN projects p ON p.id = a.project_id
		 WHERE a.id = $1 AND a.user_id = $2 AND p.deleted_at IS NULL`,
		assetID, userID,
	)
	a, err := scanAsset(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &a, err
}

// ListProjectAssets returns all assets for a project ordered by kind and sort_order.
func (r *Repo) ListProjectAssets(ctx context.Context, projectID string) ([]AssetRow, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, project_id, user_id, section_id, run_id, kind, sort_order, version_number,
			is_active, file_name, object_key, etag, COALESCE(sha256,''), mime_type, file_size,
			COALESCE(width,0), COALESCE(height,0), COALESCE(ratio_valid,false), public_meta, expires_at, created_at
		 FROM project_assets WHERE project_id = $1 ORDER BY sort_order ASC, created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssetRow
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func scanAsset(row pgx.Row) (AssetRow, error) {
	var a AssetRow
	var secID, runID sql.NullString
	var metaRaw []byte
	err := row.Scan(
		&a.ID, &a.ProjectID, &a.UserID, &secID, &runID, &a.Kind, &a.SortOrder, &a.VersionNumber,
		&a.IsActive, &a.FileName, &a.ObjectKey, &a.ETag, &a.SHA256, &a.MimeType, &a.FileSize,
		&a.Width, &a.Height, &a.RatioValid, &metaRaw, &a.ExpiresAt, &a.CreatedAt,
	)
	if err != nil {
		return AssetRow{}, err
	}
	if secID.Valid {
		v := secID.String
		a.SectionID = &v
	}
	if runID.Valid {
		v := runID.String
		a.RunID = &v
	}
	if len(metaRaw) > 0 {
		_ = json.Unmarshal(metaRaw, &a.PublicMeta)
	}
	return a, nil
}

// TotalProjectAssetBytes returns the cumulative size of uploaded/generated assets for a project.
func (r *Repo) TotalProjectAssetBytes(ctx context.Context, projectID string) (int64, error) {
	var sum int64
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(sum(file_size),0)::bigint FROM project_assets WHERE project_id = $1`, projectID).Scan(&sum)
	return sum, err
}

// NextSectionVersion returns the next version_number for generated assets in a section.
func (r *Repo) NextSectionVersion(ctx context.Context, sectionID string) (int, error) {
	var maxV int
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(max(version_number),0)::int FROM project_assets WHERE section_id = $1 AND kind = 'generated'`, sectionID).Scan(&maxV)
	return maxV + 1, err
}

// ActivateSectionVersion marks assetID active and updates project_sections.current_asset_id atomically.
func (r *Repo) ActivateSectionVersion(ctx context.Context, sectionID, assetID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE project_assets SET is_active = false WHERE section_id = $1 AND kind = 'generated'`, sectionID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE project_assets SET is_active = true WHERE id = $1 AND section_id = $2`, assetID, sectionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	if _, err := tx.Exec(ctx, `UPDATE project_sections SET current_asset_id = $2, updated_at = now() WHERE id = $1`, sectionID, assetID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
