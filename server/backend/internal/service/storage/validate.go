package storage

import (
	"fmt"
	"net/http"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
)

func validateUploadRequest(req PresignPutRequest, defaultMaxBytes int64) error {
	if strings.TrimSpace(req.Key) == "" {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "object key is required")
	}
	if req.FileSize <= 0 {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "file size must be positive")
	}
	maxBytes := defaultMaxBytes
	if req.MaxFileSize > 0 {
		maxBytes = req.MaxFileSize
	}
	if req.FileSize > maxBytes {
		return domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, fmt.Sprintf("file size exceeds limit of %d bytes", maxBytes))
	}
	if !isAllowedContentType(req.ContentType, req.AllowedContentTypes) {
		return domain.NewError(domain.CodeUnsupportedMediaType, http.StatusBadRequest, fmt.Sprintf("unsupported content type %q", req.ContentType))
	}
	return nil
}

func isAllowedContentType(raw string, custom []string) bool {
	ct := strings.ToLower(strings.TrimSpace(raw))
	if ct == "" {
		return false
	}
	if len(custom) == 0 {
		_, ok := defaultAllowedImageTypes[ct]
		return ok
	}
	for _, allowed := range custom {
		norm := strings.ToLower(strings.TrimSpace(allowed))
		if norm == "*/*" || norm == ct {
			return true
		}
	}
	return false
}
