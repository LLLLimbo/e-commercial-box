package router

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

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
	circuit_state, circuit_open_until, created_at, updated_at`

func scanProvider(row pgx.Row) (ProviderNode, error) {
	var n ProviderNode
	var extraRaw []byte
	var openUntil sql.NullTime
	err := row.Scan(
		&n.ID, &n.Name, &n.PoolType, &n.Protocol, &n.BaseURL, &n.APIKeyEncrypted, &n.ModelID,
		&extraRaw, &n.Priority, &n.Weight, &n.MaxConcurrency, &n.Enabled,
		&n.CircuitState, &openUntil, &n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return ProviderNode{}, err
	}
	if openUntil.Valid {
		t := openUntil.Time
		n.CircuitOpenUntil = &t
	}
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

// UpdateCircuitState persists circuit breaker state transitions on ai_providers.
func (s *PGStore) UpdateCircuitState(ctx context.Context, providerID string, state domain.CircuitState, openUntil *time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE ai_providers SET circuit_state = $2, circuit_open_until = $3, updated_at = now() WHERE id = $1`,
		providerID, string(state), openUntil,
	)
	if err != nil {
		return fmt.Errorf("update circuit state: %w", err)
	}
	return nil
}

// InsertCallLog inserts a provider invocation audit record.
func (s *PGStore) InsertCallLog(ctx context.Context, log CallLog) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO provider_call_logs (provider_id, run_id, stage, upstream_task_id, success, http_status, error_code, latency_ms)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		log.ProviderID, log.RunID, log.Stage, log.UpstreamTaskID, log.Success, log.HTTPStatus, log.ErrorCode, log.LatencyMs,
	)
	if err != nil {
		return fmt.Errorf("insert provider call log: %w", err)
	}
	return nil
}

// GetWindowStats counts total and failed calls since the given cutoff timestamp.
func (s *PGStore) GetWindowStats(ctx context.Context, providerID string, since time.Time) (WindowStats, error) {
	var stats WindowStats
	err := s.pool.QueryRow(ctx,
		`SELECT count(*)::int, COALESCE(sum(CASE WHEN success THEN 0 ELSE 1 END), 0)::int
		 FROM provider_call_logs WHERE provider_id = $1 AND created_at >= $2`,
		providerID, since,
	).Scan(&stats.Total, &stats.Failures)
	if err != nil {
		return WindowStats{}, fmt.Errorf("query provider window stats: %w", err)
	}
	return stats, nil
}
