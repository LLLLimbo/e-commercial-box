package ozon

import (
	"sync"
	"time"
)

// RunEvent is a strictly sanitized SSE payload pushed to clients (zero prompts or internal rules).
type RunEvent struct {
	Type        string    `json:"type"` // stage_changed|image_ready|image_failed|run_waiting|run_completed
	RunID       string    `json:"runId"`
	Status      string    `json:"status"`
	Stage       string    `json:"stage"`
	SectionID   string    `json:"sectionId,omitempty"`
	AssetID     string    `json:"assetId,omitempty"`
	DownloadURL string    `json:"downloadUrl,omitempty"`
	Width       int       `json:"width,omitempty"`
	Height      int       `json:"height,omitempty"`
	RatioValid  bool      `json:"ratioValid,omitempty"`
	Error       string    `json:"error,omitempty"`
	NoCharge    bool      `json:"noCharge,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// EventBroker manages live per-run SSE subscriber channels.
type EventBroker struct {
	mu   sync.RWMutex
	subs map[string]map[chan RunEvent]struct{}
}

// NewEventBroker creates an SSE EventBroker.
func NewEventBroker() *EventBroker {
	return &EventBroker{subs: make(map[string]map[chan RunEvent]struct{})}
}

// Subscribe registers a listener channel for runID and returns an unsubscribe cleanup func.
func (b *EventBroker) Subscribe(runID string) (<-chan RunEvent, func()) {
	ch := make(chan RunEvent, 32)
	b.mu.Lock()
	if b.subs[runID] == nil {
		b.subs[runID] = make(map[chan RunEvent]struct{})
	}
	b.subs[runID][ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if set := b.subs[runID]; set != nil {
			delete(set, ch)
			if len(set) == 0 {
				delete(b.subs, runID)
			}
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Publish broadcasts an event to all active subscribers of runID without blocking.
func (b *EventBroker) Publish(runID string, ev RunEvent) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.subs[runID] {
		select {
		case ch <- ev:
		default:
		}
	}
}
