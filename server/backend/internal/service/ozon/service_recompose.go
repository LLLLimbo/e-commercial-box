package ozon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

// RecomposeHeroSection regenerates a catalog_main hero image with >=2 visual differences while keeping copy & identity.
func (s *Service) RecomposeHeroSection(ctx context.Context, userID, sectionID, instruction, idemKey string) (RefineResult, error) {
	proj, sec, internal, sources, err := s.loadEditableSectionContext(ctx, userID, sectionID)
	if err != nil {
		return RefineResult{}, err
	}
	if sec.ImageRole != string(domain.ImageRoleCatalogMain) {
		return RefineResult{}, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "recompose is only available for catalog_main hero")
	}
	runID := uuid.NewString()
	if err := s.ledger.Reserve(ctx, userID, runID, 1, "reserve:"+idemKey); err != nil {
		return RefineResult{}, err
	}

	prompt, err := s.planRecomposedHeroPrompt(ctx, proj, sec, internal, sources, instruction)
	if err != nil {
		_ = s.ledger.Release(ctx, userID, runID, 1, "release:"+idemKey, "主图换构图失败释放额度")
		return RefineResult{}, err
	}
	return s.executeSingleImageRefine(ctx, userID, proj, sec, runID, idemKey, prompt, nil, sources)
}

func (s *Service) planRecomposedHeroPrompt(
	ctx context.Context,
	proj *ProjectRow,
	sec *SectionRow,
	internal *InternalPromptRow,
	sources map[string]NormalizedImage,
	instruction string,
) (string, error) {
	exactCopy, _ := HeroExactCopy(internal.DispatchedPrompt)
	order, imgs := s.collectRecomposeInputs(ctx, proj.UserID, sec, sources)

	var plan HeroRecompositionPlan
	var chosen HeroRecompositionResult
	_, err := s.gateway.ExecuteText(ctx, nil, "RECOMPOSE_PLAN", provider.TextRequest{
		SystemPrompt: "你是 Ozon 主图重构视觉设计师。只返回 JSON，给出 observedFrames、referenceAnchors 和 2 套 candidates，确保至少两项视觉维度差异且保留 exactCopy。referenceAnchors 必须使用 product_reference 的 imageKey（如 R1），candidates[].shot.evidenceImageKeys 必须至少包含一个 R 锚点 key；当存在 exactCopy 时 shot.frame.layout 不能为 none。",
		UserPrompt:   mustJSON(map[string]any{"exactCopy": exactCopy, "instruction": instruction, "product": proj.OzonProduct, "imageOrder": order}),
		Images:       imgs,
		SchemaJSON:   recompositionJSONSchema(),
		SchemaName:   "ozon_hero_recomposition",
	}, &plan, func() error {
		res, serr := SelectHeroRecomposition(plan, order, exactCopy)
		if serr != nil {
			return serr
		}
		chosen = res
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(chosen.EvidenceAssetIDs) == 0 {
		chosen, err = SelectHeroRecomposition(plan, order, exactCopy)
		if err != nil {
			return "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
		}
	}
	templates, _ := s.repo.LoadPromptTemplates(ctx)
	rules := CompileOzonRules(templates, proj.OzonProduct.Composition != nil)
	ozCtx := OzonContext{Version: OzonRuleVersion, Product: proj.OzonProduct, Quantity: ResolveSaleQuantity(proj.OzonProduct), Rules: &rules}
	return BuildRecomposedHeroPrompt(chosen, exactCopy, proj.UserDirection, instruction, ozCtx, nil), nil
}

func (s *Service) collectRecomposeInputs(ctx context.Context, userID string, sec *SectionRow, sources map[string]NormalizedImage) ([]HeroImageOrder, []provider.ImageInput) {
	order := make([]HeroImageOrder, 0, len(sec.ReferenceAssetIDs)+1)
	imgs := make([]provider.ImageInput, 0, len(sec.ReferenceAssetIDs)+1)
	for i, id := range sec.ReferenceAssetIDs {
		if src, ok := sources[id]; ok {
			order = append(order, HeroImageOrder{AssetID: id, ImageKey: fmt.Sprintf("R%d", i+1), Role: "product_reference"})
			imgs = append(imgs, provider.ImageInput{Bytes: src.Bytes, MimeType: "image/png"})
		}
	}
	if sec.CurrentAssetID != nil {
		if curAsset, _ := s.repo.GetAssetByID(ctx, userID, *sec.CurrentAssetID); curAsset != nil {
			if curBytes, err := s.downloadAssetBytes(ctx, curAsset.ObjectKey); err == nil {
				order = append(order, HeroImageOrder{AssetID: curAsset.ID, ImageKey: "H1", Role: "current_hero"})
				imgs = append(imgs, provider.ImageInput{Bytes: curBytes, MimeType: "image/png"})
			}
		}
	}
	return order, imgs
}

func recompositionJSONSchema() json.RawMessage {
	frameSchema := `{"type":"object","properties":{"subject":{"type":"string"},"viewpoint":{"type":"string"},"scale":{"type":"string"},"action":{"type":"string"},"layout":{"type":"string"},"setting":{"type":"string"}},"required":["subject","viewpoint","scale","action","layout","setting"]}`
	shotSchema := `{"type":"object","properties":{"frame":` + frameSchema + `,"composition":{"type":"string"},"fidelity":{"type":"string"},"evidenceImageKeys":{"type":"array","items":{"type":"string"}}},"required":["frame","composition","fidelity","evidenceImageKeys"]}`
	candSchema := `{"type":"object","properties":{"scene":{"type":"string"},"camera":{"type":"string"},"productPlacement":{"type":"string"},"lighting":{"type":"string"},"typography":{"type":"string"},"preservedConstraints":{"type":"string"},"shot":` + shotSchema + `},"required":["scene","camera","productPlacement","lighting","typography","preservedConstraints","shot"]}`
	return json.RawMessage(`{
		"type":"object",
		"properties":{
			"observedFrames":{"type":"array","items":{"type":"object","properties":{"imageKey":{"type":"string"},"frame":` + frameSchema + `},"required":["imageKey","frame"]}},
			"referenceAnchors":{"type":"array","items":{"type":"object","properties":{"imageKey":{"type":"string"},"detail":{"type":"string"}},"required":["imageKey","detail"]}},
			"candidates":{"type":"array","items":` + candSchema + `},
			"approvedOverlayLines":{"type":"array","items":{"type":"string"}}
		},
		"required":["observedFrames","referenceAnchors","candidates"]
	}`)
}
