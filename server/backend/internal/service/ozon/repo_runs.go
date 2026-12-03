package ozon

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CreateRun inserts a generation_runs record.
func (r *Repo) CreateRun(ctx context.Context, run RunRow) error {
	rulesJSON, _ := json.Marshal(run.FrozenRules)
	cpJSON, _ := json.Marshal(run.Checkpoint)
	_, err := r.pool.Exec(ctx,
		`INSERT INTO generation_runs (
			id, project_id, user_id, idempotency_key, run_type, target_section_id, priority, status, stage,
			rule_version, frozen_rules, checkpoint, reserved_quota, deducted_quota, lease_token, lease_until, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		run.ID, run.ProjectID, run.UserID, run.IdempotencyKey, string(run.RunType), run.TargetSectionID, run.Priority,
		string(run.Status), run.Stage, run.RuleVersion, rulesJSON, cpJSON,
		run.ReservedQuota, run.DeductedQuota, run.LeaseToken, run.LeaseUntil, run.CreatedAt, run.UpdatedAt,
	)
	return err
}

// GetRunByID fetches a run owned by userID.
func (r *Repo) GetRunByID(ctx context.Context, userID, runID string) (*RunRow, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, project_id, user_id, idempotency_key, run_type, target_section_id, priority, status, stage,
			rule_version, frozen_rules, checkpoint, reserved_quota, deducted_quota, lease_token, lease_until,
			COALESCE(error_code,''), COALESCE(error_message,''), created_at, updated_at
		 FROM generation_runs WHERE id = $1 AND user_id = $2`,
		runID, userID,
	)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &run, err
}

// GetRunByIdempotencyKey fetches an existing run matching idempotencyKey.
func (r *Repo) GetRunByIdempotencyKey(ctx context.Context, userID, key string) (*RunRow, error) {
	row := r.pool.QueryRow(ctx,
		`SELECT id, project_id, user_id, idempotency_key, run_type, target_section_id, priority, status, stage,
			rule_version, frozen_rules, checkpoint, reserved_quota, deducted_quota, lease_token, lease_until,
			COALESCE(error_code,''), COALESCE(error_message,''), created_at, updated_at
		 FROM generation_runs WHERE idempotency_key = $1 AND user_id = $2`,
		key, userID,
	)
	run, err := scanRun(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &run, err
}

func scanRun(row pgx.Row) (RunRow, error) {
	var run RunRow
	var targetSec, leaseTok sql.NullString
	var leaseUntil sql.NullTime
	var rulesRaw, cpRaw []byte
	err := row.Scan(
		&run.ID, &run.ProjectID, &run.UserID, &run.IdempotencyKey, &run.RunType, &targetSec, &run.Priority,
		&run.Status, &run.Stage, &run.RuleVersion, &rulesRaw, &cpRaw,
		&run.ReservedQuota, &run.DeductedQuota, &leaseTok, &leaseUntil,
		&run.ErrorCode, &run.ErrorMessage, &run.CreatedAt, &run.UpdatedAt,
	)
	if err != nil {
		return RunRow{}, err
	}
	if targetSec.Valid {
		v := targetSec.String
		run.TargetSectionID = &v
	}
	if leaseTok.Valid {
		v := leaseTok.String
		run.LeaseToken = &v
	}
	if leaseUntil.Valid {
		t := leaseUntil.Time
		run.LeaseUntil = &t
	}
	_ = json.Unmarshal(rulesRaw, &run.FrozenRules)
	_ = json.Unmarshal(cpRaw, &run.Checkpoint)
	return run, nil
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
			gr.priority, gr.status, gr.stage, gr.rule_version, gr.frozen_rules, gr.checkpoint,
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

// ClaimLease atomically acquires lease_token on a PENDING run and transitions it to RUNNING.
func (r *Repo) ClaimLease(ctx context.Context, runID, token string, until time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx,
		`UPDATE generation_runs SET status = 'RUNNING', lease_token = $2, lease_until = $3, updated_at = now()
		 WHERE id = $1 AND status = 'PENDING' AND lease_token IS NULL`,
		runID, token, until,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// RenewLease extends lease_until if the caller still owns lease_token and is RUNNING.
func (r *Repo) RenewLease(ctx context.Context, runID, token string, until time.Time) (bool, error) {
	tag, err := r.pool.Exec(ctx,
		`UPDATE generation_runs SET lease_until = $3, updated_at = now()
		 WHERE id = $1 AND lease_token = $2 AND status = 'RUNNING'`,
		runID, token, until,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ReleaseLease clears lease_token and lease_until for runID.
func (r *Repo) ReleaseLease(ctx context.Context, runID, token string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE generation_runs SET lease_token = NULL, lease_until = NULL, updated_at = now()
		 WHERE id = $1 AND lease_token = $2`,
		runID, token,
	)
	return err
}

// UpdateRunState persists status, stage, checkpoint, deducted_quota, and optional error fields.
func (r *Repo) UpdateRunState(ctx context.Context, run RunRow) error {
	cpJSON, _ := json.Marshal(run.Checkpoint)
	_, err := r.pool.Exec(ctx,
		`UPDATE generation_runs SET
			status = $2, stage = $3, checkpoint = $4, deducted_quota = $5,
			error_code = NULLIF($6,''), error_message = NULLIF($7,''), updated_at = now()
		 WHERE id = $1`,
		run.ID, string(run.Status), run.Stage, cpJSON, run.DeductedQuota, run.ErrorCode, run.ErrorMessage,
	)
	return err
}

// ListExpiredLeases returns IDs and user IDs of runs whose lease_until < now while still PENDING/RUNNING.
func (r *Repo) ListExpiredLeases(ctx context.Context, now time.Time) ([]RunRow, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, project_id, user_id, idempotency_key, run_type, target_section_id, priority, status, stage,
			rule_version, frozen_rules, checkpoint, reserved_quota, deducted_quota, lease_token, lease_until,
			COALESCE(error_code,''), COALESCE(error_message,''), created_at, updated_at
		 FROM generation_runs
		 WHERE status IN ('PENDING','RUNNING') AND lease_until IS NOT NULL AND lease_until < $1`,
		now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunRow
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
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
	secs := make([]HistorySectionItem, 0, minInt(12, len(cp.ArtDirection.Sections)))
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
