package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
)

type stubVersionProvider struct {
	minVersion string
}

func (s stubVersionProvider) MinRequiredVersion(_ context.Context, _ domain.ReleasePlatform) (string, error) {
	return s.minVersion, nil
}

type stubUserVerifier struct{}

func (stubUserVerifier) VerifyAccessToken(_ context.Context, token string) (UserClaims, error) {
	if token != "valid-user" {
		return UserClaims{}, errors.New("bad token")
	}
	return UserClaims{UserID: "u-1", SessionID: "s-1", DeviceID: "d-1", Platform: domain.PlatformWindows}, nil
}

type stubAdminVerifier struct{}

func (stubAdminVerifier) VerifyAdminToken(_ context.Context, token string) (AdminClaims, error) {
	if token != "valid-admin" {
		return AdminClaims{}, errors.New("bad admin token")
	}
	return AdminClaims{AdminID: "a-1", Username: "root", Role: "ops_viewer"}, nil
}

func TestRequestIDAndSecurityHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID(), SecurityHeaders(), CORS([]string{"https://admin.example.com"}))
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, gin.H{"pong": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://admin.example.com")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "https://admin.example.com" {
		t.Fatalf("missing CORS origin header")
	}
	if w.Header().Get(HeaderRequestID) == "" {
		t.Fatalf("missing generated X-Request-Id")
	}

	optReq := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	optReq.Header.Set("Origin", "https://admin.example.com")
	optW := httptest.NewRecorder()
	r.ServeHTTP(optW, optReq)
	if optW.Code != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", optW.Code)
	}
}

func TestClientVersionGate426(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID(), ClientVersionGate(stubVersionProvider{minVersion: "1.2.0"}))
	r.GET("/api/v1/projects", func(c *gin.Context) {
		response.OK(c, nil)
	})
	r.GET("/api/v1/app/update/windows-x86_64/1.0.0", func(c *gin.Context) {
		response.OK(c, gin.H{"isForce": true})
	})

	// Outdated client -> 426
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	req.Header.Set(HeaderClientPlatform, string(domain.ReleasePlatformWindowsX64))
	req.Header.Set(HeaderClientVersion, "1.1.9")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUpgradeRequired {
		t.Fatalf("expected 426, got %d", w.Code)
	}
	var env response.Envelope
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	if env.Code != domain.CodeClientUpgradeRequired {
		t.Fatalf("expected %s, got %s", domain.CodeClientUpgradeRequired, env.Code)
	}

	// Update endpoint must bypass version gate
	updReq := httptest.NewRequest(http.MethodGet, "/api/v1/app/update/windows-x86_64/1.0.0", nil)
	updReq.Header.Set(HeaderClientPlatform, string(domain.ReleasePlatformWindowsX64))
	updReq.Header.Set(HeaderClientVersion, "1.0.0")
	updW := httptest.NewRecorder()
	r.ServeHTTP(updW, updReq)
	if updW.Code != http.StatusOK {
		t.Fatalf("expected update route to bypass gate with 200, got %d", updW.Code)
	}

	// Current client -> 200
	okReq := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	okReq.Header.Set(HeaderClientPlatform, string(domain.ReleasePlatformMacOSArm64))
	okReq.Header.Set(HeaderClientVersion, "1.2.0")
	okW := httptest.NewRecorder()
	r.ServeHTTP(okW, okReq)
	if okW.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", okW.Code)
	}
}

func TestIdempotencyReplayAndMissingKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewMemoryIdempotencyStore()
	var hits atomic.Int32

	r := gin.New()
	r.Use(RequestID(), Idempotency(store, time.Minute, true))
	r.POST("/api/v1/quota/redeem", func(c *gin.Context) {
		n := hits.Add(1)
		response.OK(c, gin.H{"attempt": n})
	})

	// Missing Idempotency-Key -> 400
	wMissing := httptest.NewRecorder()
	r.ServeHTTP(wMissing, httptest.NewRequest(http.MethodPost, "/api/v1/quota/redeem", nil))
	if wMissing.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing key, got %d", wMissing.Code)
	}

	// First call executes handler
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/quota/redeem", nil)
	req1.Header.Set(HeaderIdempotencyKey, "idem-1")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w1.Code)
	}

	// Second call replays cached response without running handler again
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/quota/redeem", nil)
	req2.Header.Set(HeaderIdempotencyKey, "idem-1")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK || w2.Body.String() != w1.Body.String() {
		t.Fatalf("expected exact cached replay, got code=%d body=%s", w2.Code, w2.Body.String())
	}
	if hits.Load() != 1 {
		t.Fatalf("expected handler called once, got %d", hits.Load())
	}
}

func TestRateLimitAndAuthMiddlewares(t *testing.T) {
	gin.SetMode(gin.TestMode)
	limiter := NewMemoryRateLimiter()

	r := gin.New()
	r.Use(RequestID())
	r.GET("/limited", RateLimit(limiter, 2, time.Minute, func(_ *gin.Context) string { return "ip:1" }), func(c *gin.Context) {
		response.OK(c, nil)
	})
	r.GET("/user", JWTAuth(stubUserVerifier{}), func(c *gin.Context) {
		claims, ok := MustUserClaims(c)
		if !ok {
			t.Fatalf("expected user claims")
		}
		response.OK(c, gin.H{"userId": claims.UserID})
	})
	r.GET("/admin", AdminAuth(stubAdminVerifier{}), RequireAdminRole("super_admin"), func(c *gin.Context) {
		response.OK(c, nil)
	})

	for i := range 3 {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/limited", nil))
		if i < 2 && w.Code != http.StatusOK {
			t.Fatalf("expected 200 on request %d, got %d", i+1, w.Code)
		}
		if i == 2 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 on request 3, got %d", w.Code)
		}
	}

	// User auth
	uReq := httptest.NewRequest(http.MethodGet, "/user", nil)
	uReq.Header.Set("Authorization", "Bearer valid-user")
	uW := httptest.NewRecorder()
	r.ServeHTTP(uW, uReq)
	if uW.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid user token, got %d", uW.Code)
	}

	// Admin role mismatch -> 403
	aReq := httptest.NewRequest(http.MethodGet, "/admin", nil)
	aReq.Header.Set("Authorization", "Bearer valid-admin")
	aW := httptest.NewRecorder()
	r.ServeHTTP(aW, aReq)
	if aW.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for insufficient role, got %d", aW.Code)
	}
}

func TestFailLockoutLifecycle(t *testing.T) {
	lockout := NewFailLockout()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for i := range 4 {
		if locked := lockout.RecordFailure("u1", 5, 15*time.Minute, base.Add(time.Duration(i)*time.Second)); locked {
			t.Fatalf("unexpected lock on fail %d", i+1)
		}
	}
	if !lockout.RecordFailure("u1", 5, 15*time.Minute, base.Add(4*time.Second)) {
		t.Fatal("expected lock on 5th failure")
	}
	if !lockout.Check("u1", base.Add(10*time.Minute)) {
		t.Fatal("expected still locked at +10m")
	}
	if lockout.Check("u1", base.Add(16*time.Minute)) {
		t.Fatal("expected unlocked after 15m")
	}
	lockout.RecordFailure("u2", 5, 15*time.Minute, base)
	lockout.Reset("u2")
	if lockout.Check("u2", base) {
		t.Fatal("expected reset key unlocked")
	}
}
