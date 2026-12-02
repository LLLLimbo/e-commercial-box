package ozon

import (
	"errors"
	"fmt"
)

// ValidateOzonDisplay checks composition display rules; the first catalog_main hero MUST be "complete".
func ValidateOzonDisplay(display OzonDisplay, product OzonProduct, isHero bool) error {
	if product.Composition == nil {
		return errors.New("此任务未填写售卖组合")
	}
	if display.Mode != "complete" && display.Mode != "members" && display.Mode != "detail" {
		return fmt.Errorf("invalid display mode %q", display.Mode)
	}
	if isHero && display.Mode != "complete" {
		return errors.New("多件商品首张主图必须完整展示售卖组合")
	}
	if len(display.Members) == 0 {
		return errors.New("展示成员不能为空")
	}
	expected := make(map[string]OzonMember, len(product.Composition.Members))
	for _, m := range product.Composition.Members {
		expected[m.ID] = m
	}
	seen := make(map[string]bool, len(display.Members))
	for _, dm := range display.Members {
		if seen[dm.MemberID] {
			return errors.New("本图展示成员重复，请修正分镜")
		}
		seen[dm.MemberID] = true
		mem, ok := expected[dm.MemberID]
		if !ok || dm.Quantity <= 0 || dm.Quantity > mem.Quantity || (display.Mode == "complete" && dm.Quantity != mem.Quantity) {
			return errors.New("本图展示数量与已确认的售卖组成不符，请修正分镜")
		}
	}
	if display.Mode == "complete" && len(seen) != len(expected) {
		return errors.New("整套展示必须包含全部售卖成员")
	}
	return nil
}

// CompositionReferenceIDs selects valid pixel reference IDs covering every required member in display.
func CompositionReferenceIDs(ctx OzonContext, display OzonDisplay, requested []string) ([]string, error) {
	if ctx.Analysis == nil {
		return nil, errors.New("Ozon 商品分析尚未完成")
	}
	valid := make(map[string]OzonReference)
	for _, r := range ctx.Analysis.References {
		if r.Role == "same_product" || r.Role == "detail" || r.Role == "angle" || r.Role == "bundle_member" {
			valid[r.AssetID] = r
		}
	}
	reqMembers := make(map[string]bool, len(display.Members))
	for _, dm := range display.Members {
		reqMembers[dm.MemberID] = true
	}
	selected := make(map[string]bool)
	for _, id := range requested {
		if ref, ok := valid[id]; ok && anyMemberMatches(ref.MemberIDs, reqMembers) {
			selected[id] = true
		}
	}
	for _, dm := range display.Members {
		if err := ensureMemberCovered(dm.MemberID, valid, selected); err != nil {
			return nil, err
		}
	}
	allAllowed, err := OzonPixelReferences(ctx, mapKeys(selected), false)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(allAllowed))
	for _, id := range allAllowed {
		if selected[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func ensureMemberCovered(memberID string, valid map[string]OzonReference, selected map[string]bool) error {
	var firstCandidate string
	for id, ref := range valid {
		if containsStr(ref.MemberIDs, memberID) {
			if selected[id] {
				return nil
			}
			if firstCandidate == "" {
				firstCandidate = id
			}
		}
	}
	if firstCandidate == "" {
		return fmt.Errorf("售卖成员缺少有效外观参考: %s", memberID)
	}
	selected[firstCandidate] = true
	return nil
}
