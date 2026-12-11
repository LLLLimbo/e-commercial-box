package clientapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/ops"
)

// OpsHandler serves client-facing announcements, WeChat support groups, and Tauri v2 updater JSON.
type OpsHandler struct {
	svc *ops.Service
}

// NewOpsHandler creates a client ops handler.
func NewOpsHandler(svc *ops.Service) *OpsHandler {
	return &OpsHandler{svc: svc}
}

// RegisterRoutes mounts announcements, support-groups, and app update routes onto /api/v1.
func (h *OpsHandler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.GET("/app/update/:platform/:currentVersion", h.checkUpdate)

	authed := rg.Group("")
	if authMW != nil {
		authed.Use(authMW)
	}
	authed.GET("/announcements", h.listAnnouncements)
	authed.GET("/support-groups", h.listSupportGroups)
}

func (h *OpsHandler) listAnnouncements(c *gin.Context) {
	items, err := h.svc.ListActiveAnnouncements(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

func (h *OpsHandler) listSupportGroups(c *gin.Context) {
	items, err := h.svc.ListEnabledSupportGroups(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

func (h *OpsHandler) checkUpdate(c *gin.Context) {
	platform := domain.NormalizeReleasePlatform(c.Param("platform"))
	currentVersion := c.Param("currentVersion")
	upd, hasUpdate, err := h.svc.CheckUpdate(c.Request.Context(), platform, currentVersion)
	if err != nil {
		response.Error(c, err)
		return
	}
	if !hasUpdate {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, upd)
}
