package ozon

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
)

// StartRun creates a generation run, freezes rules & history, reserves quota, and launches execution.
func (s *Service) StartRun(ctx context.Context, userID, projectID, idempotencyKey string) (RunDTO, error) {
	if strings.TrimSpace(idempotencyKey) == "" {
		return RunDTO{}, domain.NewError(domain.CodeMissingIdempotencyKey, http.StatusBadRequest, "Idempotency-Key is required")
	}
	if existing, err := s.repo.GetRunByIdempotencyKey(ctx, userID, idempotencyKey); err != nil {
		return RunDTO{}, err
	} else if existing != nil {
		return s.toRunDTO(ctx, *existing), nil
	}
	p, err := s.requireEditableProject(ctx, userID, projectID)
	if err != nil {
		return RunDTO{}, err
	}
	if active, err := s.repo.HasActiveCreateRun(ctx, p.ID); err != nil {
		return RunDTO{}, err
	} else if active {
		return RunDTO{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "project already has an active run")
	}
	if err := s.ensureUserActiveRunQuota(ctx, userID); err != nil {
		return RunDTO{}, err
	}

	required := p.HeroCount + p.DetailCount
	runID := uuid.NewString()
	if err := s.ledger.Reserve(ctx, userID, runID, int64(required), "reserve:"+runID); err != nil {
		return RunDTO{}, err
	}
	run, err := s.initCreateRun(ctx, p, runID, idempotencyKey, required)
	if err != nil {
		_ = s.ledger.Release(ctx, userID, runID, int64(required), "release_init:"+runID, "任务初始化失败释放额度")
		return RunDTO{}, err
	}
	s.enqueueWake()
	return s.toRunDTO(ctx, run), nil
}

func (s *Service) ensureUserActiveRunQuota(ctx context.Context, userID string) error {
	limit := normalizeQueueConfig(s.queueCfg).MaxActiveRunsPerUser
	cnt, err := s.repo.CountUserActiveRuns(ctx, userID)
	if err != nil {
		return err
	}
	if cnt >= limit {
		return domain.NewError(domain.CodeConflict, http.StatusConflict, "当前排队与生成中的任务已达上限，请等待部分完成后再试")
	}
	return nil
}

func (s *Service) initCreateRun(ctx context.Context, p *ProjectRow, runID, idemKey string, required int) (RunRow, error) {
	templates, err := s.repo.LoadPromptTemplates(ctx)
	if err != nil {
		return RunRow{}, err
	}
	rules := CompileOzonRules(templates, p.OzonProduct.Composition != nil)
	history, err := s.repo.FindRecentCompleteStoryboards(ctx, p.UserID, p.IdentityHash, 5)
	if err != nil {
		return RunRow{}, err
	}
	assets, err := s.repo.ListProjectAssets(ctx, p.ID)
	if err != nil {
		return RunRow{}, err
	}
	ozCtx, err := buildInitialOzonContext(p, assets, &rules, history)
	if err != nil {
		return RunRow{}, err
	}
	now := s.nowFn().UTC()
	run := RunRow{
		ID: runID, ProjectID: p.ID, UserID: p.UserID, IdempotencyKey: idemKey,
		RunType: domain.RunTypeCreate, Priority: RunPriorityNormal,
		Status: domain.RunStatusPending, Stage: "QUEUED",
		RuleVersion: OzonRuleVersion, FrozenRules: rules, ReservedQuota: required,
		Checkpoint: RunCheckpoint{WorkflowVersion: 4, Ozon: &ozCtx},
		CreatedAt:  now, UpdatedAt: now,
	}
	if err := s.repo.CreateRun(ctx, run); err != nil {
		return RunRow{}, err
	}
	return run, nil
}

func buildInitialOzonContext(p *ProjectRow, assets []AssetRow, rules *OzonRuleSnapshot, history []HistoryStoryboard) (OzonContext, error) {
	orderedIDs := collectOrderedSourceIDs(assets)
	if len(orderedIDs) == 0 {
		return OzonContext{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "please upload at least one source image")
	}
	ctx := OzonContext{
		Version: OzonRuleVersion, Product: p.OzonProduct, AnchorAssetID: orderedIDs[0],
		IdentityHash: p.IdentityHash, VariationID: uuid.NewString(), SourceAssetIDs: orderedIDs,
		Quantity: ResolveSaleQuantity(p.OzonProduct), ReferenceOverrides: p.OzonReferences,
		Rules: rules, History: history,
	}
	if p.BriefCache != nil && p.BriefCache.OzonAnalysis != nil {
		if validated, err := ValidateOzonAnalysis(*p.BriefCache.OzonAnalysis, ctx); err == nil {
			ctx.Analysis = &validated
		}
	}
	return ctx, nil
}

func collectOrderedSourceIDs(assets []AssetRow) []string {
	var orderedIDs []string
	for _, a := range assets {
		if a.Kind == string(domain.AssetKindSourceMain) {
			orderedIDs = append(orderedIDs, a.ID)
		}
	}
	for _, a := range assets {
		if a.Kind == string(domain.AssetKindSourceRef) {
			orderedIDs = append(orderedIDs, a.ID)
		}
	}
	return orderedIDs
}
