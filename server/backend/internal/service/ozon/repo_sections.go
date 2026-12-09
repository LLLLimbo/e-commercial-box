package ozon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// UpsertSection inserts or updates a project_sections row keyed by (project_id, order_index).
func (r *Repo) UpsertSection(ctx context.Context, s SectionRow) (string, error) {
	refIDsJSON, _ := json.Marshal(s.ReferenceAssetIDs)
	var dispJSON []byte
	if s.DisplaySpec != nil {
		dispJSON, _ = json.Marshal(s.DisplaySpec)
	}
	var id string
	err := r.pool.QueryRow(ctx,
		`INSERT INTO project_sections (
			id, project_id, order_index, kind, image_role, shot_role, title, objective, buyer_question,
			editable_copy, user_override_note, reference_asset_ids, display_spec, current_asset_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (project_id, order_index) DO UPDATE SET
			kind = EXCLUDED.kind,
			image_role = EXCLUDED.image_role,
			shot_role = EXCLUDED.shot_role,
			title = EXCLUDED.title,
			objective = EXCLUDED.objective,
			buyer_question = EXCLUDED.buyer_question,
			editable_copy = EXCLUDED.editable_copy,
			user_override_note = EXCLUDED.user_override_note,
			reference_asset_ids = EXCLUDED.reference_asset_ids,
			display_spec = EXCLUDED.display_spec,
			updated_at = now()
		RETURNING id`,
		s.ID, s.ProjectID, s.OrderIndex, s.Kind, s.ImageRole, s.ShotRole, s.Title, s.Objective, s.BuyerQuestion,
		s.EditableCopy, s.UserOverrideNote, refIDsJSON, dispJSON, s.CurrentAssetID,
	).Scan(&id)
	return id, err
}

// ListProjectSections lists sections ordered by order_index ascending.
func (r *Repo) ListProjectSections(ctx context.Context, projectID string) ([]SectionRow, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, project_id, order_index, kind, image_role, shot_role, title, objective, buyer_question,
			editable_copy, user_override_note, reference_asset_ids, display_spec, current_asset_id, created_at, updated_at
		 FROM project_sections WHERE project_id = $1 ORDER BY order_index ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SectionRow
	for rows.Next() {
		s, err := scanSection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSection fetches a single section verifying ownership via projects.user_id.
func (r *Repo) GetSection(ctx context.Context, userID, sectionID string) (*SectionRow, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT s.id, s.project_id, s.order_index, s.kind, s.image_role, s.shot_role, s.title, s.objective, s.buyer_question,
			s.editable_copy, s.user_override_note, s.reference_asset_ids, s.display_spec, s.current_asset_id, s.created_at, s.updated_at
		 FROM project_sections s
		 JOIN projects p ON p.id = s.project_id
		 WHERE s.id = $1 AND p.user_id = $2 AND p.deleted_at IS NULL`,
		sectionID, userID,
	)
	s, err := scanSection(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &s, err
}

func scanSection(row pgx.Row) (SectionRow, error) {
	var s SectionRow
	var refsRaw, dispRaw []byte
	var curID sql.NullString
	err := row.Scan(
		&s.ID, &s.ProjectID, &s.OrderIndex, &s.Kind, &s.ImageRole, &s.ShotRole, &s.Title, &s.Objective, &s.BuyerQuestion,
		&s.EditableCopy, &s.UserOverrideNote, &refsRaw, &dispRaw, &curID, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return SectionRow{}, err
	}
	_ = json.Unmarshal(refsRaw, &s.ReferenceAssetIDs)
	if s.ReferenceAssetIDs == nil {
		s.ReferenceAssetIDs = []string{}
	}
	if len(dispRaw) > 0 {
		var d OzonDisplay
		if json.Unmarshal(dispRaw, &d) == nil {
			s.DisplaySpec = &d
		}
	}
	if curID.Valid {
		v := curID.String
		s.CurrentAssetID = &v
	}
	return s, nil
}

// UpdateSectionCopy updates sanitized editable_copy and user_override_note in advanced mode.
func (r *Repo) UpdateSectionCopy(ctx context.Context, sectionID, copyText, note string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE project_sections SET editable_copy = $2, user_override_note = $3, updated_at = now() WHERE id = $1`,
		sectionID, copyText, note,
	)
	return err
}

// UpdateSectionCurrentAsset sets current_asset_id on project_sections.
func (r *Repo) UpdateSectionCurrentAsset(ctx context.Context, sectionID, assetID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE project_sections SET current_asset_id = $2, updated_at = now() WHERE id = $1`,
		sectionID, assetID,
	)
	return err
}

// UpsertInternalPrompt stores server-only storyboard & dispatched prompts in section_internal_prompts.
func (r *Repo) UpsertInternalPrompt(ctx context.Context, p InternalPromptRow) error {
	var viewJSON, recompJSON []byte
	if p.ReferenceView != nil {
		viewJSON, _ = json.Marshal(p.ReferenceView)
	}
	if p.RecompositionMeta != nil {
		recompJSON, _ = json.Marshal(p.RecompositionMeta)
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO section_internal_prompts (section_id, run_id, storyboard_prompt, dispatched_prompt, reference_view, recomposition_meta, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,now())
		 ON CONFLICT (section_id) DO UPDATE SET
			run_id = EXCLUDED.run_id,
			storyboard_prompt = EXCLUDED.storyboard_prompt,
			dispatched_prompt = EXCLUDED.dispatched_prompt,
			reference_view = EXCLUDED.reference_view,
			recomposition_meta = EXCLUDED.recomposition_meta,
			updated_at = now()`,
		p.SectionID, p.RunID, p.StoryboardPrompt, p.DispatchedPrompt, viewJSON, recompJSON,
	)
	return err
}

// GetInternalPrompt fetches server-only prompts for replay/recompose/repaint.
func (r *Repo) GetInternalPrompt(ctx context.Context, sectionID string) (*InternalPromptRow, error) {
	var p InternalPromptRow
	var viewRaw, recompRaw []byte
	err := r.pool.QueryRow(ctx,
		`SELECT section_id, run_id, storyboard_prompt, dispatched_prompt, reference_view, recomposition_meta, updated_at
		 FROM section_internal_prompts WHERE section_id = $1`,
		sectionID,
	).Scan(&p.SectionID, &p.RunID, &p.StoryboardPrompt, &p.DispatchedPrompt, &viewRaw, &recompRaw, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(viewRaw) > 0 {
		var v OzonReferenceSelection
		if json.Unmarshal(viewRaw, &v) == nil {
			p.ReferenceView = &v
		}
	}
	if len(recompRaw) > 0 {
		_ = json.Unmarshal(recompRaw, &p.RecompositionMeta)
	}
	return &p, nil
}
