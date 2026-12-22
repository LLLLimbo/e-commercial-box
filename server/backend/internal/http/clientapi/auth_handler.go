package clientapi

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/auth"
)

const maxWebhookBodyBytes = 1 << 20

// AuthHandler serves /api/v1/auth/* and /api/v1/webhooks/logto endpoints.
type AuthHandler struct {
	svc *auth.Service
}

// NewAuthHandler creates a client auth handler.
func NewAuthHandler(svc *auth.Service) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// RegisterRoutes mounts auth and Logto webhook endpoints onto the given /api/v1 router group.
func (h *AuthHandler) RegisterRoutes(rg *gin.RouterGroup, authMW gin.HandlerFunc) {
	rg.POST("/webhooks/logto", h.logtoWebhook)

	group := rg.Group("/auth")
	group.GET("/config", h.authConfig)

	legacy := group.Group("")
	legacy.Use(h.legacyGuard())
	legacy.POST("/sms/send", h.sendSMS)
	legacy.POST("/register", h.register)
	legacy.POST("/login", h.login)
	legacy.POST("/refresh", h.refresh)
	legacy.POST("/password/reset", h.resetPassword)

	authed := group.Group("")
	if authMW != nil {
		authed.Use(authMW)
	}
	authed.GET("/me", h.me)
	authed.POST("/password/set", h.setPassword)
	authed.POST("/password/change", h.changePassword)
	authed.POST("/logout", h.logout)
}

func (h *AuthHandler) legacyGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.svc.LegacyAuthEnabled() {
			response.AbortError(c, domain.NewError(
				domain.CodeLegacyAuthDisabled,
				http.StatusGone,
				"旧版登录方式已下线，请升级至熊掌柜 v2.1.0 或更高版本",
			))
			return
		}
		c.Next()
	}
}

func (h *AuthHandler) authConfig(c *gin.Context) {
	response.OK(c, h.svc.AuthClientConfig())
}

func (h *AuthHandler) me(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	profile, err := h.svc.GetMe(c.Request.Context(), claims.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, profile)
}

func (h *AuthHandler) setPassword(c *gin.Context) {
	claims, ok := middleware.MustUserClaims(c)
	if !ok {
		response.Error(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "unauthorized"))
		return
	}
	var req auth.SetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	if err := h.svc.SetInitialPassword(c.Request.Context(), claims.UserID, req.NewPassword); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"set": true, "hasPassword": true})
}

func (h *AuthHandler) logtoWebhook(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxWebhookBodyBytes))
	if err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "failed to read webhook body", err))
		return
	}
	sig := c.GetHeader("logto-signature-sha-256")
	if err := h.svc.HandleLogtoWebhook(c.Request.Context(), raw, sig); err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"received": true})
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
