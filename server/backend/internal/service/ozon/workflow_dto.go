package ozon

import (
	"context"
	"net/http"
	"time"

	"e-commercial-box/server/backend/internal/domain"
)

// ActiveRun identifies work to resume observing after restart or on another device.
type ActiveRun struct {
	ProjectID       string           `json:"projectId"`
	RunID           string           `json:"runId"`
	RunType         domain.RunType   `json:"runType"`
	TargetSectionID *string          `json:"targetSectionId,omitempty"`
	Status          domain.RunStatus `json:"status"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

func (s *Service) ActiveRuns(ctx context.Context, userID string) ([]ActiveRun, error) {
	return s.repo.ActiveRuns(ctx, userID)
}

// LookupRun reconciles a lost submission response, including already settled runs.
func (s *Service) LookupRun(ctx context.Context, userID, key string) (*RunDTO, error) {
	if key == "" {
		return nil, domain.NewError(domain.CodeMissingIdempotencyKey, http.StatusBadRequest, "Idempotency-Key is required")
	}
	run, err := s.repo.GetRunByIdempotencyKey(ctx, userID, key)
	if err != nil || run == nil {
		return nil, err
	}
	project, err := s.repo.GetProject(ctx, userID, run.ProjectID)
	if err != nil || project == nil {
		return nil, err
	}
	dto := s.toRunDTO(ctx, *run)
	return &dto, nil
}

// GetRun returns sanitized run status, per-image progress, and optional presigned download URLs.
func (s *Service) GetRun(ctx context.Context, userID, projectID, runID string) (RunDTO, error) {
	run, err := s.repo.GetRunByID(ctx, userID, runID)
	if err != nil {
		return RunDTO{}, err
	}
	if run == nil || (projectID != "" && run.ProjectID != projectID) {
		return RunDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "run not found")
	}
	return s.toRunDTO(ctx, *run), nil
}

// SubscribeRunEvents subscribes to sanitized SSE events for a run owned by userID.
func (s *Service) SubscribeRunEvents(ctx context.Context, userID, projectID, runID string) (RunDTO, <-chan RunEvent, func(), error) {
	dto, err := s.GetRun(ctx, userID, projectID, runID)
	if err != nil {
		return RunDTO{}, nil, nil, err
	}
	ch, cancel := s.broker.Subscribe(runID)
	return dto, ch, cancel, nil
}

func (s *Service) toRunDTO(ctx context.Context, run RunRow) RunDTO {
	imgs := make([]SectionProgressDTO, 0, len(run.Checkpoint.Images))
	for _, im := range run.Checkpoint.Images {
		imgs = append(imgs, s.toSectionProgressDTO(ctx, run.UserID, im))
	}
	var secs []SectionDTO
	if run.Status == domain.RunStatusWaitingPrompts {
		secs = s.loadWaitingSectionsDTO(ctx, run.ProjectID)
	}
	var queuePos int
	if run.Status == domain.RunStatusPending && run.LeaseToken == nil {
		if pos, err := s.repo.GetQueuePosition(ctx, run); err == nil {
			queuePos = pos
		}
	}
	return RunDTO{
		ID: run.ID, ProjectID: run.ProjectID, RunType: run.RunType, TargetSectionID: run.TargetSectionID,
		Status: run.Status, Stage: run.Stage, QueuePosition: queuePos,
		ReservedQuota: run.ReservedQuota, DeductedQuota: run.DeductedQuota,
		ErrorCode: run.ErrorCode, ErrorMessage: run.ErrorMessage,
		MissingFields: run.Checkpoint.MissingFields, ContentWarnings: run.Checkpoint.ContentWarnings,
		Sections: secs, Images: imgs,
		CreatedAt: run.CreatedAt, UpdatedAt: run.UpdatedAt,
	}
}

func (s *Service) toSectionProgressDTO(ctx context.Context, userID string, im SectionImageProgress) SectionProgressDTO {
	item := SectionProgressDTO{
		SectionID: im.SectionID, OrderIndex: im.OrderIndex, Kind: im.Kind, ImageRole: im.ImageRole,
		Title: im.Title, State: im.State, AssetID: im.AssetID,
		Width: im.Width, Height: im.Height, RatioValid: im.RatioValid,
		Error: im.Error, NoCharge: im.NoCharge,
	}
	if im.AssetID != nil {
		if asset, err := s.repo.GetAssetByID(ctx, userID, *im.AssetID); err == nil && asset != nil && s.nowFn().UTC().Before(asset.ExpiresAt) {
			if u, err := s.storage.PresignedGetObject(ctx, asset.ObjectKey, 15*time.Minute); err == nil {
				item.DownloadURL = u
			}
		}
	}
	return item
}

func (s *Service) loadWaitingSectionsDTO(ctx context.Context, projectID string) []SectionDTO {
	rows, _ := s.repo.ListProjectSections(ctx, projectID)
	secs := make([]SectionDTO, 0, len(rows))
	for _, r := range rows {
		secs = append(secs, SectionDTO{
			ID: r.ID, OrderIndex: r.OrderIndex, Kind: r.Kind, ImageRole: r.ImageRole, ShotRole: r.ShotRole,
			Title: r.Title, Objective: r.Objective, BuyerQuestion: r.BuyerQuestion,
			EditableCopy: r.EditableCopy, UserOverrideNote: r.UserOverrideNote,
			ReferenceAssetIDs: r.ReferenceAssetIDs, DisplaySpec: r.DisplaySpec,
		})
	}
	return secs
}
