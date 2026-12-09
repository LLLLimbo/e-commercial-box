package ozon

import "strings"

// ValidateOzonAnalysis validates and normalizes LLM analysis output against source IDs, overrides, and quantity rules.
func ValidateOzonAnalysis(raw OzonAnalysis, ctx OzonContext) (OzonAnalysis, error) {
	if err := ValidateOzonReferenceOverrides(ctx.SourceAssetIDs, ctx.AnchorAssetID, ctx.Product, ctx.ReferenceOverrides); err != nil {
		return OzonAnalysis{}, err
	}
	if strings.TrimSpace(raw.Identity) == "" {
		return OzonAnalysis{}, ErrAnalysisInvalid
	}
	refs, err := mergeAnalyzedReferences(raw.References, ctx)
	if err != nil {
		return OzonAnalysis{}, err
	}
	facts, err := validateAnalyzedFacts(raw.Facts, refs, ctx)
	if err != nil {
		return OzonAnalysis{}, err
	}
	points := validateSellingPoints(raw.SellingPoints, facts)
	return OzonAnalysis{Identity: raw.Identity, References: refs, Facts: facts, SellingPoints: points}, nil
}

func mergeAnalyzedReferences(pred []OzonReference, ctx OzonContext) ([]OzonReference, error) {
	srcSet := toSet(ctx.SourceAssetIDs)
	predByID := make(map[string]OzonReference, len(pred))
	for _, r := range pred {
		if !srcSet[r.AssetID] || predByID[r.AssetID].AssetID != "" {
			return nil, ErrAnalysisInvalid
		}
		predByID[r.AssetID] = r
	}
	if len(predByID) != len(srcSet) {
		return nil, ErrAnalysisInvalid
	}
	ovrByID := indexReferencesByID(ctx.ReferenceOverrides)
	memberSet := memberIDSet(ctx.Product.Composition)
	out := make([]OzonReference, 0, len(ctx.SourceAssetIDs))
	for _, id := range ctx.SourceAssetIDs {
		out = append(out, buildMergedRef(id, predByID[id], ovrByID[id], ctx.Product.Composition != nil, memberSet))
	}
	if out[0].AssetID == ctx.AnchorAssetID && out[0].Role != "same_product" {
		return nil, ErrAnchorInvalid
	}
	return out, nil
}

func buildMergedRef(id string, p, o OzonReference, hasComp bool, memberSet map[string]bool) OzonReference {
	hasOvr := o.AssetID != ""
	role := p.Role
	if hasOvr && o.Role != "" {
		role = o.Role
	}
	bindings := resolveMemberBindings(hasComp, hasOvr, o, p, role, memberSet)
	if role == "bundle_member" && len(bindings) == 0 {
		role = "excluded"
	}
	reason := firstStr(o.Reason, p.Reason)
	locator := firstStr(o.Locator, p.Locator)
	if role == "excluded" {
		locator = ""
	}
	return OzonReference{
		AssetID: id, Role: role, Reason: reason, VariantConfirmed: hasOvr && o.VariantConfirmed, MemberIDs: bindings, Locator: locator,
	}
}

func firstStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func resolveMemberBindings(hasComp, hasOvr bool, o, p OzonReference, role string, valid map[string]bool) []string {
	if hasOvr && len(o.MemberIDs) > 0 {
		return o.MemberIDs
	}
	if !hasComp || !AllowsMemberBinding(role) || !AllowsMemberBinding(p.Role) {
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, id := range p.MemberIDs {
		if valid[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
