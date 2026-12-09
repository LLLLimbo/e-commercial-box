package ozon

import "e-commercial-box/server/backend/internal/domain"

func pickCoverAssetID(assets []AssetRow) *string {
	for _, a := range assets {
		if a.Kind == string(domain.AssetKindGenerated) && a.IsActive {
			id := a.ID
			return &id
		}
	}
	for _, a := range assets {
		if a.Kind == string(domain.AssetKindSourceMain) {
			id := a.ID
			return &id
		}
	}
	if len(assets) > 0 {
		id := assets[0].ID
		return &id
	}
	return nil
}

func (s *Service) toProjectDetail(p ProjectRow, sections []SectionRow, assets []AssetRow) ProjectDetail {
	now := s.nowFn().UTC()
	bySec := make(map[string][]AssetDTO)
	assetDTOs := make([]AssetDTO, 0, len(assets))
	for _, a := range assets {
		dto := toAssetDTO(a)
		assetDTOs = append(assetDTOs, dto)
		if a.SectionID != nil && a.Kind == string(domain.AssetKindGenerated) {
			bySec[*a.SectionID] = append(bySec[*a.SectionID], dto)
		}
	}
	secDTOs := make([]SectionDTO, 0, len(sections))
	for _, sec := range sections {
		secDTOs = append(secDTOs, SectionDTO{
			ID: sec.ID, OrderIndex: sec.OrderIndex, Kind: sec.Kind, ImageRole: sec.ImageRole, ShotRole: sec.ShotRole,
			Title: sec.Title, Objective: sec.Objective, BuyerQuestion: sec.BuyerQuestion,
			EditableCopy: sec.EditableCopy, UserOverrideNote: sec.UserOverrideNote,
			ReferenceAssetIDs: sec.ReferenceAssetIDs, DisplaySpec: sec.DisplaySpec,
			CurrentAssetID: sec.CurrentAssetID, Versions: bySec[sec.ID],
		})
	}
	return ProjectDetail{
		ID: p.ID, Name: p.Name, OzonProduct: p.OzonProduct, OzonReferences: p.OzonReferences,
		UserDirection: p.UserDirection, HeroCount: p.HeroCount, DetailCount: p.DetailCount,
		AdvancedMode: p.AdvancedMode, BriefCache: p.BriefCache, ReanalyzeCount: p.ReanalyzeCount,
		IsReadonly: !now.Before(p.ExpiresAt), RemainingDays: calcRemainingDays(now, p.ExpiresAt),
		ExpiresAt: p.ExpiresAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		Sections: secDTOs, Assets: assetDTOs,
	}
}

func toAssetDTO(a AssetRow) AssetDTO {
	return AssetDTO{
		ID: a.ID, ProjectID: a.ProjectID, SectionID: a.SectionID, RunID: a.RunID,
		Kind: a.Kind, SortOrder: a.SortOrder, VersionNumber: a.VersionNumber, IsActive: a.IsActive,
		FileName: a.FileName, MimeType: a.MimeType, FileSize: a.FileSize,
		Width: a.Width, Height: a.Height, RatioValid: a.RatioValid,
		PublicMeta: a.PublicMeta, ExpiresAt: a.ExpiresAt, CreatedAt: a.CreatedAt,
	}
}
