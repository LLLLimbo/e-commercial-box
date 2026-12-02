package adminapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/admin"
)

func (h *Handler) listRuns(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.admin.ListRuns(c.Request.Context(), admin.RunQuery{
		Status:    c.Query("status"),
		RunType:   c.Query("runType"),
		Phone:     c.Query("phone"),
		UserID:    c.Query("userId"),
		ProjectID: c.Query("projectId"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) reconcileRun(c *gin.Context) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	res, err := h.admin.ReconcileRun(c.Request.Context(), mustAdminID(c), c.Param("id"), body.Reason)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) listProviders(c *gin.Context) {
	items, err := h.admin.ListProviders(c.Request.Context(), c.Query("poolType"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createProvider(c *gin.Context) {
	var req admin.CreateProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.admin.CreateProvider(c.Request.Context(), mustAdminID(c), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, item)
}

func (h *Handler) updateProvider(c *gin.Context) {
	var req admin.UpdateProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.admin.UpdateProvider(c.Request.Context(), mustAdminID(c), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) deleteProvider(c *gin.Context) {
	if err := h.admin.DeleteProvider(c.Request.Context(), mustAdminID(c), c.Param("id")); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) resetProviderCircuit(c *gin.Context) {
	item, err := h.admin.ResetProviderCircuit(c.Request.Context(), mustAdminID(c), c.Param("id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) listPrompts(c *gin.Context) {
	items, err := h.admin.ListPrompts(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) updatePrompt(c *gin.Context) {
	var req admin.UpdatePromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.admin.UpdatePrompt(c.Request.Context(), mustAdminID(c), c.Param("key"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) resetPrompt(c *gin.Context) {
	item, err := h.admin.ResetPrompt(c.Request.Context(), mustAdminID(c), c.Param("key"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) previewPrompt(c *gin.Context) {
	var req admin.PromptPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.admin.PreviewPrompt(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}
