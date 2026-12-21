package ozon

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ActiveRuns deliberately excludes private checkpoints and signed URLs.
func (r *Repo) ActiveRuns(ctx context.Context, userID string) ([]ActiveRun, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT gr.project_id, gr.id, gr.run_type, gr.target_section_id, gr.status, gr.updated_at
		FROM generation_runs gr
		JOIN projects p ON p.id = gr.project_id AND p.user_id = gr.user_id
		WHERE gr.user_id = $1 AND p.deleted_at IS NULL
		  AND gr.status IN ('PENDING','RUNNING','WAITING_INPUT','WAITING_PROMPTS')
		ORDER BY gr.updated_at DESC, gr.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ActiveRun])
}

// HasActiveRun reports whether projectID has any in-flight run.
func (r *Repo) HasActiveRun(ctx context.Context, projectID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM generation_runs
			WHERE project_id = $1 AND status IN ('PENDING','RUNNING','WAITING_INPUT','WAITING_PROMPTS')
		)`,
		projectID,
	).Scan(&exists)
	return exists, err
}

// HasActiveCreateRun reports whether projectID has an in-flight full-set creation run.
func (r *Repo) HasActiveCreateRun(ctx context.Context, projectID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM generation_runs
			WHERE project_id = $1 AND run_type = 'create'
			  AND status IN ('PENDING','RUNNING','WAITING_INPUT','WAITING_PROMPTS')
		)`,
		projectID,
	).Scan(&exists)
	return exists, err
}

// HasActiveSectionRun reports whether sectionID already has a queued or running task.
func (r *Repo) HasActiveSectionRun(ctx context.Context, sectionID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM generation_runs
			WHERE target_section_id = $1 AND status IN ('PENDING','RUNNING')
		)`,
		sectionID,
	).Scan(&exists)
	return exists, err
}

// CountUserActiveRuns counts in-flight or queued runs owned by userID.
func (r *Repo) CountUserActiveRuns(ctx context.Context, userID string) (int, error) {
	var cnt int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM generation_runs
		 WHERE user_id = $1 AND status IN ('PENDING','RUNNING','WAITING_INPUT','WAITING_PROMPTS')`,
		userID,
	).Scan(&cnt)
	return cnt, err
}

// ClaimNextPendingRun atomically pops the highest-priority oldest PENDING run using FOR UPDATE SKIP LOCKED.
func (r *Repo) ClaimNextPendingRun(ctx context.Context, token string, until time.Time) (*RunRow, error) {
	row := r.pool.QueryRow(ctx,
		`WITH next_run AS (
			SELECT id
			FROM generation_runs
			WHERE status = 'PENDING' AND lease_token IS NULL
			ORDER BY priority DESC, created_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE generation_runs gr
		SET status = 'RUNNING', lease_token = $1, lease_until = $2, updated_at = now()
		FROM next_run
		WHERE gr.id = next_run.id
		RETURNING gr.id, gr.project_id, gr.user_id, gr.idempotency_key, gr.run_type, gr.target_section_id,
			gr.priority, gr.status, gr.stage, gr.rule_version, gr.checkpoint,
			gr.reserved_quota, gr.deducted_quota, gr.lease_token, gr.lease_until,
			COALESCE(gr.error_code,''), COALESCE(gr.error_message,''), gr.created_at, gr.updated_at`,
		token, until,
	)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// GetQueuePosition returns the 1-based FIFO position of a queued PENDING run (0 if not queued).
func (r *Repo) GetQueuePosition(ctx context.Context, run RunRow) (int, error) {
	if run.Status != "PENDING" || run.LeaseToken != nil {
		return 0, nil
	}
	var pos int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) + 1
		 FROM generation_runs
		 WHERE status = 'PENDING' AND lease_token IS NULL
		   AND (
		     priority > $1
		     OR (priority = $1 AND created_at < $2)
		     OR (priority = $1 AND created_at = $2 AND id < $3::uuid)
		   )`,
		run.Priority, run.CreatedAt, run.ID,
	).Scan(&pos)
	return pos, err
}

// FindRecentCompleteStoryboards fetches up to 5 non-deleted complete storyboards for the same user & identity_hash.
func (r *Repo) FindRecentCompleteStoryboards(ctx context.Context, userID, identityHash string, limit int) ([]HistoryStoryboard, error) {
	if identityHash == "" {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT gr.id, gr.checkpoint, p.hero_count, p.detail_count
		 FROM generation_runs gr
		 JOIN projects p ON p.id = gr.project_id
		 WHERE gr.user_id = $1 AND p.identity_hash = $2 AND p.deleted_at IS NULL
		 ORDER BY gr.created_at DESC LIMIT 30`,
		userID, identityHash,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HistoryStoryboard
	for rows.Next() {
		var runID string
		var cpRaw []byte
		var h, d int
		if err := rows.Scan(&runID, &cpRaw, &h, &d); err != nil {
			return nil, err
		}
		if item, ok := extractCompleteStoryboard(runID, cpRaw, h+d); ok {
			out = append(out, item)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, rows.Err()
}

func extractCompleteStoryboard(runID string, cpRaw []byte, expected int) (HistoryStoryboard, bool) {
	if expected <= 0 {
		return HistoryStoryboard{}, false
	}
	var cp RunCheckpoint
	if json.Unmarshal(cpRaw, &cp) != nil || cp.ArtDirection == nil || len(cp.ArtDirection.Sections) != expected {
		return HistoryStoryboard{}, false
	}
	seen := make(map[int]bool, expected)
	secs := make([]HistorySectionItem, 0, min(12, len(cp.ArtDirection.Sections)))
	for _, s := range cp.ArtDirection.Sections {
		if s.SectionIndex < 0 || s.SectionIndex >= expected || seen[s.SectionIndex] {
			return HistoryStoryboard{}, false
		}
		seen[s.SectionIndex] = true
		if len(secs) < 12 {
			secs = append(secs, HistorySectionItem{Expression: s.Expression, Prompt: truncateStr(s.Prompt, 300)})
		}
	}
	concept := truncateStr(cp.ArtDirection.Concept, 600)
	return HistoryStoryboard{RunID: runID, Concept: concept, Sections: secs}, true
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
