package ozon

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const (
	RunPriorityNormal = 0
	RunPriorityHigh   = 10

	DefaultQueueWorkers        = 3
	DefaultQueuePollInterval   = time.Second
	DefaultMaxActiveRunsPerUser = 5
)

// QueueConfig tunes the PostgreSQL-backed priority+FIFO generation worker pool.
type QueueConfig struct {
	Workers              int
	PollInterval         time.Duration
	MaxActiveRunsPerUser int
}

func defaultQueueConfig() QueueConfig {
	return QueueConfig{
		Workers:              DefaultQueueWorkers,
		PollInterval:         DefaultQueuePollInterval,
		MaxActiveRunsPerUser: DefaultMaxActiveRunsPerUser,
	}
}

func normalizeQueueConfig(cfg QueueConfig) QueueConfig {
	def := defaultQueueConfig()
	if cfg.Workers <= 0 {
		cfg.Workers = def.Workers
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = def.PollInterval
	}
	if cfg.MaxActiveRunsPerUser <= 0 {
		cfg.MaxActiveRunsPerUser = def.MaxActiveRunsPerUser
	}
	return cfg
}

// WithQueueConfig overrides the queue worker pool settings before StartQueueWorkers is called.
func (s *Service) WithQueueConfig(cfg QueueConfig) *Service {
	s.queueCfg = normalizeQueueConfig(cfg)
	return s
}

// StartQueueWorkers launches the bounded worker pool that consumes PENDING runs in priority+FIFO order.
func (s *Service) StartQueueWorkers(ctx context.Context) {
	if !s.workersStarted.CompareAndSwap(false, true) {
		return
	}
	cfg := normalizeQueueConfig(s.queueCfg)
	for i := 0; i < cfg.Workers; i++ {
		s.workerWG.Add(1)
		go func() {
			defer s.workerWG.Done()
			s.queueWorkerLoop(ctx, cfg.PollInterval)
		}()
	}
	s.enqueueWake()
}

// WaitQueueWorkers blocks until all running queue workers exit or timeout elapses.
func (s *Service) WaitQueueWorkers(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		s.workerWG.Wait()
		close(done)
	}()
	if timeout <= 0 {
		<-done
		return
	}
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func (s *Service) enqueueWake() {
	if s.wakeCh == nil {
		return
	}
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *Service) queueWorkerLoop(ctx context.Context, pollInterval time.Duration) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return
		}
		if s.processNextQueuedRun(ctx) {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wakeCh:
		case <-ticker.C:
		}
	}
}

func (s *Service) processNextQueuedRun(ctx context.Context) bool {
	leaseTok := uuid.NewString()
	run, err := s.repo.ClaimNextPendingRun(ctx, leaseTok, s.nowFn().UTC().Add(runLeaseTTL))
	if err != nil || run == nil {
		return false
	}
	// If more runs are waiting in the queue, nudge another idle worker immediately.
	s.enqueueWake()
	s.executeClaimedRun(run, leaseTok)
	return true
}
