package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
)

type storedProvider struct {
	name, pool, proto, baseURL, encKey, modelID, extraRaw string
	priority, weight, maxConc                             int
	enabled                                               bool
}

// UpdateProvider modifies provider routing/config and re-encrypts APIKey if supplied.
func (s *Service) UpdateProvider(ctx context.Context, adminID, id string, req UpdateProviderRequest) (ProviderItem, error) {
	var item ProviderItem
	now := s.now()
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		cur, err := loadProviderForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.applyProviderPatch(&cur, req); err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			UPDATE ai_providers
			SET name = $1, pool_type = $2, protocol = $3, base_url = $4, api_key_encrypted = $5, model_id = $6,
			    extra_config = $7::jsonb, priority = $8, weight = $9, max_concurrency = $10, enabled = $11, updated_at = $12
			WHERE id = $13
			RETURNING id::text, name, pool_type, protocol, base_url, api_key_encrypted, model_id, extra_config::text, priority, weight, max_concurrency, enabled, circuit_state, circuit_open_until, created_at, updated_at
		`, cur.name, cur.pool, cur.proto, cur.baseURL, cur.encKey, cur.modelID, cur.extraRaw, cur.priority, cur.weight, cur.maxConc, cur.enabled, now, id)
		item, err = s.scanProviderRow(row)
		if err != nil {
			return err
		}
		return writeAuditTx(ctx, tx, now, adminID, "provider.update", "ai_provider", id, map[string]any{
			"name": cur.name, "enabled": cur.enabled, "priority": cur.priority, "weight": cur.weight,
		})
	})
	return item, err
}

func loadProviderForUpdate(ctx context.Context, tx pgx.Tx, id string) (storedProvider, error) {
	var cur storedProvider
	err := tx.QueryRow(ctx, `
		SELECT name, pool_type, protocol, base_url, api_key_encrypted, model_id, extra_config::text, priority, weight, max_concurrency, enabled
		FROM ai_providers WHERE id = $1 FOR UPDATE
	`, id).Scan(&cur.name, &cur.pool, &cur.proto, &cur.baseURL, &cur.encKey, &cur.modelID, &cur.extraRaw, &cur.priority, &cur.weight, &cur.maxConc, &cur.enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return storedProvider{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "provider not found")
	}
	return cur, err
}

func (s *Service) applyProviderPatch(cur *storedProvider, req UpdateProviderRequest) error {
	if req.Name != nil {
		cur.name = strings.TrimSpace(*req.Name)
	}
	if req.PoolType != nil {
		cur.pool = string(*req.PoolType)
	}
	if req.Protocol != nil {
		cur.proto = string(*req.Protocol)
	}
	if req.BaseURL != nil {
		cur.baseURL = strings.TrimSpace(*req.BaseURL)
	}
	if req.ModelID != nil {
		cur.modelID = strings.TrimSpace(*req.ModelID)
	}
	if req.Priority != nil {
		cur.priority = *req.Priority
	}
	if req.Weight != nil && *req.Weight > 0 {
		cur.weight = *req.Weight
	}
	if req.MaxConcurrency != nil && *req.MaxConcurrency > 0 {
		cur.maxConc = *req.MaxConcurrency
	}
	if req.Enabled != nil {
		cur.enabled = *req.Enabled
	}
	if req.ExtraConfig != nil {
		b, _ := json.Marshal(req.ExtraConfig)
		cur.extraRaw = string(b)
	}
	if req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
		enc, err := EncryptAPIKey(s.aesKey, strings.TrimSpace(*req.APIKey))
		if err != nil {
			return err
		}
		cur.encKey = enc
	}
	return nil
}
