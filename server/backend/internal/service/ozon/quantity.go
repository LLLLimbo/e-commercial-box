package ozon

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const unitPat = ozonUnitPattern

var (
	reExplicitUnit = regexp.MustCompile(`(?i)([1-9]\d*)\s*(` + unitPat + `)`)
	reLabeledQty   = regexp.MustCompile(`(?i)(?:售卖数量|销售数量|包装数量|件数|数量|количество(?:\s+в\s+упаковке)?|quantity)\s*[:：=]\s*([1-9]\d*)(?:\s*$|[\n;,；])`)
	rePureInt      = regexp.MustCompile(`^[1-9]\d*$`)
)

type parsedQty struct {
	Text  string
	Value int
	Unit  string
	Start int
	End   int
}

func explicitQuantities(text string) []parsedQty {
	matches := reExplicitUnit.FindAllStringSubmatchIndex(text, -1)
	out := make([]parsedQty, 0, len(matches))
	for _, idx := range matches {
		if idx[0] > 0 && isDigitOrSep(text[idx[0]-1]) {
			continue
		}
		if idx[1] < len(text) {
			nextRune, _ := utf8.DecodeRuneInString(text[idx[1]:])
			if unicode.IsLetter(nextRune) || unicode.IsDigit(nextRune) {
				continue
			}
		}
		val, err := strconv.Atoi(text[idx[2]:idx[3]])
		if err != nil {
			continue
		}
		out = append(out, parsedQty{
			Text: strings.TrimSpace(text[idx[0]:idx[1]]), Value: val, Unit: text[idx[4]:idx[5]], Start: idx[0], End: idx[1],
		})
	}
	if len(out) == 0 {
		if m := reLabeledQty.FindStringSubmatch(text); len(m) == 2 {
			if val, err := strconv.Atoi(m[1]); err == nil {
				out = append(out, parsedQty{Text: m[1] + " 件", Value: val, Unit: "件"})
			}
		}
	}
	return out
}

func isDigitOrSep(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.' || b == ','
}

// ResolveSaleQuantity resolves sale quantity strictly by priority:
// composition > dedicated saleQuantity > attributes > title.
func ResolveSaleQuantity(product OzonProduct) *SaleQuantity {
	if product.Composition != nil {
		return compositionSaleQuantity(product.Composition)
	}
	if sq := strings.TrimSpace(product.SaleQuantity); sq != "" {
		return resolveDedicatedSaleQty(sq)
	}
	for _, src := range []struct{ id, txt string }{
		{"input:attributes", product.Attributes},
		{"input:title", product.Title},
	} {
		vals := explicitQuantities(src.txt)
		if len(vals) == 0 {
			continue
		}
		if singleUniqueQty(vals) {
			return &SaleQuantity{Text: vals[0].Text, Value: vals[0].Value, Unit: vals[0].Unit, SourceID: src.id, SourceText: src.txt}
		}
		return nil
	}
	return nil
}

func resolveDedicatedSaleQty(sq string) *SaleQuantity {
	if rePureInt.MatchString(sq) {
		val, _ := strconv.Atoi(sq)
		return &SaleQuantity{Text: sq + " 件", Value: val, Unit: "件", SourceID: "input:saleQuantity", SourceText: sq}
	}
	vals := explicitQuantities(sq)
	if len(vals) == 0 {
		return nil
	}
	txt := vals[0].Text
	if len(vals) > 1 {
		txt = sq
	}
	return &SaleQuantity{Text: txt, Value: vals[0].Value, Unit: vals[0].Unit, SourceID: "input:saleQuantity", SourceText: sq}
}

func singleUniqueQty(vals []parsedQty) bool {
	uniq := make(map[string]struct{}, len(vals))
	for _, v := range vals {
		uniq[fmt.Sprintf("%d:%s", v.Value, strings.ToLower(v.Unit))] = struct{}{}
	}
	return len(uniq) == 1
}

func compositionSaleQuantity(comp *OzonComposition) *SaleQuantity {
	val := comp.Members[0].Quantity
	unit := comp.Members[0].Unit
	if comp.Kind == "bundle" {
		val = 1
		unit = "套"
	}
	txt := fmt.Sprintf("%d %s", val, unit)
	return &SaleQuantity{Text: txt, Value: val, Unit: unit, SourceID: "input:composition", SourceText: txt}
}

func sameQty(aVal int, aUnit string, bVal int, bUnit string) bool {
	return aVal == bVal && AreOzonUnitsCompatible(aUnit, bUnit)
}
