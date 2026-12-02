package domain

import "time"

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusDisabled UserStatus = "disabled"
)

type Platform string

const (
	PlatformWindows Platform = "windows"
	PlatformMacOS   Platform = "macos"
)

type ReleasePlatform string

const (
	ReleasePlatformWindowsX64 ReleasePlatform = "windows-x86_64"
	ReleasePlatformMacOSArm64 ReleasePlatform = "macos-aarch64"
	ReleasePlatformMacOSX64   ReleasePlatform = "macos-x86_64"
)

type SMSPurpose string

const (
	SMSPurposeRegister      SMSPurpose = "register"
	SMSPurposeResetPassword SMSPurpose = "reset_password"
)

type QuotaChangeType string

const (
	QuotaChangeRedeem      QuotaChangeType = "redeem"
	QuotaChangeReserve     QuotaChangeType = "reserve"
	QuotaChangeDeduct      QuotaChangeType = "deduct"
	QuotaChangeRelease     QuotaChangeType = "release"
	QuotaChangeAdminAdjust QuotaChangeType = "admin_adjust"
)

type SectionKind string

const (
	SectionKindHero   SectionKind = "HERO"
	SectionKindDetail SectionKind = "DETAIL"
)

type ImageRole string

const (
	ImageRoleCatalogMain ImageRole = "catalog_main"
	ImageRoleCatalogAux  ImageRole = "catalog_aux"
	ImageRoleRichDetail  ImageRole = "rich_detail"
)

type AssetKind string

const (
	AssetKindSourceMain AssetKind = "source_main"
	AssetKindSourceRef  AssetKind = "source_ref"
	AssetKindGenerated  AssetKind = "generated"
)

type RunType string

const (
	RunTypeCreate    RunType = "create"
	RunTypeRecompose RunType = "recompose"
	RunTypeRepaint   RunType = "repaint"
	RunTypeReplay    RunType = "replay"
)

type RunStatus string

const (
	RunStatusPending        RunStatus = "PENDING"
	RunStatusRunning        RunStatus = "RUNNING"
	RunStatusWaitingInput   RunStatus = "WAITING_INPUT"
	RunStatusWaitingPrompts RunStatus = "WAITING_PROMPTS"
	RunStatusCompleted      RunStatus = "COMPLETED"
	RunStatusPartial        RunStatus = "PARTIAL"
	RunStatusFailed         RunStatus = "FAILED"
	RunStatusInterrupted    RunStatus = "INTERRUPTED"
	RunStatusCanceled       RunStatus = "CANCELED"
)

type PoolType string

const (
	PoolTypeLLMVision PoolType = "llm_vision"
	PoolTypeImageGen  PoolType = "image_gen"
)

type ProviderProtocol string

const (
	ProtocolOpenAIResponses   ProviderProtocol = "openai_responses"
	ProtocolOpenAIChat        ProviderProtocol = "openai_chat"
	ProtocolAnthropicMessages ProviderProtocol = "anthropic_messages"
	ProtocolGeminiNative      ProviderProtocol = "gemini_native"
	ProtocolGeminiProxy       ProviderProtocol = "gemini_proxy"
	ProtocolOpenAIImages      ProviderProtocol = "openai_images"
	ProtocolEvolinkTasks      ProviderProtocol = "evolink_tasks"
)

type CircuitState string

const (
	CircuitClosed   CircuitState = "CLOSED"
	CircuitOpen     CircuitState = "OPEN"
	CircuitHalfOpen CircuitState = "HALF_OPEN"
)

type User struct {
	ID                string
	Phone             string
	PasswordHash      string
	AvailableQuota    int64
	FrozenQuota       int64
	TotalGenerated    int64
	Status            UserStatus
	LoginFailCount    int
	LoginLockedUntil  *time.Time
	RedeemFailCount   int
	RedeemLockedUntil *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type UserSession struct {
	ID               string
	UserID           string
	RefreshTokenHash string
	DeviceID         string
	Platform         Platform
	AppVersion       string
	LastSeenAt       time.Time
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

type Package struct {
	ID                string
	Name              string
	DisplayPriceCents int
	QuotaAmount       int64
	Status            string
	SortOrder         int
	Remark            string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type QuotaLedgerEntry struct {
	ID             string
	UserID         string
	IdempotencyKey string
	ChangeType     QuotaChangeType
	DeltaAvailable int64
	DeltaFrozen    int64
	BalanceAfter   int64
	FrozenAfter    int64
	RefType        string
	RefID          *string
	Description    string
	CreatedAt      time.Time
}

type Project struct {
	ID             string
	UserID         string
	Name           string
	UserDirection  string
	HeroCount      int
	DetailCount    int
	AdvancedMode   bool
	IdentityHash   string
	ReanalyzeCount int
	ClonedFromID   *string
	ExpiresAt      time.Time
	DeletedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// IsExpired reports whether the project's 7-day cloud retention window has elapsed.
func (p Project) IsExpired(now time.Time) bool {
	return !now.Before(p.ExpiresAt)
}

type ProjectAsset struct {
	ID            string
	ProjectID     string
	UserID        string
	SectionID     *string
	RunID         *string
	Kind          AssetKind
	SortOrder     int
	VersionNumber int
	IsActive      bool
	FileName      string
	ObjectKey     string
	ETag          string
	SHA256        string
	MimeType      string
	FileSize      int64
	Width         int
	Height        int
	RatioValid    bool
	ExpiresAt     time.Time
	CreatedAt     time.Time
}

// IsExpired reports whether the asset's 7-day cloud storage lifecycle has elapsed.
func (a ProjectAsset) IsExpired(now time.Time) bool {
	return !now.Before(a.ExpiresAt)
}

// HasValid3x4Ratio verifies exact 3:4 pixel dimensions (width * 4 == height * 3).
func (a ProjectAsset) HasValid3x4Ratio() bool {
	return a.Width > 0 && a.Height > 0 && a.Width*4 == a.Height*3
}

type AIProvider struct {
	ID               string
	Name             string
	PoolType         PoolType
	Protocol         ProviderProtocol
	BaseURL          string
	APIKeyEncrypted  string
	ModelID          string
	Priority         int
	Weight           int
	MaxConcurrency   int
	Enabled          bool
	CircuitState     CircuitState
	CircuitOpenUntil *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type AppRelease struct {
	ID                 string
	Platform           ReleasePlatform
	Version            string
	MinRequiredVersion string
	IsForce            bool
	ReleaseNotes       string
	OSSObjectKey       string
	DownloadURL        string
	Ed25519Signature   string
	Status             string
	PublishedAt        time.Time
}
