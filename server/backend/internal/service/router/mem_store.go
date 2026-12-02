package router

import (
	"context"
	"sync"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// MemoryStore is an in-memory Store for unit testing router logic.
type MemoryStore struct {
	mu        sync.Mutex
	providers map[string]ProviderNode
	logs      []CallLog
}

// NewMemoryStore creates an in-memory Store seeded with initial providers.
func NewMemoryStore(nodes ...ProviderNode) *MemoryStore {
	m := make(map[string]ProviderNode, len(nodes))
	for _, n := range nodes {
		m[n.ID] = n
	}
	return &MemoryStore{providers: m}
}

func (s *MemoryStore) ListEnabledProviders(_ context.Context, pool domain.PoolType) ([]ProviderNode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ProviderNode
	for _, n := range s.providers {
		if n.Enabled && n.PoolType == pool {
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *MemoryStore) GetProviderByID(_ context.Context, id string) (*ProviderNode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.providers[id]
	if !ok {
		return nil, nil
	}
	cp := n
	return &cp, nil
}

func (s *MemoryStore) UpdateCircuitState(_ context.Context, id string, state domain.CircuitState, openUntil *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.providers[id]
	if !ok {
		return nil
	}
	n.CircuitState = state
	n.CircuitOpenUntil = openUntil
	s.providers[id] = n
	return nil
}

func (s *MemoryStore) InsertCallLog(_ context.Context, log CallLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, log)
	return nil
}

func (s *MemoryStore) GetWindowStats(_ context.Context, providerID string, since time.Time) (WindowStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var stats WindowStats
	for _, l := range s.logs {
		if l.ProviderID == providerID && !l.CreatedAt.Before(since) {
			stats.Total++
			if !l.Success {
				stats.Failures++
			}
		}
	}
	return stats, nil
}

func (s *MemoryStore) Logs() []CallLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]CallLog, len(s.logs))
	copy(cp, s.logs)
	return cp
}
