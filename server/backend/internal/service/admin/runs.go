package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/store/pg"
)

// ListRuns returns sanitized generation run records without exposing prompts.
func (s *Service) ListRuns(ctx context.Context, q RunQuery) (RunListPage, error) {
	page, pageSize, offset := pg.NormalizePaging(q.Page, q.PageSize, 200)
	where, args := buildRunFilter(q)

	var total int64
	countSQL := `SELECT count(*) FROM generation_runs r JOIN users u ON u.id = r.user_id` + where
	if err := s.db.Pool().QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return RunListPage{}, err
	}
	limitPos := len(args) + 1
	query := `
		SELECT r.id::text, r.project_id::text, p.name, r.user_id::text, u.phone, r.run_type, r.status,
		       r.stage, r.rule_version, r.reserved_quota, r.deducted_quota, r.error_code, r.error_message, r.lease_until, r.created_at, r.updated_at
		FROM generation_runs r
		JOIN projects p ON p.id = r.project_id
		JOIN users u ON u.id = r.user_id` + where + `
		ORDER BY r.created_at DESC
		LIMIT $` + strconv.Itoa(limitPos) + ` OFFSET $` + strconv.Itoa(limitPos+1)
	args = append(args, pageSize, offset)

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return RunListPage{}, err
	}
	defer rows.Close()

	items := make([]AdminRunItem, 0)
	for rows.Next() {
		var item AdminRunItem
		if err := rows.Scan(
			&item.ID, &item.ProjectID, &item.ProjectName, &item.UserID, &item.UserPhone, &item.RunType, &item.Status,
			&item.Stage, &item.RuleVersion, &item.ReservedQuota, &item.DeductedQuota, &item.ErrorCode, &item.ErrorMessage, &item.LeaseUntil, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return RunListPage{}, err
		}
		items = append(items, item)
	}
	return RunListPage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

// GetRunByID returns a single sanitized AdminRunItem.
func (s *Service) GetRunByID(ctx context.Context, runID string) (AdminRunItem, error) {
	var item AdminRunItem
	err := s.db.Pool().QueryRow(ctx, `
		SELECT r.id::text, r.project_id::text, p.name, r.user_id::text, u.phone, r.run_type, r.status,
		       r.stage, r.rule_version, r.reserved_quota, r.deducted_quota, r.error_code, r.error_message, r.lease_until, r.created_at, r.updated_at
		FROM generation_runs r
		JOIN projects p ON p.id = r.project_id
		JOIN users u ON u.id = r.user_id
		WHERE r.id = $1
	`, runID).Scan(
		&item.ID, &item.ProjectID, &item.ProjectName, &item.UserID, &item.UserPhone, &item.RunType, &item.Status,
		&item.Stage, &item.RuleVersion, &item.ReservedQuota, &item.DeductedQuota, &item.ErrorCode, &item.ErrorMessage, &item.LeaseUntil, &item.CreatedAt, &item.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminRunItem{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "generation run not found")
	}
	return item, err
}

// ReconcileRun releases any unresolved frozen quota for a stalled run and returns the updated run item.
func (s *Service) ReconcileRun(ctx context.Context, adminID, runID, reason string) (AdminRunItem, error) {
	now := s.now()
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, txErr := reconcileRunTx(ctx, tx, now, adminID, runID, reason)
		return txErr
	})
	if err != nil {
		return AdminRunItem{}, err
	}
	return s.GetRunByID(ctx, runID)
}

func reconcileRunTx(ctx context.Context, tx pgx.Tx, now time.Time, adminID, runID, reason string) (ReconcileResult, error) {
	userID, status, reserved, deducted, err := lockRunForReconcile(ctx, tx, runID)
	if err != nil {
		return ReconcileResult{}, err
	}
	pendingRelease, err := computePendingReleaseTx(ctx, tx, runID, reserved, deducted)
	if err != nil {
		return ReconcileResult{}, err
	}
	if pendingRelease > 0 {
		if err := releaseRunQuotaTx(ctx, tx, now, userID, runID, pendingRelease, reason); err != nil {
			return ReconcileResult{}, err
		}
	}
	newStatus, err := settleStalledStatusTx(ctx, tx, now, runID, status, deducted)
	if err != nil {
		return ReconcileResult{}, err
	}
	if err := writeAuditTx(ctx, tx, now, adminID, "run.reconcile", "generation_run", runID, map[string]any{
		"previousStatus": status, "newStatus": newStatus, "releasedQuota": pendingRelease, "reason": strings.TrimSpace(reason),
	}); err != nil {
		return ReconcileResult{}, err
	}
	return ReconcileResult{RunID: runID, PreviousStatus: status, NewStatus: newStatus, ReleasedQuota: pendingRelease}, nil
}

func lockRunForReconcile(ctx context.Context, tx pgx.Tx, runID string) (userID, status string, reserved, deducted int, err error) {
	err = tx.QueryRow(ctx, `
		SELECT user_id::text, status, reserved_quota, deducted_quota
		FROM generation_runs WHERE id = $1 FOR UPDATE
	`, runID).Scan(&userID, &status, &reserved, &deducted)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", 0, 0, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "generation run not found")
	}
	return userID, status, reserved, deducted, err
}

func computePendingReleaseTx(ctx context.Context, tx pgx.Tx, runID string, reserved, deducted int) (int64, error) {
	var alreadyReleased int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(-delta_frozen), 0)
		FROM quota_ledger
		WHERE ref_id = $1::uuid AND change_type = 'release'
	`, runID).Scan(&alreadyReleased); err != nil {
		return 0, err
	}
	pending := int64(reserved-deducted) - alreadyReleased
	if pending < 0 {
		return 0, nil
	}
	return pending, nil
}

func settleStalledStatusTx(ctx context.Context, tx pgx.Tx, now time.Time, runID, status string, deducted int) (string, error) {
	isActive := status == string(domain.RunStatusPending) || status == string(domain.RunStatusRunning) ||
		status == string(domain.RunStatusWaitingInput) || status == string(domain.RunStatusWaitingPrompts)
	if !isActive {
		return status, nil
	}
	newStatus := string(domain.RunStatusInterrupted)
	if deducted > 0 {
		newStatus = string(domain.RunStatusPartial)
	}
	_, err := tx.Exec(ctx, `UPDATE generation_runs SET status = $1, updated_at = $2 WHERE id = $3`, newStatus, now, runID)
	return newStatus, err
}

func releaseRunQuotaTx(ctx context.Context, tx pgx.Tx, now time.Time, userID, runID string, amount int64, reason string) error {
	var avail, frozen int64
	if err := tx.QueryRow(ctx, `SELECT available_quota, frozen_quota FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&avail, &frozen); err != nil {
		return err
	}
	if frozen < amount {
		return domain.NewError(domain.CodeConflict, http.StatusConflict, fmt.Sprintf("user frozen quota (%d) < pending release (%d)", frozen, amount))
	}
	newAvail, newFrozen := avail+amount, frozen-amount
	if _, err := tx.Exec(ctx, `
		UPDATE users SET available_quota = $1, frozen_quota = $2, updated_at = $3 WHERE id = $4
	`, newAvail, newFrozen, now, userID); err != nil {
		return err
	}
	key := "reconcile:release:" + runID
	desc := "管理员人工对账释放冻结额度"
	if strings.TrimSpace(reason) != "" {
		desc += ": " + strings.TrimSpace(reason)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO quota_ledger (user_id, idempotency_key, change_type, delta_available, delta_frozen, balance_after, frozen_after, ref_type, ref_id, description, created_at)
		VALUES ($1, $2, 'release', $3, $4, $5, $6, 'generation_run', $7, $8, $9)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, userID, key, amount, -amount, newAvail, newFrozen, runID, desc, now)
	return err
}

func buildRunFilter(q RunQuery) (string, []any) {
	var clauses []string
	var args []any
	if st := strings.TrimSpace(q.Status); st != "" {
		args = append(args, st)
		clauses = append(clauses, "r.status = $"+strconv.Itoa(len(args)))
	}
	if rt := strings.TrimSpace(q.RunType); rt != "" {
		args = append(args, rt)
		clauses = append(clauses, "r.run_type = $"+strconv.Itoa(len(args)))
	}
	if ph := strings.TrimSpace(q.Phone); ph != "" {
		args = append(args, "%"+ph+"%")
		clauses = append(clauses, "u.phone LIKE $"+strconv.Itoa(len(args)))
	}
	if uid := strings.TrimSpace(q.UserID); uid != "" {
		args = append(args, uid)
		clauses = append(clauses, "r.user_id = $"+strconv.Itoa(len(args)))
	}
	if pid := strings.TrimSpace(q.ProjectID); pid != "" {
		args = append(args, pid)
		clauses = append(clauses, "r.project_id = $"+strconv.Itoa(len(args)))
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}
