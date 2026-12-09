package ozon

import (
	"strings"
	"unicode"
)

var validSellingPointCategories = map[string]bool{
	"function_benefit": true, "material_craft": true, "spec_capacity": true,
	"usage_scene": true, "convenience_storage": true, "bundle_value": true,
}

func validateSellingPoints(raw []OzonSellingPoint, facts []OzonFact) []OzonSellingPoint {
	if len(raw) == 0 {
		return nil
	}
	keptFacts := make(map[string]bool, len(facts))
	for _, f := range facts {
		keptFacts[f.ID] = true
	}
	seenIDs := make(map[string]bool, len(raw))
	out := make([]OzonSellingPoint, 0, len(raw))
	for _, sp := range raw {
		if !validSellingPointFields(sp) || seenIDs[sp.ID] || normalizeSpCmp(sp.Feature) == normalizeSpCmp(sp.Benefit) {
			continue
		}
		validFacts := filterFactIDs(sp.FactIDs, keptFacts)
		if len(validFacts) == 0 {
			continue
		}
		seenIDs[sp.ID] = true
		sp.FactIDs = validFacts
		out = append(out, sp)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func validSellingPointFields(sp OzonSellingPoint) bool {
	if strings.TrimSpace(sp.ID) == "" || strings.TrimSpace(sp.BuyerNeed) == "" ||
		strings.TrimSpace(sp.Feature) == "" || strings.TrimSpace(sp.Benefit) == "" ||
		strings.TrimSpace(sp.ClaimBoundary) == "" {
		return false
	}
	if !validSellingPointCategories[sp.Category] {
		return false
	}
	if sp.Basis != "direct" && sp.Basis != "inferred" {
		return false
	}
	return sp.Priority == "high" || sp.Priority == "medium" || sp.Priority == "low"
}

func filterFactIDs(ids []string, kept map[string]bool) []string {
	var out []string
	for _, id := range ids {
		if kept[id] {
			out = append(out, id)
		}
	}
	return out
}

func normalizeSpCmp(v string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(v) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
