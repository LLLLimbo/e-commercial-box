package clientapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/billing"
)

// QuotaHandler serves /api/v1/quota/* endpoints (strictly no payment/purchase routes).
type QuotaHandler struct {
	svc     *billing.Service
	idempMW gin.HandlerFunc
}

// NewQuotaHandler creates a client quota and redemption handler.
func NewQuotaHandler(svc *billing.Service, idempMW gin.HandlerFunc) *QuotaHandler {
	if idempMW == nil {
		idempMW = middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), 24*time.Hour, true)
	}
	return &QuotaHandler{svc: svc, idempMW: idempMW}
}

// RegisterRoutes mounts quota endpoints onto the given /api/v1 router group.
func (h *QuotaHandler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	group := rg.Group("/quota")
	if authMW != nil {
		group.Use(authMW)
	}
	group.GET("/summary", h.summary)
	group.POST("/redeem", h.idempMW, h.redeem)
	group.GET("/ledger", h.ledger)
}

func (h *QuotaHandler) summary(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	res, err := h.svc.GetQuotaSummary(c.Request.Context(), claims.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *QuotaHandler) redeem(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	var req billing.RedeemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	req.UserID = claims.UserID
	if strings.TrimSpace(req.DeviceID) == "" {
		req.DeviceID = claims.DeviceID
	}
	req.ClientIP = c.ClientIP()
	req.IdempotencyKey = strings.TrimSpace(c.GetHeader(middleware.HeaderIdempotencyKey))

	res, err := h.svc.RedeemCode(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *QuotaHandler) ledger(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	res, err := h.svc.ListLedger(c.Request.Context(), claims.UserID, page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}
