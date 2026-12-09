package ozon

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

func (s *Service) runDirectionStage(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sources map[string]NormalizedImage,
) (bool, error) {
	s.updateStage(ctx, run, "ART_DIRECTION")
	ozCtx := run.Checkpoint.Ozon
	plan := run.Checkpoint.Plan
	expected := proj.HeroCount + proj.DetailCount
	isTextless := IsOzonTextlessRequest("ru-RU", proj.UserDirection)

	art, err := s.invokeDirectionLLM(ctx, run, proj, *ozCtx, *plan, sources, expected, isTextless)
	if err != nil {
		return false, err
	}
	if ozCtx.Version >= 14 {
		s.runV14DirectionRepair(ctx, run, proj, *ozCtx, *plan, sources, expected, isTextless, &art)
	}
	if err := validateDirectionQuantityCopy(art, *plan, *ozCtx, isTextless); err != nil {
		return false, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}
	run.Checkpoint.ArtDirection = &art

	progress, err := s.materializeAndPersistSections(ctx, run, proj, *ozCtx, *plan, art, sources, isTextless)
	if err != nil {
		return false, err
	}
	run.Checkpoint.Images = progress
	if err := s.repo.UpdateRunState(ctx, *run); err != nil {
		return false, err
	}
	return false, nil
}

func (s *Service) invokeDirectionLLM(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	ozCtx OzonContext,
	plan planResponse,
	sources map[string]NormalizedImage,
	expected int,
	isTextless bool,
) (directionResponse, error) {
	imgs := collectSourceProviderImages(ozCtx.SourceAssetIDs, sources)
	payload := mustJSON(map[string]any{
		"plan": plan, "expectedSectionCount": expected,
		"platform": "ozon", "language": "ru-RU", "textless": isTextless,
		"userInstruction": proj.UserDirection,
		"ozon": map[string]any{
			"product": ozCtx.Product, "quantity": ozCtx.Quantity, "history": ozCtx.History,
		},
	})
	var parsed directionResponse
	_, err := s.gateway.ExecuteText(ctx, &run.ID, "ART_DIRECTION", provider.TextRequest{
		SystemPrompt: run.FrozenRules.Direction, UserPrompt: payload, Images: imgs,
		SchemaJSON: directionJSONSchema(), SchemaName: "ozon_art_direction",
	}, &parsed, func() error {
		return validateDirectionSections(&parsed, expected)
	})
	return parsed, err
}

func (s *Service) runV14DirectionRepair(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	ozCtx OzonContext,
	plan planResponse,
	sources map[string]NormalizedImage,
	expected int,
	isTextless bool,
	art *directionResponse,
) {
	hasComp := ozCtx.Product.Composition != nil
	normArt, issues := ValidateAndNormalizeOzonV14Direction(*art, plan, hasComp, "ru-RU", proj.UserDirection)
	*art = normArt
	if len(issues) > 0 && !run.Checkpoint.DirectionRepairAttempted {
		run.Checkpoint.DirectionRepairAttempted = true
		imgs := collectSourceProviderImages(ozCtx.SourceAssetIDs, sources)
		repairPayload := mustJSON(map[string]any{
			"task":                 "Fix all v14 storyboard direction issues below while keeping expectedSectionCount and product facts.",
			"validationIssues":     issues,
			"currentArtDirection":  *art,
			"plan":                 plan,
			"expectedSectionCount": expected,
			"language":             "ru-RU",
			"textless":             isTextless,
		})
		var repaired directionResponse
		if _, err := s.gateway.ExecuteText(ctx, &run.ID, "ART_DIRECTION_REPAIR", provider.TextRequest{
			SystemPrompt: run.FrozenRules.Direction, UserPrompt: repairPayload, Images: imgs,
			SchemaJSON: directionJSONSchema(), SchemaName: "ozon_art_direction",
		}, &repaired, func() error {
			return validateDirectionSections(&repaired, expected)
		}); err == nil {
			*art, issues = ValidateAndNormalizeOzonV14Direction(repaired, plan, hasComp, "ru-RU", proj.UserDirection)
		}
	}
	if len(issues) > 0 {
		run.Checkpoint.ContentWarnings = mergeUniqueStrings(run.Checkpoint.ContentWarnings, issues)
	}
}

func validateDirectionQuantityCopy(art directionResponse, plan planResponse, ozCtx OzonContext, isTextless bool) error {
	for _, dSec := range art.Sections {
		if dSec.SectionIndex < 0 || dSec.SectionIndex >= len(plan.Sections) {
			continue
		}
		pSec := plan.Sections[dSec.SectionIndex]
		if isTextless || pSec.TextlessScene {
			continue
		}
		blocks := extractTextBlockStrings(dSec.TextBlocks)
		if err := AssertOzonQuantityCopy(strings.Join(blocks, "\n"), ozCtx.Quantity, ozCtx.Product.Composition, displayMemberIDs(pSec.Display), dSec.QuantityCopyBindings); err != nil {
			return err
		}
	}
	return nil
}

func validateDirectionSections(art *directionResponse, expected int) error {
	if len(art.Sections) != expected {
		return fmt.Errorf("视觉分镜数量不匹配：需要 %d，实际 %d", expected, len(art.Sections))
	}
	sort.Slice(art.Sections, func(i, j int) bool {
		return art.Sections[i].SectionIndex < art.Sections[j].SectionIndex
	})
	for i, s := range art.Sections {
		if s.SectionIndex != i {
			return fmt.Errorf("视觉分镜下标必须连续为 0..%d", expected-1)
		}
	}
	return nil
}

func resolveSectionFactClaims(analysis *OzonAnalysis, factIDs []string) []string {
	if analysis == nil || len(factIDs) == 0 {
		return nil
	}
	byID := make(map[string]string, len(analysis.Facts))
	for _, f := range analysis.Facts {
		byID[f.ID] = strings.TrimSpace(f.Claim)
	}
	seen := make(map[string]bool, len(factIDs))
	var out []string
	for _, id := range factIDs {
		claim := byID[id]
		if claim != "" && !seen[claim] {
			seen[claim] = true
			out = append(out, claim)
		}
	}
	return out
}

func (s *Service) materializeAndPersistSections(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	ozCtx OzonContext,
	plan planResponse,
	art directionResponse,
	sources map[string]NormalizedImage,
	isTextless bool,
) ([]SectionImageProgress, error) {
	qtyText := ""
	if ozCtx.Quantity != nil {
		qtyText = ozCtx.Quantity.Text
	}
	prodRules := OzonImageProductRules(run.FrozenRules.Image, qtyText)
	progress := make([]SectionImageProgress, 0, len(plan.Sections))

	for i, pSec := range plan.Sections {
		dSec := art.Sections[i]
		blocks := extractTextBlockStrings(dSec.TextBlocks)
		role := string(OzonImageRole(i, proj.HeroCount))

		secID, err := s.repo.UpsertSection(ctx, SectionRow{
			ID: uuid.NewString(), ProjectID: proj.ID, OrderIndex: i, Kind: pSec.Kind, ImageRole: role,
			ShotRole: pSec.ShotRole, Title: pSec.Title, Objective: pSec.Objective, BuyerQuestion: pSec.BuyerQuestion,
			EditableCopy: strings.Join(blocks, "\n"), ReferenceAssetIDs: pSec.ReferenceAssetIDs, DisplaySpec: pSec.Display,
		})
		if err != nil {
			return nil, err
		}

		factClaims := resolveSectionFactClaims(ozCtx.Analysis, pSec.FactIDs)
		prompt := BuildOzonImagePrompt(dSec.Prompt, blocks, i, proj.HeroCount, prodRules, factClaims, art.Concept, art.Palette, art.Typography)
		if ozCtx.Product.Composition != nil && pSec.Display != nil {
			instr := CompositionImageInstructions(ozCtx, *pSec.Display, pSec.ReferenceAssetIDs, "ru-RU", isTextless || pSec.TextlessScene)
			prompt = InjectCompositionInstructions(prompt, instr)
		}
		refView := freezeSectionView(ozCtx, pSec, dSec, art.ProductReferenceCrop, sources, prompt, role == string(domain.ImageRoleCatalogMain))
		prompt = CompositionReferencePrompt(prompt, ozCtx, pSec.ReferenceAssetIDs, refView, "")
		if err := s.repo.UpsertInternalPrompt(ctx, InternalPromptRow{
			SectionID: secID, RunID: run.ID, StoryboardPrompt: dSec.Prompt, DispatchedPrompt: prompt, ReferenceView: refView,
		}); err != nil {
			return nil, err
		}
		progress = append(progress, SectionImageProgress{
			SectionID: secID, OrderIndex: i, Kind: pSec.Kind, ImageRole: role, Title: pSec.Title, State: "pending",
		})
	}
	return progress, nil
}
