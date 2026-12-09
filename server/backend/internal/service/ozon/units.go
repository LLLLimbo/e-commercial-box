package ozon

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// OzonUnitKind represents a canonical Ozon sale unit category.
type OzonUnitKind string

const (
	UnitPiece  OzonUnitKind = "piece"
	UnitPair   OzonUnitKind = "pair"
	UnitSet    OzonUnitKind = "set"
	UnitRoll   OzonUnitKind = "roll"
	UnitPack   OzonUnitKind = "pack"
	UnitBox    OzonUnitKind = "box"
	UnitSheet  OzonUnitKind = "sheet"
	UnitBottle OzonUnitKind = "bottle"
	UnitCan    OzonUnitKind = "can"
)

const ozonUnitPattern = `(?:pieces?|pcs?\.?|шт(?:ук(?:и|а)?)?\.?|pairs?|пар[аы]?|sets?|набор(?:а|ов)?|комплект(?:а|ов)?|rolls?|рул\.?|рулон(?:а|ов)?|packs?|уп\.?|упаков(?:ка|ки|ок)|пач(?:ка|ки|ек)|box(?:es)?|кор\.?|короб(?:ка|ки|ок)|sheets?|лист\.?|лист(?:а|ов)?|bottles?|фл\.?|флакон(?:а|ов)?|бутыл(?:ка|ки|ок)|cans?|банок|банка|банки|件|个|只|双|套|盒|包|组|袋|瓶|罐|卷|对|张|把|条|支|根|块|片)`

var unitMatchers = []struct {
	kind OzonUnitKind
	re   *regexp.Regexp
}{
	{UnitPair, regexp.MustCompile(`(?i)^(?:pairs?|пар[аы]?|双|对)$`)},
	{UnitSet, regexp.MustCompile(`(?i)^(?:sets?|набор(?:а|ов)?|комплект(?:а|ов)?|套|组)$`)},
	{UnitRoll, regexp.MustCompile(`(?i)^(?:rolls?|рул\.?|рулон(?:а|ов)?|卷)$`)},
	{UnitPack, regexp.MustCompile(`(?i)^(?:packs?|уп\.?|упаков(?:ка|ки|ок)|пач(?:ка|ки|ек)|包|袋)$`)},
	{UnitBox, regexp.MustCompile(`(?i)^(?:box(?:es)?|кор\.?|короб(?:ка|ки|ок)|盒)$`)},
	{UnitSheet, regexp.MustCompile(`(?i)^(?:sheets?|лист\.?|лист(?:а|ов)?|张)$`)},
	{UnitBottle, regexp.MustCompile(`(?i)^(?:bottles?|фл\.?|флакон(?:а|ов)?|бутыл(?:ка|ки|ок)|瓶)$`)},
	{UnitCan, regexp.MustCompile(`(?i)^(?:cans?|бан(?:ка|ки|ок)|罐)$`)},
	{UnitPiece, regexp.MustCompile(`(?i)^(?:pieces?|pcs?\.?|шт(?:ук(?:и|а)?)?\.?|件|个|只|把|条|支|根|块|片)$`)},
}

var (
	reTextlessDirect   = regexp.MustCompile(`(?i)(?:无字|无文字|不要文字|不加文字|纯无字|纯图片)`)
	reTextlessBoundary = regexp.MustCompile(`(?i)(?:^|\s)(?:纯图|без\s+текста|без\s+надпис\S*|no\s+text|text-?free)`)
	reTimesQty         = regexp.MustCompile(`(?i)(?:^|[\s\n(（,;—-])([×x])\s*([1-9]\d*)`)
	reDimPrefix        = regexp.MustCompile(`\d(?:[.,]\d+)?\s*$`)
	reDimSuffix        = regexp.MustCompile(`(?i)^\s*(?:[×x]\s*\d|(?:мм|см|дм|м|mm|cm|m)(?:$|[^\p{L}\d]))`)
)

// CanonicalOzonUnit maps a localized/variant unit string to a canonical Ozon unit kind.
func CanonicalOzonUnit(unit string) string {
	u := strings.ToLower(strings.TrimSpace(unit))
	for _, m := range unitMatchers {
		if m.re.MatchString(u) {
			return string(m.kind)
		}
	}
	return u
}

// AreOzonUnitsCompatible checks unit compatibility (allowing pack/box interchangeability in Russian).
func AreOzonUnitsCompatible(actual, expected string) bool {
	a, e := CanonicalOzonUnit(actual), CanonicalOzonUnit(expected)
	return a == e || (a == string(UnitPack) && e == string(UnitBox)) || (a == string(UnitBox) && e == string(UnitPack))
}

// IsOzonTextlessRequest reports whether language or instruction asks for a text-free image set.
func IsOzonTextlessRequest(language, instruction string) bool {
	if strings.EqualFold(strings.TrimSpace(language), "none") {
		return true
	}
	text := strings.TrimSpace(instruction)
	if text == "" || reTextlessDirect.MatchString(text) {
		return text != ""
	}
	for _, idx := range reTextlessBoundary.FindAllStringIndex(text, -1) {
		if idx[1] >= len(text) {
			return true
		}
		r, _ := utf8.DecodeRuneInString(text[idx[1]:])
		if strings.ContainsRune(" \t\r\n,.，。；;!！", r) {
			return true
		}
	}
	return false
}

// DefaultMemberPresentation chooses countable / grouped / bulk by physical member quantity.
func DefaultMemberPresentation(quantity int) string {
	if quantity >= 20 {
		return "bulk"
	}
	if quantity >= 5 {
		return "grouped"
	}
	return "countable"
}

// HasForbiddenTimesQuantity returns true when text uses ×N/xN pack notation (ignoring physical dimensions).
func HasForbiddenTimesQuantity(text string) bool {
	for _, m := range reTimesQty.FindAllStringSubmatchIndex(text, -1) {
		opStart, digitsEnd := m[2], m[5]
		if digitsEnd < len(text) {
			nextRune, _ := utf8.DecodeRuneInString(text[digitsEnd:])
			if unicode.IsLetter(nextRune) || unicode.IsDigit(nextRune) {
				continue
			}
		}
		if reDimPrefix.MatchString(text[:opStart]) || reDimSuffix.MatchString(text[digitsEnd:]) {
			continue
		}
		if _, err := strconv.Atoi(text[m[4]:m[5]]); err == nil {
			return true
		}
	}
	return false
}
