package ozon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
	"e-commercial-box/server/backend/internal/service/router"
)

const DefaultReconcileInterval = 30 * time.Second

// StartReconciler launches the 30-second Lease Reconciler background loop until ctx is canceled.
func (s *Service) StartReconciler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultReconcileInterval
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = s.ReconcileOnce(ctx)
			}
		}
	}()
}

// ReconcileOnce scans expired PENDING/RUNNING runs, polls uncertain upstream tasks, and reconciles frozen quota.
func (s *Service) ReconcileOnce(ctx context.Context) (int, error) {
	staleRuns, err := s.repo.ListExpiredLeases(ctx, s.nowFn().UTC())
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range staleRuns {
		s.reconcileStaleRun(ctx, &staleRuns[i])
		count++
	}
	return count, nil
}

func (s *Service) reconcileStaleRun(ctx context.Context, run *RunRow) {
	proj, _ := s.repo.GetProject(ctx, run.UserID, run.ProjectID)
	for idx := range run.Checkpoint.Images {
		im := &run.Checkpoint.Images[idx]
		if im.AssetID != nil || im.QuotaCommitted || im.QuotaReleased {
			continue
		}
		if im.UpstreamTask != nil && im.UpstreamTask.ID != "" && proj != nil {
			s.reconcileUncertainSlot(ctx, run, proj, idx)
			continue
		}
		s.releaseSlotOnReconcile(ctx, run, im)
	}
	s.releaseRemainingNonUncertainQuota(ctx, run)
	run.LeaseToken = nil
	run.LeaseUntil = nil
	run.Status = summarizeReconciledStatus(run)
	run.Stage = "RECONCILED"
	_ = s.repo.UpdateRunState(ctx, *run)
}

func (s *Service) reconcileUncertainSlot(ctx context.Context, run *RunRow, proj *ProjectRow, idx int) {
	im := &run.Checkpoint.Images[idx]
	sec, _ := s.repo.GetSection(ctx, run.UserID, im.SectionID)
	resp, _, err := s.gateway.ExecuteImage(ctx, &run.ID, "RECONCILE", im.ProviderID, provider.ImageRequest{
		AspectRatio:  "3:4",
		UpstreamTask: im.UpstreamTask,
	})
	if err == nil && sec != nil {
		asset, _, saveErr := s.persistGeneratedBytesAndCommit(ctx, run.UserID, proj, sec, &run.ID, resp)
		if saveErr == nil {
			im.State = "generated"
			im.AssetID = &asset.ID
			im.Width = asset.Width
			im.Height = asset.Height
			im.RatioValid = asset.RatioValid
			im.QuotaCommitted = true
			im.Error = ""
			run.DeductedQuota++
			return
		}
	}
	var unc *router.UncertainResultError
	if errors.As(err, &unc) || provider.IsUncertainTimeout(err) {
		im.State = "uncertain"
		return
	}
	s.releaseSlotOnReconcile(ctx, run, im)
}

func (s *Service) releaseSlotOnReconcile(ctx context.Context, run *RunRow, im *SectionImageProgress) {
	relKey := fmt.Sprintf("reconcile:release:%s:%s", run.ID, im.SectionID)
	if err := s.ledger.Release(ctx, run.UserID, run.ID, 1, relKey, "租约过期巡检释放额度"); err == nil {
		im.QuotaReleased = true
		im.NoCharge = true
		im.State = "failed"
		run.Checkpoint.ReleasedTotal++
	}
}

func summarizeReconciledStatus(run *RunRow) domain.RunStatus {
	total := len(run.Checkpoint.Images)
	if total == 0 {
		return domain.RunStatusFailed
	}
	succeeded, uncertain := 0, 0
	for _, im := range run.Checkpoint.Images {
		if im.AssetID != nil {
			succeeded++
		} else if im.State == "uncertain" {
			uncertain++
		}
	}
	switch {
	case succeeded == total:
		return domain.RunStatusCompleted
	case succeeded > 0 || uncertain > 0:
		return domain.RunStatusInterrupted
	default:
		return domain.RunStatusFailed
	}
}
