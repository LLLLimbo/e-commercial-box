package ozon

import (
	"bytes"
	"context"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
)

// CloneProject copies source assets and product config into a new project within 7 days.
func (s *Service) CloneProject(ctx context.Context, userID, projectID string) (ProjectDetail, error) {
	orig, err := s.requireEditableProject(ctx, userID, projectID)
	if err != nil {
		return ProjectDetail{}, err
	}
	origAssets, err := s.repo.ListProjectAssets(ctx, orig.ID)
	if err != nil {
		return ProjectDetail{}, err
	}
	now := s.nowFn().UTC()
	newProj := ProjectRow{
		ID: uuid.NewString(), UserID: userID, Name: orig.Name, OzonProduct: orig.OzonProduct,
		OzonReferences: []OzonReference{}, UserDirection: orig.UserDirection,
		HeroCount: orig.HeroCount, DetailCount: orig.DetailCount, AdvancedMode: orig.AdvancedMode,
		IdentityHash: orig.IdentityHash, ClonedFromID: &orig.ID,
		ExpiresAt: now.Add(cloudRetentionDays * 24 * time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateProject(ctx, newProj); err != nil {
		return ProjectDetail{}, err
	}
	remap, err := s.copySourceAssets(ctx, userID, newProj, origAssets)
	if err != nil {
		return ProjectDetail{}, err
	}
	for _, r := range orig.OzonReferences {
		if newID, ok := remap[r.AssetID]; ok {
			r.AssetID = newID
			newProj.OzonReferences = append(newProj.OzonReferences, r)
		}
	}
	_ = s.repo.UpdateProject(ctx, newProj)
	return s.GetProject(ctx, userID, newProj.ID)
}

func (s *Service) copySourceAssets(ctx context.Context, userID string, dst ProjectRow, srcAssets []AssetRow) (map[string]string, error) {
	remap := make(map[string]string)
	for _, a := range srcAssets {
		if a.Kind != string(domain.AssetKindSourceMain) && a.Kind != string(domain.AssetKindSourceRef) {
			continue
		}
		raw, _, err := s.readUploadedObject(ctx, a.ObjectKey)
		if err != nil {
			continue
		}
		newID := uuid.NewString()
		key, err := storage.EphemeralUploadKey(userID, dst.ID, newID, extFromFileOrMime(a.FileName, a.MimeType))
		if err != nil {
			continue
		}
		putRes, err := s.storage.PutObject(ctx, key, a.MimeType, bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, err
		}
		cp := a
		cp.ID, cp.ProjectID, cp.ObjectKey, cp.ETag = newID, dst.ID, key, putRes.ETag
		cp.ExpiresAt, cp.CreatedAt = dst.ExpiresAt, dst.CreatedAt
		if err := s.repo.CreateAsset(ctx, cp); err != nil {
			return nil, err
		}
		remap[a.ID] = newID
	}
	return remap, nil
}
