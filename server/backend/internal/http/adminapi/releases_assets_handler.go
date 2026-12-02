package adminapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/ops"
)

const maxReleaseMultipartBytes int64 = 305 * 1024 * 1024

func (h *Handler) presignReleaseUpload(c *gin.Context) {
	var req ops.ReleaseUploadPresignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	res, err := h.ops.PresignReleaseUpload(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.upload_presign", "storage", res.ObjectKey, map[string]any{
		"platform": req.Platform,
		"version":  req.Version,
	})
	response.OK(c, res)
}

func (h *Handler) uploadReleaseArtifact(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxReleaseMultipartBytes)
	fh, err := c.FormFile("file")
	if err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "file form field is required", err))
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "cannot open uploaded file", err))
		return
	}
	defer func() { _ = f.Close() }()

	platform := domain.ReleasePlatform(c.PostForm("platform"))
	version := c.PostForm("version")
	ct := fh.Header.Get("Content-Type")
	res, err := h.ops.UploadReleaseArtifact(c.Request.Context(), platform, version, fh.Filename, ct, f, fh.Size)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.upload", "storage", res.ObjectKey, map[string]any{
		"platform": platform,
		"version":  version,
		"fileSize": res.FileSize,
		"sha256":   res.SHA256,
	})
	response.OK(c, res)
}

func (h *Handler) getReleaseDownloadURL(c *gin.Context) {
	id := c.Param("id")
	info, err := h.ops.GetReleaseDownloadInfo(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.download_url", "app_release", id, map[string]any{
		"exists": info.Exists,
	})
	response.OK(c, info)
}

func (h *Handler) checkReleasePreview(c *gin.Context) {
	var req ops.ReleaseCheckPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	upd, hasUpdate, err := h.ops.CheckUpdate(c.Request.Context(), req.Platform, req.CurrentVersion)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.check_preview", "app_release", string(req.Platform), map[string]any{
		"currentVersion": req.CurrentVersion,
		"hasUpdate":      hasUpdate,
	})
	response.OK(c, ops.ReleaseCheckPreviewResponse{
		HasUpdate: hasUpdate,
		Update:    upd,
	})
}
