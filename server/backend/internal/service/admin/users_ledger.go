package admin

import (
	"context"
	"strconv"
	"strings"

	"e-commercial-box/server/backend/internal/store/pg"
)

// ListQuotaLedger queries the immutable quota_ledger across users with phone/type/date filters.
func (s *Service) ListQuotaLedger(ctx context.Context, q LedgerQuery) (AdminLedgerPage, error) {
	page, pageSize, offset := pg.NormalizePaging(q.Page, q.PageSize, 200)
	where, args := buildLedgerFilter(q)

	var total int64
	countSQL := `SELECT count(*) FROM quota_ledger l JOIN users u ON u.id = l.user_id` + where
	if err := s.db.Pool().QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return AdminLedgerPage{}, err
	}
	limitPos := len(args) + 1
	query := `
		SELECT l.id::text, l.user_id::text, u.phone, l.idempotency_key, l.change_type, l.delta_available,
		       l.delta_frozen, l.balance_after, l.frozen_after, COALESCE(l.ref_type, ''), l.ref_id::text, l.description, l.created_at
		FROM quota_ledger l
		JOIN users u ON u.id = l.user_id` + where + `
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $` + strconv.Itoa(limitPos) + ` OFFSET $` + strconv.Itoa(limitPos+1)
	args = append(args, pageSize, offset)

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return AdminLedgerPage{}, err
	}
	defer rows.Close()

	items := make([]AdminLedgerItem, 0)
	for rows.Next() {
		var item AdminLedgerItem
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.UserPhone, &item.IdempotencyKey, &item.ChangeType, &item.DeltaAvailable,
			&item.DeltaFrozen, &item.BalanceAfter, &item.FrozenAfter, &item.RefType, &item.RefID, &item.Description, &item.CreatedAt,
		); err != nil {
			return AdminLedgerPage{}, err
		}
		items = append(items, item)
	}
	return AdminLedgerPage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

func buildLedgerFilter(q LedgerQuery) (string, []any) {
	var clauses []string
	var args []any
	if uid := strings.TrimSpace(q.UserID); uid != "" {
		args = append(args, uid)
		clauses = append(clauses, "l.user_id = $"+strconv.Itoa(len(args)))
	}
	if ph := strings.TrimSpace(q.Phone); ph != "" {
		args = append(args, "%"+ph+"%")
		clauses = append(clauses, "u.phone LIKE $"+strconv.Itoa(len(args)))
	}
	if ct := strings.TrimSpace(q.ChangeType); ct != "" {
		args = append(args, ct)
		clauses = append(clauses, "l.change_type = $"+strconv.Itoa(len(args)))
	}
	if sd := strings.TrimSpace(q.StartDate); sd != "" {
		args = append(args, sd)
		clauses = append(clauses, "l.created_at >= $"+strconv.Itoa(len(args))+"::timestamptz")
	}
	if ed := strings.TrimSpace(q.EndDate); ed != "" {
		args = append(args, ed)
		clauses = append(clauses, "l.created_at <= $"+strconv.Itoa(len(args))+"::timestamptz")
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}
