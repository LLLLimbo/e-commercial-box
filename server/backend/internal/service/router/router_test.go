package router

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
	"e-commercial-box/server/backend/internal/store/pg"
)

func testAESKey() []byte {
	return []byte("0123456789abcdef0123456789abcdef")
}

func TestAES256GCMRoundTrip(t *testing.T) {
	key := testAESKey()
	enc, err := EncryptAPIKey(key, "sk-live-secret-123")
	if err != nil {
		t.Fatalf("EncryptAPIKey: %v", err)
	}
	dec, err := DecryptAPIKey(key, enc)
	if err != nil || dec != "sk-live-secret-123" {
		t.Fatalf("DecryptAPIKey mismatch: dec=%q err=%v", dec, err)
	}
	if _, err := DecryptAPIKey([]byte("wrong-key-32-bytes-0000000000000"), enc); err == nil {
		t.Fatalf("expected wrong key to fail decryption")
	}
}

func TestRouter429FailoverAndCircuitBreakerLifecycle(t *testing.T) {
	key := testAESKey()
	encKey, _ := EncryptAPIKey(key, "sk-test")

	var p1Calls, p2Calls atomic.Int32
	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := p1Calls.Add(1)
		if n <= 10 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"gpt-6-luna","choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}]}`))
	}))
	defer srv1.Close()

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p2Calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"gpt-6-luna","choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}]}`))
	}))
	defer srv2.Close()

	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	store := NewMemoryStore(
		ProviderNode{AIProvider: domain.AIProvider{
			ID: "p1", Name: "primary", PoolType: domain.PoolTypeLLMVision, Protocol: domain.ProtocolOpenAIChat,
			BaseURL: srv1.URL, APIKeyEncrypted: encKey, ModelID: "gpt-6-luna", Priority: 1, Weight: 100, MaxConcurrency: 5, Enabled: true, CircuitState: domain.CircuitClosed,
		}},
		ProviderNode{AIProvider: domain.AIProvider{
			ID: "p2", Name: "backup", PoolType: domain.PoolTypeLLMVision, Protocol: domain.ProtocolOpenAIChat,
			BaseURL: srv2.URL, APIKeyEncrypted: encKey, ModelID: "gpt-6-luna", Priority: 2, Weight: 100, MaxConcurrency: 5, Enabled: true, CircuitState: domain.CircuitClosed,
		}},
	)
	gw := NewGateway(store, key, DefaultCircuitConfig(), http.DefaultClient, func() time.Time { return now })

	// 10 failures on p1 -> each fails over to p2 and succeeds, and the 10th trips p1 OPEN
	for i := 0; i < 10; i++ {
		var out struct{ OK bool `json:"ok"` }
		_, err := gw.ExecuteText(context.Background(), nil, "PLAN", provider.TextRequest{UserPrompt: "hi"}, &out, nil)
		if err != nil || !out.OK {
			t.Fatalf("iter %d failed: %v", i, err)
		}
	}
	if p1Calls.Load() != 10 || p2Calls.Load() != 10 {
		t.Fatalf("expected 10 calls on p1 and 10 failovers on p2, got p1=%d p2=%d", p1Calls.Load(), p2Calls.Load())
	}
	p1, _ := store.GetProviderByID(context.Background(), "p1")
	if p1.CircuitState != domain.CircuitOpen {
		t.Fatalf("expected p1 OPEN after 10/10 failures, got %s", p1.CircuitState)
	}

	// While OPEN, p1 is skipped completely
	var out struct{ OK bool `json:"ok"` }
	_, err := gw.ExecuteText(context.Background(), nil, "PLAN", provider.TextRequest{UserPrompt: "hi"}, &out, nil)
	if err != nil || p1Calls.Load() != 10 || p2Calls.Load() != 11 {
		t.Fatalf("expected OPEN p1 to be skipped, p1=%d p2=%d err=%v", p1Calls.Load(), p2Calls.Load(), err)
	}

	// Advance 61s -> HALF_OPEN probe 1 -> succeeds -> CLOSED
	now = now.Add(61 * time.Second)
	_, err = gw.ExecuteText(context.Background(), nil, "PLAN", provider.TextRequest{UserPrompt: "hi"}, &out, nil)
	if err != nil || p1Calls.Load() != 11 {
		t.Fatalf("expected HALF_OPEN probe on p1 to succeed, p1=%d err=%v", p1Calls.Load(), err)
	}
	p1, _ = store.GetProviderByID(context.Background(), "p1")
	if p1.CircuitState != domain.CircuitClosed {
		t.Fatalf("expected p1 CLOSED after successful probe, got %s", p1.CircuitState)
	}
}

func TestRouterImageTimeoutUncertainDoesNotSwitchProvider(t *testing.T) {
	key := testAESKey()
	encKey, _ := EncryptAPIKey(key, "sk-img")
	pngB64 := base64.StdEncoding.EncodeToString([]byte{0x89, 0x50, 0x4E, 0x47})

	var p1Post, p1Get, p2Calls atomic.Int32
	var slowMode atomic.Bool
	slowMode.Store(true)

	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/images/generations" {
			p1Post.Add(1)
			_, _ = w.Write([]byte(`{"id":"evo-999"}`))
			return
		}
		p1Get.Add(1)
		if slowMode.Load() {
			_, _ = w.Write([]byte(`{"id":"evo-999","status":"processing"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"evo-999","status":"completed","results":["https://img.example/done.png"]}`))
	}))
	defer srv1.Close()

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p2Calls.Add(1)
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + pngB64 + `"}]}`))
	}))
	defer srv2.Close()

	store := NewMemoryStore(
		ProviderNode{AIProvider: domain.AIProvider{
			ID: "img1", Name: "evolink", PoolType: domain.PoolTypeImageGen, Protocol: domain.ProtocolEvolinkTasks,
			BaseURL: srv1.URL, APIKeyEncrypted: encKey, ModelID: "gpt-image-2.5-flare", Priority: 1, Weight: 100, MaxConcurrency: 5, Enabled: true, CircuitState: domain.CircuitClosed,
		}},
		ProviderNode{AIProvider: domain.AIProvider{
			ID: "img2", Name: "openai-backup", PoolType: domain.PoolTypeImageGen, Protocol: domain.ProtocolOpenAIImages,
			BaseURL: srv2.URL, APIKeyEncrypted: encKey, ModelID: "gpt-image-2", Priority: 2, Weight: 100, MaxConcurrency: 5, Enabled: true, CircuitState: domain.CircuitClosed,
		}},
	)
	gw := NewGateway(store, key, DefaultCircuitConfig(), http.DefaultClient, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	var persistedTask provider.UpstreamTask
	_, provID, err := gw.ExecuteImage(ctx, nil, "GENERATE", "", provider.ImageRequest{
		Prompt:       "hero",
		AspectRatio:  "3:4",
		PollInterval: 30 * time.Millisecond,
		OnUpstreamTask: func(ut provider.UpstreamTask) error {
			persistedTask = ut
			return nil
		},
	})
	var unc *UncertainResultError
	if !errors.As(err, &unc) || provID != "img1" || persistedTask.ID != "evo-999" {
		t.Fatalf("expected UncertainResultError with task evo-999, got err=%v provID=%s task=%+v", err, provID, persistedTask)
	}
	if p2Calls.Load() != 0 {
		t.Fatalf("MUST NOT switch provider on uncertain timeout, p2Calls=%d", p2Calls.Load())
	}

	// Recover via resumeImageTask -> only GETs, returns completed URL
	slowMode.Store(false)
	resp, provID, err := gw.ExecuteImage(context.Background(), nil, "RESUME", provID, provider.ImageRequest{
		Prompt:       "hero",
		AspectRatio:  "3:4",
		PollInterval: 5 * time.Millisecond,
		UpstreamTask: &persistedTask,
	})
	if err != nil || resp.URL != "https://img.example/done.png" || p1Post.Load() != 1 || p2Calls.Load() != 0 {
		t.Fatalf("recovery failed: resp=%+v err=%v post=%d p2=%d", resp, err, p1Post.Load(), p2Calls.Load())
	}
}

func TestPGStoreProvidersAndLogsIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := pg.NewPool(ctx, dbURL, 4, 1, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	id := uuid.NewString()
	key := testAESKey()
	encKey, _ := EncryptAPIKey(key, "sk-pg-test")
	_, err = db.Pool().Exec(ctx,
		`INSERT INTO ai_providers (id, name, pool_type, protocol, base_url, api_key_encrypted, model_id, priority, weight, max_concurrency, enabled)
		 VALUES ($1, 'pg-test', 'llm_vision', 'openai_chat', 'http://127.0.0.1:9', $2, 'gpt-6-luna', 1, 100, 2, true)`,
		id, encKey,
	)
	if err != nil {
		t.Fatalf("insert test provider: %v", err)
	}
	defer func() {
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM provider_call_logs WHERE provider_id = $1`, id)
		_, _ = db.Pool().Exec(context.Background(), `DELETE FROM ai_providers WHERE id = $1`, id)
	}()

	store := NewPGStore(db.Pool())
	list, err := store.ListEnabledProviders(ctx, domain.PoolTypeLLMVision)
	if err != nil || len(list) == 0 {
		t.Fatalf("ListEnabledProviders: list=%d err=%v", len(list), err)
	}
	if err := store.InsertCallLog(ctx, CallLog{ProviderID: id, Stage: "TEST", Success: false, LatencyMs: 12}); err != nil {
		t.Fatalf("InsertCallLog: %v", err)
	}
	stats, err := store.GetWindowStats(ctx, id, time.Now().UTC().Add(-time.Minute))
	if err != nil || stats.Total != 1 || stats.Failures != 1 {
		t.Fatalf("unexpected stats=%+v err=%v", stats, err)
	}
}
