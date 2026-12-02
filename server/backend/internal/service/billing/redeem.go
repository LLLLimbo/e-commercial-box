package billing

import (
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

type redeemFailMeta struct {
	userID      string
	prevCount   int
	lockedUntil *time.Time
}

type lockedCodeInfo struct {
	codeID, batchID, codeMask, pkgName string
	quotaAmount                        int64
}

// RedeemCode atomically validates and redeems a code with idempotency, IP rate limit, and 5-fail lockout.
func (s *Service) RedeemCode(ctx context.Context, req RedeemRequest) (RedeemResult, error) {
	if strings.TrimSpace(req.IdempotencyKey) == "" {
		return RedeemResult{}, domain.NewError(domain.CodeMissingIdempotencyKey, http.StatusBadRequest, "Idempotency-Key is required")
	}
	ip := defaultString(req.ClientIP, "127.0.0.1")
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
	res, failUser, err := s.tryRedeemTx(ctx, req, ledgerKey, now)
	if failUser != nil {
		return RedeemResult{}, s.recordRedeemFailure(ctx, failUser.userID, failUser.prevCount, failUser.lockedUntil, now)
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
		LEFT JOIN packages p ON p.id = c.package_id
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

func (s *Service) tryRedeemTx(ctx context.Context, req RedeemRequest, ledgerKey string, now time.Time) (RedeemResult, *redeemFailMeta, error) {
	var result RedeemResult
	var failMeta *redeemFailMeta
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		avail, frozen, failCount, lockedUntil, err := lockRedeemUserTx(ctx, tx, req.UserID, now)
		if err != nil {
			return err
		}
		codeInfo, meta, err := s.lockAndConsumeCodeTx(ctx, tx, req, failCount, lockedUntil, now)
		if err != nil {
			failMeta = meta
			return err
		}
		result, err = creditRedeemedUserTx(ctx, tx, req, codeInfo, avail, frozen, ledgerKey, now)
		return err
	})
	return result, failMeta, err
}

func lockRedeemUserTx(ctx context.Context, tx pgx.Tx, userID string, now time.Time) (avail, frozen int64, failCount int, lockedUntil *time.Time, err error) {
	var status string
	err = tx.QueryRow(ctx, `
		SELECT available_quota, frozen_quota, status, redeem_fail_count, redeem_locked_until
		FROM users WHERE id = $1 FOR UPDATE
	`, userID).Scan(&avail, &frozen, &status, &failCount, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, 0, nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "user not found")
	}
	if err != nil {
		return 0, 0, 0, nil, err
	}
	if status != string(domain.UserStatusActive) {
		return 0, 0, 0, nil, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "账号已被禁用")
	}
	if lockedUntil != nil && now.Before(*lockedUntil) {
		return 0, 0, 0, nil, domain.ErrAccountLocked("兑换码连续试错次数过多，请15分钟后再试")
	}
	return avail, frozen, failCount, lockedUntil, nil
}

func (s *Service) lockAndConsumeCodeTx(ctx context.Context, tx pgx.Tx, req RedeemRequest, failCount int, lockedUntil *time.Time, now time.Time) (lockedCodeInfo, *redeemFailMeta, error) {
	norm, normErr := NormalizeCode(req.Code)
	if normErr != nil {
		return lockedCodeInfo{}, &redeemFailMeta{userID: req.UserID, prevCount: failCount, lockedUntil: lockedUntil}, normErr
	}
	codeHash := HashCode(s.redeemSecret, norm)
	var info lockedCodeInfo
	var codeStatus, batchStatus string
	var codeExpiresAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT c.id::text, c.batch_id::text, c.code_mask, c.status, b.status, b.code_expires_at, p.name, p.quota_amount
		FROM redemption_codes c
		JOIN redemption_batches b ON b.id = c.batch_id
		JOIN packages p ON p.id = c.package_id
		WHERE c.code_hash = $1 FOR UPDATE OF c
	`, codeHash).Scan(&info.codeID, &info.batchID, &info.codeMask, &codeStatus, &batchStatus, &codeExpiresAt, &info.pkgName, &info.quotaAmount)
	if errors.Is(err, pgx.ErrNoRows) || codeStatus != "unused" || batchStatus != "active" || (codeExpiresAt != nil && !now.Before(*codeExpiresAt)) {
		return lockedCodeInfo{}, &redeemFailMeta{userID: req.UserID, prevCount: failCount, lockedUntil: lockedUntil}, domain.ErrRedeemInvalidOrUsed()
	}
	if err != nil {
		return lockedCodeInfo{}, nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE redemption_codes SET status = 'redeemed', redeemed_by = $1, redeemed_at = $2, redeemed_device = $3 WHERE id = $4
	`, req.UserID, now, strings.TrimSpace(req.DeviceID), info.codeID); err != nil {
		return lockedCodeInfo{}, nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE redemption_batches SET redeemed_count = redeemed_count + 1 WHERE id = $1`, info.batchID); err != nil {
		return lockedCodeInfo{}, nil, err
	}
	return info, nil, nil
}

func creditRedeemedUserTx(ctx context.Context, tx pgx.Tx, req RedeemRequest, info lockedCodeInfo, avail, frozen int64, ledgerKey string, now time.Time) (RedeemResult, error) {
	newAvail := avail + info.quotaAmount
	if _, err := tx.Exec(ctx, `
		UPDATE users SET available_quota = $1, redeem_fail_count = 0, redeem_locked_until = NULL, updated_at = $2 WHERE id = $3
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

func (s *Service) recordRedeemFailure(ctx context.Context, userID string, prevCount int, lockedUntil *time.Time, now time.Time) error {
	if lockedUntil != nil && !now.Before(*lockedUntil) {
		prevCount = 0
	}
	nextCount := prevCount + 1
	if nextCount >= maxRedeemFailures {
		lockUntil := now.Add(redeemLockDuration)
		_, _ = s.db.Pool().Exec(ctx, `UPDATE users SET redeem_fail_count = $1, redeem_locked_until = $2, updated_at = $3 WHERE id = $4`, nextCount, lockUntil, now, userID)
		return domain.ErrAccountLocked("兑换码连续错误5次，已锁定兑换功能15分钟")
	}
	_, _ = s.db.Pool().Exec(ctx, `UPDATE users SET redeem_fail_count = $1, redeem_locked_until = NULL, updated_at = $2 WHERE id = $3`, nextCount, now, userID)
	return domain.ErrRedeemInvalidOrUsed()
}
