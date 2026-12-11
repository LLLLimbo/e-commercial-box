package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/http/response"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func TestRouterHealthzAndMounting(t *testing.T) {
	r := NewRouter(RouterDeps{
		Mode: gin.TestMode,
		DB:   stubPinger{},
		MountClientRoutes: func(rg *gin.RouterGroup) {
			rg.GET("/ping", func(c *gin.Context) {
				response.OK(c, gin.H{"scope": "client"})
			})
		},
		MountAdminRoutes: func(rg *gin.RouterGroup) {
			rg.GET("/ping", func(c *gin.Context) {
				response.OK(c, gin.H{"scope": "admin"})
			})
		},
	})

	for _, tc := range []struct {
		path string
		code int
	}{
		{"/healthz", http.StatusOK},
		{"/api/v1/ping", http.StatusOK},
		{"/admin/api/v1/ping", http.StatusOK},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.code {
			t.Fatalf("%s expected %d, got %d", tc.path, tc.code, w.Code)
		}
		if tc.path == "/healthz" {
			var payload struct {
				Data struct {
					Status  string `json:"status"`
					Version string `json:"version"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
				t.Fatalf("failed to decode /healthz response: %v", err)
			}
			if payload.Data.Status != "ok" || payload.Data.Version == "" {
				t.Fatalf("unexpected /healthz payload: %+v", payload)
			}
		}
	}

	unhealthy := NewRouter(RouterDeps{
		Mode: gin.TestMode,
		DB:   stubPinger{err: errors.New("connection refused")},
	})
	w := httptest.NewRecorder()
	unhealthy.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when db down, got %d", w.Code)
	}
}
