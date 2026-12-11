package router

import (
	"context"
	"sync"

	"e-commercial-box/server/backend/internal/domain"
)

// MemoryStore is an in-memory Store for unit testing router logic.
type MemoryStore struct {
	mu        sync.Mutex
	providers map[string]ProviderNode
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
