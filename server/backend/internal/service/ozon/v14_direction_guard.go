package ozon

import (
	"fmt"
	"strings"
)

// ValidateAndNormalizeOzonV14Direction strips disallowed crops, enforces textlessScene, and checks hero block & unit rules.
func ValidateAndNormalizeOzonV14Direction(
	art directionResponse,
	plan planResponse,
	hasComposition bool,
	language string,
	userInstruction string,
) (directionResponse, []string) {
	globalTextless := IsOzonTextlessRequest(language, userInstruction)
	var issues []string
	textlessAuxCount := 0
	out := make([]directionSection, len(art.Sections))
	for i, sec := range art.Sections {
		var planSec planSection
		if sec.SectionIndex >= 0 && sec.SectionIndex < len(plan.Sections) {
			planSec = plan.Sections[sec.SectionIndex]
		}
		normSec, secIssues, isTextlessAux := normalizeV14DirectionSection(sec, planSec, hasComposition, globalTextless)
		out[i] = normSec
		issues = append(issues, secIssues...)
		if isTextlessAux {
			textlessAuxCount++
		}
	}
	if !globalTextless && len(out) >= 5 && textlessAuxCount > 1 {
		issues = append(issues, fmt.Sprintf("分镜中共有 %d 张无字附图，超过上限 1 张。", textlessAuxCount))
	}
	art.Sections = out
	return art, issues
}

func normalizeV14DirectionSection(
	sec directionSection,
	planSec planSection,
	hasComposition bool,
	globalTextless bool,
) (directionSection, []string, bool) {
	var issues []string
	isHero := sec.SectionIndex == 0
	isTextless := globalTextless || planSec.TextlessScene

	if planSec.ShotRole != "" && planSec.ShotRole != "detail_closeup" {
		if hasComposition {
			sec.MemberReferenceCrops = nil
		} else {
			sec.ReferenceCrop = nil
		}
	}
	if isTextless {
		sec.TextBlocks = []directionTextBlock{}
		sec.QuantityCopyBindings = nil
	}

	nonEmpty, hasTimes := inspectDirectionTextBlocks(sec.TextBlocks)
	if isHero && !globalTextless && nonEmpty > 3 {
		issues = append(issues, fmt.Sprintf("第 1 张主图叠加文案块共 %d 块，超过上限 3 块（核心品类词 + 至多 1 个卖点标签 + 独立数量徽章）。", nonEmpty))
	}
	if hasComposition && hasTimes {
		issues = append(issues, fmt.Sprintf("第 %d 张禁止使用 ×N 写法，请改用规范俄语单位（如 6 шт. / 2 пары / 4 рул.）。", sec.SectionIndex+1))
	}
	return sec, issues, (!isHero && nonEmpty == 0)
}

func inspectDirectionTextBlocks(blocks []directionTextBlock) (nonEmpty int, hasTimes bool) {
	for _, b := range blocks {
		if strings.TrimSpace(b.Text) != "" {
			nonEmpty++
			if HasForbiddenTimesQuantity(b.Text) {
				hasTimes = true
			}
		}
	}
	return nonEmpty, hasTimes
}
