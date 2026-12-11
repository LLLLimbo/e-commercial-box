package router

import (
	"context"
	"log"
	"sync"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

const (
	metricsRetentionWindow = 24 * time.Hour
	maxSamplesPerProvider  = 2000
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

type circuitEntry struct {
	state     domain.CircuitState
	openUntil *time.Time
}

type callSample struct {
	at        time.Time
	success   bool
	latencyMs int
}

type circuitCoordinator struct {
	cfg   CircuitConfig
	nowFn func() time.Time

	mu               sync.Mutex
	halfOpenInFlight map[string]bool
	activeConns      map[string]int
	states           map[string]circuitEntry
	samples          map[string][]callSample
}

func newCircuitCoordinator(_ Store, cfg CircuitConfig, nowFn func() time.Time) *circuitCoordinator {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &circuitCoordinator{
		cfg:              cfg,
		nowFn:            nowFn,
		halfOpenInFlight: make(map[string]bool),
		activeConns:      make(map[string]int),
		states:           make(map[string]circuitEntry),
		samples:          make(map[string][]callSample),
	}
}

func (c *circuitCoordinator) tryAcquire(_ context.Context, node ProviderNode) (isHalfOpenProbe bool, ok bool) {
	now := c.nowFn().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.activeConns[node.ID] >= node.MaxConcurrency {
		return false, false
	}
	entry := c.states[node.ID]
	switch entry.state {
	case domain.CircuitOpen:
		if entry.openUntil != nil && now.Before(*entry.openUntil) {
			return false, false
		}
		if c.halfOpenInFlight[node.ID] {
			return false, false
		}
		c.halfOpenInFlight[node.ID] = true
		c.activeConns[node.ID]++
		c.states[node.ID] = circuitEntry{state: domain.CircuitHalfOpen, openUntil: entry.openUntil}
		return true, true
	case domain.CircuitHalfOpen:
		if c.halfOpenInFlight[node.ID] {
			return false, false
		}
		c.halfOpenInFlight[node.ID] = true
		c.activeConns[node.ID]++
		return true, true
	default:
		c.activeConns[node.ID]++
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

func (c *circuitCoordinator) recordOutcome(_ context.Context, node ProviderNode, isProbe bool, entry CallLog) {
	now := c.nowFn().UTC()
	if !entry.Success {
		errCode := ""
		if entry.ErrorCode != nil {
			errCode = *entry.ErrorCode
		}
		httpStatus := 0
		if entry.HTTPStatus != nil {
			httpStatus = *entry.HTTPStatus
		}
		log.Printf("router provider call failed provider=%s stage=%s http=%d code=%s latency_ms=%d",
			node.ID, entry.Stage, httpStatus, errCode, entry.LatencyMs)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.appendSampleLocked(node.ID, callSample{at: now, success: entry.Success, latencyMs: entry.LatencyMs}, now)

	if isProbe {
		if entry.Success {
			c.states[node.ID] = circuitEntry{state: domain.CircuitClosed}
			return
		}
		until := now.Add(c.cfg.OpenDuration)
		c.states[node.ID] = circuitEntry{state: domain.CircuitOpen, openUntil: &until}
		return
	}
	if entry.Success {
		return
	}

	total, failures := c.windowCountsLocked(node.ID, now.Add(-c.cfg.WindowDuration))
	if total >= c.cfg.MinCalls && failures*2 >= total {
		until := now.Add(c.cfg.OpenDuration)
		c.states[node.ID] = circuitEntry{state: domain.CircuitOpen, openUntil: &until}
	}
}

func (c *circuitCoordinator) getState(providerID string) (domain.CircuitState, *time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.states[providerID]
	if !ok || ent.state == "" {
		return domain.CircuitClosed, nil
	}
	var cp *time.Time
	if ent.openUntil != nil {
		t := *ent.openUntil
		cp = &t
	}
	return ent.state, cp
}

func (c *circuitCoordinator) reset(providerID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.states[providerID] = circuitEntry{state: domain.CircuitClosed}
	delete(c.halfOpenInFlight, providerID)
}
