package auth

import (
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

type SendSMSRequest struct {
	Phone    string            `json:"phone"`
	Purpose  domain.SMSPurpose `json:"purpose"`
	ClientIP string            `json:"-"`
}

type RegisterRequest struct {
	Phone      string          `json:"phone"`
	SMSCode    string          `json:"smsCode"`
	Password   string          `json:"password"`
	DeviceID   string          `json:"deviceId"`
	Platform   domain.Platform `json:"platform"`
	AppVersion string          `json:"appVersion"`
}

type LoginRequest struct {
	Phone      string          `json:"phone"`
	Password   string          `json:"password"`
	DeviceID   string          `json:"deviceId"`
	Platform   domain.Platform `json:"platform"`
	AppVersion string          `json:"appVersion"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
	AppVersion   string `json:"appVersion,omitempty"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

type ResetPasswordRequest struct {
	Phone       string `json:"phone"`
	SMSCode     string `json:"smsCode"`
	NewPassword string `json:"newPassword"`
}

type SetPasswordRequest struct {
	NewPassword string `json:"newPassword"`
}

type UserProfile struct {
	ID             string `json:"id"`
	Phone          string `json:"phone"`
	AvailableQuota int64  `json:"availableQuota"`
	FrozenQuota    int64  `json:"frozenQuota"`
	TotalGenerated int64  `json:"totalGenerated"`
	Status         string `json:"status"`
	HasPassword    bool   `json:"hasPassword"`
	AuthProvider   string `json:"authProvider,omitempty"`
}

type AuthResponse struct {
	AccessToken      string      `json:"accessToken"`
	AccessExpiresAt  time.Time   `json:"accessExpiresAt"`
	RefreshToken     string      `json:"refreshToken"`
	RefreshExpiresAt time.Time   `json:"refreshExpiresAt"`
	SessionID        string      `json:"sessionId"`
	User             UserProfile `json:"user"`
}
