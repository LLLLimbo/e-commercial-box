package ozon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// CreateProject inserts a new Ozon project with a 7-day retention window.
func (r *Repo) CreateProject(ctx context.Context, p ProjectRow) error {
	prodJSON, _ := json.Marshal(p.OzonProduct)
	refsJSON, _ := json.Marshal(p.OzonReferences)
	_, err := r.pool.Exec(ctx,
		`INSERT INTO projects (
			id, user_id, name, ozon_product, ozon_references, user_direction,
			hero_count, detail_count, advanced_mode, identity_hash, cloned_from_id, expires_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11,$12,$13,$14)`,
		p.ID, p.UserID, p.Name, prodJSON, refsJSON, p.UserDirection,
		p.HeroCount, p.DetailCount, p.AdvancedMode, p.IdentityHash, p.ClonedFromID, p.ExpiresAt, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

// GetProject returns a non-deleted project owned by userID.
func (r *Repo) GetProject(ctx context.Context, userID, projectID string) (*ProjectRow, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, user_id, name, ozon_product, ozon_references, user_direction,
			hero_count, detail_count, advanced_mode, COALESCE(identity_hash,''),
			brief_cache, COALESCE(brief_signature,''), reanalyze_count, cloned_from_id,
			expires_at, deleted_at, created_at, updated_at
		 FROM projects WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`,
		projectID, userID,
	)
	p, err := scanProject(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	return &p, nil
}

func scanProject(row pgx.Row) (ProjectRow, error) {
	var p ProjectRow
	var prodRaw, refsRaw, briefRaw []byte
	var cloned sql.NullString
	var deleted sql.NullTime
	err := row.Scan(
		&p.ID, &p.UserID, &p.Name, &prodRaw, &refsRaw, &p.UserDirection,
		&p.HeroCount, &p.DetailCount, &p.AdvancedMode, &p.IdentityHash,
		&briefRaw, &p.BriefSignature, &p.ReanalyzeCount, &cloned,
		&p.ExpiresAt, &deleted, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return ProjectRow{}, err
	}
	_ = json.Unmarshal(prodRaw, &p.OzonProduct)
	_ = json.Unmarshal(refsRaw, &p.OzonReferences)
	if p.OzonReferences == nil {
		p.OzonReferences = []OzonReference{}
	}
	if len(briefRaw) > 0 {
		var b BriefCacheDTO
		if json.Unmarshal(briefRaw, &b) == nil {
			p.BriefCache = &b
		}
	}
	if cloned.Valid {
		v := cloned.String
		p.ClonedFromID = &v
	}
	if deleted.Valid {
		t := deleted.Time
		p.DeletedAt = &t
	}
	return p, nil
}

// ListProjects lists non-deleted projects for a user ordered by updated_at desc.
func (r *Repo) ListProjects(ctx context.Context, userID string, limit, offset int) ([]ProjectRow, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*)::int FROM projects WHERE user_id = $1 AND deleted_at IS NULL`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx,
		`SELECT id, user_id, name, ozon_product, ozon_references, user_direction,
			hero_count, detail_count, advanced_mode, COALESCE(identity_hash,''),
			brief_cache, COALESCE(brief_signature,''), reanalyze_count, cloned_from_id,
			expires_at, deleted_at, created_at, updated_at
		 FROM projects WHERE user_id = $1 AND deleted_at IS NULL
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		userID, limit, offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []ProjectRow
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, p)
	}
	return items, total, rows.Err()
}

// UpdateProject persists mutable project configuration fields.
func (r *Repo) UpdateProject(ctx context.Context, p ProjectRow) error {
	prodJSON, _ := json.Marshal(p.OzonProduct)
	refsJSON, _ := json.Marshal(p.OzonReferences)
	_, err := r.pool.Exec(ctx,
		`UPDATE projects SET name=$3, ozon_product=$4, ozon_references=$5, user_direction=$6,
			hero_count=$7, detail_count=$8, advanced_mode=$9, updated_at=now()
		 WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL`,
		p.ID, p.UserID, p.Name, prodJSON, refsJSON, p.UserDirection,
		p.HeroCount, p.DetailCount, p.AdvancedMode,
	)
	return err
}

// SoftDeleteProject marks a project deleted across all devices without deleting billing ledger entries.
func (r *Repo) SoftDeleteProject(ctx context.Context, userID, projectID string, now time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx,
		`UPDATE projects SET deleted_at = $3, updated_at = $3 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`,
		projectID, userID, now,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SetProjectIdentityHash sets the primary anchor SHA-256 on the project.
func (r *Repo) SetProjectIdentityHash(ctx context.Context, projectID, hash string) error {
	_, err := r.pool.Exec(ctx, `UPDATE projects SET identity_hash = $2, updated_at = now() WHERE id = $1`, projectID, hash)
	return err
}

// UpdateProjectBrief saves sanitized brief_cache and optionally increments reanalyze_count.
func (r *Repo) UpdateProjectBrief(ctx context.Context, projectID string, brief BriefCacheDTO, sig string, incReanalyze bool) error {
	raw, _ := json.Marshal(brief)
	delta := 0
	if incReanalyze {
		delta = 1
	}
	_, err := r.pool.Exec(ctx,
		`UPDATE projects SET brief_cache = $2, brief_signature = $3, reanalyze_count = reanalyze_count + $4, updated_at = now() WHERE id = $1`,
		projectID, raw, sig, delta,
	)
	return err
}
