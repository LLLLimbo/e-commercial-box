package ozon

func validCropBounds(c ReferenceCrop) bool {
	return c.X >= 0 && c.Y >= 0 && c.Width > 0 && c.Height > 0 && c.X+c.Width <= 1 && c.Y+c.Height <= 1
}

func indexReferencesByID(refs []OzonReference) map[string]OzonReference {
	out := make(map[string]OzonReference, len(refs))
	for _, r := range refs {
		out[r.AssetID] = r
	}
	return out
}

func anyMemberMatches(ids []string, req map[string]bool) bool {
	for _, id := range ids {
		if req[id] {
			return true
		}
	}
	return false
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func filterMemberIDs(ids []string, memSet map[string]bool) []string {
	var out []string
	for _, id := range ids {
		if memSet[id] {
			out = append(out, id)
		}
	}
	return out
}

func hasCroppedAsset(views []OzonMemberViewItem, assetID string) bool {
	for _, v := range views {
		if v.AssetID == assetID && v.Crop != nil {
			return true
		}
	}
	return false
}

func allCovered(ids []string, covered map[string]bool) bool {
	for _, id := range ids {
		if !covered[id] {
			return false
		}
	}
	return true
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
