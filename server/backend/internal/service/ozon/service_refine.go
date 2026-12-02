package ozon

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

// RefineResult returns the newly generated active asset and download URL.
type RefineResult struct {
	SectionID   string   `json:"sectionId"`
	Asset       AssetDTO `json:"asset"`
	DownloadURL string   `json:"downloadUrl"`
}

// RepaintSection applies a user edit instruction using the current generated asset as base canvas + original references.
func (s *Service) RepaintSection(ctx context.Context, userID, sectionID, instruction, idemKey string) (RefineResult, error) {
	if strings.TrimSpace(instruction) == "" {
		return RefineResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "instruction is required")
	}
	proj, sec, internal, sources, err := s.loadEditableSectionContext(ctx, userID, sectionID)
	if err != nil {
		return RefineResult{}, err
	}
	if sec.CurrentAssetID == nil {
		return RefineResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "section has no base image to repaint")
	}
	curAsset, err := s.repo.GetAssetByID(ctx, userID, *sec.CurrentAssetID)
	if err != nil || curAsset == nil {
		return RefineResult{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "current section asset not found")
	}
	baseBytes, err := s.downloadAssetBytes(ctx, curAsset.ObjectKey)
	if err != nil {
		return RefineResult{}, err
	}
	runID := uuid.NewString()
	if err := s.ledger.Reserve(ctx, userID, runID, 1, "reserve:"+idemKey); err != nil {
		return RefineResult{}, err
	}
	prompt := buildRepaintPrompt(proj, internal.DispatchedPrompt, instruction)
	baseInput := &provider.ImageInput{Bytes: baseBytes, MimeType: curAsset.MimeType}
	return s.executeSingleImageRefine(ctx, userID, proj, sec, runID, idemKey, prompt, baseInput, sources)
}

func buildRepaintPrompt(proj *ProjectRow, dispatchedPrompt, instruction string) string {
	identity := proj.OzonProduct.Title
	if proj.BriefCache != nil && proj.BriefCache.OzonAnalysis != nil {
		identity = proj.BriefCache.OzonAnalysis.Identity
	}
	qtyText := ""
	if qty := ResolveSaleQuantity(proj.OzonProduct); qty != nil {
		qtyText = qty.Text
	}
	return AppendOzonScopedEdit(dispatchedPrompt, instruction, identity, qtyText)
}

// ReplaySection regenerates a single section using its frozen server-side prompt and reference view.
func (s *Service) ReplaySection(ctx context.Context, userID, sectionID, idemKey string) (RefineResult, error) {
	proj, sec, internal, sources, err := s.loadEditableSectionContext(ctx, userID, sectionID)
	if err != nil {
		return RefineResult{}, err
	}
	runID := uuid.NewString()
	if err := s.ledger.Reserve(ctx, userID, runID, 1, "reserve:"+idemKey); err != nil {
		return RefineResult{}, err
	}
	return s.executeSingleImageRefine(ctx, userID, proj, sec, runID, idemKey, internal.DispatchedPrompt, nil, sources)
}

// ActivateSectionVersion switches the active historical version of a section (free, zero quota cost).
func (s *Service) ActivateSectionVersion(ctx context.Context, userID, sectionID, assetID string) (SectionDTO, error) {
	sec, err := s.repo.GetSection(ctx, userID, sectionID)
	if err != nil || sec == nil {
		return SectionDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section not found")
	}
	if err := s.repo.ActivateSectionVersion(ctx, sectionID, assetID); err != nil {
		return SectionDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "asset version not found for section")
	}
	updated, _ := s.repo.GetSection(ctx, userID, sectionID)
	return SectionDTO{
		ID: updated.ID, OrderIndex: updated.OrderIndex, Kind: updated.Kind, ImageRole: updated.ImageRole,
		Title: updated.Title, Objective: updated.Objective, BuyerQuestion: updated.BuyerQuestion,
		EditableCopy: updated.EditableCopy, UserOverrideNote: updated.UserOverrideNote,
		ReferenceAssetIDs: updated.ReferenceAssetIDs, DisplaySpec: updated.DisplaySpec,
		CurrentAssetID: updated.CurrentAssetID,
	}, nil
}

func (s *Service) executeSingleImageRefine(
	ctx context.Context,
	userID string,
	proj *ProjectRow,
	sec *SectionRow,
	runID, idemKey, prompt string,
	baseImg *provider.ImageInput,
	sources map[string]NormalizedImage,
) (RefineResult, error) {
	var refInputs []provider.ImageInput
	for _, id := range sec.ReferenceAssetIDs {
		if src, ok := sources[id]; ok {
			refInputs = append(refInputs, provider.ImageInput{Bytes: src.Bytes, MimeType: "image/png"})
		}
	}
	resp, _, err := s.gateway.ExecuteImage(ctx, nil, "REFINE", "", provider.ImageRequest{
		Prompt: prompt, AspectRatio: "3:4", Quality: "medium", OutputFormat: "png",
		BaseImage: baseImg, ReferenceImages: refInputs,
	})
	if err != nil {
		_ = s.ledger.Release(ctx, userID, runID, 1, "release:"+idemKey, "单图精修失败释放额度")
		return RefineResult{}, err
	}
	asset, dlURL, err := s.persistGeneratedBytesAndCommit(ctx, userID, proj, sec, nil, resp)
	if err != nil {
		_ = s.ledger.Release(ctx, userID, runID, 1, "release:"+idemKey, "成图落盘失败释放额度")
		return RefineResult{}, err
	}
	return RefineResult{SectionID: sec.ID, Asset: toAssetDTO(asset), DownloadURL: dlURL}, nil
}

func (s *Service) loadEditableSectionContext(ctx context.Context, userID, sectionID string) (*ProjectRow, *SectionRow, *InternalPromptRow, map[string]NormalizedImage, error) {
	sec, err := s.repo.GetSection(ctx, userID, sectionID)
	if err != nil || sec == nil {
		return nil, nil, nil, nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section not found")
	}
	proj, err := s.requireEditableProject(ctx, userID, sec.ProjectID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	internal, err := s.repo.GetInternalPrompt(ctx, sec.ID)
	if err != nil || internal == nil {
		return nil, nil, nil, nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section prompt context missing")
	}
	assets, err := s.repo.ListProjectAssets(ctx, proj.ID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	sources, _, _, err := s.loadAndNormalizeSources(ctx, assets)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return proj, sec, internal, sources, nil
}

func (s *Service) downloadAssetBytes(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := s.storage.GetObject(ctx, key)
	if err != nil {
		return nil, domain.NewError(domain.CodeAssetExpiredFromCloud, http.StatusGone, "asset expired or missing from cloud storage")
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, maxSingleFileBytes+1))
}
