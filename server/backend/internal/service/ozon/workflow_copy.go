package ozon

import (
	"context"
	"net/http"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
)

func freezeSectionView(
	ozCtx OzonContext,
	pSec planSection,
	dSec directionSection,
	prodCrop *ReferenceCrop,
	sources map[string]NormalizedImage,
	prompt string,
	isHero bool,
) *OzonReferenceSelection {
	if ozCtx.Product.Composition != nil && pSec.Display != nil {
		mIDs := displayMemberIDs(pSec.Display)
		if ozCtx.Analysis != nil {
			sel, err := FreezeOzonMemberReferences(mIDs, dSec.MemberReferenceCrops, ozCtx.Analysis.References, pSec.ReferenceAssetIDs, sources, prompt, pSec.Display.Mode == "detail")
			if err == nil {
				return sel
			}
		}
		return nil
	}
	return FreezeOzonReferenceView(dSec.ReferenceCrop, prodCrop, pSec.ReferenceAssetIDs, sources, prompt, isHero, ozCtx.AnchorAssetID, pSec.VariantOverview)
}

func (s *Service) applyConfirmedCopy(ctx context.Context, run *RunRow, pages []ConfirmCopyPageInput) error {
	sections, err := s.repo.ListProjectSections(ctx, run.ProjectID)
	if err != nil {
		return err
	}
	if len(pages) != len(sections) {
		return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "pages count mismatch")
	}
	byID := make(map[string]SectionRow, len(sections))
	for _, sec := range sections {
		byID[sec.ID] = sec
	}
	proj, err := s.repo.GetProject(ctx, run.UserID, run.ProjectID)
	if err != nil || proj == nil {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "project not found")
	}
	if err := s.hydrateRunRules(ctx, run, proj.OzonProduct.Composition != nil); err != nil {
		return err
	}
	prodRules := resolveConfirmedProdRules(run)

	for _, pg := range pages {
		sec, ok := byID[pg.SectionID]
		if !ok {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "unknown sectionId: "+pg.SectionID)
		}
		if err := s.saveOneConfirmedSection(ctx, run, proj, sec, pg, prodRules); err != nil {
			return err
		}
	}
	return nil
}

func resolveConfirmedProdRules(run *RunRow) string {
	qtyText := ""
	if run.Checkpoint.Ozon != nil && run.Checkpoint.Ozon.Quantity != nil {
		qtyText = run.Checkpoint.Ozon.Quantity.Text
	}
	return OzonImageProductRules(run.FrozenRules.Image, qtyText)
}

func (s *Service) saveOneConfirmedSection(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sec SectionRow,
	pg ConfirmCopyPageInput,
	prodRules string,
) error {
	ozCtx := run.Checkpoint.Ozon
	isTextless := IsOzonTextlessRequest("ru-RU", proj.UserDirection) || strings.TrimSpace(pg.EditableCopy) == ""
	if ozCtx != nil && !isTextless {
		if err := AssertOzonQuantityCopy(pg.EditableCopy, ozCtx.Quantity, ozCtx.Product.Composition, displayMemberIDs(sec.DisplaySpec), nil); err != nil {
			return domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
		}
	}
	if err := s.repo.UpdateSectionCopy(ctx, sec.ID, pg.EditableCopy, pg.UserOverrideNote); err != nil {
		return err
	}
	internal, _ := s.repo.GetInternalPrompt(ctx, sec.ID)
	sbPrompt := buildConfirmedStoryboardPrompt(sec, internal, pg.UserOverrideNote)
	dispatched, refView := assembleConfirmedPrompt(run, proj, sec, internal, sbPrompt, pg.EditableCopy, prodRules, isTextless)
	return s.repo.UpsertInternalPrompt(ctx, InternalPromptRow{
		SectionID: sec.ID, RunID: run.ID, StoryboardPrompt: sbPrompt, DispatchedPrompt: dispatched,
		ReferenceView: refView,
	})
}
