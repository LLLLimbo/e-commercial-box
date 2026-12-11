package billing

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

const (
	maxRedeemFailures  = 5
	redeemLockDuration = 15 * time.Minute
	redeemIPLimit      = 20
	redeemIPWindow     = 15 * time.Minute
)

type lockedCodeInfo struct {
	codeID, batchID, codeMask, pkgName string
	quotaAmount                        int64
}

// RedeemCode atomically validates and redeems a code with idempotency, IP rate limit, and 5-fail lockout.
func (s *Service) RedeemCode(ctx context.Context, req RedeemRequest) (RedeemResult, error) {
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return RedeemResult{}, domain.NewError(domain.CodeMissingIdempotencyKey, http.StatusBadRequest, "Idempotency-Key is required")
	}
	ip := cmp.Or(strings.TrimSpace(req.ClientIP), "127.0.0.1")
	allowed, err := s.ipLimiter.Allow(ctx, "redeem:ip:"+ip, redeemIPLimit, redeemIPWindow)
	if err != nil {
		return RedeemResult{}, err
	}
	if !allowed {
		return RedeemResult{}, domain.NewError(domain.CodeRateLimited, http.StatusTooManyRequests, "兑换请求过于频繁，请稍后再试")
	}

	ledgerKey := "redeem:" + strings.TrimSpace(req.IdempotencyKey)
	if existing, ok, err := s.findExistingRedeem(ctx, ledgerKey); err != nil {
		return RedeemResult{}, err
	} else if ok {
		return existing, nil
	}

	now := s.now()
	res, failUserID, err := s.tryRedeemTx(ctx, req, ledgerKey, now)
	if failUserID != "" {
		if s.redeemLockout.RecordFailure(failUserID, maxRedeemFailures, redeemLockDuration, now) {
			return RedeemResult{}, domain.ErrAccountLocked("兑换码连续错误5次，已锁定兑换功能15分钟")
		}
		return RedeemResult{}, domain.ErrRedeemInvalidOrUsed()
	}
	if err == nil {
		s.redeemLockout.Reset(req.UserID)
	}
	return res, err
}

func (s *Service) findExistingRedeem(ctx context.Context, ledgerKey string) (RedeemResult, bool, error) {
	var delta, balance int64
	var refID *string
	var pkgName, codeMask string
	err := s.db.Pool().QueryRow(ctx, `
		SELECT l.delta_available, l.balance_after, l.ref_id::text, COALESCE(p.name, ''), COALESCE(c.code_mask, '')
		FROM quota_ledger l
		LEFT JOIN redemption_codes c ON c.id = l.ref_id
		LEFT JOIN redemption_batches b ON b.id = c.batch_id
		LEFT JOIN packages p ON p.id = b.package_id
		WHERE l.idempotency_key = $1 AND l.change_type = 'redeem'
	`, ledgerKey).Scan(&delta, &balance, &refID, &pkgName, &codeMask)
	if errors.Is(err, pgx.ErrNoRows) {
		return RedeemResult{}, false, nil
	}
	if err != nil {
		return RedeemResult{}, false, err
	}
	return RedeemResult{PackageName: pkgName, AddedQuota: delta, AvailableQuota: balance, CodeMask: codeMask}, true, nil
}

func (s *Service) tryRedeemTx(ctx context.Context, req RedeemRequest, ledgerKey string, now time.Time) (RedeemResult, string, error) {
	var result RedeemResult
	var failUserID string
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		avail, frozen, err := s.lockRedeemUserTx(ctx, tx, req.UserID, now)
		if err != nil {
			return err
		}
		codeInfo, failed, err := s.lockAndConsumeCodeTx(ctx, tx, req, now)
		if err != nil {
			if failed {
				failUserID = req.UserID
			}
			return err
		}
		result, err = creditRedeemedUserTx(ctx, tx, req, codeInfo, avail, frozen, ledgerKey, now)
		return err
	})
	return result, failUserID, err
}

func (s *Service) lockRedeemUserTx(ctx context.Context, tx pgx.Tx, userID string, now time.Time) (avail, frozen int64, err error) {
	var status string
	err = tx.QueryRow(ctx, `
		SELECT available_quota, frozen_quota, status
		FROM users WHERE id = $1 FOR UPDATE
	`, userID).Scan(&avail, &frozen, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "user not found")
	}
	if err != nil {
		return 0, 0, err
	}
	if status != string(domain.UserStatusActive) {
		return 0, 0, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "账号已被禁用")
	}
	if s.redeemLockout.Check(userID, now) {
		return 0, 0, domain.ErrAccountLocked("兑换码连续试错次数过多，请15分钟后再试")
	}
	return avail, frozen, nil
}

func (s *Service) lockAndConsumeCodeTx(ctx context.Context, tx pgx.Tx, req RedeemRequest, now time.Time) (lockedCodeInfo, bool, error) {
	norm, normErr := NormalizeCode(req.Code)
	if normErr != nil {
		return lockedCodeInfo{}, true, normErr
	}
	codeHash := HashCode(s.redeemSecret, norm)
	var info lockedCodeInfo
	var codeStatus, batchStatus string
	var codeExpiresAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT c.id::text, c.batch_id::text, c.code_mask, c.status, b.status, b.code_expires_at, p.name, p.quota_amount
		FROM redemption_codes c
		JOIN redemption_batches b ON b.id = c.batch_id
		JOIN packages p ON p.id = b.package_id
		WHERE c.code_hash = $1 FOR UPDATE OF c
	`, codeHash).Scan(&info.codeID, &info.batchID, &info.codeMask, &codeStatus, &batchStatus, &codeExpiresAt, &info.pkgName, &info.quotaAmount)
	if errors.Is(err, pgx.ErrNoRows) || codeStatus != "unused" || batchStatus != "active" || (codeExpiresAt != nil && !now.Before(*codeExpiresAt)) {
		return lockedCodeInfo{}, true, domain.ErrRedeemInvalidOrUsed()
	}
	if err != nil {
		return lockedCodeInfo{}, false, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE redemption_codes SET status = 'redeemed', redeemed_by = $1, redeemed_at = $2, redeemed_device = $3 WHERE id = $4
	`, req.UserID, now, strings.TrimSpace(req.DeviceID), info.codeID); err != nil {
		return lockedCodeInfo{}, false, err
	}
	return info, false, nil
}

func creditRedeemedUserTx(ctx context.Context, tx pgx.Tx, req RedeemRequest, info lockedCodeInfo, avail, frozen int64, ledgerKey string, now time.Time) (RedeemResult, error) {
	newAvail := avail + info.quotaAmount
	if _, err := tx.Exec(ctx, `
		UPDATE users SET available_quota = $1, updated_at = $2 WHERE id = $3
	`, newAvail, now, req.UserID); err != nil {
		return RedeemResult{}, err
	}
	desc := fmt.Sprintf("兑换套餐「%s」(%s)", info.pkgName, info.codeMask)
	if _, err := tx.Exec(ctx, `
		INSERT INTO quota_ledger (user_id, idempotency_key, change_type, delta_available, delta_frozen, balance_after, frozen_after, ref_type, ref_id, description, created_at)
		VALUES ($1, $2, 'redeem', $3, 0, $4, $5, 'redemption_code', $6, $7, $8)
	`, req.UserID, ledgerKey, info.quotaAmount, newAvail, frozen, info.codeID, desc, now); err != nil {
		return RedeemResult{}, err
	}
	return RedeemResult{PackageName: info.pkgName, AddedQuota: info.quotaAmount, AvailableQuota: newAvail, CodeMask: info.codeMask}, nil
}
