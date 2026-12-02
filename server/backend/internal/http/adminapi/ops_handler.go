package adminapi

import (
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/ops"
)

func (h *Handler) listAnnouncements(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.ops.ListAnnouncementsPage(c.Request.Context(), page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) createAnnouncement(c *gin.Context) {
	var req ops.CreateAnnouncementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.ops.CreateAnnouncement(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "announcement.create", "announcement", item.ID, map[string]any{"title": item.Title})
	response.Created(c, item)
}

func (h *Handler) updateAnnouncement(c *gin.Context) {
	var req ops.UpdateAnnouncementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.ops.UpdateAnnouncement(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "announcement.update", "announcement", item.ID, map[string]any{"status": item.Status})
	response.OK(c, item)
}

func (h *Handler) deleteAnnouncement(c *gin.Context) {
	id := c.Param("id")
	if err := h.ops.DeleteAnnouncement(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "announcement.delete", "announcement", id, nil)
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) listReleases(c *gin.Context) {
	items, err := h.ops.ListReleases(c.Request.Context(), c.Query("platform"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createRelease(c *gin.Context) {
	var req ops.CreateReleaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.ops.CreateRelease(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.create", "app_release", item.ID, map[string]any{
		"platform": item.Platform,
		"version":  item.Version,
	})
	response.Created(c, item)
}

func (h *Handler) updateRelease(c *gin.Context) {
	var req ops.UpdateReleaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.ops.UpdateRelease(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.update", "app_release", item.ID, map[string]any{"status": item.Status})
	response.OK(c, item)
}

func (h *Handler) deleteRelease(c *gin.Context) {
	id := c.Param("id")
	if err := h.ops.DeleteRelease(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "release.delete", "app_release", id, nil)
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) listSupportGroups(c *gin.Context) {
	items, err := h.ops.ListSupportGroups(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createSupportGroup(c *gin.Context) {
	var req ops.CreateSupportGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.ops.CreateSupportGroup(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "support_group.create", "support_group", item.ID, map[string]any{"name": item.Name})
	response.Created(c, item)
}

func (h *Handler) updateSupportGroup(c *gin.Context) {
	var req ops.UpdateSupportGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	item, err := h.ops.UpdateSupportGroup(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "support_group.update", "support_group", item.ID, map[string]any{"joinStatus": item.JoinStatus})
	response.OK(c, item)
}

func (h *Handler) deleteSupportGroup(c *gin.Context) {
	id := c.Param("id")
	if err := h.ops.DeleteSupportGroup(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "support_group.delete", "support_group", id, nil)
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) uploadSupportGroupQR(c *gin.Context) {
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

	data, err := io.ReadAll(io.LimitReader(f, 6*1024*1024))
	if err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "failed reading uploaded file", err))
		return
	}
	ct := detectQRContentType(fh.Header.Get("Content-Type"), data)
	res, err := h.ops.UploadSupportGroupQR(c.Request.Context(), c.PostForm("groupId"), ct, data)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "support_group.upload_qr", "storage", res.ObjectKey, nil)
	response.OK(c, res)
}

func detectQRContentType(headerCT string, data []byte) string {
	ct := strings.ToLower(strings.TrimSpace(headerCT))
	if idx := strings.Index(ct, ";"); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	if ct == "" || ct == "application/octet-stream" {
		return http.DetectContentType(data)
	}
	return ct
}
