package middleware

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
)

const HeaderIdempotencyKey = "Idempotency-Key"

type IdempotencyRecord struct {
	Completed   bool
	StatusCode  int
	ContentType string
	Body        []byte
	ExpiresAt   time.Time
}

// IdempotencyStore persists idempotency states across retries.
type IdempotencyStore interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (existing *IdempotencyRecord, acquired bool, err error)
	Complete(ctx context.Context, key string, record IdempotencyRecord, ttl time.Duration) error
	Release(ctx context.Context, key string) error
}

// MemoryIdempotencyStore is a thread-safe in-memory IdempotencyStore for tests and single-node setups.
type MemoryIdempotencyStore struct {
	mu      sync.Mutex
	records map[string]IdempotencyRecord
}

func NewMemoryIdempotencyStore() *MemoryIdempotencyStore {
	return &MemoryIdempotencyStore{records: make(map[string]IdempotencyRecord)}
}

func (s *MemoryIdempotencyStore) Acquire(_ context.Context, key string, ttl time.Duration) (*IdempotencyRecord, bool, error) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()

	if rec, ok := s.records[key]; ok {
		if now.Before(rec.ExpiresAt) {
			cp := rec
			return &cp, false, nil
		}
		delete(s.records, key)
	}
	s.records[key] = IdempotencyRecord{ExpiresAt: now.Add(ttl)}
	return nil, true, nil
}

func (s *MemoryIdempotencyStore) Complete(_ context.Context, key string, record IdempotencyRecord, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record.Completed = true
	record.ExpiresAt = time.Now().UTC().Add(ttl)
	s.records[key] = record
	return nil
}

func (s *MemoryIdempotencyStore) Release(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.records, key)
	return nil
}

// Idempotency deduplicates mutating HTTP requests keyed by method, path, and Idempotency-Key.
func Idempotency(store IdempotencyStore, ttl time.Duration, requireKey bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawKey := strings.TrimSpace(c.GetHeader(HeaderIdempotencyKey))
		if rawKey == "" {
			if requireKey {
				response.AbortError(c, domain.NewError(domain.CodeMissingIdempotencyKey, http.StatusBadRequest, "Idempotency-Key header is required"))
				return
			}
			c.Next()
			return
		}
		if store == nil {
			c.Next()
			return
		}

		compositeKey := c.Request.Method + ":" + c.Request.URL.Path + ":" + rawKey
		existing, acquired, err := store.Acquire(c.Request.Context(), compositeKey, ttl)
		if err != nil {
			response.AbortError(c, err)
			return
		}
		if !acquired {
			replayOrConflict(c, existing)
			return
		}

		bw := &bodyCaptureWriter{ResponseWriter: c.Writer, statusCode: http.StatusOK}
		c.Writer = bw
		c.Next()

		if c.IsAborted() && bw.statusCode >= http.StatusInternalServerError {
			_ = store.Release(c.Request.Context(), compositeKey)
			return
		}
		_ = store.Complete(c.Request.Context(), compositeKey, IdempotencyRecord{
			StatusCode:  bw.statusCode,
			ContentType: bw.Header().Get("Content-Type"),
			Body:        append([]byte(nil), bw.buf.Bytes()...),
		}, ttl)
	}
}

func replayOrConflict(c *gin.Context, rec *IdempotencyRecord) {
	if rec == nil || !rec.Completed {
		response.AbortError(c, domain.NewError(domain.CodeIdempotencyConflict, http.StatusConflict, "request with this Idempotency-Key is already in progress"))
		return
	}
	ct := rec.ContentType
	if ct == "" {
		ct = "application/json; charset=utf-8"
	}
	c.Data(rec.StatusCode, ct, rec.Body)
	c.Abort()
}

type bodyCaptureWriter struct {
	gin.ResponseWriter
	statusCode int
	buf        bytes.Buffer
}

func (w *bodyCaptureWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *bodyCaptureWriter) Write(b []byte) (int, error) {
	_, _ = w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}
