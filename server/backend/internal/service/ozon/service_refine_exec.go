package ozon

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

func (s *Service) executeRefineRun(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sources map[string]NormalizedImage,
) {
	if s.isRunCanceled(ctx, run.ID) {
		return
	}
	sec, internal, ok := s.loadRefineTarget(ctx, run)
	if !ok {
		return
	}
	var mu sync.Mutex
	mu.Lock()
	run.Stage = "GENERATE"
	run.Checkpoint.Images[0].State = "generating"
	_ = s.repo.UpdateRunState(ctx, *run)
	mu.Unlock()
	s.broker.Publish(run.ID, RunEvent{
		Type: "stage_changed", RunID: run.ID, Status: string(domain.RunStatusRunning),
		Stage: "GENERATE", SectionID: sec.ID,
	})

	prompt, baseImg, prepErr := s.prepareRefinePayload(ctx, run, proj, sec, internal, sources)
	if prepErr != nil {
		s.markSlotFailed(ctx, &mu, run, 0, prepErr)
		s.finalizeRunState(ctx, run)
		return
	}
	refInputs, refErr := buildImageRefInputs(sec, internal, sources)
	if refErr != nil {
		s.markSlotFailed(ctx, &mu, run, 0, refErr)
		s.finalizeRunState(ctx, run)
		return
	}
	req := s.buildSlotImageRequest(ctx, &mu, run, 0, run.Checkpoint.Images[0], prompt, refInputs)
	req.BaseImage = baseImg
	resp, provID, callErr := s.gateway.ExecuteImage(ctx, &run.ID, "REFINE", run.Checkpoint.Images[0].ProviderID, req)
	if callErr != nil {
		s.handleSlotCallError(ctx, &mu, run, 0, provID, callErr)
	} else {
		s.commitSlotSuccess(ctx, &mu, run, proj, 0, sec, provID, resp)
	}
	s.finalizeRunState(ctx, run)
}

func (s *Service) loadRefineTarget(ctx context.Context, run *RunRow) (*SectionRow, *InternalPromptRow, bool) {
	if len(run.Checkpoint.Images) == 0 || run.TargetSectionID == nil {
		s.failRun(ctx, run, "GENERATE", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "missing target section"))
		return nil, nil, false
	}
	sec, err := s.repo.GetSection(ctx, run.UserID, *run.TargetSectionID)
	if err != nil || sec == nil {
		s.failRun(ctx, run, "GENERATE", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section not found"))
		return nil, nil, false
	}
	internal, err := s.repo.GetInternalPrompt(ctx, sec.ID)
	if err != nil || internal == nil {
		s.failRun(ctx, run, "GENERATE", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section prompt context missing"))
		return nil, nil, false
	}
	return sec, internal, true
}

func (s *Service) prepareRefinePayload(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sec *SectionRow,
	internal *InternalPromptRow,
	sources map[string]NormalizedImage,
) (string, *provider.ImageInput, error) {
	instruction, baseAssetID := "", ""
	if run.Checkpoint.Refine != nil {
		instruction = run.Checkpoint.Refine.Instruction
		baseAssetID = run.Checkpoint.Refine.BaseAssetID
	}
	switch run.RunType {
	case domain.RunTypeRepaint:
		return s.prepareRepaintPayload(ctx, run.UserID, proj, sec, internal, instruction, baseAssetID)
	case domain.RunTypeRecompose:
		prompt, err := s.planRecomposedHeroPrompt(ctx, proj, sec, internal, sources, instruction)
		return prompt, nil, err
	case domain.RunTypeReplay:
		return internal.DispatchedPrompt, nil, nil
	default:
		return "", nil, errors.New("unsupported refine run type")
	}
}

func (s *Service) prepareRepaintPayload(
	ctx context.Context,
	userID string,
	proj *ProjectRow,
	sec *SectionRow,
	internal *InternalPromptRow,
	instruction, baseAssetID string,
) (string, *provider.ImageInput, error) {
	if baseAssetID == "" && sec.CurrentAssetID != nil {
		baseAssetID = *sec.CurrentAssetID
	}
	if baseAssetID == "" {
		return "", nil, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "section has no base image to repaint")
	}
	curAsset, err := s.repo.GetAssetByID(ctx, userID, baseAssetID)
	if err != nil || curAsset == nil {
		return "", nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "current section asset not found")
	}
	baseBytes, err := s.downloadAssetBytes(ctx, curAsset.ObjectKey)
	if err != nil {
		return "", nil, err
	}
	return buildRepaintPrompt(proj, internal.DispatchedPrompt, instruction), &provider.ImageInput{
		Bytes: baseBytes, MimeType: curAsset.MimeType,
	}, nil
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

func (s *Service) downloadAssetBytes(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := s.storage.GetObject(ctx, key)
	if err != nil {
		return nil, domain.NewError(domain.CodeAssetExpiredFromCloud, http.StatusGone, "asset expired or missing from cloud storage")
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, maxSingleFileBytes+1))
}
