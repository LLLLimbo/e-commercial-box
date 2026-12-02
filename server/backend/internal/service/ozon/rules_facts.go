package ozon

import "fmt"

func validateAnalyzedFacts(raw []OzonFact, refs []OzonReference, ctx OzonContext) ([]OzonFact, error) {
	refByID := indexReferencesByID(refs)
	inputSources := ozonInputSourceSet(ctx.Product)
	seen := make(map[string]bool)
	facts := make([]OzonFact, 0, len(raw)+4)
	for _, f := range raw {
		if skipRawFact(f, ctx.Product.Composition != nil) {
			continue
		}
		src, isRef := refByID[f.SourceID]
		if (!isRef && !inputSources[f.SourceID]) || seen[f.ID] {
			return nil, ErrAnalysisInvalid
		}
		seen[f.ID] = true
		if isRef && (src.Role == "excluded" || (src.Role == "variant" && !src.VariantConfirmed)) {
			continue
		}
		facts = append(facts, normalizeFactScope(f, src, isRef))
	}
	return appendAuthoritativeQuantityFacts(facts, ctx), nil
}

func skipRawFact(f OzonFact, hasComp bool) bool {
	if f.Kind == "quantity" || f.ID == "sale_quantity" {
		return true
	}
	return hasComp && (f.Kind == "contents" || f.SourceID == "input:composition")
}

func normalizeFactScope(f OzonFact, src OzonReference, isRef bool) OzonFact {
	if f.MemberID == "" && isRef && len(src.MemberIDs) == 1 {
		f.MemberID = src.MemberIDs[0]
	}
	switch {
	case f.MemberID != "":
		f.Scope = "member"
	case isRef && src.Role == "variant":
		f.Scope = "variant"
	default:
		f.Scope = "product"
	}
	return f
}

func appendAuthoritativeQuantityFacts(facts []OzonFact, ctx OzonContext) []OzonFact {
	qty := ctx.Quantity
	if ctx.Product.Composition != nil {
		qty = compositionSaleQuantity(ctx.Product.Composition)
	}
	if qty != nil {
		facts = append(facts, OzonFact{
			ID: "sale_quantity", Claim: qty.Text, SourceID: qty.SourceID, Kind: "quantity", Scope: "product",
		})
	}
	if ctx.Product.Composition != nil {
		for _, m := range ctx.Product.Composition.Members {
			facts = append(facts,
				OzonFact{ID: "member_contents:" + m.ID, Claim: m.Name, SourceID: "input:composition", Kind: "contents", Scope: "member", MemberID: m.ID},
				OzonFact{ID: "member_quantity:" + m.ID, Claim: fmt.Sprintf("%s %d %s", m.Name, m.Quantity, m.Unit), SourceID: "input:composition", Kind: "quantity", Scope: "member", MemberID: m.ID},
			)
		}
	}
	return facts
}

func ozonInputSourceSet(p OzonProduct) map[string]bool {
	out := map[string]bool{}
	if p.Title != "" {
		out["input:title"] = true
	}
	if p.Attributes != "" {
		out["input:attributes"] = true
	}
	if p.SaleQuantity != "" {
		out["input:saleQuantity"] = true
	}
	if p.Composition != nil {
		out["input:composition"] = true
	}
	return out
}
