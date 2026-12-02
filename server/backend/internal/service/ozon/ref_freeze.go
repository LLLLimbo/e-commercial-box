package ozon

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

var ErrOzonReferenceChanged = errors.New("Ozon 成员参考的原图已变更，未发起生图请求")

// FreezeOzonReferenceView freezes a single-product detail crop or whole-product crop before approval.
func FreezeOzonReferenceView(
	crop *ReferenceCrop,
	productCrop *ReferenceCrop,
	referenceIDs []string,
	sources map[string]NormalizedImage,
	prompt string,
	isHero bool,
	anchorAssetID string,
	variantOverview bool,
) *OzonReferenceSelection {
	if variantOverview {
		return nil
	}
	type cand struct {
		c       *ReferenceCrop
		product bool
	}
	var candidates []cand
	if !isHero {
		candidates = append(candidates, cand{c: crop, product: false})
	}
	candidates = append(candidates, cand{c: productCrop, product: true})

	refSet := toSet(referenceIDs)
	for _, item := range candidates {
		if sel := tryFreezeSingleCandidate(item.c, item.product, refSet, sources, prompt, anchorAssetID); sel != nil {
			return sel
		}
	}
	return nil
}

func tryFreezeSingleCandidate(
	c *ReferenceCrop,
	isProduct bool,
	refSet map[string]bool,
	sources map[string]NormalizedImage,
	prompt, anchorAssetID string,
) *OzonReferenceSelection {
	if c == nil || (isProduct && c.AssetID != anchorAssetID) || !refSet[c.AssetID] || !validCropBounds(*c) {
		return nil
	}
	src, ok := sources[c.AssetID]
	if !ok {
		return nil
	}
	if _, err := CropNormalized(src.Bytes, *c); err != nil {
		return nil
	}
	kind := ""
	if isProduct {
		kind = "product"
	}
	ph := sha256Hex([]byte(prompt))
	return &OzonReferenceSelection{
		Version:    1,
		PromptHash: ph,
		Single: &OzonReferenceView{
			Crop: *c, Kind: kind, IncludeSelectedContext: true, SourceHash: src.SHA256, PromptHash: ph,
		},
	}
}

// FreezeOzonMemberReferences isolates per-member crops so each member keeps its own original pixels.
func FreezeOzonMemberReferences(
	memberIDs []string,
	crops []MemberReferenceCrop,
	refs []OzonReference,
	referenceIDs []string,
	sources map[string]NormalizedImage,
	prompt string,
	includeSourceContext bool,
) (*OzonReferenceSelection, error) {
	refByID := indexReferencesByID(refs)
	refSet, memSet := toSet(referenceIDs), toSet(memberIDs)
	covered := make(map[string]bool)
	var views []OzonMemberViewItem

	for _, mc := range crops {
		if !eligibleMemberCrop(mc, memSet, covered, refSet, refByID) {
			continue
		}
		src, ok := sources[mc.Crop.AssetID]
		if !ok {
			return nil, errors.New("Ozon 成员原始参考图已移除")
		}
		if _, err := CropNormalized(src.Bytes, mc.Crop); err != nil {
			continue
		}
		cCopy := mc.Crop
		views = append(views, OzonMemberViewItem{
			AssetID: mc.Crop.AssetID, MemberIDs: []string{mc.MemberID}, Crop: &cCopy, SourceHash: src.SHA256,
		})
		covered[mc.MemberID] = true
	}

	views = appendUncoveredMemberViews(views, referenceIDs, refByID, memSet, covered, sources, includeSourceContext)
	for _, id := range memberIDs {
		if !covered[id] {
			return nil, errors.New("售卖成员缺少完整参考，请修正素材关联后重新创建任务")
		}
	}
	return &OzonReferenceSelection{Version: 2, PromptHash: sha256Hex([]byte(prompt)), Views: views}, nil
}

func eligibleMemberCrop(
	mc MemberReferenceCrop,
	memSet, covered, refSet map[string]bool,
	refByID map[string]OzonReference,
) bool {
	if !memSet[mc.MemberID] || covered[mc.MemberID] || !refSet[mc.Crop.AssetID] || !validCropBounds(mc.Crop) {
		return false
	}
	return containsStr(refByID[mc.Crop.AssetID].MemberIDs, mc.MemberID)
}

func appendUncoveredMemberViews(
	views []OzonMemberViewItem,
	referenceIDs []string,
	refByID map[string]OzonReference,
	memSet, covered map[string]bool,
	sources map[string]NormalizedImage,
	includeContext bool,
) []OzonMemberViewItem {
	for _, assetID := range referenceIDs {
		mids := filterMemberIDs(refByID[assetID].MemberIDs, memSet)
		if !includeContext && hasCroppedAsset(views, assetID) && len(mids) > 0 && allCovered(mids, covered) {
			continue
		}
		src := sources[assetID]
		views = append(views, OzonMemberViewItem{
			AssetID: assetID, MemberIDs: mids, Crop: nil, SourceHash: src.SHA256,
		})
		for _, id := range mids {
			covered[id] = true
		}
	}
	return views
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
