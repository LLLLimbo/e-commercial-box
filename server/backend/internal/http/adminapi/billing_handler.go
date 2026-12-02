package adminapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/billing"
)

func (h *Handler) listPackages(c *gin.Context) {
	items, err := h.billing.ListPackages(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) createPackage(c *gin.Context) {
	var req billing.CreatePackageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	pkg, err := h.billing.CreatePackage(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "package.create", "package", pkg.ID, map[string]any{"name": pkg.Name})
	response.Created(c, pkg)
}

func (h *Handler) updatePackage(c *gin.Context) {
	var req billing.UpdatePackageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	pkg, err := h.billing.UpdatePackage(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "package.update", "package", pkg.ID, map[string]any{"status": pkg.Status})
	response.OK(c, pkg)
}

func (h *Handler) deletePackage(c *gin.Context) {
	pkgID := c.Param("id")
	if err := h.billing.DeletePackage(c.Request.Context(), pkgID); err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "package.delete", "package", pkgID, nil)
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) listBatches(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.billing.ListBatchesPage(c.Request.Context(), page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) createBatch(c *gin.Context) {
	var req billing.GenerateBatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return
	}
	req.CreatedBy = mustAdminID(c)
	res, err := h.billing.GenerateBatch(c.Request.Context(), req)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), req.CreatedBy, "redemption_batch.create", "redemption_batch", res.ID, map[string]any{
		"totalCount": res.TotalCount,
		"packageId":  res.PackageID,
	})
	response.Created(c, res)
}

func (h *Handler) listBatchCodes(c *gin.Context) {
	page, pageSize := parsePaging(c)
	items, total, err := h.billing.ListBatchCodes(c.Request.Context(), c.Param("id"), page, pageSize)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handler) listRedemptionCodes(c *gin.Context) {
	page, pageSize := parsePaging(c)
	res, err := h.billing.ListCodes(c.Request.Context(), billing.CodeQuery{
		BatchID:       c.Query("batchId"),
		Status:        c.Query("status"),
		CodeMask:      c.Query("codeMask"),
		RedeemedPhone: c.Query("redeemedPhone"),
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, res)
}

func (h *Handler) exportBatchCSV(c *gin.Context) {
	batchID := c.Param("id")
	csvBytes, err := h.billing.TakeBatchCSV(batchID)
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "redemption_batch.export", "redemption_batch", batchID, nil)
	c.Header("Content-Disposition", `attachment; filename="redemption-batch-`+batchID+`.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", csvBytes)
}

func (h *Handler) voidBatch(c *gin.Context) {
	batchID := c.Param("id")
	if err := h.billing.VoidBatch(c.Request.Context(), batchID); err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "redemption_batch.void", "redemption_batch", batchID, nil)
	response.OK(c, gin.H{"voided": true})
}

func (h *Handler) voidCode(c *gin.Context) {
	codeID := c.Param("id")
	if err := h.billing.VoidCode(c.Request.Context(), codeID); err != nil {
		response.Error(c, err)
		return
	}
	_ = h.admin.RecordAudit(c.Request.Context(), mustAdminID(c), "redemption_code.void", "redemption_code", codeID, nil)
	response.OK(c, gin.H{"voided": true})
}
