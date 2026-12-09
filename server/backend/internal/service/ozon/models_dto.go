package ozon

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// BriefCacheDTO is the sanitized AI recognition summary returned to clients.
type BriefCacheDTO struct {
	ProductName   string        `json:"productName"`
	Category      string        `json:"category"`
	Uncertainties []string      `json:"uncertainties"`
	OzonAnalysis  *OzonAnalysis `json:"ozonAnalysis,omitempty"`
}

// ProjectListItem is a sanitized summary item for GET /api/v1/projects.
type ProjectListItem struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	HeroCount     int        `json:"heroCount"`
	DetailCount   int        `json:"detailCount"`
	AdvancedMode  bool       `json:"advancedMode"`
	CoverAssetID  *string    `json:"coverAssetId,omitempty"`
	IsReadonly    bool       `json:"isReadonly"`
	RemainingDays int        `json:"remainingDays"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// AssetDTO is a sanitized project asset representation (no prompt fields).
type AssetDTO struct {
	ID            string         `json:"id"`
	ProjectID     string         `json:"projectId"`
	SectionID     *string        `json:"sectionId,omitempty"`
	RunID         *string        `json:"runId,omitempty"`
	Kind          string         `json:"kind"`
	SortOrder     int            `json:"sortOrder"`
	VersionNumber int            `json:"versionNumber"`
	IsActive      bool           `json:"isActive"`
	FileName      string         `json:"fileName"`
	MimeType      string         `json:"mimeType"`
	FileSize      int64          `json:"fileSize"`
	Width         int            `json:"width"`
	Height        int            `json:"height"`
	RatioValid    bool           `json:"ratioValid"`
	PublicMeta    map[string]any `json:"publicMeta,omitempty"`
	ExpiresAt     time.Time      `json:"expiresAt"`
	CreatedAt     time.Time      `json:"createdAt"`
}

// SectionDTO is a strictly sanitized section representation (ZERO prompts).
type SectionDTO struct {
	ID                string       `json:"id"`
	OrderIndex        int          `json:"orderIndex"`
	Kind              string       `json:"kind"`
	ImageRole         string       `json:"imageRole"`
	ShotRole          string       `json:"shotRole,omitempty"`
	Title             string       `json:"title"`
	Objective         string       `json:"objective"`
	BuyerQuestion     string       `json:"buyerQuestion"`
	EditableCopy      string       `json:"editableCopy"`
	UserOverrideNote  string       `json:"userOverrideNote"`
	ReferenceAssetIDs []string     `json:"referenceAssetIds"`
	DisplaySpec       *OzonDisplay `json:"displaySpec,omitempty"`
	CurrentAssetID    *string      `json:"currentAssetId,omitempty"`
	Versions          []AssetDTO   `json:"versions,omitempty"`
}

// ProjectDetail is the sanitized full project payload for GET /api/v1/projects/:id.
type ProjectDetail struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	OzonProduct    OzonProduct     `json:"ozonProduct"`
	OzonReferences []OzonReference `json:"ozonReferences"`
	UserDirection  string          `json:"userDirection"`
	HeroCount      int             `json:"heroCount"`
	DetailCount    int             `json:"detailCount"`
	AdvancedMode   bool            `json:"advancedMode"`
	BriefCache     *BriefCacheDTO  `json:"briefCache,omitempty"`
	ReanalyzeCount int             `json:"reanalyzeCount"`
	IsReadonly     bool            `json:"isReadonly"`
	RemainingDays  int             `json:"remainingDays"`
	ExpiresAt      time.Time       `json:"expiresAt"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
	Sections       []SectionDTO    `json:"sections"`
	Assets         []AssetDTO      `json:"assets"`
}

// CreateProjectInput defines validated input for POST /api/v1/projects.
type CreateProjectInput struct {
	Name          string      `json:"name"`
	OzonProduct   OzonProduct `json:"ozonProduct"`
	UserDirection string      `json:"userDirection"`
	HeroCount     *int        `json:"heroCount"`
	DetailCount   *int        `json:"detailCount"`
	AdvancedMode  bool        `json:"advancedMode"`
}

// UpdateProjectInput defines mutable fields for PATCH /api/v1/projects/:id.
type UpdateProjectInput struct {
	Name           *string         `json:"name"`
	OzonProduct    *OzonProduct    `json:"ozonProduct"`
	OzonReferences []OzonReference `json:"ozonReferences"`
	UserDirection  *string         `json:"userDirection"`
	HeroCount      *int            `json:"heroCount"`
	DetailCount    *int            `json:"detailCount"`
	AdvancedMode   *bool           `json:"advancedMode"`
}

// PresignUploadInput requests a 15-min S3 Presigned PUT URL.
type PresignUploadInput struct {
	FileName  string `json:"fileName"`
	MimeType  string `json:"mimeType"`
	FileSize  int64  `json:"fileSize"`
	Kind      string `json:"kind"` // source_main | source_ref
	SortOrder int    `json:"sortOrder"`
}

// PresignUploadOutput returns the upload URL and generated asset ID.
type PresignUploadOutput struct {
	AssetID   string            `json:"assetId"`
	ObjectKey string            `json:"objectKey"`
	UploadURL string            `json:"uploadUrl"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

// ConfirmUploadInput confirms client direct upload to S3.
type ConfirmUploadInput struct {
	AssetID   string `json:"assetId"`
	ObjectKey string `json:"objectKey"`
	FileName  string `json:"fileName"`
	MimeType  string `json:"mimeType"`
	Kind      string `json:"kind"`
	SortOrder int    `json:"sortOrder"`
}

// MissingFieldDTO describes one missing field returned during WAITING_INPUT.
type MissingFieldDTO struct {
	Field    string `json:"field"`
	Question string `json:"question"`
	Blocking bool   `json:"blocking"`
}

// SectionProgressDTO exposes sanitized per-image state (ZERO prompts).
type SectionProgressDTO struct {
	SectionID   string  `json:"sectionId"`
	OrderIndex  int     `json:"orderIndex"`
	Kind        string  `json:"kind"`
	ImageRole   string  `json:"imageRole"`
	Title       string  `json:"title"`
	State       string  `json:"state"`
	AssetID     *string `json:"assetId,omitempty"`
	DownloadURL string  `json:"downloadUrl,omitempty"`
	Width       int     `json:"width,omitempty"`
	Height      int     `json:"height,omitempty"`
	RatioValid  bool    `json:"ratioValid,omitempty"`
	Error       string  `json:"error,omitempty"`
	NoCharge    bool    `json:"noCharge,omitempty"`
}

// RunDTO is the strictly sanitized generation run state returned to clients (ZERO prompts or frozen rules).
type RunDTO struct {
	ID              string               `json:"id"`
	ProjectID       string               `json:"projectId"`
	RunType         domain.RunType       `json:"runType"`
	TargetSectionID *string              `json:"targetSectionId,omitempty"`
	Status          domain.RunStatus     `json:"status"`
	Stage           string               `json:"stage"`
	QueuePosition   int                  `json:"queuePosition,omitempty"`
	ReservedQuota   int                  `json:"reservedQuota"`
	DeductedQuota   int                  `json:"deductedQuota"`
	ErrorCode       string               `json:"errorCode,omitempty"`
	ErrorMessage    string               `json:"errorMessage,omitempty"`
	MissingFields   []MissingFieldDTO    `json:"missingFields,omitempty"`
	ContentWarnings []string             `json:"contentWarnings,omitempty"`
	Sections        []SectionDTO         `json:"sections,omitempty"`
	Images          []SectionProgressDTO `json:"images"`
	CreatedAt       time.Time            `json:"createdAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
}

// ConfirmCopyPageInput carries sanitized editable Russian copy and override note per section.
type ConfirmCopyPageInput struct {
	SectionID        string `json:"sectionId"`
	EditableCopy     string `json:"editableCopy"`
	UserOverrideNote string `json:"userOverrideNote"`
}

// ConfirmCopyInput submits user-confirmed Russian copy in advanced mode.
type ConfirmCopyInput struct {
	Pages []ConfirmCopyPageInput `json:"pages"`
}

// AnswerInput submits supplemental product information during WAITING_INPUT.
type AnswerInput struct {
	Answer string `json:"answer"`
	Skip   bool   `json:"skip"`
}
