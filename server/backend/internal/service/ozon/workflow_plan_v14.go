package ozon

import (
	"context"
	"fmt"

	"e-commercial-box/server/backend/internal/provider"
)

func buildPlanInputPayload(run *RunRow, proj *ProjectRow, ozCtx OzonContext, isTextless bool) map[string]any {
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
	return map[string]any{
		"productName": proj.OzonProduct.Title, "description": proj.OzonProduct.Attributes,
		"platform": "ozon", "language": "ru-RU", "textless": isTextless,
		"userInstruction": proj.UserDirection, "answers": run.Checkpoint.Answers,
		"requestedHeroCount": proj.HeroCount, "requestedDetailCount": proj.DetailCount,
		"sectionSlots": slots,
		"ozon": map[string]any{
			"product": ozCtx.Product, "quantity": ozCtx.Quantity,
			"analysis": ozCtx.Analysis, "history": ozCtx.History, "variationId": ozCtx.VariationID,
		},
	}
}

func (s *Service) runV14PlanRepairAndWarnings(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	ozCtx OzonContext,
	sources map[string]NormalizedImage,
	plan *planResponse,
	isTextless bool,
) {
	v14Check := ValidateOzonV14Plan(*plan, ozCtx.Analysis, proj.HeroCount, proj.DetailCount, "ru-RU", proj.UserDirection)
	combined := append(v14Check.Issues, collectV14PlanQuantityIssues(*plan, proj.HeroCount, ozCtx, isTextless)...)
	if len(combined) > 0 && !run.Checkpoint.PlanRepairAttempted {
		run.Checkpoint.PlanRepairAttempted = true
		imgs := collectSourceProviderImages(ozCtx.SourceAssetIDs, sources)
		sys := formatPlanSystemPrompt(run.FrozenRules.Planning, proj.HeroCount, proj.DetailCount)
		repairPayload := mustJSON(map[string]any{
			"task":             "Fix all v14 plan validation issues below while keeping all verified product facts and exact sectionSlots count.",
			"validationIssues": combined,
			"currentPlan":      *plan,
			"context":          buildPlanInputPayload(run, proj, ozCtx, isTextless),
		})
		var repaired planResponse
		if _, err := s.gateway.ExecuteText(ctx, &run.ID, "PLAN_REPAIR", provider.TextRequest{
			SystemPrompt: sys, UserPrompt: repairPayload, Images: imgs,
			SchemaJSON: planJSONSchema(), SchemaName: "ozon_plan",
		}, &repaired, func() error {
			return reconcileAndCheckPlanCounts(&repaired, proj.HeroCount, proj.DetailCount)
		}); err == nil {
			*plan = repaired
			v14Check = ValidateOzonV14Plan(*plan, ozCtx.Analysis, proj.HeroCount, proj.DetailCount, "ru-RU", proj.UserDirection)
		}
	}
	if len(v14Check.Issues) > 0 {
		run.Checkpoint.ContentWarnings = mergeUniqueStrings(run.Checkpoint.ContentWarnings, v14Check.Issues)
	}
}

func collectV14PlanQuantityIssues(plan planResponse, heroCount int, ozCtx OzonContext, isTextless bool) []string {
	if isTextless {
		return nil
	}
	var issues []string
	for i, sec := range plan.Sections {
		if sec.TextlessScene {
			continue
		}
		if msg := checkPlanSectionQuantity(i, sec, i == 0 && heroCount > 0, ozCtx); msg != "" {
			issues = append(issues, msg)
		}
	}
	return issues
}

func checkPlanSectionQuantity(idx int, sec planSection, isHero bool, ozCtx OzonContext) string {
	testCopy, testBindings := sec.Copy, sec.QuantityCopyBindings
	var memberIDs []string
	if ozCtx.Product.Composition != nil && sec.Display != nil {
		disp, err := NormalizeAndValidateOzonDisplay(*sec.Display, ozCtx.Product, isHero, ozCtx.Version)
		if err != nil {
			return fmt.Sprintf("第 %d 张（%s）display 不符合规范：%s", idx+1, sec.Title, err.Error())
		}
		memberIDs = displayMemberIDs(&disp)
		testCopy, testBindings = NormalizeOzonPlanQuantityLabels(testCopy, testBindings, *ozCtx.Product.Composition, "ru-RU")
	}
	if err := AssertOzonQuantityCopy(testCopy, ozCtx.Quantity, ozCtx.Product.Composition, memberIDs, testBindings); err != nil {
		return fmt.Sprintf("第 %d 张（%s）数量/单位文案或 quantityCopyBindings 不符合规范：%s。仅可将真实出现在 copy 中的带单位成员数量（如 6 шт.，禁用 ×N）填入 quantityCopyBindings；无数量文案则设 quantityCopyBindings=[]。", idx+1, sec.Title, err.Error())
	}
	return ""
}

func displayMemberIDs(disp *OzonDisplay) []string {
	if disp == nil {
		return nil
	}
	out := make([]string, 0, len(disp.Members))
	for _, m := range disp.Members {
		out = append(out, m.MemberID)
	}
	return out
}

func reconcileAndCheckPlanCounts(plan *planResponse, heroCount, detailCount int) error {
	reconcilePlanSlots(plan, heroCount, detailCount)
	if len(plan.Sections) != heroCount+detailCount {
		return fmt.Errorf("规划图片张数(%d)与请求张数(%d)不匹配", len(plan.Sections), heroCount+detailCount)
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

func collectSourceProviderImages(ids []string, sources map[string]NormalizedImage) []provider.ImageInput {
	imgs := make([]provider.ImageInput, 0, len(ids))
	for _, id := range ids {
		imgs = append(imgs, provider.ImageInput{Bytes: sources[id].Bytes, MimeType: "image/png"})
	}
	return imgs
}

func mergeUniqueStrings(existing, extra []string) []string {
	seen := make(map[string]bool, len(existing)+len(extra))
	var out []string
	for _, list := range [][]string{existing, extra} {
		for _, item := range list {
			if item != "" && !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
	}
	return out
}
