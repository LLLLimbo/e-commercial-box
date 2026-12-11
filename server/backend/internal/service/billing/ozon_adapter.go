package billing

import (
	"context"

	"github.com/google/uuid"
)

// OzonLedgerAdapter adapts billing.Service to the minimal QuotaLedger contract expected by service/ozon.
type OzonLedgerAdapter struct {
	svc *Service
}

// OzonAdapter returns a two-phase ledger adapter compatible with service/ozon.QuotaLedger.
func (s *Service) OzonAdapter() *OzonLedgerAdapter {
	return &OzonLedgerAdapter{svc: s}
}

// GetAvailableQuota returns userID's current available quota.
func (a *OzonLedgerAdapter) GetAvailableQuota(ctx context.Context, userID string) (int64, error) {
	sum, err := a.svc.GetQuotaSummary(ctx, userID)
	return sum.AvailableQuota, err
}

// Reserve freezes amount from userID's available quota for runID.
func (a *OzonLedgerAdapter) Reserve(ctx context.Context, userID, runID string, amount int64, idempotencyKey string) error {
	_, err := a.svc.Reserve(ctx, ReserveRequest{
		UserID:         userID,
		Amount:         amount,
		IdempotencyKey: idempotencyKey,
		RefType:        "generation_run",
		RefID:          optionalUUID(runID),
	})
	return err
}

// CommitAfterS3 deducts 1 frozen quota and increments total_generated after assetID persists to S3.
func (a *OzonLedgerAdapter) CommitAfterS3(ctx context.Context, userID, runID, assetID string, idempotencyKey string) error {
	refType := "asset"
	refID := optionalUUID(assetID)
	if refID == nil {
		refType = "generation_run"
		refID = optionalUUID(runID)
	}
	_, err := a.svc.CommitAfterS3(ctx, CommitRequest{
		UserID:         userID,
		Amount:         1,
		IdempotencyKey: idempotencyKey,
		RefType:        refType,
		RefID:          refID,
	})
	return err
}

// Release returns frozen quota back to available quota on failure or cancellation.
func (a *OzonLedgerAdapter) Release(ctx context.Context, userID, runID string, amount int64, idempotencyKey, description string) error {
	_, err := a.svc.Release(ctx, ReleaseRequest{
		UserID:         userID,
		Amount:         amount,
		IdempotencyKey: idempotencyKey,
		RefType:        "generation_run",
		RefID:          optionalUUID(runID),
		Description:    description,
	})
	return err
}

func optionalUUID(raw string) *string {
	if _, err := uuid.Parse(raw); err != nil {
		return nil
	}
	cp := raw
	return &cp
}
