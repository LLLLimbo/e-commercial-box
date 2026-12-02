package clientapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/ozon"
)

// ProjectHandler serves /api/v1/projects/* and /api/v1/assets/* routes.
type ProjectHandler struct {
	svc     *ozon.Service
	idempMW gin.HandlerFunc
}

// NewProjectHandler constructs a ProjectHandler.
func NewProjectHandler(svc *ozon.Service, idempMW gin.HandlerFunc) *ProjectHandler {
	if idempMW == nil {
		idempMW = middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), 24*time.Hour, true)
	}
	return &ProjectHandler{svc: svc, idempMW: idempMW}
}

// RegisterRoutes mounts project and asset routes onto the /api/v1 router group.
func (h *ProjectHandler) RegisterRoutes(rg *gin.RouterGroup, authMW ...gin.HandlerFunc) {
	p := rg.Group("/projects")
	p.Use(authMW...)
	p.POST("", h.createProject)
	p.GET("", h.listProjects)
	p.GET("/:id", h.getProject)
	p.PATCH("/:id", h.updateProject)
	p.DELETE("/:id", h.deleteProject)
	p.POST("/:id/assets/presign-upload", h.presignUpload)
	p.POST("/:id/assets/confirm", h.confirmUpload)
	p.POST("/:id/clone", h.idempMW, h.cloneProject)

	a := rg.Group("/assets")
	a.Use(authMW...)
	a.GET("/:assetId/download-url", h.getDownloadURL)
}

func (h *ProjectHandler) createProject(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	var in ozon.CreateProjectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.CreateProject(c.Request.Context(), userID, in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, res)
}

func (h *ProjectHandler) listProjects(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	items, total, err := h.svc.ListProjects(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (h *ProjectHandler) getProject(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	res, err := h.svc.GetProject(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *ProjectHandler) updateProject(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	var in ozon.UpdateProjectInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.UpdateProject(c.Request.Context(), userID, c.Param("id"), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *ProjectHandler) deleteProject(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteProject(c.Request.Context(), userID, c.Param("id")); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *ProjectHandler) presignUpload(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	var in ozon.PresignUploadInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.PresignUpload(c.Request.Context(), userID, c.Param("id"), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *ProjectHandler) confirmUpload(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	var in ozon.ConfirmUploadInput
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.ConfirmUpload(c.Request.Context(), userID, c.Param("id"), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, res)
}

func (h *ProjectHandler) getDownloadURL(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	u, err := h.svc.GetAssetDownloadURL(c.Request.Context(), userID, c.Param("assetId"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"downloadUrl": u})
}

func (h *ProjectHandler) cloneProject(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	res, err := h.svc.CloneProject(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, res)
}

func requireUserID(c *gin.Context) (string, bool) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok || claims.UserID == "" {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return "", false
	}
	return claims.UserID, true
}
