package router

import (
	"context"
	"sync"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// CircuitConfig configures the sliding-window circuit breaker thresholds.
type CircuitConfig struct {
	WindowDuration time.Duration
	MinCalls       int
	OpenDuration   time.Duration
}

// DefaultCircuitConfig returns the standard 60s / >=10 calls / >=50% failure rate / 60s open policy.
func DefaultCircuitConfig() CircuitConfig {
	return CircuitConfig{
		WindowDuration: 60 * time.Second,
		MinCalls:       10,
		OpenDuration:   60 * time.Second,
	}
}

type circuitCoordinator struct {
	store Store
	cfg   CircuitConfig
	nowFn func() time.Time

	mu               sync.Mutex
	halfOpenInFlight map[string]bool
	activeConns      map[string]int
}

func newCircuitCoordinator(store Store, cfg CircuitConfig, nowFn func() time.Time) *circuitCoordinator {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &circuitCoordinator{
		store:            store,
		cfg:              cfg,
		nowFn:            nowFn,
		halfOpenInFlight: make(map[string]bool),
		activeConns:      make(map[string]int),
	}
}

func (c *circuitCoordinator) tryAcquire(ctx context.Context, node ProviderNode) (isHalfOpenProbe bool, ok bool) {
	now := c.nowFn().UTC()
	c.mu.Lock()
	if c.activeConns[node.ID] >= node.MaxConcurrency {
		c.mu.Unlock()
		return false, false
	}

	switch node.CircuitState {
	case domain.CircuitOpen:
		if node.CircuitOpenUntil != nil && now.Before(*node.CircuitOpenUntil) {
			c.mu.Unlock()
			return false, false
		}
		if c.halfOpenInFlight[node.ID] {
			c.mu.Unlock()
			return false, false
		}
		c.halfOpenInFlight[node.ID] = true
		c.activeConns[node.ID]++
		c.mu.Unlock()
		_ = c.store.UpdateCircuitState(ctx, node.ID, domain.CircuitHalfOpen, node.CircuitOpenUntil)
		return true, true
	case domain.CircuitHalfOpen:
		if c.halfOpenInFlight[node.ID] {
			c.mu.Unlock()
			return false, false
		}
		c.halfOpenInFlight[node.ID] = true
		c.activeConns[node.ID]++
		c.mu.Unlock()
		return true, true
	default:
		c.activeConns[node.ID]++
		c.mu.Unlock()
		return false, true
	}
}

func (c *circuitCoordinator) release(providerID string, isHalfOpenProbe bool) {
	c.mu.Lock()
	if c.activeConns[providerID] > 0 {
		c.activeConns[providerID]--
	}
	if isHalfOpenProbe {
		delete(c.halfOpenInFlight, providerID)
	}
	c.mu.Unlock()
}

func (c *circuitCoordinator) recordOutcome(ctx context.Context, node ProviderNode, isProbe bool, log CallLog) {
	now := c.nowFn().UTC()
	log.CreatedAt = now
	_ = c.store.InsertCallLog(ctx, log)

	if isProbe {
		if log.Success {
			_ = c.store.UpdateCircuitState(ctx, node.ID, domain.CircuitClosed, nil)
			return
		}
		until := now.Add(c.cfg.OpenDuration)
		_ = c.store.UpdateCircuitState(ctx, node.ID, domain.CircuitOpen, &until)
		return
	}

	if log.Success {
		return
	}
	stats, err := c.store.GetWindowStats(ctx, node.ID, now.Add(-c.cfg.WindowDuration))
	if err != nil {
		return
	}
	if stats.Total >= c.cfg.MinCalls && stats.Failures*2 >= stats.Total {
		until := now.Add(c.cfg.OpenDuration)
		_ = c.store.UpdateCircuitState(ctx, node.ID, domain.CircuitOpen, &until)
	}
}
