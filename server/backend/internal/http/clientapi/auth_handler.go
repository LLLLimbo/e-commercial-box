package clientapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/auth"
)

// AuthHandler serves /api/v1/auth/* endpoints.
type AuthHandler struct {
	svc *auth.Service
}

// NewAuthHandler creates a client auth handler.
func NewAuthHandler(svc *auth.Service) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// RegisterRoutes mounts auth endpoints onto the given /api/v1 router group.
func (h *AuthHandler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	group := rg.Group("/auth")
	group.POST("/sms/send", h.sendSMS)
	group.POST("/register", h.register)
	group.POST("/login", h.login)
	group.POST("/refresh", h.refresh)
	group.POST("/password/reset", h.resetPassword)

	authed := group.Group("")
	if authMW != nil {
		authed.Use(authMW)
	}
	authed.POST("/password/change", h.changePassword)
	authed.POST("/logout", h.logout)
}

func (h *AuthHandler) sendSMS(c *gin.Context) {
	var req auth.SendSMSRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	req.ClientIP = c.ClientIP()
	if err := h.svc.SendSMS(c.Request.Context(), req); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"sent": true, "cooldownSeconds": 60})
}

func (h *AuthHandler) register(c *gin.Context) {
	var req auth.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.Register(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, res)
}

func (h *AuthHandler) login(c *gin.Context) {
	var req auth.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.Login(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *AuthHandler) refresh(c *gin.Context) {
	var req auth.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.svc.Refresh(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *AuthHandler) resetPassword(c *gin.Context) {
	var req auth.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"reset": true})
}

func (h *AuthHandler) changePassword(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	var req auth.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), claims.UserID, req); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"changed": true})
}

func (h *AuthHandler) logout(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	if err := h.svc.Logout(c.Request.Context(), claims.UserID, claims.SessionID); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"loggedOut": true})
}
