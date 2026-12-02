package adminapi

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/service/admin"
	"e-commercial-box/server/backend/internal/service/billing"
	"e-commercial-box/server/backend/internal/service/ops"
)

// Handler exposes all /admin/api/v1 endpoints with RBAC protection.
type Handler struct {
	admin   *admin.Service
	billing *billing.Service
	ops     *ops.Service
}

// NewHandler creates the admin API handler bundle.
func NewHandler(adminSvc *admin.Service, billingSvc *billing.Service, opsSvc *ops.Service) *Handler {
	return &Handler{
		admin:   adminSvc,
		billing: billingSvc,
		ops:     opsSvc,
	}
}

// RegisterRoutes mounts /admin/api/v1 routes onto the supplied router group.
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup, adminAuthMW gin.HandlerFunc) {
	rg.POST("/auth/login", h.login)

	authed := rg.Group("")
	if adminAuthMW != nil {
		authed.Use(adminAuthMW)
	}
	h.registerReadRoutes(authed)
	h.registerOperatorRoutes(authed)
	h.registerSuperAdminRoutes(authed)
}

func (h *Handler) registerReadRoutes(authed *gin.RouterGroup) {
	authed.GET("/dashboard/stats", h.dashboardStats)
	authed.GET("/users", h.listUsers)
	authed.GET("/quota-ledger", h.listQuotaLedger)
	authed.GET("/packages", h.listPackages)
	authed.GET("/redemption-batches", h.listBatches)
	authed.GET("/redemption-batches/:id/codes", h.listBatchCodes)
	authed.GET("/redemption-codes", h.listRedemptionCodes)
	authed.GET("/runs", h.listRuns)
	authed.GET("/providers", h.listProviders)
	authed.GET("/prompts", h.listPrompts)
	authed.GET("/announcements", h.listAnnouncements)
	authed.GET("/releases", h.listReleases)
	authed.GET("/support-groups", h.listSupportGroups)
	authed.GET("/audit-logs", h.listAuditLogs)
}

func (h *Handler) registerOperatorRoutes(authed *gin.RouterGroup) {
	op := authed.Group("")
	op.Use(middleware.RequireAdminRole("super_admin", "operator"))

	op.PATCH("/users/:id/status", h.updateUserStatus)
	op.POST("/users/:id/quota-adjust", h.adjustUserQuota)
	op.POST("/packages", h.createPackage)
	op.PUT("/packages/:id", h.updatePackage)
	op.PATCH("/packages/:id", h.updatePackage)
	op.DELETE("/packages/:id", h.deletePackage)

	op.POST("/redemption-batches", h.createBatch)
	op.GET("/redemption-batches/:id/export", h.exportBatchCSV)
	op.POST("/redemption-batches/:id/void", h.voidBatch)
	op.POST("/redemption-codes/:id/void", h.voidCode)
	op.POST("/runs/:id/reconcile", h.reconcileRun)

	op.POST("/announcements", h.createAnnouncement)
	op.PUT("/announcements/:id", h.updateAnnouncement)
	op.PATCH("/announcements/:id", h.updateAnnouncement)
	op.DELETE("/announcements/:id", h.deleteAnnouncement)

	op.POST("/releases", h.createRelease)
	op.POST("/releases/upload-presign", h.presignReleaseUpload)
	op.POST("/releases/upload", h.uploadReleaseArtifact)
	op.POST("/releases/check-preview", h.checkReleasePreview)
	op.GET("/releases/:id/download-url", h.getReleaseDownloadURL)
	op.PUT("/releases/:id", h.updateRelease)
	op.PATCH("/releases/:id", h.updateRelease)
	op.DELETE("/releases/:id", h.deleteRelease)

	op.POST("/support-groups", h.createSupportGroup)
	op.PUT("/support-groups/:id", h.updateSupportGroup)
	op.PATCH("/support-groups/:id", h.updateSupportGroup)
	op.DELETE("/support-groups/:id", h.deleteSupportGroup)
	op.POST("/support-groups/upload-qr", h.uploadSupportGroupQR)
}

func (h *Handler) registerSuperAdminRoutes(authed *gin.RouterGroup) {
	sa := authed.Group("")
	sa.Use(middleware.RequireAdminRole("super_admin"))

	sa.POST("/providers", h.createProvider)
	sa.PUT("/providers/:id", h.updateProvider)
	sa.PATCH("/providers/:id", h.updateProvider)
	sa.DELETE("/providers/:id", h.deleteProvider)
	sa.POST("/providers/:id/circuit-reset", h.resetProviderCircuit)

	sa.PUT("/prompts/:key", h.updatePrompt)
	sa.POST("/prompts/:key/reset", h.resetPrompt)
	sa.POST("/prompts/preview", h.previewPrompt)
}

func parsePaging(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	return page, pageSize
}

func mustAdminID(c *gin.Context) string {
	claims, _ := middleware.MustAdminClaims(c)
	return claims.AdminID
}
