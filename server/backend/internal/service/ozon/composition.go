package ozon

import (
	"errors"
	"fmt"
)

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
