package ozon

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/store/pg"
)

const (
	cloudRetentionDays = 7
	maxSingleFileBytes = 20 * 1024 * 1024
	maxProjectBytes    = 300 * 1024 * 1024
)

// CreateProject creates a new single-product Ozon project with a 7-day cloud retention window.
func (s *Service) CreateProject(ctx context.Context, userID string, in CreateProjectInput) (ProjectDetail, error) {
	heroCount, detailCount := 5, 0
	if in.HeroCount != nil {
		heroCount = *in.HeroCount
	}
	if in.DetailCount != nil {
		detailCount = *in.DetailCount
	}
	if err := validateCountsAndProduct(heroCount, detailCount, in.OzonProduct); err != nil {
		return ProjectDetail{}, err
	}
	name := resolveProjectName(in.Name, in.OzonProduct.Title)
	now := s.nowFn().UTC()
	p := ProjectRow{
		ID: uuid.NewString(), UserID: userID, Name: name, OzonProduct: in.OzonProduct,
		OzonReferences: []OzonReference{}, UserDirection: strings.TrimSpace(in.UserDirection),
		HeroCount: heroCount, DetailCount: detailCount, AdvancedMode: in.AdvancedMode,
		ExpiresAt: now.Add(cloudRetentionDays * 24 * time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateProject(ctx, p); err != nil {
		return ProjectDetail{}, err
	}
	return s.toProjectDetail(p, nil, nil), nil
}

// ListProjects returns paginated non-deleted projects with 7-day status and cover asset.
func (s *Service) ListProjects(ctx context.Context, userID string, page, pageSize int) ([]ProjectListItem, int, error) {
	page, pageSize, offset := pg.NormalizePaging(page, pageSize, 100)
	rows, total, err := s.repo.ListProjects(ctx, userID, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	now := s.nowFn().UTC()
	out := make([]ProjectListItem, 0, len(rows))
	for _, p := range rows {
		sections, _ := s.repo.ListProjectSections(ctx, p.ID)
		assets, _ := s.repo.ListProjectAssets(ctx, p.ID)
		out = append(out, ProjectListItem{
			ID: p.ID, Name: p.Name, HeroCount: p.HeroCount, DetailCount: p.DetailCount,
			AdvancedMode: p.AdvancedMode, CoverAssetID: pickCoverAssetID(sections, assets),
			IsReadonly: !now.Before(p.ExpiresAt), RemainingDays: calcRemainingDays(now, p.ExpiresAt),
			ExpiresAt: p.ExpiresAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		})
	}
	return out, total, nil
}

// GetProject returns sanitized project detail, sections (zero prompts!), and assets.
func (s *Service) GetProject(ctx context.Context, userID, projectID string) (ProjectDetail, error) {
	p, err := s.requireProject(ctx, userID, projectID)
	if err != nil {
		return ProjectDetail{}, err
	}
	sections, err := s.repo.ListProjectSections(ctx, p.ID)
	if err != nil {
		return ProjectDetail{}, err
	}
	assets, err := s.repo.ListProjectAssets(ctx, p.ID)
	if err != nil {
		return ProjectDetail{}, err
	}
	return s.toProjectDetail(*p, sections, assets), nil
}

// UpdateProject updates product data, references, or counts if within the 7-day window and idle.
func (s *Service) UpdateProject(ctx context.Context, userID, projectID string, in UpdateProjectInput) (ProjectDetail, error) {
	p, err := s.requireEditableProject(ctx, userID, projectID)
	if err != nil {
		return ProjectDetail{}, err
	}
	if active, err := s.repo.HasActiveRun(ctx, p.ID); err != nil {
		return ProjectDetail{}, err
	} else if active {
		return ProjectDetail{}, domain.NewError(domain.CodeConflict, http.StatusConflict, "project has an active generation run")
	}
	applyProjectPatch(p, in)
	if err := validateCountsAndProduct(p.HeroCount, p.DetailCount, p.OzonProduct); err != nil {
		return ProjectDetail{}, err
	}
	if err := s.repo.UpdateProject(ctx, *p); err != nil {
		return ProjectDetail{}, err
	}
	return s.GetProject(ctx, userID, projectID)
}

// DeleteProject performs cross-device cloud soft-delete while preserving billing ledger history.
func (s *Service) DeleteProject(ctx context.Context, userID, projectID string) error {
	ok, err := s.repo.SoftDeleteProject(ctx, userID, projectID, s.nowFn().UTC())
	if err != nil {
		return err
	}
	if !ok {
		return domain.NewError(domain.CodeNotFound, http.StatusNotFound, "project not found")
	}
	return nil
}

func (s *Service) requireProject(ctx context.Context, userID, projectID string) (*ProjectRow, error) {
	p, err := s.repo.GetProject(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, domain.NewError(domain.CodeNotFound, http.StatusNotFound, "project not found")
	}
	return p, nil
}

func (s *Service) requireEditableProject(ctx context.Context, userID, projectID string) (*ProjectRow, error) {
	p, err := s.requireProject(ctx, userID, projectID)
	if err != nil {
		return nil, err
	}
	if !s.nowFn().UTC().Before(p.ExpiresAt) {
		return nil, domain.ErrProjectReadonlyExpired()
	}
	return p, nil
}
