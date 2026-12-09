package ozon

import (
	"fmt"
	"strings"
)

func validateV14AuxSlots(
	plan planResponse,
	heroCount int,
	globalTextless bool,
	pointByID map[string]bool,
) ([]string, V14PlanMetrics) {
	auxStart := 0
	if heroCount > 0 && len(plan.Sections) > 0 {
		auxStart = 1
	}
	roles := make(map[string]bool)
	var m V14PlanMetrics
	for i := auxStart; i < len(plan.Sections); i++ {
		role := plan.Sections[i].ShotRole
		if role == "" {
			role = "feature_benefit"
		}
		roles[role] = true
		if role == "detail_closeup" {
			m.DetailCloseupCount++
		}
		if plan.Sections[i].TextlessScene || strings.TrimSpace(plan.Sections[i].Copy) == "" {
			m.TextlessAuxCount++
		}
	}
	m.DistinctAuxRoles = len(roles)

	var issues []string
	for i, sec := range plan.Sections {
		issues = append(issues, checkSectionSellingPoints(i, sec, heroCount, globalTextless, plan.InsufficientSourceFacts, pointByID)...)
	}
	return issues, m
}

func checkSectionSellingPoints(
	idx int,
	sec planSection,
	heroCount int,
	globalTextless bool,
	insufficientFacts bool,
	pointByID map[string]bool,
) []string {
	var issues []string
	for _, id := range sec.SellingPointIDs {
		if !pointByID[id] {
			issues = append(issues, fmt.Sprintf("第 %d 张引用了不存在的卖点编号 %s。", idx+1, id))
		}
	}
	isAux := heroCount == 0 || idx > 0
	isSpec := sec.ShotRole == "spec_and_contents"
	isTextless := globalTextless || sec.TextlessScene || strings.TrimSpace(sec.Copy) == ""
	if isAux && !isSpec && !isTextless && len(pointByID) > 0 && !insufficientFacts && len(sec.SellingPointIDs) == 0 {
		issues = append(issues, fmt.Sprintf("第 %d 张非规格附图未绑定 sellingPointIds（需绑定 1–2 条买家收益卖点，不能只拍无利益点的外观）。", idx+1))
	}
	return issues
}

func countHighPoints(points []OzonSellingPoint) int {
	cnt := 0
	for _, p := range points {
		if p.Priority == "high" {
			cnt++
		}
	}
	return cnt
}

func calcHighPriorityCoverage(sections []planSection, points []OzonSellingPoint) float64 {
	covered := make(map[string]bool)
	for _, s := range sections {
		for _, id := range s.SellingPointIDs {
			covered[id] = true
		}
	}
	highTotal, highCovered := 0, 0
	for _, p := range points {
		if p.Priority == "high" {
			highTotal++
			if covered[p.ID] {
				highCovered++
			}
		}
	}
	if highTotal == 0 {
		return 1
	}
	return float64(highCovered) / float64(highTotal)
}
