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
	userClaimsKey  = "user_claims"
	adminClaimsKey = "admin_claims"
)

// UserClaims represents an authenticated desktop client user session.
type UserClaims struct {
	UserID    string
	SessionID string
	DeviceID  string
	Platform  domain.Platform
}

// AdminClaims represents an authenticated admin operator session.
type AdminClaims struct {
	AdminID  string
	Username string
	Role     string
}

// UserTokenVerifier validates client access tokens.
type UserTokenVerifier interface {
	VerifyAccessToken(ctx context.Context, token string) (UserClaims, error)
}

// AdminTokenVerifier validates admin access tokens.
type AdminTokenVerifier interface {
	VerifyAdminToken(ctx context.Context, token string) (AdminClaims, error)
}

// JWTAuth enforces Bearer JWT authentication for client API routes.
func JWTAuth(verifier UserTokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := extractBearerToken(c)
		if !ok || verifier == nil {
			response.AbortError(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "missing or invalid bearer token"))
			return
		}
		claims, err := verifier.VerifyAccessToken(c.Request.Context(), token)
		if err != nil {
			response.AbortError(c, domain.WrapError(domain.CodeUnauthorized, http.StatusUnauthorized, "invalid or expired access token", err))
			return
		}
		c.Set(userClaimsKey, claims)
		c.Next()
	}
}

// AdminAuth enforces Bearer JWT authentication for admin API routes.
func AdminAuth(verifier AdminTokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := extractBearerToken(c)
		if !ok || verifier == nil {
			response.AbortError(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "missing or invalid admin token"))
			return
		}
		claims, err := verifier.VerifyAdminToken(c.Request.Context(), token)
		if err != nil {
			response.AbortError(c, domain.WrapError(domain.CodeUnauthorized, http.StatusUnauthorized, "invalid or expired admin token", err))
			return
		}
		c.Set(adminClaimsKey, claims)
		c.Next()
	}
}

// RequireAdminRole restricts an admin route to one of the specified roles.
func RequireAdminRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		claims, ok := MustAdminClaims(c)
		if !ok {
			response.AbortError(c, domain.NewError(domain.CodeUnauthorized, http.StatusUnauthorized, "admin authentication required"))
			return
		}
		if len(allowed) > 0 {
			if _, ok := allowed[claims.Role]; !ok {
				response.AbortError(c, domain.NewError(domain.CodeForbidden, http.StatusForbidden, "insufficient admin role"))
				return
			}
		}
		c.Next()
	}
}

// MustUserClaims returns authenticated user claims attached by JWTAuth.
func MustUserClaims(c *gin.Context) (UserClaims, bool) {
	v, ok := c.Get(userClaimsKey)
	if !ok {
		return UserClaims{}, false
	}
	claims, ok := v.(UserClaims)
	return claims, ok
}

// MustAdminClaims returns authenticated admin claims attached by AdminAuth.
func MustAdminClaims(c *gin.Context) (AdminClaims, bool) {
	v, ok := c.Get(adminClaimsKey)
	if !ok {
		return AdminClaims{}, false
	}
	claims, ok := v.(AdminClaims)
	return claims, ok
}

func extractBearerToken(c *gin.Context) (string, bool) {
	auth := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(auth) < 8 || !strings.EqualFold(auth[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(auth[7:])
	return token, token != ""
}
