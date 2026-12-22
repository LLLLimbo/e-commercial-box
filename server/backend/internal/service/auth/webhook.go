package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"e-commercial-box/server/backend/internal/domain"
)

type logtoWebhookData struct {
	ID           string `json:"id"`
	PrimaryPhone string `json:"primaryPhone"`
	HasPassword  *bool  `json:"hasPassword"`
	IsSuspended  *bool  `json:"isSuspended"`
}

type logtoWebhookCtx struct {
	Params map[string]string `json:"params"`
	Path   string            `json:"path"`
}

type logtoWebhookPayload struct {
	Event   string            `json:"event"`
	Data    *logtoWebhookData `json:"data"`
	Params  map[string]string `json:"params"`
	Path    string            `json:"path"`
	Context *logtoWebhookCtx  `json:"context"`
}

func resolveWebhookSub(payload logtoWebhookPayload) string {
	if payload.Data != nil {
		if id := strings.TrimSpace(payload.Data.ID); id != "" {
			return id
		}
	}
	for _, params := range []map[string]string{payload.Params, ctxParams(payload.Context)} {
		for _, key := range []string{"userId", "id"} {
			if id := strings.TrimSpace(params[key]); id != "" {
				return id
			}
		}
	}
	for _, p := range []string{payload.Path, ctxPath(payload.Context)} {
		if id := extractUserIDFromPath(p); id != "" {
			return id
		}
	}
	return ""
}

func ctxParams(c *logtoWebhookCtx) map[string]string {
	if c == nil {
		return nil
	}
	return c.Params
}

func ctxPath(c *logtoWebhookCtx) string {
	if c == nil {
		return ""
	}
	return c.Path
}

func extractUserIDFromPath(raw string) string {
	const prefix = "/api/users/"
	idx := strings.Index(raw, prefix)
	if idx < 0 {
		return ""
	}
	rest := strings.TrimPrefix(raw[idx:], prefix)
	if slash := strings.IndexAny(rest, "/?"); slash >= 0 {
		rest = rest[:slash]
	}
	return strings.TrimSpace(rest)
}

// VerifyWebhookSignature validates Logto's raw-body HMAC-SHA256 hex digest in constant time.
func VerifyWebhookSignature(signingKey string, rawBody []byte, headerSig string) bool {
	if strings.TrimSpace(signingKey) == "" || strings.TrimSpace(headerSig) == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(signingKey))
	_, _ = mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	got := strings.ToLower(strings.TrimSpace(headerSig))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(got)) == 1
}

// HandleLogtoWebhook verifies signature and applies User.* synchronization events idempotently.
func (s *Service) HandleLogtoWebhook(ctx context.Context, rawBody []byte, signature string) error {
	if !VerifyWebhookSignature(s.logtoCfg.WebhookSigningKey, rawBody, signature) {
		return domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "invalid webhook signature")
	}
	var payload logtoWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid webhook payload", err)
	}
	sub := resolveWebhookSub(payload)
	if sub == "" {
		return nil
	}
	now := s.now()
	switch payload.Event {
	case "User.SuspensionStatus.Updated":
		if payload.Data == nil || payload.Data.IsSuspended == nil {
			return nil
		}
		status := string(domain.UserStatusActive)
		if *payload.Data.IsSuspended {
			status = string(domain.UserStatusDisabled)
		}
		_, err := s.db.Pool().Exec(ctx, `UPDATE users SET status = $1, updated_at = $2 WHERE logto_sub = $3`, status, now, sub)
		return err
	case "User.Data.Updated":
		if payload.Data == nil {
			return nil
		}
		return s.applyLogtoUserUpdate(ctx, sub, payload.Data.PrimaryPhone, payload.Data.HasPassword, now)
	case "User.Deleted":
		// Preserve immutable financial ledger rows; disable account and clear external binding.
		_, err := s.db.Pool().Exec(ctx, `UPDATE users SET status = 'disabled', logto_sub = NULL, updated_at = $1 WHERE logto_sub = $2`, now, sub)
		return err
	default:
		return nil
	}
}

func (s *Service) applyLogtoUserUpdate(ctx context.Context, sub, rawPhone string, hasPassword *bool, now time.Time) error {
	if rawPhone != "" {
		if phone, err := NormalizeLogtoPhone(rawPhone); err == nil {
			if _, err := s.db.Pool().Exec(ctx, `UPDATE users SET phone = $1, updated_at = $2 WHERE logto_sub = $3`, phone, now, sub); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					log.Printf("logto webhook phone conflict: sub=%s phone=%s", sub, phone)
				} else {
					return err
				}
			}
		}
	}
	if hasPassword != nil {
		if _, err := s.db.Pool().Exec(ctx, `UPDATE users SET has_password = $1, updated_at = $2 WHERE logto_sub = $3`, *hasPassword, now, sub); err != nil {
			return err
		}
	}
	return nil
}
