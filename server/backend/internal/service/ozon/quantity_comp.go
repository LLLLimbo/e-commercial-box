package ozon

import (
	"regexp"
	"strconv"
	"strings"
)

func assertCompositionQuantityCopy(text string, comp *OzonComposition, memberIDs []string, bindings []QuantityCopyBinding) error {
	if HasForbiddenTimesQuantity(text) {
		return ErrOzonQuantityCopy
	}
	found := compositionQuantities(text, comp)
	members, selected := buildMemberSelection(comp.Members, memberIDs)
	bound, err := bindExplicitCopyPhrases(text, found, members, selected, bindings)
	if err != nil {
		return err
	}
	sale := compositionSaleQuantity(comp)
	for fi, q := range found {
		if _, ok := bound[fi]; ok {
			continue
		}
		if err := validateUnboundQuantity(text, q, comp.Members, members, selected, sale); err != nil {
			return err
		}
	}
	return nil
}

func buildMemberSelection(list []OzonMember, memberIDs []string) (map[string]OzonMember, map[string]bool) {
	members := make(map[string]OzonMember, len(list))
	selected := make(map[string]bool)
	for _, m := range list {
		members[m.ID] = m
		if len(memberIDs) == 0 {
			selected[m.ID] = true
		}
	}
	for _, id := range memberIDs {
		selected[id] = true
	}
	return members, selected
}

func bindExplicitCopyPhrases(
	text string,
	found []parsedQty,
	members map[string]OzonMember,
	selected map[string]bool,
	bindings []QuantityCopyBinding,
) (map[int]string, error) {
	bound := make(map[int]string)
	for _, b := range bindings {
		m, ok := members[b.MemberID]
		if !ok || !selected[m.ID] || strings.TrimSpace(b.Text) == "" {
			return nil, ErrOzonQuantityCopy
		}
		idx := strings.Index(text, b.Text)
		if idx < 0 {
			return nil, ErrOzonQuantityCopy
		}
		matchedAny := false
		for fi, q := range found {
			if q.Start >= idx && q.End <= idx+len(b.Text) {
				matchedAny = true
				if !sameQty(q.Value, q.Unit, m.Quantity, m.Unit) {
					return nil, ErrOzonQuantityCopy
				}
				bound[fi] = m.ID
			}
		}
		if !matchedAny {
			return nil, ErrOzonQuantityCopy
		}
	}
	return bound, nil
}

func validateUnboundQuantity(
	text string,
	q parsedQty,
	all []OzonMember,
	members map[string]OzonMember,
	selected map[string]bool,
	sale *SaleQuantity,
) error {
	named := membersNamedNear(text, q, all)
	if len(named) != 1 && sameQty(q.Value, q.Unit, sale.Value, sale.Unit) {
		return nil
	}
	var target *OzonMember
	if len(named) == 1 {
		target = &named[0]
	} else if len(named) == 0 && len(selected) == 1 {
		for id := range selected {
			m := members[id]
			target = &m
		}
	}
	if target == nil || !selected[target.ID] || !sameQty(q.Value, q.Unit, target.Quantity, target.Unit) {
		return ErrOzonQuantityCopy
	}
	return nil
}

func compositionQuantities(text string, comp *OzonComposition) []parsedQty {
	out := explicitQuantities(text)
	seen := make(map[int]bool, len(out))
	for _, q := range out {
		seen[q.Start] = true
	}
	for _, m := range comp.Members {
		u := strings.TrimSpace(m.Unit)
		if u == "" {
			continue
		}
		re := regexp.MustCompile(`(?i)([1-9]\d*)\s*` + regexp.QuoteMeta(u))
		for _, idx := range re.FindAllStringSubmatchIndex(text, -1) {
			if seen[idx[0]] {
				continue
			}
			val, _ := strconv.Atoi(text[idx[2]:idx[3]])
			out = append(out, parsedQty{Text: text[idx[0]:idx[1]], Value: val, Unit: u, Start: idx[0], End: idx[1]})
			seen[idx[0]] = true
		}
	}
	return out
}

func membersNamedNear(text string, q parsedQty, members []OzonMember) []OzonMember {
	lo := maxInt(0, q.Start-60)
	hi := minInt(len(text), q.End+60)
	window := strings.ToLower(text[lo:hi])
	var out []OzonMember
	for _, m := range members {
		if strings.Contains(window, strings.ToLower(m.Name)) {
			out = append(out, m)
		}
	}
	return out
}
