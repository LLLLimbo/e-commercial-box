package ozon

import (
	"context"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
)

func (s *Service) failRun(ctx context.Context, run *RunRow, stage string, err error) {
	s.releaseRemainingNonUncertainQuota(ctx, run)
	run.Status = domain.RunStatusFailed
	run.Stage = stage
	run.ErrorCode = sanitizeErrCode(err)
	run.ErrorMessage = sanitizeErrMsg(err)
	_ = s.repo.UpdateRunState(ctx, *run)
	s.broker.Publish(run.ID, RunEvent{
		Type: "run_completed", RunID: run.ID, Status: string(run.Status), Stage: stage, Error: run.ErrorMessage, NoCharge: true,
	})
}

func (s *Service) runLeaseHeartbeat(ctx context.Context, runID, token string) {
	ticker := time.NewTicker(runHeartbeatEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = s.repo.RenewLease(context.Background(), runID, token, s.nowFn().UTC().Add(runLeaseTTL))
		}
	}
}

func (s *Service) loadRunInternal(ctx context.Context, runID string) (*RunRow, error) {
	row := s.repo.pool.QueryRow(ctx,
		`SELECT id, project_id, user_id, idempotency_key, run_type, target_section_id, priority, status, stage,
			rule_version, frozen_rules, checkpoint, reserved_quota, deducted_quota, lease_token, lease_until,
			COALESCE(error_code,''), COALESCE(error_message,''), created_at, updated_at
		 FROM generation_runs WHERE id = $1`,
		runID,
	)
	r, err := scanRun(row)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func sanitizeErrCode(err error) string {
	if appErr, ok := domain.AsAppError(err); ok {
		return appErr.Code
	}
	return domain.CodeInternalError
}

func sanitizeErrMsg(err error) string {
	if appErr, ok := domain.AsAppError(err); ok {
		return appErr.Message
	}
	if err == nil {
		return ""
	}
	return "生成阶段发生异常，未出图部分未扣费"
}

func (s *Service) releaseRemainingNonUncertainQuota(ctx context.Context, run *RunRow) {
	uncertainCnt := 0
	for _, im := range run.Checkpoint.Images {
		if im.AssetID == nil && im.State == "uncertain" && !im.QuotaReleased && !im.QuotaCommitted {
			uncertainCnt++
		}
	}
	remaining := run.ReservedQuota - run.DeductedQuota - run.Checkpoint.ReleasedTotal - uncertainCnt
	if remaining <= 0 {
		return
	}
	key := "release:run:" + run.ID + ":" + uuid.NewString()
	if err := s.ledger.Release(ctx, run.UserID, run.ID, int64(remaining), key, "任务终止释放未出图额度"); err == nil {
		run.Checkpoint.ReleasedTotal += remaining
	}
}
