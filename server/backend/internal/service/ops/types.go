package ops

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

type Announcement struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	BodyMD      string    `json:"bodyMd"`
	Level       string    `json:"level"`
	DisplayMode string    `json:"displayMode"`
	IsPinned    bool      `json:"isPinned"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

type AnnouncementPage struct {
	Items    []Announcement `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"pageSize"`
}

type CreateAnnouncementRequest struct {
	Title       string    `json:"title"`
	BodyMD      string    `json:"bodyMd"`
	Level       string    `json:"level"`
	DisplayMode string    `json:"displayMode"`
	IsPinned    bool      `json:"isPinned"`
	StartsAt    time.Time `json:"startsAt"`
	EndsAt      time.Time `json:"endsAt"`
	Status      string    `json:"status"`
}

type UpdateAnnouncementRequest struct {
	Title       *string    `json:"title"`
	BodyMD      *string    `json:"bodyMd"`
	Level       *string    `json:"level"`
	DisplayMode *string    `json:"displayMode"`
	IsPinned    *bool      `json:"isPinned"`
	StartsAt    *time.Time `json:"startsAt"`
	EndsAt      *time.Time `json:"endsAt"`
	Status      *string    `json:"status"`
}

type AppRelease struct {
	ID                 string                 `json:"id"`
	Platform           domain.ReleasePlatform `json:"platform"`
	Version            string                 `json:"version"`
	MinRequiredVersion string                 `json:"minRequiredVersion"`
	IsForce            bool                   `json:"isForce"`
	ReleaseNotes       string                 `json:"releaseNotes"`
	OSSObjectKey       string                 `json:"ossObjectKey"`
	DownloadURL        string                 `json:"downloadUrl"`
	Ed25519Signature   string                 `json:"ed25519Signature"`
	Status             string                 `json:"status"`
	PublishedAt        time.Time              `json:"publishedAt"`
}

type CreateReleaseRequest struct {
	Platform           domain.ReleasePlatform `json:"platform"`
	Version            string                 `json:"version"`
	MinRequiredVersion string                 `json:"minRequiredVersion"`
	IsForce            bool                   `json:"isForce"`
	ReleaseNotes       string                 `json:"releaseNotes"`
	OSSObjectKey       string                 `json:"ossObjectKey"`
	DownloadURL        string                 `json:"downloadUrl"`
	Ed25519Signature   string                 `json:"ed25519Signature"`
	Status             string                 `json:"status"`
}

type UpdateReleaseRequest struct {
	MinRequiredVersion *string `json:"minRequiredVersion"`
	IsForce            *bool   `json:"isForce"`
	ReleaseNotes       *string `json:"releaseNotes"`
	OSSObjectKey       *string `json:"ossObjectKey"`
	DownloadURL        *string `json:"downloadUrl"`
	Ed25519Signature   *string `json:"ed25519Signature"`
	Status             *string `json:"status"`
}

// TauriUpdateResponse matches Tauri v2 Updater JSON plus force-update metadata.
type TauriUpdateResponse struct {
	Version            string `json:"version"`
	Notes              string `json:"notes"`
	PubDate            string `json:"pub_date"`
	URL                string `json:"url"`
	Signature          string `json:"signature"`
	IsForce            bool   `json:"isForce"`
	MinRequiredVersion string `json:"minRequiredVersion"`
}

type SupportGroup struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Tag         string    `json:"tag"`
	Description string    `json:"description"`
	JoinStatus  string    `json:"joinStatus"`
	QRObjectKey string    `json:"qrObjectKey"`
	QRPublicURL string    `json:"qrPublicUrl"`
	SortOrder   int       `json:"sortOrder"`
	Enabled     bool      `json:"enabled"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CreateSupportGroupRequest struct {
	Name        string `json:"name"`
	Tag         string `json:"tag"`
	Description string `json:"description"`
	JoinStatus  string `json:"joinStatus"`
	QRObjectKey string `json:"qrObjectKey"`
	QRPublicURL string `json:"qrPublicUrl"`
	SortOrder   int    `json:"sortOrder"`
	Enabled     *bool  `json:"enabled"`
}

type UpdateSupportGroupRequest struct {
	Name        *string `json:"name"`
	Tag         *string `json:"tag"`
	Description *string `json:"description"`
	JoinStatus  *string `json:"joinStatus"`
	QRObjectKey *string `json:"qrObjectKey"`
	QRPublicURL *string `json:"qrPublicUrl"`
	SortOrder   *int    `json:"sortOrder"`
	Enabled     *bool   `json:"enabled"`
}

type QRUploadResult struct {
	ObjectKey string `json:"objectKey"`
	PublicURL string `json:"publicUrl"`
	ETag      string `json:"etag"`
}
