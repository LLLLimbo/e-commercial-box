package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/secretbox"
)

const selectAdminProviderCols = `
	id::text, name, pool_type, protocol, base_url, api_key_encrypted, model_id,
	extra_config::text, priority, weight, max_concurrency, enabled, created_at, updated_at`

// ListProviders returns AI providers with redacted API keys and runtime circuit/health metrics.
func (s *Service) ListProviders(ctx context.Context, poolType string) ([]ProviderItem, error) {
	query := `SELECT ` + selectAdminProviderCols + ` FROM ai_providers`
	var args []any
	if pt := strings.TrimSpace(poolType); pt != "" {
		query += ` WHERE pool_type = $1`
		args = append(args, pt)
	}
	query += ` ORDER BY pool_type ASC, priority ASC, created_at ASC`

	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ProviderItem, 0)
	for rows.Next() {
		item, err := s.scanProviderRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// CreateProvider encrypts the upstream API key and registers a provider node.
func (s *Service) CreateProvider(ctx context.Context, adminID string, req CreateProviderRequest) (ProviderItem, error) {
	if err := validateProviderCreate(req); err != nil {
		return ProviderItem{}, err
	}
	encrypted, err := secretbox.Encrypt(s.aesKey, strings.TrimSpace(req.APIKey))
	if err != nil {
		return ProviderItem{}, err
	}
	enabled := req.Enabled == nil || *req.Enabled
	weight := maxInt(req.Weight, 100)
	maxConc := maxInt(req.MaxConcurrency, 10)
	extraJSON, _ := json.Marshal(nonNilMap(req.ExtraConfig))
	now := s.now()

	var item ProviderItem
	err = s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			INSERT INTO ai_providers (name, pool_type, protocol, base_url, api_key_encrypted, model_id, extra_config, priority, weight, max_concurrency, enabled, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10, $11, $12, $12)
			RETURNING `+selectAdminProviderCols,
			strings.TrimSpace(req.Name), string(req.PoolType), string(req.Protocol), strings.TrimSpace(req.BaseURL), encrypted, strings.TrimSpace(req.ModelID), string(extraJSON), req.Priority, weight, maxConc, enabled, now,
		)
		var scanErr error
		item, scanErr = s.scanProviderRow(row)
		if scanErr != nil {
			return scanErr
		}
		return writeAuditTx(ctx, tx, now, adminID, "provider.create", "ai_provider", item.ID, map[string]any{
			"name": item.Name, "poolType": item.PoolType, "protocol": item.Protocol, "modelId": item.ModelID,
		})
	})
	return item, err
}

// DeleteProvider removes a provider node and records an audit log.
func (s *Service) DeleteProvider(ctx context.Context, adminID, id string) error {
	now := s.now()
	return s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM ai_providers WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "provider not found")
		}
		return writeAuditTx(ctx, tx, now, adminID, "provider.delete", "ai_provider", id, nil)
	})
}

// ResetProviderCircuit resets the in-memory circuit breaker for a provider to CLOSED.
func (s *Service) ResetProviderCircuit(ctx context.Context, adminID, id string) (ProviderItem, error) {
	var item ProviderItem
	now := s.now()
	err := s.db.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			UPDATE ai_providers SET updated_at = $1 WHERE id = $2
			RETURNING `+selectAdminProviderCols,
			now, id,
		)
		var scanErr error
		item, scanErr = s.scanProviderRow(row)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "provider not found")
		}
		if scanErr != nil {
			return scanErr
		}
		return writeAuditTx(ctx, tx, now, adminID, "provider.circuit_reset", "ai_provider", id, map[string]any{
			"circuitState": "CLOSED",
		})
	})
	if err != nil {
		return ProviderItem{}, err
	}
	if s.metrics != nil {
		s.metrics.ResetProviderCircuit(id)
	}
	item.CircuitState = domain.CircuitClosed
	item.CircuitOpenUntil = nil
	return item, nil
}

func (s *Service) scanProviderRow(row pgx.Row) (ProviderItem, error) {
	var item ProviderItem
	var encKey, extraRaw string
	err := row.Scan(
		&item.ID, &item.Name, &item.PoolType, &item.Protocol, &item.BaseURL, &encKey, &item.ModelID,
		&extraRaw, &item.Priority, &item.Weight, &item.MaxConcurrency, &item.Enabled, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return ProviderItem{}, err
	}
	if plain, decErr := secretbox.Decrypt(s.aesKey, encKey); decErr == nil {
		item.APIKeyMasked = secretbox.Mask(plain)
	} else {
		item.APIKeyMasked = "****"
	}
	item.ExtraConfig = map[string]any{}
	_ = json.Unmarshal([]byte(extraRaw), &item.ExtraConfig)
	item.CircuitState = domain.CircuitClosed
	item.SuccessRate = 100.0
	if s.metrics != nil {
		item.CircuitState, item.CircuitOpenUntil = s.metrics.GetProviderCircuit(item.ID)
		item.P95LatencyMs, item.SuccessRate = s.metrics.GetProviderHealth24h(item.ID)
	}
	return item, nil
}

func validateProviderCreate(req CreateProviderRequest) error {
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.BaseURL) == "" || strings.TrimSpace(req.APIKey) == "" || strings.TrimSpace(req.ModelID) == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "name, baseUrl, apiKey, and modelId are required")
	}
	if req.PoolType != domain.PoolTypeLLMVision && req.PoolType != domain.PoolTypeImageGen {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid poolType")
	}
	return nil
}

func nonNilMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func maxInt(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}
