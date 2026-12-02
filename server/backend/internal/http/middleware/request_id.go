package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/http/response"
)

const HeaderRequestID = "X-Request-Id"

// RequestID attaches a request correlation ID to the context and response header.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := strings.TrimSpace(c.GetHeader(HeaderRequestID))
		if !isSafeRequestID(reqID) {
			reqID = "req_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		}
		c.Set(response.RequestIDKey, reqID)
		c.Header(HeaderRequestID, reqID)
		c.Next()
	}
}

func isSafeRequestID(v string) bool {
	if len(v) < 4 || len(v) > 64 {
		return false
	}
	for i := range len(v) {
		ch := v[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if !isAlphaNum && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}
