package ozon

import (
	"context"
	"net/http"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
)

// SubmitAnswer resolves WAITING_INPUT and resumes planning.
func (s *Service) SubmitAnswer(ctx context.Context, userID, runID string, in AnswerInput) (RunDTO, error) {
	run, err := s.repo.GetRunByID(ctx, userID, runID)
	if err != nil || run == nil {
		return RunDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "run not found")
	}
	if run.Status != domain.RunStatusWaitingInput {
		return RunDTO{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "run is not waiting for input")
	}
	ans := strings.TrimSpace(in.Answer)
	if in.Skip {
		ans = "按现有信息继续；缺失字段不得推断。"
	} else if ans == "" {
		return RunDTO{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "answer or skip=true is required")
	}
	run.Checkpoint.Answers = append(run.Checkpoint.Answers, ans)
	run.Checkpoint.MissingFields = nil
	run.Checkpoint.Plan = nil
	run.Checkpoint.ArtDirection = nil
	run.Status = domain.RunStatusPending
	run.Stage = "PLAN"
	if err := s.repo.UpdateRunState(ctx, *run); err != nil {
		return RunDTO{}, err
	}
	go s.executeRun(run.ID)
	return s.toRunDTO(ctx, *run), nil
}

// ConfirmCopy saves sanitized editable Russian copy & override notes in advanced mode, rebuilds server prompts, and starts GENERATE.
func (s *Service) ConfirmCopy(ctx context.Context, userID, runID string, in ConfirmCopyInput) (RunDTO, error) {
	run, err := s.repo.GetRunByID(ctx, userID, runID)
	if err != nil || run == nil {
		return RunDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "run not found")
	}
	if run.Status != domain.RunStatusWaitingPrompts {
		return RunDTO{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "run is not waiting for copy confirmation")
	}
	if err := s.applyConfirmedCopy(ctx, run, in.Pages); err != nil {
		return RunDTO{}, err
	}
	run.Checkpoint.PromptsApproved = true
	run.Status = domain.RunStatusPending
	run.Stage = "GENERATE"
	if err := s.repo.UpdateRunState(ctx, *run); err != nil {
		return RunDTO{}, err
	}
	go s.executeRun(run.ID)
	return s.toRunDTO(ctx, *run), nil
}

// CancelRun cancels a run and releases un-dispatched frozen quota.
func (s *Service) CancelRun(ctx context.Context, userID, runID string) (RunDTO, error) {
	run, err := s.repo.GetRunByID(ctx, userID, runID)
	if err != nil || run == nil {
		return RunDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "run not found")
	}
	if run.Status == domain.RunStatusCompleted || run.Status == domain.RunStatusCanceled {
		return s.toRunDTO(ctx, *run), nil
	}
	run.Status = domain.RunStatusCanceled
	run.Stage = "CANCELED"
	s.releaseRemainingNonUncertainQuota(ctx, run)
	if err := s.repo.UpdateRunState(ctx, *run); err != nil {
		return RunDTO{}, err
	}
	s.broker.Publish(run.ID, RunEvent{Type: "run_completed", RunID: run.ID, Status: string(run.Status), Stage: run.Stage})
	return s.toRunDTO(ctx, *run), nil
}

// ResumeRun resumes an interrupted/partial/failed run (querying uncertain tasks without re-submitting POST).
func (s *Service) ResumeRun(ctx context.Context, userID, runID string) (RunDTO, error) {
	run, err := s.repo.GetRunByID(ctx, userID, runID)
	if err != nil || run == nil {
		return RunDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "run not found")
	}
	if run.Status == domain.RunStatusCompleted || run.Status == domain.RunStatusWaitingInput || run.Status == domain.RunStatusWaitingPrompts {
		return s.toRunDTO(ctx, *run), nil
	}
	run.Status = domain.RunStatusPending
	run.ErrorCode = ""
	run.ErrorMessage = ""
	if err := s.repo.UpdateRunState(ctx, *run); err != nil {
		return RunDTO{}, err
	}
	go s.executeRun(run.ID)
	return s.toRunDTO(ctx, *run), nil
}
