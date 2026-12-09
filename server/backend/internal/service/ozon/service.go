package ozon

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
	"e-commercial-box/server/backend/internal/store/pg"
)

// Service implements the Stage 3 Ozon Rule V14 engine, workflow state machine, and storage integration.
type Service struct {
	repo           *Repo
	storage        storage.ObjectStorage
	gateway        *router.Gateway
	ledger         QuotaLedger
	broker         *EventBroker
	httpClient     *http.Client
	clockMu        sync.RWMutex
	clockFn        func() time.Time
	nowFn          func() time.Time
	queueCfg       QueueConfig
	wakeCh         chan struct{}
	workerWG       sync.WaitGroup
	workersStarted atomic.Bool
}

// NewService constructs an Ozon Service instance.
func NewService(
	db *pg.DB,
	store storage.ObjectStorage,
	gw *router.Gateway,
	ledger QuotaLedger,
	httpClient *http.Client,
) *Service {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 90 * time.Second}
	}
	svc := &Service{
		repo:       NewRepo(db.Pool()),
		storage:    store,
		gateway:    gw,
		ledger:     ledger,
		broker:     NewEventBroker(),
		httpClient: httpClient,
		clockFn:    time.Now,
		queueCfg:   defaultQueueConfig(),
		wakeCh:     make(chan struct{}, 1),
	}
	svc.nowFn = func() time.Time {
		svc.clockMu.RLock()
		fn := svc.clockFn
		svc.clockMu.RUnlock()
		return fn()
	}
	return svc
}

// WithNow overrides the clock function (primarily for deterministic 7-day expiry tests).
func (s *Service) WithNow(fn func() time.Time) {
	if fn != nil {
		s.clockMu.Lock()
		s.clockFn = fn
		s.clockMu.Unlock()
	}
}

// EnsureSeeded seeds default Rule V14 prompt templates into prompt_templates.
func (s *Service) EnsureSeeded(ctx context.Context) error {
	return s.repo.EnsurePromptTemplatesSeeded(ctx)
}
