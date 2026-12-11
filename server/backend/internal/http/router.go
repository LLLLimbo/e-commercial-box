package httpapi

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/version"
)

// DBPinger checks PostgreSQL health for readiness probes.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// RouterDeps groups infrastructure dependencies and module route mounting hooks.
type RouterDeps struct {
	Mode               string
	CORSAllowedOrigins []string
	DB                 DBPinger
	VersionProvider    middleware.VersionPolicyProvider
	MountClientRoutes  func(rg *gin.RouterGroup)
	MountAdminRoutes   func(rg *gin.RouterGroup)
}

// NewRouter constructs the root Gin engine with shared middlewares, /healthz, and /api/v1 & /admin/api/v1 groups.
func NewRouter(deps RouterDeps) *gin.Engine {
	if deps.Mode != "" {
		gin.SetMode(deps.Mode)
	}

	engine := gin.New()
	engine.Use(
		gin.Recovery(),
		middleware.RequestID(),
		middleware.SecurityHeaders(),
		middleware.CORS(deps.CORSAllowedOrigins),
	)

	engine.GET("/healthz", healthHandler(deps.DB))

	clientGroup := engine.Group("/api/v1")
	clientGroup.Use(middleware.ClientVersionGate(deps.VersionProvider))
	if deps.MountClientRoutes != nil {
		deps.MountClientRoutes(clientGroup)
	}

	adminGroup := engine.Group("/admin/api/v1")
	if deps.MountAdminRoutes != nil {
		deps.MountAdminRoutes(adminGroup)
	}

	return engine
}

func healthHandler(db DBPinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		pgStatus := "not_configured"
		if db != nil {
			if err := db.Ping(c.Request.Context()); err != nil {
				response.Error(c, domain.WrapError(domain.CodeServiceUnavailable, http.StatusServiceUnavailable, "database unavailable", err))
				return
			}
			pgStatus = "ok"
		}
		response.OK(c, gin.H{
			"status":   "ok",
			"postgres": pgStatus,
			"version":  version.Version,
		})
	}
}
