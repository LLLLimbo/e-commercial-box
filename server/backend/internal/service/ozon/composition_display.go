package ozon

import (
	"errors"
	"fmt"
)

var validPresentations = map[string]bool{"": true, "countable": true, "grouped": true, "bulk": true}

// ValidateOzonDisplay checks composition display rules; the first catalog_main hero MUST be "complete".
func ValidateOzonDisplay(display OzonDisplay, product OzonProduct, isHero bool) error {
	_, err := NormalizeAndValidateOzonDisplay(display, product, isHero, OzonRuleVersion)
	return err
}

// NormalizeAndValidateOzonDisplay validates composition display and normalizes V14 member presentations.
func NormalizeAndValidateOzonDisplay(display OzonDisplay, product OzonProduct, isHero bool, ruleVersion int) (OzonDisplay, error) {
	if err := checkDisplayHeader(display, product, isHero); err != nil {
		return display, err
	}
	expected := make(map[string]OzonMember, len(product.Composition.Members))
	for _, m := range product.Composition.Members {
		expected[m.ID] = m
	}
	seen := make(map[string]bool, len(display.Members))
	norm := make([]OzonDisplayMember, len(display.Members))
	for i, dm := range display.Members {
		normalized, err := normalizeDisplayMember(dm, display.Mode, expected, seen, ruleVersion)
		if err != nil {
			return display, err
		}
		norm[i] = normalized
	}
	if display.Mode == "complete" && len(seen) != len(expected) {
		return display, errors.New("整套展示必须包含全部售卖成员")
	}
	display.Members = norm
	return display, nil
}

func checkDisplayHeader(display OzonDisplay, product OzonProduct, isHero bool) error {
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
	return nil
}

func normalizeDisplayMember(
	dm OzonDisplayMember,
	mode string,
	expected map[string]OzonMember,
	seen map[string]bool,
	ruleVersion int,
) (OzonDisplayMember, error) {
	if seen[dm.MemberID] {
		return dm, errors.New("本图展示成员重复，请修正分镜")
	}
	seen[dm.MemberID] = true
	mem, ok := expected[dm.MemberID]
	if !ok || dm.Quantity <= 0 || dm.Quantity > mem.Quantity || (mode == "complete" && dm.Quantity != mem.Quantity) {
		return dm, errors.New("本图展示数量与已确认的售卖组成不符，请修正分镜")
	}
	if !validPresentations[dm.Presentation] {
		return dm, fmt.Errorf("invalid member presentation %q", dm.Presentation)
	}
	if ruleVersion >= 14 {
		if dm.Quantity >= 20 && (dm.Presentation == "" || dm.Presentation == "countable") {
			dm.Presentation = "bulk"
		} else if dm.Presentation == "" {
			dm.Presentation = DefaultMemberPresentation(dm.Quantity)
		}
	}
	return dm, nil
}
