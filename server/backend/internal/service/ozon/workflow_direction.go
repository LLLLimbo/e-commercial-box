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

	art, err := s.invokeDirectionLLM(ctx, run, proj, *ozCtx, *plan, sources, expected)
	if err != nil {
		return false, err
	}
	if err := validateDirectionSections(&art, expected); err != nil {
		return false, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}
	run.Checkpoint.ArtDirection = &art

	progress, err := s.materializeAndPersistSections(ctx, run, proj, *ozCtx, *plan, art, sources)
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
) (directionResponse, error) {
	imgs := make([]provider.ImageInput, 0, len(ozCtx.SourceAssetIDs))
	for _, id := range ozCtx.SourceAssetIDs {
		imgs = append(imgs, provider.ImageInput{Bytes: sources[id].Bytes, MimeType: "image/png"})
	}
	payload := mustJSON(map[string]any{
		"plan": plan, "expectedSectionCount": expected,
		"platform": "ozon", "language": "ru-RU", "userInstruction": proj.UserDirection,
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

func (s *Service) materializeAndPersistSections(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	ozCtx OzonContext,
	plan planResponse,
	art directionResponse,
	sources map[string]NormalizedImage,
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
			Title: pSec.Title, Objective: pSec.Objective, BuyerQuestion: pSec.BuyerQuestion,
			EditableCopy: strings.Join(blocks, "\n"), ReferenceAssetIDs: pSec.ReferenceAssetIDs, DisplaySpec: pSec.Display,
		})
		if err != nil {
			return nil, err
		}

		prompt := BuildOzonImagePrompt(dSec.Prompt, blocks, i, proj.HeroCount, prodRules, pSec.FactIDs, art.Concept, art.Palette, art.Typography)
		refView := freezeSectionView(ozCtx, pSec, dSec, art.ProductReferenceCrop, sources, prompt, role == string(domain.ImageRoleCatalogMain))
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
