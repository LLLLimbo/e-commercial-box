package admin

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// ProviderRuntimeMetrics exposes in-memory circuit state and 24h health metrics from the router gateway.
type ProviderRuntimeMetrics interface {
	GetProviderCircuit(providerID string) (domain.CircuitState, *time.Time)
	ResetProviderCircuit(providerID string)
	GetProviderHealth24h(providerID string) (p95LatencyMs int64, successRate float64)
}

type AdminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AdminProfile struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Enabled  bool   `json:"enabled"`
}

type AdminLoginResponse struct {
	AccessToken string       `json:"accessToken"`
	ExpiresAt   time.Time    `json:"expiresAt"`
	Admin       AdminProfile `json:"admin"`
}

type ProviderHealthSummary struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	PoolType     string  `json:"poolType"`
	Protocol     string  `json:"protocol"`
	CircuitState string  `json:"circuitState"`
	Enabled      bool    `json:"enabled"`
	P95LatencyMs int64   `json:"p95LatencyMs"`
	SuccessRate  float64 `json:"successRate"`
}

type TrendPoint struct {
	Date          string `json:"date"`
	NewUsers      int64  `json:"newUsers"`
	RedeemedQuota int64  `json:"redeemedQuota"`
	SuccessImages int64  `json:"successImages"`
	FailedImages  int64  `json:"failedImages"`
}

type DashboardStats struct {
	TodayNewUsers      int64                   `json:"todayNewUsers"`
	TodayRedeemedQuota int64                   `json:"todayRedeemedQuota"`
	TodaySuccessImages int64                   `json:"todaySuccessImages"`
	TodayFailedImages  int64                   `json:"todayFailedImages"`
	ActiveRuns         int64                   `json:"activeRuns"`
	OSSEphemeralCount  int64                   `json:"ossEphemeralCount"`
	OSSEphemeralBytes  int64                   `json:"ossEphemeralBytes"`
	OSSLongTermCount   int64                   `json:"ossLongTermCount"`
	ProviderHealth     []ProviderHealthSummary `json:"providerHealth"`
	Trend7d            []TrendPoint            `json:"trend7d"`
}

type AdminUserItem struct {
	ID             string    `json:"id"`
	Phone          string    `json:"phone"`
	AvailableQuota int64     `json:"availableQuota"`
	FrozenQuota    int64     `json:"frozenQuota"`
	TotalGenerated int64     `json:"totalGenerated"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type UserListPage struct {
	Items    []AdminUserItem `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
}

type UpdateUserStatusRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type QuotaAdjustRequest struct {
	Delta          int64  `json:"delta"`
	DeltaAvailable int64  `json:"deltaAvailable"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotencyKey"`
}

type AdminLedgerItem struct {
	ID             string                 `json:"id"`
	UserID         string                 `json:"userId"`
	UserPhone      string                 `json:"userPhone"`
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

type AdminLedgerPage struct {
	Items    []AdminLedgerItem `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
}

type AdminRunItem struct {
	ID            string     `json:"id"`
	ProjectID     string     `json:"projectId"`
	ProjectName   string     `json:"projectName"`
	UserID        string     `json:"userId"`
	UserPhone     string     `json:"userPhone"`
	RunType       string     `json:"runType"`
	Status        string     `json:"status"`
	Stage         string     `json:"stage"`
	RuleVersion   int        `json:"ruleVersion"`
	ReservedQuota int        `json:"reservedQuota"`
	DeductedQuota int        `json:"deductedQuota"`
	ErrorCode     *string    `json:"errorCode,omitempty"`
	ErrorMessage  *string    `json:"errorMessage,omitempty"`
	LeaseUntil    *time.Time `json:"leaseUntil,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type RunListPage struct {
	Items    []AdminRunItem `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type ReconcileResult struct {
	RunID          string `json:"runId"`
	PreviousStatus string `json:"previousStatus"`
	NewStatus      string `json:"newStatus"`
	ReleasedQuota  int64  `json:"releasedQuota"`
}
