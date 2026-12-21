package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
)

const (
	HeaderClientVersion  = "X-Client-Version"
	HeaderClientPlatform = "X-Client-Platform"
	HeaderClientChannel  = "X-Client-Channel"
)

// VersionPolicyProvider returns the minimum allowed SemVer for a client platform.
// Returning an empty string disables minimum version enforcement for that platform.
type VersionPolicyProvider interface {
	MinRequiredVersion(ctx context.Context, platform domain.ReleasePlatform) (string, error)
}

// ClientVersionGate rejects outdated desktop clients with HTTP 426 CLIENT_UPGRADE_REQUIRED.
func ClientVersionGate(provider VersionPolicyProvider) gin.HandlerFunc {
	return func(c *gin.Context) {
		if provider == nil || strings.HasPrefix(c.Request.URL.Path, "/api/v1/app/update/") {
			c.Next()
			return
		}

		platformRaw := strings.TrimSpace(c.GetHeader(HeaderClientPlatform))
		versionRaw := strings.TrimSpace(c.GetHeader(HeaderClientVersion))
		if platformRaw == "" || versionRaw == "" {
			c.Next()
			return
		}
		if c.GetHeader(HeaderClientChannel) == "gpui" {
			platformRaw = "gpui-" + platformRaw
		}
		if !domain.IsValidReleasePlatform(platformRaw) {
			response.AbortError(c, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid client platform"))
			return
		}

		minVer, err := provider.MinRequiredVersion(c.Request.Context(), domain.ReleasePlatform(platformRaw))
		if err != nil || strings.TrimSpace(minVer) == "" {
			c.Next()
			return
		}

		cmp, err := domain.CompareSemVer(versionRaw, minVer)
		if err != nil {
			response.AbortError(c, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid client version"))
			return
		}
		if cmp < 0 {
			response.AbortError(c, domain.ErrClientUpgradeRequired(minVer))
			return
		}
		c.Next()
	}
}
