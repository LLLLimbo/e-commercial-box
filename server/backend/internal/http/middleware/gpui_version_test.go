package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"e-commercial-box/server/backend/internal/domain"
	"github.com/gin-gonic/gin"
)

type channelVersions struct{}

func (channelVersions) MinRequiredVersion(_ context.Context, p domain.ReleasePlatform) (string, error) {
	if p == "gpui-macos-aarch64" {
		return "2.0.0", nil
	}
	return "1.0.0", nil
}

func TestVersionGateUsesNativeChannelOnlyForGPUI(t *testing.T) {
	router := gin.New()
	router.Use(ClientVersionGate(channelVersions{}))
	router.GET("/api/v1/projects", func(c *gin.Context) { c.Status(http.StatusOK) })
	for channel, expected := range map[string]int{"": 200, "gpui": 426} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
		req.Header.Set(HeaderClientPlatform, "macos-aarch64")
		req.Header.Set(HeaderClientVersion, "1.1.2")
		req.Header.Set("X-Client-Channel", channel)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != expected {
			t.Errorf("channel %q got %d, expected %d", channel, response.Code, expected)
		}
	}
}
