package clientapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/http/middleware"
	"e-commercial-box/server/backend/internal/http/response"
	"e-commercial-box/server/backend/internal/service/ozon"
)

// OzonHandler serves Ozon Rule V13 analysis, workflow runs, SSE events, and section refinement routes.
type OzonHandler struct {
	svc     *ozon.Service
	idempMW gin.HandlerFunc
}

// NewOzonHandler constructs an OzonHandler.
func NewOzonHandler(svc *ozon.Service, idempMW gin.HandlerFunc) *OzonHandler {
	if idempMW == nil {
		idempMW = middleware.Idempotency(middleware.NewMemoryIdempotencyStore(), 24*time.Hour, true)
	}
	return &OzonHandler{svc: svc, idempMW: idempMW}
}

// RegisterRoutes mounts Ozon workflow routes onto the /api/v1 router group.
func (h *OzonHandler) RegisterRoutes(rg *gin.RouterGroup, authMW ...gin.HandlerFunc) {
	proj := rg.Group("/projects")
	proj.Use(authMW...)
	proj.POST("/:id/analyze", h.analyze)
	proj.POST("/:id/runs", h.idempMW, h.startRun)
	proj.GET("/:id/runs/:runId", h.getRun)
	proj.GET("/:id/runs/:runId/events", h.streamRunEvents)

	runs := rg.Group("/runs")
	runs.Use(authMW...)
	runs.GET("/active", h.activeRuns)
	runs.GET("/lookup", h.lookupRun)
	runs.POST("/:runId/answers", h.submitAnswer)
	runs.POST("/:runId/confirm-copy", h.confirmCopy)
	runs.POST("/:runId/cancel", h.cancelRun)
	runs.POST("/:runId/resume", h.resumeRun)

	sec := rg.Group("/sections")
	sec.Use(authMW...)
	sec.POST("/:sectionId/recompose", h.idempMW, h.recompose)
	sec.POST("/:sectionId/repaint", h.idempMW, h.repaint)
	sec.POST("/:sectionId/replay", h.idempMW, h.replay)
	sec.PATCH("/:sectionId/versions/:assetId/activate", h.activateVersion)
}

func respondUserCall(c *gin.Context, status int, fn func(userID string) (any, error)) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	res, err := fn(userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	if status == http.StatusCreated {
		response.Created(c, res)
		return
	}
	response.OK(c, res)
}

func bindBody[T any](c *gin.Context) (T, bool) {
	var in T
	if err := c.ShouldBindJSON(&in); err != nil {
		response.Error(c, domain.WrapError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid request body", err))
		return in, false
	}
	return in, true
}

func (h *OzonHandler) analyze(c *gin.Context) {
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.AnalyzeProject(c.Request.Context(), uid, c.Param("id"))
	})
}

func (h *OzonHandler) startRun(c *gin.Context) {
	idem := strings.TrimSpace(c.GetHeader(middleware.HeaderIdempotencyKey))
	respondUserCall(c, http.StatusCreated, func(uid string) (any, error) {
		return h.svc.StartRun(c.Request.Context(), uid, c.Param("id"), idem)
	})
}

func (h *OzonHandler) activeRuns(c *gin.Context) {
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		items, err := h.svc.ActiveRuns(c.Request.Context(), uid)
		return gin.H{"items": items}, err
	})
}

func (h *OzonHandler) lookupRun(c *gin.Context) {
	key := strings.TrimSpace(c.GetHeader(middleware.HeaderIdempotencyKey))
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		item, err := h.svc.LookupRun(c.Request.Context(), uid, key)
		return gin.H{"item": item}, err
	})
}

func (h *OzonHandler) getRun(c *gin.Context) {
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.GetRun(c.Request.Context(), uid, c.Param("id"), c.Param("runId"))
	})
}

func (h *OzonHandler) submitAnswer(c *gin.Context) {
	in, ok := bindBody[ozon.AnswerInput](c)
	if !ok {
		return
	}
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.SubmitAnswer(c.Request.Context(), uid, c.Param("runId"), in)
	})
}

func (h *OzonHandler) confirmCopy(c *gin.Context) {
	in, ok := bindBody[ozon.ConfirmCopyInput](c)
	if !ok {
		return
	}
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.ConfirmCopy(c.Request.Context(), uid, c.Param("runId"), in)
	})
}

func (h *OzonHandler) cancelRun(c *gin.Context) {
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.CancelRun(c.Request.Context(), uid, c.Param("runId"))
	})
}

func (h *OzonHandler) resumeRun(c *gin.Context) {
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.ResumeRun(c.Request.Context(), uid, c.Param("runId"))
	})
}

func (h *OzonHandler) recompose(c *gin.Context) {
	var body struct {
		Instruction string `json:"instruction"`
	}
	_ = c.ShouldBindJSON(&body)
	idem := strings.TrimSpace(c.GetHeader(middleware.HeaderIdempotencyKey))
	respondUserCall(c, http.StatusCreated, func(uid string) (any, error) {
		return h.svc.RecomposeHeroSection(c.Request.Context(), uid, c.Param("sectionId"), body.Instruction, idem)
	})
}

func (h *OzonHandler) repaint(c *gin.Context) {
	in, ok := bindBody[struct {
		Instruction string `json:"instruction"`
	}](c)
	if !ok {
		return
	}
	idem := strings.TrimSpace(c.GetHeader(middleware.HeaderIdempotencyKey))
	respondUserCall(c, http.StatusCreated, func(uid string) (any, error) {
		return h.svc.RepaintSection(c.Request.Context(), uid, c.Param("sectionId"), in.Instruction, idem)
	})
}

func (h *OzonHandler) replay(c *gin.Context) {
	idem := strings.TrimSpace(c.GetHeader(middleware.HeaderIdempotencyKey))
	respondUserCall(c, http.StatusCreated, func(uid string) (any, error) {
		return h.svc.ReplaySection(c.Request.Context(), uid, c.Param("sectionId"), idem)
	})
}

func (h *OzonHandler) activateVersion(c *gin.Context) {
	respondUserCall(c, http.StatusOK, func(uid string) (any, error) {
		return h.svc.ActivateSectionVersion(c.Request.Context(), uid, c.Param("sectionId"), c.Param("assetId"))
	})
}

func (h *OzonHandler) streamRunEvents(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}
	snapshot, ch, cancel, err := h.svc.SubscribeRunEvents(c.Request.Context(), userID, c.Param("id"), c.Param("runId"))
	if err != nil {
		response.Error(c, err)
		return
	}
	defer cancel()

	w := c.Writer
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	writeSSEFrame(w, "snapshot", snapshot)
	if snapshot.Status == domain.RunStatusCompleted || snapshot.Status == domain.RunStatusPartial ||
		snapshot.Status == domain.RunStatusFailed || snapshot.Status == domain.RunStatusCanceled {
		return
	}

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-keepAlive.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			w.Flush()
		case ev := <-ch:
			writeSSEFrame(w, ev.Type, ev)
			if ev.Type == "run_completed" {
				return
			}
		}
	}
}

func writeSSEFrame(w gin.ResponseWriter, event string, payload any) {
	b, _ := json.Marshal(payload)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	w.Flush()
}
