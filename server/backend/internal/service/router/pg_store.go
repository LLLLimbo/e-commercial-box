package router

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"e-commercial-box/server/backend/internal/domain"
)

// PGStore implements Store using PostgreSQL 17.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore creates a PostgreSQL-backed router store.
func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool}
}

const selectProviderCols = `
	id, name, pool_type, protocol, base_url, api_key_encrypted, model_id,
	extra_config, priority, weight, max_concurrency, enabled,
	created_at, updated_at`

func scanProvider(row pgx.Row) (ProviderNode, error) {
	var n ProviderNode
	var extraRaw []byte
	err := row.Scan(
		&n.ID, &n.Name, &n.PoolType, &n.Protocol, &n.BaseURL, &n.APIKeyEncrypted, &n.ModelID,
		&extraRaw, &n.Priority, &n.Weight, &n.MaxConcurrency, &n.Enabled,
		&n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return ProviderNode{}, err
	}
	n.CircuitState = domain.CircuitClosed
	n.ExtraConfig = parseExtraConfig(extraRaw)
	return n, nil
}

// ListEnabledProviders returns enabled providers for a pool ordered by priority ascending.
func (s *PGStore) ListEnabledProviders(ctx context.Context, pool domain.PoolType) ([]ProviderNode, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+selectProviderCols+` FROM ai_providers WHERE pool_type = $1 AND enabled = true ORDER BY priority ASC, created_at ASC`,
		string(pool),
	)
	if err != nil {
		return nil, fmt.Errorf("list enabled providers: %w", err)
	}
	defer rows.Close()
	var out []ProviderNode
	for rows.Next() {
		n, err := scanProvider(rows)
		if err != nil {
			return nil, fmt.Errorf("scan provider: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// GetProviderByID fetches a single provider by UUID.
func (s *PGStore) GetProviderByID(ctx context.Context, id string) (*ProviderNode, error) {
	n, err := scanProvider(s.pool.QueryRow(ctx, `SELECT `+selectProviderCols+` FROM ai_providers WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get provider %s: %w", id, err)
	}
	return &n, nil
}
