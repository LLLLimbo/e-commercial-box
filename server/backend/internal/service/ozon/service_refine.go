package ozon

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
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
		ShotRole: updated.ShotRole, Title: updated.Title, Objective: updated.Objective, BuyerQuestion: updated.BuyerQuestion,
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
	run := buildRefineRunRow(runID, proj.ID, userID, key, runType, sec, rules, refineCP, s.nowFn().UTC())
	if err := s.repo.CreateRun(ctx, run); err != nil {
		_ = s.ledger.Release(ctx, userID, runID, 1, "release_init:"+runID, "单图精修入队失败释放额度")
		return RunDTO{}, err
	}
	s.enqueueWake()
	return s.toRunDTO(ctx, run), nil
}

func buildRefineRunRow(
	runID, projectID, userID, idemKey string,
	runType domain.RunType,
	sec *SectionRow,
	rules OzonRuleSnapshot,
	refineCP *RefineCheckpoint,
	now time.Time,
) RunRow {
	secID := sec.ID
	return RunRow{
		ID:              runID,
		ProjectID:       projectID,
		UserID:          userID,
		IdempotencyKey:  idemKey,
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
