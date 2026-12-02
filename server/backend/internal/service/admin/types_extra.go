package admin

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

type ProviderItem struct {
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	PoolType         domain.PoolType         `json:"poolType"`
	Protocol         domain.ProviderProtocol `json:"protocol"`
	BaseURL          string                  `json:"baseUrl"`
	APIKeyMasked     string                  `json:"apiKeyMasked"`
	ModelID          string                  `json:"modelId"`
	ExtraConfig      map[string]any          `json:"extraConfig"`
	Priority         int                     `json:"priority"`
	Weight           int                     `json:"weight"`
	MaxConcurrency   int                     `json:"maxConcurrency"`
	Enabled          bool                    `json:"enabled"`
	CircuitState     domain.CircuitState     `json:"circuitState"`
	CircuitOpenUntil *time.Time              `json:"circuitOpenUntil,omitempty"`
	P95LatencyMs     int64                   `json:"p95LatencyMs"`
	SuccessRate      float64                 `json:"successRate"`
	CreatedAt        time.Time               `json:"createdAt"`
	UpdatedAt        time.Time               `json:"updatedAt"`
}

type CreateProviderRequest struct {
	Name           string                  `json:"name"`
	PoolType       domain.PoolType         `json:"poolType"`
	Protocol       domain.ProviderProtocol `json:"protocol"`
	BaseURL        string                  `json:"baseUrl"`
	APIKey         string                  `json:"apiKey"`
	ModelID        string                  `json:"modelId"`
	ExtraConfig    map[string]any          `json:"extraConfig"`
	Priority       int                     `json:"priority"`
	Weight         int                     `json:"weight"`
	MaxConcurrency int                     `json:"maxConcurrency"`
	Enabled        *bool                   `json:"enabled"`
}

type UpdateProviderRequest struct {
	Name           *string                  `json:"name"`
	PoolType       *domain.PoolType         `json:"poolType"`
	Protocol       *domain.ProviderProtocol `json:"protocol"`
	BaseURL        *string                  `json:"baseUrl"`
	APIKey         *string                  `json:"apiKey"`
	ModelID        *string                  `json:"modelId"`
	ExtraConfig    map[string]any           `json:"extraConfig"`
	Priority       *int                     `json:"priority"`
	Weight         *int                     `json:"weight"`
	MaxConcurrency *int                     `json:"maxConcurrency"`
	Enabled        *bool                    `json:"enabled"`
}

type PromptTemplateItem struct {
	Key            string    `json:"key"`
	Content        string    `json:"content"`
	DefaultContent string    `json:"defaultContent"`
	Version        int       `json:"version"`
	UpdatedBy      *string   `json:"updatedBy,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type UpdatePromptRequest struct {
	Content string `json:"content"`
}

type PromptPreviewRequest struct {
	Mode            string `json:"mode"`
	Key             string `json:"key"`
	ContentOverride string `json:"contentOverride"`
	Content         string `json:"content"`
	SampleTitle     string `json:"sampleTitle"`
	ProductTitle    string `json:"productTitle"`
	SampleSpecs     string `json:"sampleSpecs"`
	SampleMembers   string `json:"sampleMembers"`
	SaleQuantity    string `json:"saleQuantity"`
}

type PromptPreviewSection struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type PromptPreviewResponse struct {
	Key             string                 `json:"key"`
	Version         int                    `json:"version"`
	AssembledPrompt string                 `json:"assembledPrompt"`
	Sections        []PromptPreviewSection `json:"sections"`
	Warnings        []string               `json:"warnings,omitempty"`
}

type AuditLogItem struct {
	ID            string         `json:"id"`
	AdminID       string         `json:"adminId"`
	AdminUsername string         `json:"adminUsername"`
	Action        string         `json:"action"`
	TargetType    string         `json:"targetType"`
	TargetID      string         `json:"targetId"`
	Detail        map[string]any `json:"detail"`
	CreatedAt     time.Time      `json:"createdAt"`
}

type AuditLogPage struct {
	Items    []AuditLogItem `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type LedgerQuery struct {
	UserID     string
	Phone      string
	ChangeType string
	StartDate  string
	EndDate    string
	Page       int
	PageSize   int
}

type RunQuery struct {
	Status    string
	RunType   string
	Phone     string
	UserID    string
	ProjectID string
	Page      int
	PageSize  int
}

type AuditLogQuery struct {
	AdminUsername string
	Action        string
	TargetType    string
	StartDate     string
	EndDate       string
	Page          int
	PageSize      int
}
