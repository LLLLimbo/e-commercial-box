package router

import (
	"context"
	"encoding/json"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// ProviderNode represents a configured upstream provider with parsed extra_config and runtime circuit state.
type ProviderNode struct {
	domain.AIProvider
	ExtraConfig      map[string]any
	CircuitState     domain.CircuitState
	CircuitOpenUntil *time.Time
}

// CallLog records a single upstream invocation outcome for in-memory sliding-window circuit & metrics calculation.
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

// ProviderHealthMetrics summarizes 24h in-memory latency and success rate for a provider.
type ProviderHealthMetrics struct {
	P95LatencyMs int64
	SuccessRate  float64
}

// Store abstracts persistence for ai_providers.
type Store interface {
	ListEnabledProviders(ctx context.Context, pool domain.PoolType) ([]ProviderNode, error)
	GetProviderByID(ctx context.Context, id string) (*ProviderNode, error)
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
