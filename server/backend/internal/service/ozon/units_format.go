package ozon

import (
	"fmt"
	"strings"
)

var (
	enSingularUnits = map[OzonUnitKind]string{
		UnitPair: "pair", UnitSet: "set", UnitRoll: "roll", UnitPack: "pack",
		UnitBox: "box", UnitSheet: "sheet", UnitBottle: "bottle", UnitCan: "can", UnitPiece: "pcs",
	}
	enPluralUnits = map[OzonUnitKind]string{
		UnitPair: "pairs", UnitSet: "sets", UnitRoll: "rolls", UnitPack: "packs",
		UnitBox: "boxes", UnitSheet: "sheets", UnitBottle: "bottles", UnitCan: "cans", UnitPiece: "pcs",
	}
	ruFixedUnits = map[OzonUnitKind]string{
		UnitRoll: "рул.", UnitPack: "уп.", UnitBox: "уп.",
		UnitSheet: "лист.", UnitBottle: "фл.", UnitPiece: "шт.",
	}
	ruDeclinedUnits = map[OzonUnitKind][3]string{
		UnitPair: {"пара", "пары", "пар"},
		UnitSet:  {"набор", "набора", "наборов"},
		UnitCan:  {"банка", "банки", "банок"},
	}
)

func russianPluralForm(n int, forms [3]string) string {
	mod10, mod100 := n%10, n%100
	if mod10 == 1 && mod100 != 11 {
		return forms[0]
	}
	if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
		return forms[1]
	}
	return forms[2]
}

// FormatOzonQuantity formats a quantity and unit in the target language (default ru-RU).
func FormatOzonQuantity(value int, unit, language string) string {
	lang := strings.ToLower(strings.TrimSpace(language))
	if lang == "" {
		lang = "ru-ru"
	}
	if lang == "none" {
		return ""
	}
	kind := OzonUnitKind(CanonicalOzonUnit(unit))
	if strings.HasPrefix(lang, "en") {
		tbl := enPluralUnits
		if value == 1 {
			tbl = enSingularUnits
		}
		if label, ok := tbl[kind]; ok {
			return fmt.Sprintf("%d %s", value, label)
		}
	} else if !strings.HasPrefix(lang, "zh") {
		if label, ok := ruFixedUnits[kind]; ok {
			return fmt.Sprintf("%d %s", value, label)
		}
		if forms, ok := ruDeclinedUnits[kind]; ok {
			return fmt.Sprintf("%d %s", value, russianPluralForm(value, forms))
		}
	}
	return fmt.Sprintf("%d %s", value, strings.TrimSpace(unit))
}
