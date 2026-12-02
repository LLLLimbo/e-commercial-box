package ozon

import (
	"context"
	"errors"
	"sync"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

func (s *Service) runGenerateStage(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sources map[string]NormalizedImage,
) {
	s.updateStage(ctx, run, "GENERATE")
	var mu sync.Mutex

	if len(run.Checkpoint.Images) > 0 && run.Checkpoint.Images[0].AssetID == nil {
		s.generateSingleSection(ctx, &mu, run, proj, 0, sources)
	}

	sem := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for i := 1; i < len(run.Checkpoint.Images); i++ {
		if run.Checkpoint.Images[i].AssetID != nil {
			continue
		}
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s.generateSingleSection(ctx, &mu, run, proj, idx, sources)
		}(i)
	}
	wg.Wait()
}

func (s *Service) generateSingleSection(
	ctx context.Context,
	mu *sync.Mutex,
	run *RunRow,
	proj *ProjectRow,
	idx int,
	sources map[string]NormalizedImage,
) {
	if s.isRunCanceled(ctx, run.ID) {
		return
	}
	im, sec, req, ok := s.prepareSlotRequest(ctx, mu, run, idx, sources)
	if !ok {
		return
	}
	resp, provID, callErr := s.gateway.ExecuteImage(ctx, &run.ID, "GENERATE", im.ProviderID, req)
	if callErr != nil {
		s.handleSlotCallError(ctx, mu, run, idx, provID, callErr)
		return
	}
	s.commitSlotSuccess(ctx, mu, run, proj, idx, sec, provID, resp)
}

func (s *Service) isRunCanceled(ctx context.Context, runID string) bool {
	latest, _ := s.loadRunInternal(ctx, runID)
	return latest != nil && latest.Status == domain.RunStatusCanceled
}

func (s *Service) prepareSlotRequest(
	ctx context.Context,
	mu *sync.Mutex,
	run *RunRow,
	idx int,
	sources map[string]NormalizedImage,
) (SectionImageProgress, *SectionRow, provider.ImageRequest, bool) {
	mu.Lock()
	im := run.Checkpoint.Images[idx]
	if im.AssetID != nil || im.QuotaReleased {
		mu.Unlock()
		return im, nil, provider.ImageRequest{}, false
	}
	im.State = "generating"
	run.Checkpoint.Images[idx] = im
	_ = s.repo.UpdateRunState(ctx, *run)
	mu.Unlock()

	sec, _ := s.repo.GetSection(ctx, run.UserID, im.SectionID)
	internal, _ := s.repo.GetInternalPrompt(ctx, im.SectionID)
	if sec == nil || internal == nil {
		s.markSlotFailed(ctx, mu, run, idx, errors.New("section prompt missing"))
		return im, nil, provider.ImageRequest{}, false
	}
	refInputs, err := buildImageRefInputs(sec, internal, sources)
	if err != nil {
		s.markSlotFailed(ctx, mu, run, idx, err)
		return im, nil, provider.ImageRequest{}, false
	}
	req := s.buildSlotImageRequest(ctx, mu, run, idx, im, internal.DispatchedPrompt, refInputs)
	return im, sec, req, true
}

func (s *Service) buildSlotImageRequest(
	ctx context.Context,
	mu *sync.Mutex,
	run *RunRow,
	idx int,
	im SectionImageProgress,
	prompt string,
	refInputs []provider.ImageInput,
) provider.ImageRequest {
	return provider.ImageRequest{
		Prompt: prompt, AspectRatio: "3:4", Quality: "medium", OutputFormat: "png",
		ReferenceImages: refInputs, UpstreamTask: im.UpstreamTask,
		BeforeSubmit: func() error {
			if s.isRunCanceled(ctx, run.ID) {
				return context.Canceled
			}
			return nil
		},
		OnUpstreamTask: func(ut provider.UpstreamTask) error {
			mu.Lock()
			defer mu.Unlock()
			cp := ut
			run.Checkpoint.Images[idx].UpstreamTask = &cp
			return s.repo.UpdateRunState(ctx, *run)
		},
	}
}

func buildImageRefInputs(sec *SectionRow, internal *InternalPromptRow, sources map[string]NormalizedImage) ([]provider.ImageInput, error) {
	if internal.ReferenceView != nil && len(sec.ReferenceAssetIDs) > 0 {
		imgs, _, err := ResolveOzonReferenceBytes(internal.ReferenceView, sec.ReferenceAssetIDs, sources, internal.DispatchedPrompt, true)
		if err == nil && len(imgs) > 0 {
			return bytesToImageInputs(imgs), nil
		}
	}
	var rawList [][]byte
	for _, id := range sec.ReferenceAssetIDs {
		if src, ok := sources[id]; ok {
			rawList = append(rawList, src.Bytes)
		}
	}
	return bytesToImageInputs(rawList), nil
}

func bytesToImageInputs(items [][]byte) []provider.ImageInput {
	out := make([]provider.ImageInput, 0, len(items))
	for _, b := range items {
		out = append(out, provider.ImageInput{Bytes: b, MimeType: "image/png"})
	}
	return out
}
