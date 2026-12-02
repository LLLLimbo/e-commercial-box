package billing

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

type quotaMutation struct {
	userID         string
	idempotencyKey string
	changeType     domain.QuotaChangeType
	deltaAvail     int64
	deltaFrozen    int64
	deltaGenerated int64
	refType        string
	refID          *string
	description    string
}

func (s *Service) applyQuotaMutation(ctx context.Context, m quotaMutation) (LedgerEntryResult, error) {
	var out LedgerEntryResult
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var txErr error
		out, txErr = applyQuotaMutationTx(ctx, tx, s.now(), m)
		return txErr
	})
	return out, err
}

func applyQuotaMutationTx(ctx context.Context, tx pgx.Tx, now time.Time, m quotaMutation) (LedgerEntryResult, error) {
	if existing, found, err := findLedgerEntryByKey(ctx, tx, m.idempotencyKey); err != nil {
		return LedgerEntryResult{}, err
	} else if found {
		return existing, nil
	}

	avail, frozen, totalGen, status, err := lockUserQuota(ctx, tx, m.userID)
	if err != nil {
		return LedgerEntryResult{}, err
	}
	if m.changeType == domain.QuotaChangeReserve && status != string(domain.UserStatusActive) {
		return LedgerEntryResult{}, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "账号已被禁用")
	}

	newAvail := avail + m.deltaAvail
	newFrozen := frozen + m.deltaFrozen
	newGen := totalGen + m.deltaGenerated
	if newAvail < 0 {
		return LedgerEntryResult{}, domain.ErrQuotaInsufficient(-m.deltaAvail, avail)
	}
	if newFrozen < 0 {
		return LedgerEntryResult{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "frozen quota is insufficient for operation")
	}

	if _, err := tx.Exec(ctx, `
		UPDATE users
		SET available_quota = $1, frozen_quota = $2, total_generated = $3, updated_at = $4
		WHERE id = $5
	`, newAvail, newFrozen, newGen, now, m.userID); err != nil {
		return LedgerEntryResult{}, err
	}

	entry, err := insertLedgerEntry(ctx, tx, now, m, newAvail, newFrozen)
	if err != nil {
		return LedgerEntryResult{}, err
	}
	return LedgerEntryResult{
		Entry:          entry,
		AvailableQuota: newAvail,
		FrozenQuota:    newFrozen,
		TotalGenerated: newGen,
	}, nil
}

func findLedgerEntryByKey(ctx context.Context, tx pgx.Tx, key string) (LedgerEntryResult, bool, error) {
	var existing LedgerEntry
	err := tx.QueryRow(ctx, `
		SELECT id::text, user_id::text, idempotency_key, change_type, delta_available, delta_frozen,
		       balance_after, frozen_after, COALESCE(ref_type, ''), ref_id::text, description, created_at
		FROM quota_ledger WHERE idempotency_key = $1
	`, key).Scan(
		&existing.ID, &existing.UserID, &existing.IdempotencyKey, &existing.ChangeType, &existing.DeltaAvailable, &existing.DeltaFrozen,
		&existing.BalanceAfter, &existing.FrozenAfter, &existing.RefType, &existing.RefID, &existing.Description, &existing.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return LedgerEntryResult{}, false, nil
	}
	if err != nil {
		return LedgerEntryResult{}, false, err
	}
	var totalGen int64
	_ = tx.QueryRow(ctx, `SELECT total_generated FROM users WHERE id = $1`, existing.UserID).Scan(&totalGen)
	return LedgerEntryResult{
		Entry:          existing,
		AvailableQuota: existing.BalanceAfter,
		FrozenQuota:    existing.FrozenAfter,
		TotalGenerated: totalGen,
		AlreadyApplied: true,
	}, true, nil
}

func lockUserQuota(ctx context.Context, tx pgx.Tx, userID string) (avail, frozen, totalGen int64, status string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT available_quota, frozen_quota, total_generated, status
		FROM users WHERE id = $1 FOR UPDATE
	`, userID).Scan(&avail, &frozen, &totalGen, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, 0, "", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "user not found")
	}
	return avail, frozen, totalGen, status, err
}

func insertLedgerEntry(ctx context.Context, tx pgx.Tx, now time.Time, m quotaMutation, newAvail, newFrozen int64) (LedgerEntry, error) {
	var entry LedgerEntry
	err := tx.QueryRow(ctx, `
		INSERT INTO quota_ledger (user_id, idempotency_key, change_type, delta_available, delta_frozen, balance_after, frozen_after, ref_type, ref_id, description, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id::text, user_id::text, idempotency_key, change_type, delta_available, delta_frozen, balance_after, frozen_after, COALESCE(ref_type, ''), ref_id::text, description, created_at
	`, m.userID, m.idempotencyKey, string(m.changeType), m.deltaAvail, m.deltaFrozen, newAvail, newFrozen, m.refType, m.refID, m.description, now).Scan(
		&entry.ID, &entry.UserID, &entry.IdempotencyKey, &entry.ChangeType, &entry.DeltaAvailable, &entry.DeltaFrozen,
		&entry.BalanceAfter, &entry.FrozenAfter, &entry.RefType, &entry.RefID, &entry.Description, &entry.CreatedAt,
	)
	return entry, err
}

func defaultString(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}

func normalizePaging(page, pageSize int) (int, int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	return page, pageSize, (page - 1) * pageSize
}
