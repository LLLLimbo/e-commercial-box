package adminapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/admin"
)

func (h *Handler) login(c *gin.Context) {
	var req admin.AdminLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.admin.Login(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) dashboardStats(c *gin.Context) {
	stats, err := h.admin.GetDashboardStats(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, stats)
}

func (h *Handler) listUsers(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.admin.ListUsers(c.Request.Context(), c.Query("phone"), c.Query("status"), page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) updateUserStatus(c *gin.Context) {
	var req admin.UpdateUserStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	user, err := h.admin.UpdateUserStatus(c.Request.Context(), mustAdminID(c), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, user)
}

func (h *Handler) adjustUserQuota(c *gin.Context) {
	var req admin.QuotaAdjustRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	user, err := h.admin.AdjustUserQuota(c.Request.Context(), mustAdminID(c), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, user)
}

func (h *Handler) listQuotaLedger(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.admin.ListQuotaLedger(c.Request.Context(), admin.LedgerQuery{
		UserID:     c.Query("userId"),
		Phone:      c.Query("phone"),
		ChangeType: c.Query("changeType"),
		StartDate:  c.Query("startDate"),
		EndDate:    c.Query("endDate"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) listAuditLogs(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.admin.ListAuditLogs(c.Request.Context(), admin.AuditLogQuery{
		AdminUsername: c.Query("adminUsername"),
		Action:        c.Query("action"),
		TargetType:    c.Query("targetType"),
		StartDate:     c.Query("startDate"),
		EndDate:       c.Query("endDate"),
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}
