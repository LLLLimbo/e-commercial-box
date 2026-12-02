package ozon

import "errors"

// ResolveOzonReferenceBytes materializes cropped or full reference PNGs and checks SHA-256 identity.
func ResolveOzonReferenceBytes(
	sel *OzonReferenceSelection,
	referenceIDs []string,
	sources map[string]NormalizedImage,
	prompt string,
	allowCrop bool,
) ([][]byte, *OzonReferenceSelection, error) {
	full := make([][]byte, 0, len(referenceIDs))
	for _, id := range referenceIDs {
		src, ok := sources[id]
		if !ok {
			return nil, nil, errors.New("Ozon 原始参考图已移除")
		}
		full = append(full, src.Bytes)
	}
	if sel == nil || !allowCrop || sel.PromptHash != sha256Hex([]byte(prompt)) {
		if sel != nil && sel.Version == 2 {
			if err := verifyMemberViewHashes(sel.Views, referenceIDs, sources); err != nil {
				return nil, nil, err
			}
		}
		return full, nil, nil
	}
	if sel.Version == 2 {
		imgs, err := resolveMemberViews(sel.Views, referenceIDs, sources)
		return imgs, sel, err
	}
	if sel.Single == nil {
		return full, nil, nil
	}
	imgs, err := resolveSingleView(sel.Single, referenceIDs, sources)
	return imgs, sel, err
}

func verifyMemberViewHashes(views []OzonMemberViewItem, referenceIDs []string, sources map[string]NormalizedImage) error {
	refSet := toSet(referenceIDs)
	for _, v := range views {
		if refSet[v.AssetID] && sources[v.AssetID].SHA256 != v.SourceHash {
			return ErrOzonReferenceChanged
		}
	}
	return nil
}

func resolveMemberViews(views []OzonMemberViewItem, referenceIDs []string, sources map[string]NormalizedImage) ([][]byte, error) {
	refSet := toSet(referenceIDs)
	out := make([][]byte, 0, len(views))
	for _, v := range views {
		if !refSet[v.AssetID] {
			return nil, errors.New("已保存的 Ozon 成员来源无效")
		}
		src := sources[v.AssetID]
		if src.SHA256 != v.SourceHash {
			return nil, ErrOzonReferenceChanged
		}
		if v.Crop == nil {
			out = append(out, src.Bytes)
			continue
		}
		cropped, err := CropNormalized(src.Bytes, *v.Crop)
		if err != nil {
			return nil, err
		}
		out = append(out, cropped)
	}
	return out, nil
}

func resolveSingleView(v *OzonReferenceView, referenceIDs []string, sources map[string]NormalizedImage) ([][]byte, error) {
	src, ok := sources[v.Crop.AssetID]
	if !ok {
		return nil, errors.New("Ozon 原始参考图已移除")
	}
	if src.SHA256 != v.SourceHash {
		return nil, ErrOzonReferenceChanged
	}
	cropped, err := CropNormalized(src.Bytes, v.Crop)
	if err != nil {
		return nil, err
	}
	out := [][]byte{cropped}
	if !v.IncludeSelectedContext {
		return out, nil
	}
	for _, id := range referenceIDs {
		if v.Kind == "product" && id == v.Crop.AssetID {
			continue
		}
		out = append(out, sources[id].Bytes)
	}
	return out, nil
}
