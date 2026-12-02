package ozon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

const maxFreeReanalyzeCount = 3

// AnalyzeProject triggers free AI product recognition (requires quota >= 1 and reanalyze_count <= 3).
func (s *Service) AnalyzeProject(ctx context.Context, userID, projectID string) (BriefCacheDTO, error) {
	p, err := s.requireEditableProject(ctx, userID, projectID)
	if err != nil {
		return BriefCacheDTO{}, err
	}
	avail, err := s.ledger.GetAvailableQuota(ctx, userID)
	if err != nil {
		return BriefCacheDTO{}, err
	}
	if avail < 1 {
		return BriefCacheDTO{}, domain.ErrZeroQuotaBlocked()
	}
	isReanalyze := p.BriefCache != nil
	if isReanalyze && p.ReanalyzeCount >= maxFreeReanalyzeCount {
		return BriefCacheDTO{}, domain.ErrReanalyzeLimitExceeded()
	}

	assets, err := s.repo.ListProjectAssets(ctx, p.ID)
	if err != nil {
		return BriefCacheDTO{}, err
	}
	sources, orderedIDs, anchorID, err := s.loadAndNormalizeSources(ctx, assets)
	if err != nil {
		return BriefCacheDTO{}, err
	}
	ozCtx := OzonContext{
		Version: OzonRuleVersion, Product: p.OzonProduct, AnchorAssetID: anchorID,
		IdentityHash: p.IdentityHash, SourceAssetIDs: orderedIDs,
		Quantity: ResolveSaleQuantity(p.OzonProduct), ReferenceOverrides: p.OzonReferences,
	}
	if err := ValidateOzonReferenceOverrides(orderedIDs, anchorID, p.OzonProduct, p.OzonReferences); err != nil {
		return BriefCacheDTO{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}

	brief, err := s.invokeAnalysisLLM(ctx, nil, p, ozCtx, sources)
	if err != nil {
		return BriefCacheDTO{}, err
	}
	sig := sha256Hex([]byte(mustJSON(map[string]any{"product": p.OzonProduct, "assets": orderedIDs, "refs": p.OzonReferences})))
	if err := s.repo.UpdateProjectBrief(ctx, p.ID, brief, sig, isReanalyze); err != nil {
		return BriefCacheDTO{}, err
	}
	return brief, nil
}

func (s *Service) invokeAnalysisLLM(
	ctx context.Context,
	runID *string,
	p *ProjectRow,
	ozCtx OzonContext,
	sources map[string]NormalizedImage,
) (BriefCacheDTO, error) {
	templates, err := s.repo.LoadPromptTemplates(ctx)
	if err != nil {
		return BriefCacheDTO{}, err
	}
	rules := CompileOzonRules(templates, p.OzonProduct.Composition != nil)
	imgs := make([]provider.ImageInput, 0, len(ozCtx.SourceAssetIDs))
	for _, id := range ozCtx.SourceAssetIDs {
		imgs = append(imgs, provider.ImageInput{Bytes: sources[id].Bytes, MimeType: "image/png"})
	}
	inputPayload := mustJSON(map[string]any{
		"product": p.OzonProduct, "quantity": ozCtx.Quantity,
		"anchorAssetId": ozCtx.AnchorAssetID, "assetIds": ozCtx.SourceAssetIDs,
		"referenceOverrides": ozCtx.ReferenceOverrides,
		"allowedFactSourceIds": append(append([]string(nil), ozCtx.SourceAssetIDs...), "input:title", "input:attributes", "input:saleQuantity"),
	})
	var parsed analysisResponse
	var validated OzonAnalysis
	_, err = s.gateway.ExecuteText(ctx, runID, "ANALYSIS", provider.TextRequest{
		SystemPrompt: rules.Analysis + "\n" + rules.Grounding + "\n约束：ozonAnalysis.references 中 anchorAssetId(" + ozCtx.AnchorAssetID + ") 的 role 必须为 \"same_product\"，且 references 覆盖所有 assetIds；facts[].sourceId 必须来自 allowedFactSourceIds。",
		UserPrompt:   inputPayload,
		Images:       imgs,
		SchemaJSON:   analysisJSONSchema(),
		SchemaName:   "ozon_product_analysis",
	}, &parsed, func() error {
		v, verr := ValidateOzonAnalysis(parsed.OzonAnalysis, ozCtx)
		if verr != nil {
			return fmt.Errorf("%w (anchorAssetId=%s role must be same_product; facts.sourceId must be in allowedFactSourceIds)", verr, ozCtx.AnchorAssetID)
		}
		validated = v
		return nil
	})
	if err != nil {
		return BriefCacheDTO{}, err
	}
	if len(validated.References) == 0 {
		v, verr := ValidateOzonAnalysis(parsed.OzonAnalysis, ozCtx)
		if verr != nil {
			return BriefCacheDTO{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, verr.Error())
		}
		validated = v
	}
	return BriefCacheDTO{
		ProductName:   parsed.Name,
		Category:      parsed.Category,
		Uncertainties: parsed.Uncertainties,
		OzonAnalysis:  &validated,
	}, nil
}

func (s *Service) loadAndNormalizeSources(ctx context.Context, assets []AssetRow) (map[string]NormalizedImage, []string, string, error) {
	var ordered []AssetRow
	for _, a := range assets {
		if a.Kind == string(domain.AssetKindSourceMain) {
			ordered = append(ordered, a)
		}
	}
	for _, a := range assets {
		if a.Kind == string(domain.AssetKindSourceRef) {
			ordered = append(ordered, a)
		}
	}
	if len(ordered) == 0 {
		return nil, nil, "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "please upload at least one source product image")
	}
	sources := make(map[string]NormalizedImage, len(ordered))
	ids := make([]string, 0, len(ordered))
	for _, a := range ordered {
		rc, _, err := s.storage.GetObject(ctx, a.ObjectKey)
		if err != nil {
			return nil, nil, "", domain.NewError(domain.CodeAssetExpiredFromCloud, http.StatusGone, "source asset missing from cloud storage")
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxSingleFileBytes+1))
		_ = rc.Close()
		if err != nil {
			return nil, nil, "", err
		}
		norm, err := NormalizeImage(raw, DefaultMaxImageDim)
		if err != nil {
			return nil, nil, "", err
		}
		sources[a.ID] = norm
		ids = append(ids, a.ID)
	}
	return sources, ids, ids[0], nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
