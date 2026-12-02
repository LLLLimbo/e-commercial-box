package billing

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

type Package struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	DisplayPriceCents int       `json:"displayPriceCents"`
	QuotaAmount       int64     `json:"quotaAmount"`
	Status            string    `json:"status"`
	SortOrder         int       `json:"sortOrder"`
	Remark            string    `json:"remark"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type CreatePackageRequest struct {
	Name              string `json:"name"`
	DisplayPriceCents int    `json:"displayPriceCents"`
	QuotaAmount       int64  `json:"quotaAmount"`
	Status            string `json:"status"`
	SortOrder         int    `json:"sortOrder"`
	Remark            string `json:"remark"`
}

type UpdatePackageRequest struct {
	Name              *string `json:"name"`
	DisplayPriceCents *int    `json:"displayPriceCents"`
	QuotaAmount       *int64  `json:"quotaAmount"`
	Status            *string `json:"status"`
	SortOrder         *int    `json:"sortOrder"`
	Remark            *string `json:"remark"`
}

type GenerateBatchRequest struct {
	PackageID     string     `json:"packageId"`
	BatchName     string     `json:"batchName"`
	ChannelTag    string     `json:"channelTag"`
	TotalCount    int        `json:"totalCount"`
	Count         int        `json:"count"`
	CodeExpiresAt *time.Time `json:"codeExpiresAt"`
	CreatedBy     string     `json:"-"`
}

type RedemptionBatch struct {
	ID            string     `json:"id"`
	PackageID     string     `json:"packageId"`
	PackageName   string     `json:"packageName,omitempty"`
	QuotaAmount   int64      `json:"quotaAmount,omitempty"`
	BatchName     string     `json:"batchName"`
	ChannelTag    string     `json:"channelTag"`
	TotalCount    int        `json:"totalCount"`
	RedeemedCount int        `json:"redeemedCount"`
	CodeExpiresAt *time.Time `json:"codeExpiresAt,omitempty"`
	Status        string     `json:"status"`
	CreatedBy     string     `json:"createdBy"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type GenerateBatchResult struct {
	RedemptionBatch
	CSVContent string `json:"csvContent"`
	CodeCount  int    `json:"codeCount"`
}

type BatchPage struct {
	Items    []RedemptionBatch `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
}

type RedemptionCodeInfo struct {
	ID              string     `json:"id"`
	BatchID         string     `json:"batchId"`
	BatchName       string     `json:"batchName,omitempty"`
	PackageID       string     `json:"packageId"`
	PackageName     string     `json:"packageName,omitempty"`
	CodeMask        string     `json:"codeMask"`
	Status          string     `json:"status"`
	RedeemedBy      *string    `json:"redeemedBy,omitempty"`
	RedeemedByPhone *string    `json:"redeemedByPhone,omitempty"`
	RedeemedAt      *time.Time `json:"redeemedAt,omitempty"`
	RedeemedDevice  *string    `json:"redeemedDevice,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type CodeQuery struct {
	BatchID       string
	Status        string
	CodeMask      string
	RedeemedPhone string
	Page          int
	PageSize      int
}

type CodePage struct {
	Items    []RedemptionCodeInfo `json:"items"`
	Total    int64                `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"pageSize"`
}

type RedeemRequest struct {
	UserID         string `json:"-"`
	DeviceID       string `json:"deviceId"`
	ClientIP       string `json:"-"`
	Code           string `json:"code"`
	IdempotencyKey string `json:"-"`
}

type RedeemResult struct {
	PackageName    string `json:"packageName"`
	AddedQuota     int64  `json:"addedQuota"`
	AvailableQuota int64  `json:"availableQuota"`
	CodeMask       string `json:"codeMask"`
}

type QuotaSummary struct {
	AvailableQuota int64 `json:"availableQuota"`
	FrozenQuota    int64 `json:"frozenQuota"`
	TotalGenerated int64 `json:"totalGenerated"`
}

type LedgerEntry struct {
	ID             string                 `json:"id"`
	UserID         string                 `json:"userId"`
	IdempotencyKey string                 `json:"idempotencyKey"`
	ChangeType     domain.QuotaChangeType `json:"changeType"`
	DeltaAvailable int64                  `json:"deltaAvailable"`
	DeltaFrozen    int64                  `json:"deltaFrozen"`
	BalanceAfter   int64                  `json:"balanceAfter"`
	FrozenAfter    int64                  `json:"frozenAfter"`
	RefType        string                 `json:"refType,omitempty"`
	RefID          *string                `json:"refId,omitempty"`
	Description    string                 `json:"description"`
	CreatedAt      time.Time              `json:"createdAt"`
}

type LedgerPage struct {
	Items    []LedgerEntry `json:"items"`
	Total    int64         `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
}

type ReserveRequest struct {
	UserID         string
	Amount         int64
	IdempotencyKey string
	RefType        string
	RefID          *string
	Description    string
}

type CommitRequest struct {
	UserID         string
	Amount         int64
	IdempotencyKey string
	RefType        string
	RefID          *string
	Description    string
}

type ReleaseRequest struct {
	UserID         string
	Amount         int64
	IdempotencyKey string
	RefType        string
	RefID          *string
	Description    string
}

type AdminAdjustRequest struct {
	UserID         string
	Delta          int64
	IdempotencyKey string
	AdminID        string
	Reason         string
}

type LedgerEntryResult struct {
	Entry          LedgerEntry `json:"entry"`
	AvailableQuota int64       `json:"availableQuota"`
	FrozenQuota    int64       `json:"frozenQuota"`
	TotalGenerated int64       `json:"totalGenerated"`
	AlreadyApplied bool        `json:"alreadyApplied"`
}

type ReconciliationReport struct {
	UserID         string `json:"userId"`
	TotalCredited  int64  `json:"totalCredited"`
	TotalDeducted  int64  `json:"totalDeducted"`
	CurrentFrozen  int64  `json:"currentFrozen"`
	CurrentAvail   int64  `json:"currentAvailable"`
	ExpectedAvail  int64  `json:"expectedAvailable"`
	Balanced       bool   `json:"balanced"`
}
