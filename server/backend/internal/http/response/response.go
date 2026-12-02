package response

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
)

const RequestIDKey = "request_id"

// Envelope defines the unified JSON response structure across client and admin APIs.
type Envelope struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"requestId"`
}

// GetRequestID extracts the request ID from Gin context.
func GetRequestID(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if v, ok := c.Get(RequestIDKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// OK writes a 200 JSON envelope response.
func OK(c *gin.Context, data any) {
	JSON(c, http.StatusOK, domain.CodeOK, "success", data)
}

// Created writes a 201 JSON envelope response.
func Created(c *gin.Context, data any) {
	JSON(c, http.StatusCreated, domain.CodeOK, "success", data)
}

// JSON writes an envelope response with explicit HTTP status, code, message, and data.
func JSON(c *gin.Context, status int, code, message string, data any) {
	if data == nil {
		data = gin.H{}
	}
	c.JSON(status, Envelope{
		Code:      code,
		Message:   message,
		Data:      data,
		RequestID: GetRequestID(c),
	})
}

// Error writes a sanitized error envelope mapped from err.
func Error(c *gin.Context, err error) {
	if appErr, ok := domain.AsAppError(err); ok {
		JSON(c, appErr.HTTPStatus, appErr.Code, appErr.Message, appErr.Details)
		return
	}
	JSON(c, http.StatusInternalServerError, domain.CodeInternalError, "internal server error", nil)
}

// AbortError writes an error envelope and aborts remaining Gin handlers.
func AbortError(c *gin.Context, err error) {
	Error(c, err)
	c.Abort()
}
