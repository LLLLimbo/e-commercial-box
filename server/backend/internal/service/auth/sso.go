package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
)

// AuthClientConfigResponse exposes non-secret OIDC parameters consumed by desktop clients.
type AuthClientConfigResponse struct {
	Provider              string `json:"provider"`
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorizationEndpoint"`
	TokenEndpoint         string `json:"tokenEndpoint"`
	RevocationEndpoint    string `json:"revocationEndpoint"`
	EndSessionEndpoint    string `json:"endSessionEndpoint"`
	ClientID              string `json:"clientId"`
	Resource              string `json:"resource"`
	TokenUse              string `json:"tokenUse"`
	Scopes                string `json:"scopes"`
	RedirectPorts         []int  `json:"redirectPorts"`
	LegacyAuthEnabled     bool   `json:"legacyAuthEnabled"`
}

// NormalizeLogtoPhone converts "+86138...", "86138...", or "138..." to an 11-digit mainland phone.
// Non-mainland country codes (e.g. "+15551234567") are strictly rejected.
func NormalizeLogtoPhone(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	if strings.HasPrefix(cleaned, "+") {
		if !strings.HasPrefix(cleaned, "+86") {
			return "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "phone must be a mainland China (+86) mobile number")
		}
		cleaned = strings.TrimPrefix(cleaned, "+86")
	} else if len(cleaned) == 13 && strings.HasPrefix(cleaned, "86") {
		cleaned = cleaned[2:]
	}
	if err := ValidateMainlandPhone(cleaned); err != nil {
		return "", err
	}
	return cleaned, nil
}

// FormatLogtoPhone converts an 11-digit mainland phone number into Logto's digits-only E.164 format.
func FormatLogtoPhone(mainland11 string) (string, error) {
	norm, err := NormalizeLogtoPhone(mainland11)
	if err != nil {
		return "", err
	}
	return "86" + norm, nil
}

// AuthClientConfig returns the public OIDC discovery parameters for native clients.
func (s *Service) AuthClientConfig() AuthClientConfigResponse {
	if !s.logtoCfg.Enabled {
		return AuthClientConfigResponse{Provider: "legacy", LegacyAuthEnabled: s.legacyEnabled}
	}
	issuer := strings.TrimRight(s.logtoCfg.Issuer, "/")
	return AuthClientConfigResponse{
		Provider:              "logto",
		Issuer:                issuer,
		AuthorizationEndpoint: issuer + "/auth",
		TokenEndpoint:         issuer + "/token",
		RevocationEndpoint:    issuer + "/token/revocation",
		EndSessionEndpoint:    issuer + "/session/end",
		ClientID:              s.logtoCfg.DesktopClientID,
		Resource:              strings.TrimSpace(s.logtoCfg.APIResource),
		TokenUse:              s.logtoCfg.TokenUse(),
		Scopes:                "openid profile phone offline_access",
		RedirectPorts:         append([]int(nil), s.logtoCfg.RedirectPorts...),
		LegacyAuthEnabled:     s.legacyEnabled,
	}
}

// LegacyAuthEnabled reports whether legacy self-hosted login/register routes remain active.
func (s *Service) LegacyAuthEnabled() bool {
	return s.legacyEnabled
}

// SyncUserSuspended propagates admin disable/enable decisions to Logto when configured.
func (s *Service) SyncUserSuspended(ctx context.Context, logtoSub string, suspended bool) error {
	if s.logtoMgmt == nil || strings.TrimSpace(logtoSub) == "" {
		return nil
	}
	return s.logtoMgmt.SetSuspended(ctx, logtoSub, suspended)
}

func (s *Service) verifyLogtoClaims(ctx context.Context, token string) (middleware.UserClaims, error) {
	claims, err := s.logtoVerifier.Verify(ctx, token)
	if err != nil {
		return middleware.UserClaims{}, err
	}
	profile, err := s.ResolveOrProvisionUser(ctx, claims.Sub, claims.Phone)
	if err != nil {
		return middleware.UserClaims{}, err
	}
	if profile.Status != string(domain.UserStatusActive) {
		return middleware.UserClaims{}, errors.New("user disabled")
	}
	return middleware.UserClaims{
		UserID:    profile.ID,
		SessionID: "logto:" + claims.Sub,
	}, nil
}

// ResolveOrProvisionUser looks up a user by logto_sub, binds an existing phone record, or creates one idempotently.
func (s *Service) ResolveOrProvisionUser(ctx context.Context, logtoSub, hintPhone string) (UserProfile, error) {
	sub := strings.TrimSpace(logtoSub)
	if sub == "" {
		return UserProfile{}, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "missing logto subject")
	}
	if p, ok, err := s.findUserByLogtoSub(ctx, sub); err != nil || ok {
		return p, err
	}
	if s.logtoMgmt == nil {
		return UserProfile{}, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "user not provisioned")
	}
	remote, err := s.logtoMgmt.GetUser(ctx, sub)
	if err != nil {
		return UserProfile{}, domain.WrapError(domain.CodeUnauthorized, http.StatusUnauthorized, "failed to load identity profile", err)
	}
	rawPhone := remote.PrimaryPhone
	if rawPhone == "" {
		rawPhone = hintPhone
	}
	phone, err := NormalizeLogtoPhone(rawPhone)
	if err != nil {
		return UserProfile{}, domain.WrapError(domain.CodeForbidden, http.StatusForbidden, "verified mainland phone number is required", err)
	}
	status := string(domain.UserStatusActive)
	if remote.IsSuspended {
		status = string(domain.UserStatusDisabled)
	}
	return s.upsertLogtoUser(ctx, sub, phone, remote.HasPassword, status)
}

func (s *Service) upsertLogtoUser(ctx context.Context, sub, phone string, hasPassword bool, status string) (UserProfile, error) {
	now := s.now()
	var profile UserProfile
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE users
			SET logto_sub = $1,
			    has_password = $2,
			    status = CASE WHEN $5 = 'disabled' THEN 'disabled' ELSE status END,
			    updated_at = $3
			WHERE phone = $4 AND logto_sub IS NULL
			RETURNING id::text, phone, available_quota, frozen_quota, total_generated, status, has_password
		`, sub, hasPassword, now, phone, status).Scan(
			&profile.ID, &profile.Phone, &profile.AvailableQuota, &profile.FrozenQuota, &profile.TotalGenerated, &profile.Status, &profile.HasPassword,
		)
		if err == nil {
			profile.AuthProvider = "logto"
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO users (phone, logto_sub, password_hash, has_password, available_quota, frozen_quota, total_generated, status, created_at, updated_at)
			VALUES ($1, $2, '', $3, 0, 0, 0, $4, $5, $5)
			ON CONFLICT DO NOTHING
		`, phone, sub, hasPassword, status, now)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			SELECT id::text, phone, available_quota, frozen_quota, total_generated, status, has_password
			FROM users WHERE logto_sub = $1
		`, sub).Scan(
			&profile.ID, &profile.Phone, &profile.AvailableQuota, &profile.FrozenQuota, &profile.TotalGenerated, &profile.Status, &profile.HasPassword,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeConflict, http.StatusConflict, "手机号已绑定其他账号")
		}
		profile.AuthProvider = "logto"
		return err
	})
	return profile, err
}

func (s *Service) findUserByLogtoSub(ctx context.Context, sub string) (UserProfile, bool, error) {
	var p UserProfile
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, phone, available_quota, frozen_quota, total_generated, status, has_password
		FROM users WHERE logto_sub = $1
	`, sub).Scan(&p.ID, &p.Phone, &p.AvailableQuota, &p.FrozenQuota, &p.TotalGenerated, &p.Status, &p.HasPassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserProfile{}, false, nil
	}
	if err != nil {
		return UserProfile{}, false, err
	}
	p.AuthProvider = "logto"
	return p, true, nil
}

// GetMe returns the authenticated user's profile including password status and provider.
func (s *Service) GetMe(ctx context.Context, userID string) (UserProfile, error) {
	var p UserProfile
	var logtoSub *string
	err := s.db.Pool().QueryRow(ctx, `
		SELECT id::text, phone, available_quota, frozen_quota, total_generated, status, has_password, logto_sub
		FROM users WHERE id = $1
	`, userID).Scan(&p.ID, &p.Phone, &p.AvailableQuota, &p.FrozenQuota, &p.TotalGenerated, &p.Status, &p.HasPassword, &logtoSub)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserProfile{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "用户不存在")
	}
	if err != nil {
		return UserProfile{}, err
	}
	if logtoSub != nil && *logtoSub != "" {
		p.AuthProvider = "logto"
	} else {
		p.AuthProvider = "legacy"
	}
	return p, nil
}
