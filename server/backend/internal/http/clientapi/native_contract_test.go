package clientapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// TestNativeDesktopContract connects the actual Rust client to the Gin routes.
// Only authentication, the quota ledger and upstream model calls are fixtures.
func TestNativeDesktopContract(t *testing.T) {
	if os.Getenv("TOOLBOX_TEST_NATIVE") != "1" {
		t.Skip("set TOOLBOX_TEST_NATIVE=1 for the cross-language integration test")
	}
	r, _, user, _ := newOzonClientFixture(t)
	r.POST("/api/v1/auth/login", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"code": "OK", "data": gin.H{
			"user":        gin.H{"id": user, "phone": "13800000000", "availableQuota": 10, "frozenQuota": 0, "totalGenerated": 0},
			"accessToken": "tok", "refreshToken": "fixture",
		}})
	})
	server := httptest.NewServer(r)
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "cargo", "test", "--locked", "-p", "toolbox-core", "--test", "server", "--", "--ignored", "--nocapture")
	cmd.Dir = "../../../../../toolbox"
	cmd.Env = append(os.Environ(), "TOOLBOX_TEST_ORIGIN="+server.URL)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native desktop contract failed (%v)\n%s", err, output)
	}
	t.Logf("%s", output)
}
