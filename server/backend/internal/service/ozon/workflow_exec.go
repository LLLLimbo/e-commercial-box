package ozon

import (
	"context"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
)

const (
	runLeaseTTL       = 60 * time.Second
	runHeartbeatEvery = 15 * time.Second
)

func (s *Service) executeRun(runID string) {
	ctx := context.Background()
	leaseTok := uuid.NewString()
	ok, err := s.repo.ClaimLease(ctx, runID, leaseTok, s.nowFn().UTC().Add(runLeaseTTL))
	if err != nil || !ok {
		return
	}
	run, err := s.loadRunInternal(ctx, runID)
	if err != nil || run == nil {
		_ = s.repo.ReleaseLease(ctx, runID, leaseTok)
		return
	}
	s.executeClaimedRun(run, leaseTok)
}

func (s *Service) executeClaimedRun(run *RunRow, leaseTok string) {
	ctx := context.Background()
	hbCtx, stopHB := context.WithCancel(ctx)
	defer func() {
		stopHB()
		_ = s.repo.ReleaseLease(ctx, run.ID, leaseTok)
	}()
	go s.runLeaseHeartbeat(hbCtx, run.ID, leaseTok)

	var secID string
	if run.TargetSectionID != nil {
		secID = *run.TargetSectionID
	}
	s.broker.Publish(run.ID, RunEvent{
		Type: "stage_changed", RunID: run.ID, Status: string(domain.RunStatusRunning),
		Stage: run.Stage, SectionID: secID,
	})

	proj, err := s.repo.GetProject(ctx, run.UserID, run.ProjectID)
	if err != nil || proj == nil {
		return
	}
	if err := s.hydrateRunRules(ctx, run, proj.OzonProduct.Composition != nil); err != nil {
		s.failRun(ctx, run, "PREPARE", err)
		return
	}
	assets, err := s.repo.ListProjectAssets(ctx, proj.ID)
	if err != nil {
		s.failRun(ctx, run, "PREPARE", err)
		return
	}
	sources, _, _, err := s.loadAndNormalizeSources(ctx, assets)
	if err != nil {
		s.failRun(ctx, run, "PREPARE", err)
		return
	}

	switch run.RunType {
	case domain.RunTypeRepaint, domain.RunTypeReplay, domain.RunTypeRecompose:
		s.executeRefineRun(ctx, run, proj, sources)
	default:
		if paused := s.advanceWorkflowStages(ctx, run, proj, sources); paused {
			return
		}
		s.finalizeRunState(ctx, run)
	}
}

func (s *Service) hydrateRunRules(ctx context.Context, run *RunRow, hasComposition bool) error {
	templates, err := s.repo.LoadPromptTemplates(ctx)
	if err != nil {
		return err
	}
	rules := CompileOzonRules(templates, hasComposition)
	run.FrozenRules = rules
	if run.Checkpoint.Ozon != nil {
		run.Checkpoint.Ozon.Rules = &rules
	}
	return nil
}

func (s *Service) advanceWorkflowStages(ctx context.Context, run *RunRow, proj *ProjectRow, sources map[string]NormalizedImage) bool {
	if run.Checkpoint.Plan == nil {
		paused, err := s.runPrepareAndPlanStage(ctx, run, proj, sources)
		if err != nil {
			s.failRun(ctx, run, "PLAN", err)
			return true
		}
		if paused {
			return true
		}
	}
	if run.Checkpoint.ArtDirection == nil || len(run.Checkpoint.Images) == 0 {
		paused, err := s.runDirectionStage(ctx, run, proj, sources)
		if err != nil {
			s.failRun(ctx, run, "ART_DIRECTION", err)
			return true
		}
		if paused {
			return true
		}
	}
	if proj.AdvancedMode && !run.Checkpoint.PromptsApproved {
		run.Status = domain.RunStatusWaitingPrompts
		run.Stage = "WAITING_PROMPTS"
		_ = s.repo.UpdateRunState(ctx, *run)
		s.broker.Publish(run.ID, RunEvent{Type: "run_waiting", RunID: run.ID, Status: string(run.Status), Stage: run.Stage})
		return true
	}
	s.runGenerateStage(ctx, run, proj, sources)
	return false
}

func (s *Service) finalizeRunState(ctx context.Context, run *RunRow) {
	latest, _ := s.loadRunInternal(ctx, run.ID)
	if latest != nil && latest.Status == domain.RunStatusCanceled {
		return
	}
	run.Status, run.Stage = computeFinalRunStatus(run.Checkpoint.Images)
	_ = s.repo.UpdateRunState(ctx, *run)
	s.broker.Publish(run.ID, RunEvent{Type: "run_completed", RunID: run.ID, Status: string(run.Status), Stage: run.Stage})
}

func computeFinalRunStatus(images []SectionImageProgress) (domain.RunStatus, string) {
	total := len(images)
	succeeded, uncertain := 0, 0
	for _, im := range images {
		if im.AssetID != nil {
			succeeded++
		} else if im.State == "uncertain" {
			uncertain++
		}
	}
	switch {
	case total > 0 && succeeded == total:
		return domain.RunStatusCompleted, "COMPLETED"
	case succeeded > 0 || uncertain > 0:
		return domain.RunStatusPartial, "PARTIAL"
	default:
		return domain.RunStatusFailed, "FAILED"
	}
}
