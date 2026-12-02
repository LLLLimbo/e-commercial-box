package router

import (
	"context"
	"encoding/json"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// ProviderNode represents a configured upstream provider with parsed extra_config.
type ProviderNode struct {
	domain.AIProvider
	ExtraConfig map[string]any
}

// CallLog records a single upstream invocation outcome for sliding-window circuit calculation.
type CallLog struct {
	ProviderID     string
	RunID          *string
	Stage          string
	UpstreamTaskID *string
	Success        bool
	HTTPStatus     *int
	ErrorCode      *string
	LatencyMs      int
	CreatedAt      time.Time
}

// WindowStats holds sliding-window call totals for a provider.
type WindowStats struct {
	Total    int
	Failures int
}

// Store abstracts persistence for ai_providers and provider_call_logs.
type Store interface {
	ListEnabledProviders(ctx context.Context, pool domain.PoolType) ([]ProviderNode, error)
	GetProviderByID(ctx context.Context, id string) (*ProviderNode, error)
	UpdateCircuitState(ctx context.Context, providerID string, state domain.CircuitState, openUntil *time.Time) error
	InsertCallLog(ctx context.Context, log CallLog) error
	GetWindowStats(ctx context.Context, providerID string, since time.Time) (WindowStats, error)
}

func parseExtraConfig(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[string]any{}
	}
	return out
}
