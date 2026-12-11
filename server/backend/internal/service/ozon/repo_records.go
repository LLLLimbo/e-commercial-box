package ozon

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

// ProjectRow mirrors a row in the projects table.
type ProjectRow struct {
	ID             string
	UserID         string
	Name           string
	OzonProduct    OzonProduct
	OzonReferences []OzonReference
	UserDirection  string
	HeroCount      int
	DetailCount    int
	AdvancedMode   bool
	IdentityHash   string
	BriefCache     *BriefCacheDTO
	ReanalyzeCount int
	ClonedFromID   *string
	ExpiresAt      time.Time
	DeletedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SectionRow mirrors a row in project_sections (prompt-free).
type SectionRow struct {
	ID                string
	ProjectID         string
	OrderIndex        int
	Kind              string
	ImageRole         string
	ShotRole          string
	Title             string
	Objective         string
	BuyerQuestion     string
	EditableCopy      string
	UserOverrideNote  string
	ReferenceAssetIDs []string
	DisplaySpec       *OzonDisplay
	CurrentAssetID    *string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// AssetRow mirrors a row in project_assets.
type AssetRow struct {
	ID            string
	ProjectID     string
	UserID        string
	SectionID     *string
	RunID         *string
	Kind          string
	SortOrder     int
	VersionNumber int
	FileName      string
	ObjectKey     string
	ETag          string
	SHA256        string
	MimeType      string
	FileSize      int64
	Width         int
	Height        int
	RatioValid    bool
	PublicMeta    map[string]any
	ExpiresAt     time.Time
	CreatedAt     time.Time
}

// InternalPromptRow is stored inside project_sections.internal_prompt (server-internal ONLY).
type InternalPromptRow struct {
	SectionID        string                  `json:"-"`
	RunID            string                  `json:"runId"`
	StoryboardPrompt string                  `json:"storyboardPrompt"`
	DispatchedPrompt string                  `json:"dispatchedPrompt"`
	ReferenceView    *OzonReferenceSelection `json:"referenceView,omitempty"`
	UpdatedAt        time.Time               `json:"updatedAt"`
}

// SectionImageProgress tracks per-section execution state inside generation_runs.checkpoint.
type SectionImageProgress struct {
	SectionID      string                 `json:"sectionId"`
	OrderIndex     int                    `json:"orderIndex"`
	Kind           string                 `json:"kind"`
	ImageRole      string                 `json:"imageRole"`
	Title          string                 `json:"title"`
	State          string                 `json:"state"` // pending|generating|generated|uncertain|failed
	AssetID        *string                `json:"assetId,omitempty"`
	ProviderID     string                 `json:"providerId,omitempty"`
	UpstreamTask   *provider.UpstreamTask `json:"upstreamTask,omitempty"`
	Width          int                    `json:"width,omitempty"`
	Height         int                    `json:"height,omitempty"`
	RatioValid     bool                   `json:"ratioValid,omitempty"`
	Error          string                 `json:"error,omitempty"`
	NoCharge       bool                   `json:"noCharge,omitempty"`
	QuotaCommitted bool                   `json:"quotaCommitted,omitempty"`
	QuotaReleased  bool                   `json:"quotaReleased,omitempty"`
}

// RefineCheckpoint stores server-internal instructions for single-image refine runs.
type RefineCheckpoint struct {
	Instruction string `json:"instruction,omitempty"`
	BaseAssetID string `json:"baseAssetId,omitempty"`
}

// RunCheckpoint stores server-internal V4 workflow recovery state.
type RunCheckpoint struct {
	WorkflowVersion int                    `json:"workflowVersion"`
	Ozon            *OzonContext           `json:"ozon,omitempty"`
	Plan            *planResponse          `json:"plan,omitempty"`
	ArtDirection    *directionResponse     `json:"artDirection,omitempty"`
	Answers         []string               `json:"answers,omitempty"`
	MissingFields   []MissingFieldDTO      `json:"missingFields,omitempty"`
	PromptsApproved bool                   `json:"promptsApproved,omitempty"`
	Images                 []SectionImageProgress `json:"images,omitempty"`
	ReleasedTotal          int                    `json:"releasedTotal,omitempty"`
	Refine                 *RefineCheckpoint      `json:"refine,omitempty"`
	ContentWarnings        []string               `json:"contentWarnings,omitempty"`
	PlanRepairAttempted    bool                   `json:"planRepairAttempted,omitempty"`
	DirectionRepairAttempted bool                 `json:"directionRepairAttempted,omitempty"`
}

// RunRow mirrors generation_runs.
type RunRow struct {
	ID              string
	ProjectID       string
	UserID          string
	IdempotencyKey  string
	RunType         domain.RunType
	TargetSectionID *string
	Priority        int
	Status          domain.RunStatus
	Stage           string
	RuleVersion     int
	FrozenRules     OzonRuleSnapshot
	Checkpoint      RunCheckpoint
	ReservedQuota   int
	DeductedQuota   int
	LeaseToken      *string
	LeaseUntil      *time.Time
	ErrorCode       string
	ErrorMessage    string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
