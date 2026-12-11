package billing

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/store/pg"
)

// GetQuotaSummary returns available, frozen, and cumulative generated counts for a user.
func (s *Service) GetQuotaSummary(ctx context.Context, userID string) (QuotaSummary, error) {
	var out QuotaSummary
	err := s.db.Pool().QueryRow(ctx, `
		SELECT available_quota, frozen_quota, total_generated FROM users WHERE id = $1
	`, userID).Scan(&out.AvailableQuota, &out.FrozenQuota, &out.TotalGenerated)
	if errors.Is(err, pgx.ErrNoRows) {
		return QuotaSummary{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "user not found")
	}
	return out, err
}

// ListLedger returns paginated immutable quota ledger entries for a user.
func (s *Service) ListLedger(ctx context.Context, userID string, page, pageSize int) (LedgerPage, error) {
	page, pageSize, offset := pg.NormalizePaging(page, pageSize, 200)
	var total int64
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM quota_ledger WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return LedgerPage{}, err
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT id::text, user_id::text, idempotency_key, change_type, delta_available, delta_frozen,
		       balance_after, frozen_after, COALESCE(ref_type, ''), ref_id::text, description, created_at
		FROM quota_ledger
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`, userID, pageSize, offset)
	if err != nil {
		return LedgerPage{}, err
	}
	defer rows.Close()

	var items []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.IdempotencyKey, &e.ChangeType, &e.DeltaAvailable, &e.DeltaFrozen,
			&e.BalanceAfter, &e.FrozenAfter, &e.RefType, &e.RefID, &e.Description, &e.CreatedAt,
		); err != nil {
			return LedgerPage{}, err
		}
		items = append(items, e)
	}
	return LedgerPage{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

// Reserve freezes quota from available_quota using SELECT ... FOR UPDATE with idempotency_key.
func (s *Service) Reserve(ctx context.Context, req ReserveRequest) (LedgerEntryResult, error) {
	if req.Amount <= 0 || strings.TrimSpace(req.IdempotencyKey) == "" {
		return LedgerEntryResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "positive amount and idempotencyKey are required")
	}
	return s.applyQuotaMutation(ctx, quotaMutation{
		userID:         req.UserID,
		idempotencyKey: strings.TrimSpace(req.IdempotencyKey),
		changeType:     domain.QuotaChangeReserve,
		deltaAvail:     -req.Amount,
		deltaFrozen:    req.Amount,
		refType:        cmp.Or(strings.TrimSpace(req.RefType), "generation_run"),
		refID:          req.RefID,
		description:    cmp.Or(strings.TrimSpace(req.Description), fmt.Sprintf("预占冻结 %d 额度", req.Amount)),
	})
}

// CommitAfterS3 deducts frozen_quota and increments total_generated after image persistence to S3.
func (s *Service) CommitAfterS3(ctx context.Context, req CommitRequest) (LedgerEntryResult, error) {
	amt := req.Amount
	if amt == 0 {
		amt = 1
	}
	if amt < 0 || strings.TrimSpace(req.IdempotencyKey) == "" {
		return LedgerEntryResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "positive amount and idempotencyKey are required")
	}
	return s.applyQuotaMutation(ctx, quotaMutation{
		userID:         req.UserID,
		idempotencyKey: strings.TrimSpace(req.IdempotencyKey),
		changeType:     domain.QuotaChangeDeduct,
		deltaAvail:     0,
		deltaFrozen:    -amt,
		deltaGenerated: amt,
		refType:        cmp.Or(strings.TrimSpace(req.RefType), "asset"),
		refID:          req.RefID,
		description:    cmp.Or(strings.TrimSpace(req.Description), fmt.Sprintf("成图落盘 S3 实扣 %d 额度", amt)),
	})
}

// Release returns frozen_quota back to available_quota on generation or S3 upload failure.
func (s *Service) Release(ctx context.Context, req ReleaseRequest) (LedgerEntryResult, error) {
	if req.Amount <= 0 || strings.TrimSpace(req.IdempotencyKey) == "" {
		return LedgerEntryResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "positive amount and idempotencyKey are required")
	}
	return s.applyQuotaMutation(ctx, quotaMutation{
		userID:         req.UserID,
		idempotencyKey: strings.TrimSpace(req.IdempotencyKey),
		changeType:     domain.QuotaChangeRelease,
		deltaAvail:     req.Amount,
		deltaFrozen:    -req.Amount,
		refType:        cmp.Or(strings.TrimSpace(req.RefType), "generation_run"),
		refID:          req.RefID,
		description:    cmp.Or(strings.TrimSpace(req.Description), fmt.Sprintf("失败释放 %d 冻结额度", req.Amount)),
	})
}

// AdjustInTx performs an atomic manual quota adjustment inside an existing database transaction.
func (s *Service) AdjustInTx(ctx context.Context, tx pgx.Tx, req AdminAdjustRequest) (LedgerEntryResult, error) {
	if req.Delta == 0 || strings.TrimSpace(req.Reason) == "" || strings.TrimSpace(req.IdempotencyKey) == "" {
		return LedgerEntryResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "non-zero delta, reason, and idempotencyKey are required")
	}
	refID := req.AdminID
	return applyQuotaMutationTx(ctx, tx, s.now(), quotaMutation{
		userID:         req.UserID,
		idempotencyKey: strings.TrimSpace(req.IdempotencyKey),
		changeType:     domain.QuotaChangeAdminAdjust,
		deltaAvail:     req.Delta,
		deltaFrozen:    0,
		refType:        "admin",
		refID:          &refID,
		description:    strings.TrimSpace(req.Reason),
	})
}

// ComputeReconciliation verifies: totalCredited - totalDeducted - currentFrozen == currentAvailable.
func (s *Service) ComputeReconciliation(ctx context.Context, userID string) (ReconciliationReport, error) {
	var r ReconciliationReport
	r.UserID = userID
	err := s.db.Pool().QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN change_type IN ('redeem', 'admin_adjust') THEN delta_available ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN change_type = 'deduct' THEN -delta_frozen ELSE 0 END), 0)
		FROM quota_ledger
		WHERE user_id = $1
	`, userID).Scan(&r.TotalCredited, &r.TotalDeducted)
	if err != nil {
		return ReconciliationReport{}, err
	}
	err = s.db.Pool().QueryRow(ctx, `
		SELECT available_quota, frozen_quota FROM users WHERE id = $1
	`, userID).Scan(&r.CurrentAvail, &r.CurrentFrozen)
	if err != nil {
		return ReconciliationReport{}, err
	}
	r.ExpectedAvail = r.TotalCredited - r.TotalDeducted - r.CurrentFrozen
	r.Balanced = r.ExpectedAvail == r.CurrentAvail
	return r, nil
}
