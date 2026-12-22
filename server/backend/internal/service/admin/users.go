package admin

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/store/pg"
)

// ListUsers queries users with optional phone substring and status filters.
func (s *Service) ListUsers(ctx context.Context, phone, status string, page, pageSize int) (UserListPage, error) {
	page, pageSize, offset := pg.NormalizePaging(page, pageSize, 200)
	where, args := buildUserFilter(phone, status)

	var total int64
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM users`+where, args...).Scan(&total); err != nil {
		return UserListPage{}, err
	}

	limitPos := len(args) + 1
	query := `SELECT id::text, phone, available_quota, frozen_quota, total_generated, status, created_at, updated_at
		FROM users` + where + ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(limitPos) + ` OFFSET $` + strconv.Itoa(limitPos+1)
	args = append(args, pageSize, offset)

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return UserListPage{}, err
	}
	defer rows.Close()

	items := make([]AdminUserItem, 0)
	for rows.Next() {
		var u AdminUserItem
		if err := rows.Scan(&u.ID, &u.Phone, &u.AvailableQuota, &u.FrozenQuota, &u.TotalGenerated, &u.Status, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return UserListPage{}, err
		}
		items = append(items, u)
	}
	return UserListPage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

// GetUserByID fetches a single user record for admin display.
func (s *Service) GetUserByID(ctx context.Context, userID string) (AdminUserItem, error) {
	var u AdminUserItem
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, phone, available_quota, frozen_quota, total_generated, status, created_at, updated_at
		FROM users WHERE id = $1
	`, userID).Scan(&u.ID, &u.Phone, &u.AvailableQuota, &u.FrozenQuota, &u.TotalGenerated, &u.Status, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminUserItem{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "user not found")
	}
	return u, err
}

// UpdateUserStatus enables or disables a user account, revoking active sessions when disabled and logging an audit entry.
func (s *Service) UpdateUserStatus(ctx context.Context, adminID, userID string, req UpdateUserStatusRequest) (AdminUserItem, error) {
	status := strings.TrimSpace(req.Status)
	if status != string(domain.UserStatusActive) && status != string(domain.UserStatusDisabled) {
		return AdminUserItem{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "status must be active or disabled")
	}
	now := s.now()
	var updated AdminUserItem
	var logtoSub *string
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE users SET status = $1, updated_at = $2 WHERE id = $3
			RETURNING id::text, phone, available_quota, frozen_quota, total_generated, status, created_at, updated_at, logto_sub
		`, status, now, userID).Scan(
			&updated.ID, &updated.Phone, &updated.AvailableQuota, &updated.FrozenQuota, &updated.TotalGenerated, &updated.Status, &updated.CreatedAt, &updated.UpdatedAt, &logtoSub,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "user not found")
		}
		if err != nil {
			return err
		}
		if status == string(domain.UserStatusDisabled) {
			if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = $1 WHERE user_id = $2 AND revoked_at IS NULL`, now, userID); err != nil {
				return err
			}
		}
		return writeAuditTx(ctx, tx, now, adminID, "user.status_update", "user", userID, map[string]any{
			"status": status, "reason": strings.TrimSpace(req.Reason),
		})
	})
	if err == nil && s.suspensionSyncer != nil && logtoSub != nil && *logtoSub != "" {
		if syncErr := s.suspensionSyncer.SyncUserSuspended(ctx, *logtoSub, status == string(domain.UserStatusDisabled)); syncErr != nil {
			return updated, domain.WrapError(domain.CodeServiceUnavailable, http.StatusBadGateway, "本地状态已更新，但 Logto 同步失败，请稍后重试", syncErr)
		}
	}
	return updated, err
}

// AdjustUserQuota performs a manual quota adjustment with mandatory reason and immutable audit log.
func (s *Service) AdjustUserQuota(ctx context.Context, adminID, userID string, req QuotaAdjustRequest) (AdminUserItem, error) {
	if s.billing == nil {
		return AdminUserItem{}, errors.New("billing service is not configured")
	}
	delta := req.DeltaAvailable
	if delta == 0 {
		delta = req.Delta
	}
	if delta == 0 || strings.TrimSpace(req.Reason) == "" {
		return AdminUserItem{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "non-zero deltaAvailable and reason are required")
	}
	key := normalizeAdjustKey(req.IdempotencyKey)
	now := s.now()
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		result, adjErr := s.billing.AdjustInTx(ctx, tx, billing.AdminAdjustRequest{
			UserID: userID, Delta: delta, IdempotencyKey: key, AdminID: adminID, Reason: strings.TrimSpace(req.Reason),
		})
		if adjErr != nil || result.AlreadyApplied {
			return adjErr
		}
		return writeAuditTx(ctx, tx, now, adminID, "user.quota_adjust", "user", userID, map[string]any{
			"delta": delta, "reason": strings.TrimSpace(req.Reason), "idempotencyKey": key, "balanceAfter": result.AvailableQuota,
		})
	})
	if err != nil {
		return AdminUserItem{}, err
	}
	return s.GetUserByID(ctx, userID)
}

func normalizeAdjustKey(raw string) string {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "admin_adjust:" + uuid.NewString()
	}
	if !strings.HasPrefix(key, "admin_adjust:") {
		return "admin_adjust:" + key
	}
	return key
}

func buildUserFilter(phone, status string) (string, []any) {
	var clauses []string
	var args []any
	if p := strings.TrimSpace(phone); p != "" {
		args = append(args, "%"+p+"%")
		clauses = append(clauses, "phone LIKE $"+strconv.Itoa(len(args)))
	}
	if st := strings.TrimSpace(status); st != "" {
		args = append(args, st)
		clauses = append(clauses, "status = $"+strconv.Itoa(len(args)))
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}
