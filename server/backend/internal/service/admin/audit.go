package admin

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"e-commercial-box/server/backend/internal/store/pg"
)

// ListAuditLogs returns paginated admin audit entries with optional filters.
func (s *Service) ListAuditLogs(ctx context.Context, q AuditLogQuery) (AuditLogPage, error) {
	page, pageSize, offset := pg.NormalizePaging(q.Page, q.PageSize, 200)
	where, args := buildAuditFilter(q)

	var total int64
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM admin_audit_logs l JOIN admins a ON a.id = l.admin_id`+where, args...).Scan(&total); err != nil {
		return AuditLogPage{}, err
	}
	limitPos := len(args) + 1
	query := `
		SELECT l.id::text, l.admin_id::text, a.username, l.action, l.target_type, l.target_id, l.detail::text, l.created_at
		FROM admin_audit_logs l
		JOIN admins a ON a.id = l.admin_id` + where + `
		ORDER BY l.created_at DESC LIMIT $` + strconv.Itoa(limitPos) + ` OFFSET $` + strconv.Itoa(limitPos+1)
	args = append(args, pageSize, offset)

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return AuditLogPage{}, err
	}
	defer rows.Close()

	items := make([]AuditLogItem, 0)
	for rows.Next() {
		var item AuditLogItem
		var detailRaw string
		if err := rows.Scan(&item.ID, &item.AdminID, &item.AdminUsername, &item.Action, &item.TargetType, &item.TargetID, &detailRaw, &item.CreatedAt); err != nil {
			return AuditLogPage{}, err
		}
		_ = json.Unmarshal([]byte(detailRaw), &item.Detail)
		items = append(items, item)
	}
	return AuditLogPage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

func buildAuditFilter(q AuditLogQuery) (string, []any) {
	var clauses []string
	var args []any
	if u := strings.TrimSpace(q.AdminUsername); u != "" {
		args = append(args, "%"+u+"%")
		clauses = append(clauses, "a.username ILIKE $"+strconv.Itoa(len(args)))
	}
	if a := strings.TrimSpace(q.Action); a != "" {
		args = append(args, a)
		clauses = append(clauses, "l.action = $"+strconv.Itoa(len(args)))
	}
	if tt := strings.TrimSpace(q.TargetType); tt != "" {
		args = append(args, tt)
		clauses = append(clauses, "l.target_type = $"+strconv.Itoa(len(args)))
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
