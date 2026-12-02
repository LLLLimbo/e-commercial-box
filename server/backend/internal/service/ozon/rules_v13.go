package ozon

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrAnalysisInvalid    = errors.New("Ozon 商品分析结果不完整或引用了无效来源")
	ErrAnchorInvalid      = errors.New("第一张参考图必须作为商品身份依据")
	ErrReferenceForbidden = errors.New("Ozon 分镜选择了仅供信息使用、未确认的变体或不一致参考图")
)

// AllowsMemberBinding reports whether a reference role may supply appearance pixels for composition members.
func AllowsMemberBinding(role string) bool {
	switch role {
	case "", "product_identity", "same_product", "detail", "angle", "bundle_member":
		return true
	default:
		return false
	}
}

// ValidateOzonReferenceOverrides checks reference override bindings against product composition.
func ValidateOzonReferenceOverrides(sourceIDs []string, anchorID string, product OzonProduct, overrides []OzonReference) error {
	srcSet := toSet(sourceIDs)
	seen := make(map[string]bool, len(overrides))
	for _, row := range overrides {
		if seen[row.AssetID] {
			return fmt.Errorf("参考图不能重复: %s", row.AssetID)
		}
		seen[row.AssetID] = true
		if !srcSet[row.AssetID] {
			return errors.New("参考图分类包含已移除的素材，请重新确认")
		}
		if row.AssetID == anchorID && row.Role != "same_product" {
			return ErrAnchorInvalid
		}
		if err := checkMemberBinding(product.Composition, row); err != nil {
			return err
		}
	}
	return nil
}

func checkMemberBinding(comp *OzonComposition, row OzonReference) error {
	if row.Role == "bundle_member" && len(row.MemberIDs) == 0 {
		return errors.New("套装成员参考图至少需要关联一个成员")
	}
	if len(row.MemberIDs) == 0 && strings.TrimSpace(row.Locator) == "" {
		return nil
	}
	if comp == nil {
		return errors.New("只有已确认套装构成的 Ozon 商品可以关联成员参考图")
	}
	if !AllowsMemberBinding(row.Role) {
		return errors.New("这类参考图不能作为套装成员的外观依据")
	}
	validMembers := memberIDSet(comp)
	for _, id := range row.MemberIDs {
		if !validMembers[id] {
			return errors.New("参考图关联了不存在的套装成员")
		}
	}
	return nil
}

// IsOzonPixelReference reports whether a classified reference may supply image pixels.
func IsOzonPixelReference(r OzonReference, allowVariants bool) bool {
	if r.Role == "same_product" || r.Role == "detail" || r.Role == "angle" {
		return true
	}
	if r.Role == "bundle_member" && len(r.MemberIDs) > 0 {
		return true
	}
	return allowVariants && r.Role == "variant" && r.VariantConfirmed
}

// OzonPixelReferences filters and validates pixel reference IDs, always anchoring on AnchorAssetID.
func OzonPixelReferences(ctx OzonContext, requested []string, allowVariants bool) ([]string, error) {
	if ctx.Analysis == nil {
		return nil, errors.New("Ozon 商品分析尚未完成")
	}
	allowed := make(map[string]bool)
	for _, r := range ctx.Analysis.References {
		if IsOzonPixelReference(r, allowVariants) {
			allowed[r.AssetID] = true
		}
	}
	out := []string{ctx.AnchorAssetID}
	seen := map[string]bool{ctx.AnchorAssetID: true}
	for _, id := range requested {
		if !allowed[id] {
			return nil, ErrReferenceForbidden
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}

func memberIDSet(comp *OzonComposition) map[string]bool {
	m := map[string]bool{}
	if comp == nil {
		return m
	}
	for _, mem := range comp.Members {
		m[mem.ID] = true
	}
	return m
}
