package ozon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
	imgprov "e-commercial-box/server/backend/internal/provider/image"
	"e-commercial-box/server/backend/internal/service/router"
	"e-commercial-box/server/backend/internal/service/storage"
)

func (s *Service) handleSlotCallError(ctx context.Context, mu *sync.Mutex, run *RunRow, idx int, provID string, err error) {
	var unc *router.UncertainResultError
	if errors.As(err, &unc) {
		mu.Lock()
		run.Checkpoint.Images[idx].State = "uncertain"
		run.Checkpoint.Images[idx].ProviderID = unc.ProviderID
		if unc.UpstreamTask != nil {
			cp := *unc.UpstreamTask
			run.Checkpoint.Images[idx].UpstreamTask = &cp
		}
		run.Checkpoint.Images[idx].Error = "上游响应超时，等待查询确认（未扣费）"
		_ = s.repo.UpdateRunState(ctx, *run)
		mu.Unlock()
		return
	}
	mu.Lock()
	run.Checkpoint.Images[idx].ProviderID = provID
	mu.Unlock()
	s.markSlotFailed(ctx, mu, run, idx, err)
}

func (s *Service) markSlotFailed(ctx context.Context, mu *sync.Mutex, run *RunRow, idx int, err error) {
	mu.Lock()
	im := run.Checkpoint.Images[idx]
	if !im.QuotaReleased && !im.QuotaCommitted {
		relKey := fmt.Sprintf("release:%s:%s", run.ID, im.SectionID)
		if relErr := s.ledger.Release(ctx, run.UserID, run.ID, 1, relKey, "生图失败释放额度"); relErr == nil {
			im.QuotaReleased = true
			run.Checkpoint.ReleasedTotal++
		}
	}
	im.State = "failed"
	im.NoCharge = true
	im.Error = sanitizeErrMsg(err)
	run.Checkpoint.Images[idx] = im
	_ = s.repo.UpdateRunState(ctx, *run)
	mu.Unlock()

	s.broker.Publish(run.ID, RunEvent{
		Type: "image_failed", RunID: run.ID, Status: string(run.Status), Stage: "GENERATE",
		SectionID: im.SectionID, Error: im.Error, NoCharge: true,
	})
}

func (s *Service) commitSlotSuccess(
	ctx context.Context,
	mu *sync.Mutex,
	run *RunRow,
	proj *ProjectRow,
	idx int,
	sec *SectionRow,
	provID string,
	resp provider.ImageResponse,
) {
	asset, dlURL, err := s.persistGeneratedBytesAndCommit(ctx, run.UserID, proj, sec, &run.ID, resp)
	if err != nil {
		s.markSlotFailed(ctx, mu, run, idx, err)
		return
	}

	mu.Lock()
	im := run.Checkpoint.Images[idx]
	im.State = "generated"
	im.AssetID = &asset.ID
	im.ProviderID = provID
	im.Width, im.Height, im.RatioValid = asset.Width, asset.Height, asset.RatioValid
	im.QuotaCommitted = true
	im.Error = ""
	im.NoCharge = false
	run.DeductedQuota++
	run.Checkpoint.Images[idx] = im
	_ = s.repo.UpdateRunState(ctx, *run)
	mu.Unlock()

	s.broker.Publish(run.ID, RunEvent{
		Type: "image_ready", RunID: run.ID, Status: string(run.Status), Stage: "GENERATE",
		SectionID: sec.ID, AssetID: asset.ID, DownloadURL: dlURL,
		Width: asset.Width, Height: asset.Height, RatioValid: asset.RatioValid,
	})
}

func (s *Service) persistGeneratedBytesAndCommit(
	ctx context.Context,
	userID string,
	proj *ProjectRow,
	sec *SectionRow,
	runID *string,
	resp provider.ImageResponse,
) (AssetRow, string, error) {
	raw, mime, err := imgprov.MaterializeBytes(ctx, s.httpClient, resp)
	if err != nil {
		return AssetRow{}, "", err
	}
	meta, err := InspectImage(raw)
	if err != nil {
		return AssetRow{}, "", fmt.Errorf("invalid generated image bytes: %w", err)
	}
	assetID := uuid.NewString()
	ext := extFromFileOrMime("out.png", mime)
	key, err := storage.EphemeralGeneratedKey(userID, proj.ID, assetID, ext)
	if err != nil {
		return AssetRow{}, "", err
	}
	putRes, err := s.storage.PutObject(ctx, key, meta.MimeType, bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return AssetRow{}, "", err
	}
	ver, _ := s.repo.NextSectionVersion(ctx, sec.ID)
	asset := buildGeneratedAssetRow(assetID, userID, proj, sec, runID, ver, ext, key, putRes.ETag, meta, len(raw), s.nowFn().UTC())
	if err := s.commitAssetQuotaAndDB(ctx, userID, sec.ID, assetID, runID, ver, asset); err != nil {
		return AssetRow{}, "", err
	}
	dlURL, _ := s.storage.PresignedGetObject(ctx, key, 15*time.Minute)
	return asset, dlURL, nil
}

func buildGeneratedAssetRow(
	assetID, userID string, proj *ProjectRow, sec *SectionRow, runID *string,
	ver int, ext, key, etag string, meta ImageMeta, size int, now time.Time,
) AssetRow {
	return AssetRow{
		ID: assetID, ProjectID: proj.ID, UserID: userID, SectionID: &sec.ID, RunID: runID,
		Kind: string(domain.AssetKindGenerated), SortOrder: sec.OrderIndex, VersionNumber: ver, IsActive: true,
		FileName: fmt.Sprintf("section-%d-v%d.%s", sec.OrderIndex+1, ver, ext),
		ObjectKey: key, ETag: etag, SHA256: meta.SHA256, MimeType: meta.MimeType, FileSize: int64(size),
		Width: meta.Width, Height: meta.Height, RatioValid: meta.RatioValid,
		PublicMeta: map[string]any{"imageRole": sec.ImageRole, "referenceAssetIds": sec.ReferenceAssetIDs},
		ExpiresAt:  proj.ExpiresAt, CreatedAt: now,
	}
}

func (s *Service) commitAssetQuotaAndDB(
	ctx context.Context, userID, sectionID, assetID string, runID *string, ver int, asset AssetRow,
) error {
	deductKey := fmt.Sprintf("deduct:%s:%s", sectionID, assetID)
	rID := ""
	if runID != nil {
		rID = *runID
		deductKey = fmt.Sprintf("deduct:%s:%s:%d", *runID, sectionID, ver)
	}
	if err := s.ledger.CommitAfterS3(ctx, userID, rID, assetID, deductKey); err != nil {
		return err
	}
	if err := s.repo.CreateAsset(ctx, asset); err != nil {
		return err
	}
	_ = s.repo.ActivateSectionVersion(ctx, sectionID, assetID)
	return nil
}
