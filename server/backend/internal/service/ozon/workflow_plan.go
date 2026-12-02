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
	plan, err := s.invokePlanLLM(ctx, run, proj, *ozCtx, sources)
	if err != nil {
		return false, err
	}
	if err := validateAndReconcilePlan(&plan, proj.HeroCount, proj.DetailCount, *ozCtx); err != nil {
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
) (planResponse, error) {
	imgs := make([]provider.ImageInput, 0, len(ozCtx.SourceAssetIDs))
	for _, id := range ozCtx.SourceAssetIDs {
		imgs = append(imgs, provider.ImageInput{Bytes: sources[id].Bytes, MimeType: "image/png"})
	}
	slots := make([]map[string]any, 0, proj.HeroCount+proj.DetailCount)
	for i := 0; i < proj.HeroCount+proj.DetailCount; i++ {
		kind := "HERO"
		if i >= proj.HeroCount {
			kind = "DETAIL"
		}
		slots = append(slots, map[string]any{
			"sectionIndex": i, "kind": kind, "imageRole": string(OzonImageRole(i, proj.HeroCount)),
		})
	}
	sys := fmt.Sprintf("%s\n本次总计 %d 张：HERO 恰好 %d 张商品卡图片、DETAIL 恰好 %d 张富文本详情图；sections 与 sectionSlots 一一对应。",
		run.FrozenRules.Planning, proj.HeroCount+proj.DetailCount, proj.HeroCount, proj.DetailCount)
	userPayload := mustJSON(map[string]any{
		"productName": proj.OzonProduct.Title, "description": proj.OzonProduct.Attributes,
		"platform": "ozon", "language": "ru-RU", "userInstruction": proj.UserDirection,
		"answers": run.Checkpoint.Answers, "requestedHeroCount": proj.HeroCount,
		"requestedDetailCount": proj.DetailCount, "sectionSlots": slots,
		"ozon": map[string]any{
			"product": ozCtx.Product, "quantity": ozCtx.Quantity,
			"analysis": ozCtx.Analysis, "history": ozCtx.History, "variationId": ozCtx.VariationID,
		},
	})
	var parsed planResponse
	_, err := s.gateway.ExecuteText(ctx, &run.ID, "PLAN", provider.TextRequest{
		SystemPrompt: sys, UserPrompt: userPayload, Images: imgs,
		SchemaJSON: planJSONSchema(), SchemaName: "ozon_plan",
	}, &parsed, func() error {
		return validateAndReconcilePlan(&parsed, proj.HeroCount, proj.DetailCount, ozCtx)
	})
	return parsed, err
}

func validateAndReconcilePlan(plan *planResponse, heroCount, detailCount int, ozCtx OzonContext) error {
	reconcilePlanSlots(plan, heroCount, detailCount)
	if len(plan.Sections) != heroCount+detailCount {
		return fmt.Errorf("规划图片张数(%d)与请求张数(%d)不匹配", len(plan.Sections), heroCount+detailCount)
	}
	hasComp := ozCtx.Product.Composition != nil
	for i := range plan.Sections {
		sec := &plan.Sections[i]
		if hasComp {
			if sec.Display == nil {
				return fmt.Errorf("套装第 %d 张图缺少 display 规格", i+1)
			}
			if err := ValidateOzonDisplay(*sec.Display, ozCtx.Product, i == 0 && heroCount > 0); err != nil {
				return err
			}
			refIDs, err := CompositionReferenceIDs(ozCtx, *sec.Display, sec.ReferenceAssetIDs)
			if err != nil {
				return err
			}
			sec.ReferenceAssetIDs = refIDs
			sec.Copy, sec.QuantityCopyBindings = NormalizeOzonPlanPieceLabels(sec.Copy, sec.QuantityCopyBindings, *ozCtx.Product.Composition)
		} else {
			refIDs, err := OzonPixelReferences(ozCtx, sec.ReferenceAssetIDs, sec.VariantOverview)
			if err != nil {
				sec.ReferenceAssetIDs = []string{ozCtx.AnchorAssetID}
			} else {
				sec.ReferenceAssetIDs = refIDs
			}
		}
		var memberIDs []string
		if sec.Display != nil {
			for _, m := range sec.Display.Members {
				memberIDs = append(memberIDs, m.MemberID)
			}
		}
		if err := AssertOzonQuantityCopy(sec.Copy, ozCtx.Quantity, ozCtx.Product.Composition, memberIDs, sec.QuantityCopyBindings); err != nil {
			return err
		}
	}
	return nil
}

func reconcilePlanSlots(plan *planResponse, heroCount, detailCount int) {
	var heroes, details []planSection
	for _, s := range plan.Sections {
		if s.Kind == "HERO" {
			heroes = append(heroes, s)
		} else {
			details = append(details, s)
		}
	}
	if len(heroes) < heroCount || len(details) < detailCount {
		return
	}
	out := make([]planSection, 0, heroCount+detailCount)
	out = append(out, heroes[:heroCount]...)
	out = append(out, details[:detailCount]...)
	plan.Sections = out
}

func (s *Service) updateStage(ctx context.Context, run *RunRow, stage string) {
	run.Stage = stage
	_ = s.repo.UpdateRunState(ctx, *run)
	s.broker.Publish(run.ID, RunEvent{Type: "stage_changed", RunID: run.ID, Status: string(run.Status), Stage: stage})
}
