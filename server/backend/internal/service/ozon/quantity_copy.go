package ozon

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var (
	reMeasureWord  = regexp.MustCompile(`(?i)^(?:(?:милли|санти|деци|кило)?метр|(?:милли|кило)?грамм|(?:милли)?литр|секунд|минут|час|дн|день|недел|месяц|год|лет|ватт|вольт|градус|процент|оборот|режим|скорост)`)
	reCyrillicWord = regexp.MustCompile(`\p{Cyrillic}+`)
	reCountNoun    = regexp.MustCompile(`^([1-9]\d*) (\p{Cyrillic}{3,})$`)
	reLabelPrefix  = regexp.MustCompile(`(?i)^(?:售卖数量|销售数量|包装数量|件数|数量|количество(?:\s+в\s+упаковке)?|quantity)\s*[:：=]\s*`)
)

var ErrOzonQuantityCopy = errors.New("Ozon 文案含没有有效输入依据的售卖数量，请核对原始数量资料或删除相应文案；尚未提交生图。")

// CompatibleOzonSaleQuantity validates that optional saleQuantity text matches confirmed composition.
func CompatibleOzonSaleQuantity(text string, comp *OzonComposition) bool {
	if strings.TrimSpace(text) == "" || comp == nil {
		return true
	}
	cleaned := reLabelPrefix.ReplaceAllString(strings.TrimSpace(text), "")
	exp := compositionSaleQuantity(comp)
	if rePureInt.MatchString(cleaned) {
		v, _ := strconv.Atoi(cleaned)
		return sameQty(v, "件", exp.Value, exp.Unit)
	}
	vals := explicitQuantities(cleaned)
	return len(vals) == 1 && vals[0].Text == cleaned && sameQty(vals[0].Value, vals[0].Unit, exp.Value, exp.Unit)
}

// AssertOzonQuantityCopy checks that all quantity expressions in text match confirmed quantity or composition.
func AssertOzonQuantityCopy(text string, quantity *SaleQuantity, comp *OzonComposition, memberIDs []string, bindings []QuantityCopyBinding) error {
	if comp != nil {
		return assertCompositionQuantityCopy(text, comp, memberIDs, bindings)
	}
	found := explicitQuantities(text)
	var allowed []parsedQty
	if quantity != nil {
		allowed = explicitQuantities(quantity.Text)
	}
	for _, v := range found {
		if !matchesAnyAllowedQty(v, allowed) {
			return ErrOzonQuantityCopy
		}
	}
	return nil
}

func matchesAnyAllowedQty(v parsedQty, allowed []parsedQty) bool {
	for _, a := range allowed {
		if sameQty(v.Value, v.Unit, a.Value, a.Unit) {
			return true
		}
	}
	return false
}

func indexOfString(list []string, target string) int {
	for i, s := range list {
		if s == target {
			return i
		}
	}
	return -1
}
