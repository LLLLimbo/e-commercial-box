package ozon

import "context"

// QuotaLedger abstracts two-phase billing (Reserve -> CommitAfterS3 / Release) without coupling to service/billing.
type QuotaLedger interface {
	GetAvailableQuota(ctx context.Context, userID string) (int64, error)
	Reserve(ctx context.Context, userID, runID string, amount int64, idempotencyKey string) error
	CommitAfterS3(ctx context.Context, userID, runID, assetID string, idempotencyKey string) error
	Release(ctx context.Context, userID, runID string, amount int64, idempotencyKey, description string) error
}
