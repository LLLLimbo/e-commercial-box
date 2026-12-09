package ozon

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// NormalizeOzonPlanPieceLabels normalizes standalone ru-RU multipack piece counts (e.g. "5 дисков" -> "5 шт.").
func NormalizeOzonPlanPieceLabels(copyText string, bindings []QuantityCopyBinding, comp OzonComposition) (string, []QuantityCopyBinding) {
	if comp.Kind != "multipack" || len(bindings) == 0 || len(comp.Members) == 0 {
		return copyText, bindings
	}
	member := comp.Members[0]
	if CanonicalOzonUnit(member.Unit) != string(UnitPiece) {
		return copyText, bindings
	}
	lines := strings.Split(copyText, "\n")
	out := make([]QuantityCopyBinding, len(bindings))
	copy(out, bindings)
	for i, b := range out {
		lineIdx := indexOfString(lines, b.Text)
		m := reCountNoun.FindStringSubmatch(b.Text)
		if lineIdx < 0 || b.MemberID != member.ID || len(m) != 3 {
			continue
		}
		cnt, _ := strconv.Atoi(m[1])
		if cnt == member.Quantity && len(explicitQuantities(b.Text)) == 0 && !reMeasureWord.MatchString(m[2]) && hasCyrillicNounMatch(lines, lineIdx, m[2]) {
			replacement := fmt.Sprintf("%d шт.", member.Quantity)
			lines[lineIdx] = replacement
			out[i].Text = replacement
		}
	}
	return strings.Join(lines, "\n"), out
}

func hasCyrillicNounMatch(lines []string, skipIdx int, noun string) bool {
	target := nounStem(noun)
	for idx, line := range lines {
		if idx == skipIdx {
			continue
		}
		for _, w := range reCyrillicWord.FindAllString(line, -1) {
			if nounStem(w) == target {
				return true
			}
		}
	}
	return false
}

func nounStem(word string) string {
	lower := strings.ToLower(word)
	for _, suf := range []string{"ов", "ев", "ы", "и", "а", "я"} {
		if strings.HasSuffix(lower, suf) && len(lower) > len(suf)+2 {
			return strings.TrimSuffix(lower, suf)
		}
	}
	return lower
}

// NormalizeOzonPlanQuantityLabels translates standalone bound counts and drops stray bindings absent from copy.
func NormalizeOzonPlanQuantityLabels(copyText string, bindings []QuantityCopyBinding, comp OzonComposition, language string) (string, []QuantityCopyBinding) {
	nextCopy, step1Bindings := NormalizeOzonPlanPieceLabels(copyText, bindings, comp)
	if len(step1Bindings) == 0 || strings.EqualFold(strings.TrimSpace(language), "none") {
		return nextCopy, step1Bindings
	}
	members := make(map[string]OzonMember, len(comp.Members))
	for _, m := range comp.Members {
		members[m.ID] = m
	}
	var out []QuantityCopyBinding
	for _, b := range step1Bindings {
		if m, ok := members[b.MemberID]; ok {
			b, nextCopy = normalizeTimesBinding(b, m, nextCopy, language)
		}
		if strings.TrimSpace(b.Text) != "" && strings.Contains(nextCopy, b.Text) {
			out = append(out, b)
		}
	}
	return nextCopy, out
}

func normalizeTimesBinding(b QuantityCopyBinding, m OzonMember, copyText, language string) (QuantityCopyBinding, string) {
	expected := FormatOzonQuantity(m.Quantity, m.Unit, language)
	if expected == "" || !strings.Contains(copyText, b.Text) {
		return b, copyText
	}
	reTimes := regexp.MustCompile(fmt.Sprintf(`(?i)(^|\s)[×x]\s*%d(?:$|\s)`, m.Quantity))
	loc := reTimes.FindStringIndex(b.Text)
	if loc == nil {
		return b, copyText
	}
	prefix := ""
	if strings.HasPrefix(b.Text[loc[0]:loc[1]], " ") {
		prefix = " "
	}
	suffix := ""
	if strings.HasSuffix(b.Text[loc[0]:loc[1]], " ") {
		suffix = " "
	}
	updated := b.Text[:loc[0]] + prefix + expected + suffix + b.Text[loc[1]:]
	nextCopy := strings.Replace(copyText, b.Text, updated, 1)
	b.Text = updated
	return b, nextCopy
}
