package ozon

import (
	"context"
	"fmt"
	"net/http"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

func (s *Service) runPrepareAndPlanStage(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sources map[string]NormalizedImage,
) (paused bool, err error) {
	ozCtx := run.Checkpoint.Ozon
	if ozCtx == nil {
		return false, fmt.Errorf("missing ozon context")
	}
	if ozCtx.Analysis == nil {
		s.updateStage(ctx, run, "PREPARE")
		brief, err := s.invokeAnalysisLLM(ctx, &run.ID, proj, *ozCtx, sources)
		if err != nil {
			return false, err
		}
		ozCtx.Analysis = brief.OzonAnalysis
		_ = s.repo.UpdateProjectBrief(ctx, proj.ID, brief, "", false)
		_ = s.repo.UpdateRunState(ctx, *run)
	}

	s.updateStage(ctx, run, "PLAN")
	isTextless := IsOzonTextlessRequest("ru-RU", proj.UserDirection)
	plan, err := s.invokePlanLLM(ctx, run, proj, *ozCtx, sources, isTextless)
	if err != nil {
		return false, err
	}
	if ozCtx.Version >= 14 {
		s.runV14PlanRepairAndWarnings(ctx, run, proj, *ozCtx, sources, &plan, isTextless)
	}
	if err := validateAndFinalizePlan(&plan, proj, *ozCtx, isTextless); err != nil {
		return false, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}

	run.Checkpoint.Plan = &plan
	if len(plan.MissingFields) > 0 && len(run.Checkpoint.Answers) == 0 {
		run.Checkpoint.MissingFields = plan.MissingFields
		run.Status = domain.RunStatusWaitingInput
		run.Stage = "WAITING_INPUT"
		if err := s.repo.UpdateRunState(ctx, *run); err != nil {
			return false, err
		}
		s.broker.Publish(run.ID, RunEvent{Type: "run_waiting", RunID: run.ID, Status: string(run.Status), Stage: run.Stage})
		return true, nil
	}
	return false, s.repo.UpdateRunState(ctx, *run)
}

func (s *Service) invokePlanLLM(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	ozCtx OzonContext,
	sources map[string]NormalizedImage,
	isTextless bool,
) (planResponse, error) {
	imgs := collectSourceProviderImages(ozCtx.SourceAssetIDs, sources)
	sys := formatPlanSystemPrompt(run.FrozenRules.Planning, proj.HeroCount, proj.DetailCount)
	userPayload := mustJSON(buildPlanInputPayload(run, proj, ozCtx, isTextless))
	var parsed planResponse
	_, err := s.gateway.ExecuteText(ctx, &run.ID, "PLAN", provider.TextRequest{
		SystemPrompt: sys, UserPrompt: userPayload, Images: imgs,
		SchemaJSON: planJSONSchema(), SchemaName: "ozon_plan",
	}, &parsed, func() error {
		return reconcileAndCheckPlanCounts(&parsed, proj.HeroCount, proj.DetailCount)
	})
	return parsed, err
}

func formatPlanSystemPrompt(planningRule string, heroCount, detailCount int) string {
	return fmt.Sprintf("%s\n本次总计 %d 张：HERO 恰好 %d 张商品卡图片、DETAIL 恰好 %d 张富文本详情图；sections 与 sectionSlots 一一对应。",
		planningRule, heroCount+detailCount, heroCount, detailCount)
}

func validateAndFinalizePlan(plan *planResponse, proj *ProjectRow, ozCtx OzonContext, isTextless bool) error {
	if err := reconcileAndCheckPlanCounts(plan, proj.HeroCount, proj.DetailCount); err != nil {
		return err
	}
	for i := range plan.Sections {
		if err := finalizePlanSection(i, &plan.Sections[i], i == 0 && proj.HeroCount > 0, ozCtx, isTextless); err != nil {
			return err
		}
	}
	return nil
}

func finalizePlanSection(idx int, sec *planSection, isHero bool, ozCtx OzonContext, isTextless bool) error {
	secTextless := isTextless || sec.TextlessScene
	if ozCtx.Product.Composition != nil {
		if err := finalizeCompPlanSection(idx, sec, isHero, ozCtx, secTextless); err != nil {
			return err
		}
	} else {
		sec.ReferenceAssetIDs = resolveNonCompRefs(ozCtx, sec)
		if secTextless {
			sec.Copy = ""
		}
	}
	if secTextless {
		return nil
	}
	return AssertOzonQuantityCopy(sec.Copy, ozCtx.Quantity, ozCtx.Product.Composition, displayMemberIDs(sec.Display), sec.QuantityCopyBindings)
}

func finalizeCompPlanSection(idx int, sec *planSection, isHero bool, ozCtx OzonContext, secTextless bool) error {
	if sec.Display == nil {
		return fmt.Errorf("套装第 %d 张图缺少 display 规格", idx+1)
	}
	disp, err := NormalizeAndValidateOzonDisplay(*sec.Display, ozCtx.Product, isHero, ozCtx.Version)
	if err != nil {
		return err
	}
	sec.Display = &disp
	refIDs, err := CompositionReferenceIDs(ozCtx, disp, sec.ReferenceAssetIDs)
	if err != nil {
		return err
	}
	sec.ReferenceAssetIDs = refIDs
	if secTextless {
		sec.Copy, sec.QuantityCopyBindings = "", nil
		return nil
	}
	sec.Copy, sec.QuantityCopyBindings = NormalizeOzonPlanQuantityLabels(sec.Copy, sec.QuantityCopyBindings, *ozCtx.Product.Composition, "ru-RU")
	return nil
}

func resolveNonCompRefs(ozCtx OzonContext, sec *planSection) []string {
	refIDs, err := OzonPixelReferences(ozCtx, sec.ReferenceAssetIDs, sec.VariantOverview)
	if err != nil {
		return []string{ozCtx.AnchorAssetID}
	}
	return refIDs
}

func (s *Service) updateStage(ctx context.Context, run *RunRow, stage string) {
	run.Stage = stage
	_ = s.repo.UpdateRunState(ctx, *run)
	s.broker.Publish(run.ID, RunEvent{Type: "stage_changed", RunID: run.ID, Status: string(run.Status), Stage: stage})
}
