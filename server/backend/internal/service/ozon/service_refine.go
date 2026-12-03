package ozon

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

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

// RepaintSection enqueues an async repaint run using the current generated asset as base canvas + original references.
func (s *Service) RepaintSection(ctx context.Context, userID, sectionID, instruction, idemKey string) (RunDTO, error) {
	if strings.TrimSpace(instruction) == "" {
		return RunDTO{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "instruction is required")
	}
	if dto, ok, err := s.findExistingRefineRun(ctx, userID, idemKey); err != nil || ok {
		return dto, err
	}
	proj, sec, _, err := s.validateEditableSectionForRefine(ctx, userID, sectionID)
	if err != nil {
		return RunDTO{}, err
	}
	if sec.CurrentAssetID == nil {
		return RunDTO{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "section has no base image to repaint")
	}
	curAsset, err := s.repo.GetAssetByID(ctx, userID, *sec.CurrentAssetID)
	if err != nil || curAsset == nil {
		return RunDTO{}, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "current section asset not found")
	}
	return s.enqueueRefineRun(ctx, userID, proj, sec, domain.RunTypeRepaint, idemKey, &RefineCheckpoint{
		Instruction: instruction,
		BaseAssetID: curAsset.ID,
	})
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

// ReplaySection enqueues an async single-section regeneration using its frozen server-side prompt and reference view.
func (s *Service) ReplaySection(ctx context.Context, userID, sectionID, idemKey string) (RunDTO, error) {
	if dto, ok, err := s.findExistingRefineRun(ctx, userID, idemKey); err != nil || ok {
		return dto, err
	}
	proj, sec, _, err := s.validateEditableSectionForRefine(ctx, userID, sectionID)
	if err != nil {
		return RunDTO{}, err
	}
	return s.enqueueRefineRun(ctx, userID, proj, sec, domain.RunTypeReplay, idemKey, &RefineCheckpoint{})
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

func (s *Service) findExistingRefineRun(ctx context.Context, userID, idemKey string) (RunDTO, bool, error) {
	key := strings.TrimSpace(idemKey)
	if key == "" {
		return RunDTO{}, false, nil
	}
	existing, err := s.repo.GetRunByIdempotencyKey(ctx, userID, key)
	if err != nil {
		return RunDTO{}, false, err
	}
	if existing != nil {
		return s.toRunDTO(ctx, *existing), true, nil
	}
	return RunDTO{}, false, nil
}

func (s *Service) enqueueRefineRun(
	ctx context.Context,
	userID string,
	proj *ProjectRow,
	sec *SectionRow,
	runType domain.RunType,
	idemKey string,
	refineCP *RefineCheckpoint,
) (RunDTO, error) {
	if active, err := s.repo.HasActiveSectionRun(ctx, sec.ID); err != nil {
		return RunDTO{}, err
	} else if active {
		return RunDTO{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "该图片已有任务正在排队或生成中")
	}
	if err := s.ensureUserActiveRunQuota(ctx, userID); err != nil {
		return RunDTO{}, err
	}

	key := strings.TrimSpace(idemKey)
	if key == "" {
		key = "refine:" + uuid.NewString()
	}
	runID := uuid.NewString()
	if err := s.ledger.Reserve(ctx, userID, runID, 1, "reserve:"+runID); err != nil {
		return RunDTO{}, err
	}

	templates, err := s.repo.LoadPromptTemplates(ctx)
	if err != nil {
		_ = s.ledger.Release(ctx, userID, runID, 1, "release_init:"+runID, "单图精修初始化失败释放额度")
		return RunDTO{}, err
	}
	rules := CompileOzonRules(templates, proj.OzonProduct.Composition != nil)
	now := s.nowFn().UTC()
	secID := sec.ID
	run := RunRow{
		ID:              runID,
		ProjectID:       proj.ID,
		UserID:          userID,
		IdempotencyKey:  key,
		RunType:         runType,
		TargetSectionID: &secID,
		Priority:        RunPriorityHigh,
		Status:          domain.RunStatusPending,
		Stage:           "QUEUED",
		RuleVersion:     OzonRuleVersion,
		FrozenRules:     rules,
		ReservedQuota:   1,
		Checkpoint: RunCheckpoint{
			WorkflowVersion: 4,
			Refine:          refineCP,
			Images: []SectionImageProgress{{
				SectionID:  sec.ID,
				OrderIndex: sec.OrderIndex,
				Kind:       sec.Kind,
				ImageRole:  sec.ImageRole,
				Title:      sec.Title,
				State:      "pending",
			}},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateRun(ctx, run); err != nil {
		_ = s.ledger.Release(ctx, userID, runID, 1, "release_init:"+runID, "单图精修入队失败释放额度")
		return RunDTO{}, err
	}
	s.enqueueWake()
	return s.toRunDTO(ctx, run), nil
}

func (s *Service) executeRefineRun(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sources map[string]NormalizedImage,
) {
	if s.isRunCanceled(ctx, run.ID) {
		return
	}
	if len(run.Checkpoint.Images) == 0 || run.TargetSectionID == nil {
		s.failRun(ctx, run, "GENERATE", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "missing target section"))
		return
	}
	sec, err := s.repo.GetSection(ctx, run.UserID, *run.TargetSectionID)
	if err != nil || sec == nil {
		s.failRun(ctx, run, "GENERATE", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section not found"))
		return
	}
	internal, err := s.repo.GetInternalPrompt(ctx, sec.ID)
	if err != nil || internal == nil {
		s.failRun(ctx, run, "GENERATE", domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section prompt context missing"))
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

func (s *Service) prepareRefinePayload(
	ctx context.Context,
	run *RunRow,
	proj *ProjectRow,
	sec *SectionRow,
	internal *InternalPromptRow,
	sources map[string]NormalizedImage,
) (string, *provider.ImageInput, error) {
	instruction := ""
	baseAssetID := ""
	if run.Checkpoint.Refine != nil {
		instruction = run.Checkpoint.Refine.Instruction
		baseAssetID = run.Checkpoint.Refine.BaseAssetID
	}

	switch run.RunType {
	case domain.RunTypeRepaint:
		if baseAssetID == "" && sec.CurrentAssetID != nil {
			baseAssetID = *sec.CurrentAssetID
		}
		if baseAssetID == "" {
			return "", nil, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "section has no base image to repaint")
		}
		curAsset, err := s.repo.GetAssetByID(ctx, run.UserID, baseAssetID)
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
	case domain.RunTypeRecompose:
		prompt, err := s.planRecomposedHeroPrompt(ctx, proj, sec, internal, sources, instruction)
		if err != nil {
			return "", nil, err
		}
		return prompt, nil, nil
	case domain.RunTypeReplay:
		return internal.DispatchedPrompt, nil, nil
	default:
		return "", nil, errors.New("unsupported refine run type")
	}
}

func (s *Service) validateEditableSectionForRefine(ctx context.Context, userID, sectionID string) (*ProjectRow, *SectionRow, *InternalPromptRow, error) {
	sec, err := s.repo.GetSection(ctx, userID, sectionID)
	if err != nil || sec == nil {
		return nil, nil, nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section not found")
	}
	proj, err := s.requireEditableProject(ctx, userID, sec.ProjectID)
	if err != nil {
		return nil, nil, nil, err
	}
	internal, err := s.repo.GetInternalPrompt(ctx, sec.ID)
	if err != nil || internal == nil {
		return nil, nil, nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "section prompt context missing")
	}
	return proj, sec, internal, nil
}

func (s *Service) downloadAssetBytes(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := s.storage.GetObject(ctx, key)
	if err != nil {
		return nil, domain.NewError(domain.CodeAssetExpiredFromCloud, http.StatusGone, "asset expired or missing from cloud storage")
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, maxSingleFileBytes+1))
}
