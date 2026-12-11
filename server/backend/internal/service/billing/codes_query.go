package billing

import (
	"context"
	"strconv"
	"strings"

	"e-commercial-box/server/backend/internal/store/pg"
)

// ListBatchesPage returns paginated redemption batches with package metadata.
func (s *Service) ListBatchesPage(ctx context.Context, page, pageSize int) (BatchPage, error) {
	page, pageSize, offset := pg.NormalizePaging(page, pageSize, 200)
	var total int64
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM redemption_batches`).Scan(&total); err != nil {
		return BatchPage{}, err
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT b.id::text, b.package_id::text, p.name, p.quota_amount, b.batch_name, b.channel_tag,
		       b.total_count,
		       COALESCE((SELECT count(*)::int FROM redemption_codes c WHERE c.batch_id = b.id AND c.status = 'redeemed'), 0),
		       b.code_expires_at, b.status, b.created_by::text, b.created_at
		FROM redemption_batches b
		JOIN packages p ON p.id = b.package_id
		ORDER BY b.created_at DESC
		LIMIT $1 OFFSET $2
	`, pageSize, offset)
	if err != nil {
		return BatchPage{}, err
	}
	defer rows.Close()

	items := make([]RedemptionBatch, 0)
	for rows.Next() {
		var b RedemptionBatch
		if err := rows.Scan(
			&b.ID, &b.PackageID, &b.PackageName, &b.QuotaAmount, &b.BatchName, &b.ChannelTag,
			&b.TotalCount, &b.RedeemedCount, &b.CodeExpiresAt, &b.Status, &b.CreatedBy, &b.CreatedAt,
		); err != nil {
			return BatchPage{}, err
		}
		items = append(items, b)
	}
	return BatchPage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

// ListCodes queries masked redemption codes across batches with optional filters.
func (s *Service) ListCodes(ctx context.Context, q CodeQuery) (CodePage, error) {
	page, pageSize, offset := pg.NormalizePaging(q.Page, q.PageSize, 200)
	where, args := buildCodeFilter(q)

	var total int64
	countSQL := `SELECT count(*) FROM redemption_codes c LEFT JOIN users u ON u.id = c.redeemed_by` + where
	if err := s.db.Pool().QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return CodePage{}, err
	}

	limitPos := len(args) + 1
	query := `
		SELECT c.id::text, c.batch_id::text, b.batch_name, b.package_id::text, p.name,
		       c.code_mask, c.status, c.redeemed_by::text, u.phone, c.redeemed_at, c.redeemed_device, c.created_at
		FROM redemption_codes c
		JOIN redemption_batches b ON b.id = c.batch_id
		JOIN packages p ON p.id = b.package_id
		LEFT JOIN users u ON u.id = c.redeemed_by` + where + `
		ORDER BY c.created_at DESC, c.id ASC
		LIMIT $` + strconv.Itoa(limitPos) + ` OFFSET $` + strconv.Itoa(limitPos+1)
	args = append(args, pageSize, offset)

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return CodePage{}, err
	}
	defer rows.Close()

	items := make([]RedemptionCodeInfo, 0)
	for rows.Next() {
		var item RedemptionCodeInfo
		if err := rows.Scan(
			&item.ID, &item.BatchID, &item.BatchName, &item.PackageID, &item.PackageName,
			&item.CodeMask, &item.Status, &item.RedeemedBy, &item.RedeemedByPhone, &item.RedeemedAt, &item.RedeemedDevice, &item.CreatedAt,
		); err != nil {
			return CodePage{}, err
		}
		items = append(items, item)
	}
	return CodePage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

func buildCodeFilter(q CodeQuery) (string, []any) {
	var clauses []string
	var args []any
	if v := strings.TrimSpace(q.BatchID); v != "" {
		args = append(args, v)
		clauses = append(clauses, "c.batch_id = $"+strconv.Itoa(len(args)))
	}
	if v := strings.TrimSpace(q.Status); v != "" {
		args = append(args, v)
		clauses = append(clauses, "c.status = $"+strconv.Itoa(len(args)))
	}
	if v := strings.TrimSpace(q.CodeMask); v != "" {
		args = append(args, "%"+v+"%")
		clauses = append(clauses, "c.code_mask ILIKE $"+strconv.Itoa(len(args)))
	}
	if v := strings.TrimSpace(q.RedeemedPhone); v != "" {
		args = append(args, "%"+v+"%")
		clauses = append(clauses, "u.phone LIKE $"+strconv.Itoa(len(args)))
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}
