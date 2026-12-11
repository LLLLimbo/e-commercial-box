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
	"e-commercial-box/server/backend/internal/store/pg"
)

const (
	minBatchCount = 1
	maxBatchCount = 5000
)

type generatedCodeRow struct {
	formatted string
	hash      string
	mask      string
}

// GenerateBatch creates a redemption batch of 1-5000 codes, stores HMAC hashes + masks, and caches a one-time CSV.
func (s *Service) GenerateBatch(ctx context.Context, req GenerateBatchRequest) (GenerateBatchResult, error) {
	if req.TotalCount == 0 && req.Count > 0 {
		req.TotalCount = req.Count
	}
	pkg, batchName, channel, err := s.validateBatchRequest(ctx, req)
	if err != nil {
		return GenerateBatchResult{}, err
	}
	rowsData, formattedCodes, err := s.buildUniqueCodes(req.TotalCount)
	if err != nil {
		return GenerateBatchResult{}, err
	}
	csvBytes, err := BuildBatchCSV(batchName, pkg.Name, pkg.QuotaAmount, formattedCodes)
	if err != nil {
		return GenerateBatchResult{}, err
	}

	now := s.now()
	batch, err := s.persistBatchTx(ctx, req, pkg, batchName, channel, rowsData, now)
	if err != nil {
		return GenerateBatchResult{}, err
	}
	batch.PackageName = pkg.Name
	batch.QuotaAmount = pkg.QuotaAmount
	s.csvStore.Put(batch.ID, csvBytes, now)
	return GenerateBatchResult{
		RedemptionBatch: batch,
		CSVContent:      string(csvBytes),
		CodeCount:       len(formattedCodes),
	}, nil
}

func (s *Service) validateBatchRequest(ctx context.Context, req GenerateBatchRequest) (Package, string, string, error) {
	if req.TotalCount < minBatchCount || req.TotalCount > maxBatchCount {
		return Package{}, "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "totalCount must be between 1 and 5000")
	}
	batchName := strings.TrimSpace(req.BatchName)
	if batchName == "" || len(batchName) > 100 {
		return Package{}, "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "batchName is required (max 100 chars)")
	}
	pkg, err := s.GetPackage(ctx, req.PackageID)
	if err != nil {
		return Package{}, "", "", err
	}
	if pkg.Status != "active" {
		return Package{}, "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "cannot generate codes for inactive package")
	}
	channel := strings.TrimSpace(req.ChannelTag)
	if channel == "" {
		channel = "taobao"
	}
	return pkg, batchName, channel, nil
}

func (s *Service) persistBatchTx(ctx context.Context, req GenerateBatchRequest, pkg Package, batchName, channel string, rowsData []generatedCodeRow, now time.Time) (RedemptionBatch, error) {
	var batch RedemptionBatch
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO redemption_batches (package_id, batch_name, channel_tag, total_count, code_expires_at, status, created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, 'active', $6, $7)
			RETURNING id::text, package_id::text, batch_name, channel_tag, total_count, 0::int, code_expires_at, status, created_by::text, created_at
		`, pkg.ID, batchName, channel, req.TotalCount, req.CodeExpiresAt, req.CreatedBy, now).Scan(
			&batch.ID, &batch.PackageID, &batch.BatchName, &batch.ChannelTag, &batch.TotalCount, &batch.RedeemedCount, &batch.CodeExpiresAt, &batch.Status, &batch.CreatedBy, &batch.CreatedAt,
		)
		if err != nil {
			return err
		}
		_, err = tx.CopyFrom(
			ctx,
			pgx.Identifier{"redemption_codes"},
			[]string{"batch_id", "code_hash", "code_mask", "status", "created_at"},
			pgx.CopyFromSlice(len(rowsData), func(i int) ([]any, error) {
				return []any{batch.ID, rowsData[i].hash, rowsData[i].mask, "unused", now}, nil
			}),
		)
		return err
	})
	if err != nil {
		return RedemptionBatch{}, fmt.Errorf("persist redemption batch: %w", err)
	}
	return batch, nil
}

func (s *Service) buildUniqueCodes(count int) ([]generatedCodeRow, []string, error) {
	seen := make(map[string]struct{}, count)
	rows := make([]generatedCodeRow, 0, count)
	formatted := make([]string, 0, count)
	for len(rows) < count {
		fmtCode, norm, err := GenerateRedeemCode()
		if err != nil {
			return nil, nil, err
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		rows = append(rows, generatedCodeRow{
			formatted: fmtCode,
			hash:      HashCode(s.redeemSecret, norm),
			mask:      MaskCode(norm),
		})
		formatted = append(formatted, fmtCode)
	}
	return rows, formatted, nil
}

// TakeBatchCSV returns and consumes the one-time CSV export for a newly generated batch.
func (s *Service) TakeBatchCSV(batchID string) ([]byte, error) {
	return s.csvStore.Take(batchID, s.now())
}

// ListBatches lists redemption batches with package summaries.
func (s *Service) ListBatches(ctx context.Context) ([]RedemptionBatch, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT b.id::text, b.package_id::text, p.name, p.quota_amount, b.batch_name, b.channel_tag,
		       b.total_count,
		       COALESCE((SELECT count(*)::int FROM redemption_codes c WHERE c.batch_id = b.id AND c.status = 'redeemed'), 0),
		       b.code_expires_at, b.status, b.created_by::text, b.created_at
		FROM redemption_batches b
		JOIN packages p ON p.id = b.package_id
		ORDER BY b.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RedemptionBatch
	for rows.Next() {
		var b RedemptionBatch
		if err := rows.Scan(
			&b.ID, &b.PackageID, &b.PackageName, &b.QuotaAmount, &b.BatchName, &b.ChannelTag,
			&b.TotalCount, &b.RedeemedCount, &b.CodeExpiresAt, &b.Status, &b.CreatedBy, &b.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ListBatchCodes returns masked code status rows for a batch (never plaintext).
func (s *Service) ListBatchCodes(ctx context.Context, batchID string, page, pageSize int) ([]RedemptionCodeInfo, int64, error) {
	page, pageSize, offset := pg.NormalizePaging(page, pageSize, 200)
	var total int64
	if err := s.db.Pool().QueryRow(ctx, `SELECT count(*) FROM redemption_codes WHERE batch_id = $1`, batchID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT c.id::text, c.batch_id::text, b.package_id::text, c.code_mask, c.status,
		       c.redeemed_by::text, u.phone, c.redeemed_at, c.redeemed_device, c.created_at
		FROM redemption_codes c
		JOIN redemption_batches b ON b.id = c.batch_id
		LEFT JOIN users u ON u.id = c.redeemed_by
		WHERE c.batch_id = $1
		ORDER BY c.created_at ASC, c.id ASC
		LIMIT $2 OFFSET $3
	`, batchID, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]RedemptionCodeInfo, 0)
	for rows.Next() {
		var item RedemptionCodeInfo
		if err := rows.Scan(
			&item.ID, &item.BatchID, &item.PackageID, &item.CodeMask, &item.Status,
			&item.RedeemedBy, &item.RedeemedByPhone, &item.RedeemedAt, &item.RedeemedDevice, &item.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

// VoidBatch marks a batch and all its unused codes as voided.
func (s *Service) VoidBatch(ctx context.Context, batchID string) error {
	return s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE redemption_batches SET status = 'voided' WHERE id = $1`, batchID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "batch not found")
		}
		_, err = tx.Exec(ctx, `UPDATE redemption_codes SET status = 'voided' WHERE batch_id = $1 AND status = 'unused'`, batchID)
		return err
	})
}

// VoidCode marks a single unused redemption code as voided.
func (s *Service) VoidCode(ctx context.Context, codeID string) error {
	var status string
	err := s.db.Pool().QueryRow(ctx, `SELECT status FROM redemption_codes WHERE id = $1`, codeID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "redemption code not found")
	}
	if err != nil {
		return err
	}
	if status == "redeemed" {
		return domain.NewError(domain.CodeConflict, http.StatusConflict, "cannot void an already redeemed code")
	}
	_, err = s.db.Pool().Exec(ctx, `UPDATE redemption_codes SET status = 'voided' WHERE id = $1 AND status = 'unused'`, codeID)
	return err
}
