package ozon

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// V14PlanMetrics summarizes structural quality metrics for a V14 plan.
type V14PlanMetrics struct {
	DetailCloseupCount     int
	TextlessAuxCount       int
	DistinctAuxRoles       int
	HighPrioritySpCoverage float64
}

// V14PlanValidation returns deterministic V14 rule violations and metrics.
type V14PlanValidation struct {
	Issues  []string
	Metrics V14PlanMetrics
}

var (
	reIsolatedStillLife  = regexp.MustCompile(`(?i)(?:纯白底|白底静物|纯台面静物|纯色底静物|white\s+background\s+still\s+life|isolated\s+product\s+only|бел(?:ом|ого|ый)\s+изолирован\S*|изолированн\S*\s+предметн\S*\s+кадр)`)
	reNegatedClause      = regexp.MustCompile(`(?i)(?:禁止|非|不是|不要|避免|без|without|never|not|no)\s+[^\n.。,;]{0,50}`)
	reUsageSceneCue      = regexp.MustCompile(`(?i)(?:使用|场景|桌面|客厅|厨房|卧室|卫浴|车载|户外|佩戴|穿戴|手持|操作|装入|收纳|猫|狗|宠物|usage|scene|in\s+use|lifestyle|desktop|\bdesk\b|\bkitchen\b|\bliving\b|\bbathroom\b|\bcar\b|\bpet\b|\bhand\b|\bholding\b|\bwearing\b|\bplaying\b|\borganizing\b|\bhanging\b|\bmounted\b|сцен|использован|обстановк|рабоч|стол|домашн|комнат|интерьер|кухн|ванн|спальн|гостин|офис|авто|машин|улиц|прогулк|питомц|кошк|собак|игр|рук[аеуи]|лап[аойу]|держа|ношени|надет|хранен|размещен|бытов)`)
	reUserIsolatedPrompt = regexp.MustCompile(`(?i)(?:纯白底|白底静物|仅静物|isolated\s+still\s+life|white\s+background\s+only)`)
)

// ValidateOzonV14Plan checks selling-point binding, Slot 1 usage-poster, golden first-3, and diversity rules.
func ValidateOzonV14Plan(
	plan planResponse,
	analysis *OzonAnalysis,
	heroCount int,
	detailCount int,
	language string,
	userInstruction string,
) V14PlanValidation {
	_ = detailCount
	globalTextless := IsOzonTextlessRequest(language, userInstruction)
	points := resolvePlanSellingPoints(plan, analysis)
	issues, pointByID := validateV14SellingPoints(points, analysis)
	if heroCount > 0 && len(plan.Sections) > 0 {
		issues = append(issues, validateV14HeroSlot(plan.Sections[0], userInstruction)...)
	}
	auxIssues, metrics := validateV14AuxSlots(plan, heroCount, globalTextless, pointByID)
	issues = append(issues, auxIssues...)
	issues = append(issues, validateV14MultiImageMetrics(plan, heroCount, globalTextless, points, &metrics)...)
	return V14PlanValidation{Issues: issues, Metrics: metrics}
}

func resolvePlanSellingPoints(plan planResponse, analysis *OzonAnalysis) []OzonSellingPoint {
	if len(plan.SellingPoints) > 0 {
		return plan.SellingPoints
	}
	if analysis != nil {
		return analysis.SellingPoints
	}
	return nil
}

func validateV14SellingPoints(points []OzonSellingPoint, analysis *OzonAnalysis) ([]string, map[string]bool) {
	var issues []string
	pointByID := make(map[string]bool, len(points))
	factIDs := collectAnalysisFactIDs(analysis)
	dupReported := false
	for _, sp := range points {
		if pointByID[sp.ID] && !dupReported {
			issues = append(issues, "sellingPoints 编号重复，请保证每条卖点 id 唯一。")
			dupReported = true
		}
		pointByID[sp.ID] = true
		if normalizeSpCmp(sp.Feature) == normalizeSpCmp(sp.Benefit) {
			issues = append(issues, fmt.Sprintf("卖点 %s 仅复述外观特征，请改写为买家实际收益。", sp.ID))
		}
		if len(factIDs) > 0 && hasMissingFactID(sp.FactIDs, factIDs) {
			issues = append(issues, fmt.Sprintf("卖点 %s 引用了不存在的 facts 编号。", sp.ID))
		}
	}
	return issues, pointByID
}

func collectAnalysisFactIDs(analysis *OzonAnalysis) map[string]bool {
	factIDs := make(map[string]bool)
	if analysis == nil {
		return factIDs
	}
	for _, f := range analysis.Facts {
		factIDs[f.ID] = true
	}
	return factIDs
}

func hasMissingFactID(ids []string, valid map[string]bool) bool {
	for _, id := range ids {
		if !valid[id] {
			return true
		}
	}
	return false
}

func validateV14HeroSlot(hero planSection, userInstruction string) []string {
	var issues []string
	if hero.ShotRole != "hero_poster" {
		issues = append(issues, "第 1 张主图（Slot 1）的 shotRole 必须为 hero_poster。")
	}
	if reUserIsolatedPrompt.MatchString(userInstruction) {
		return issues
	}
	heroText := strings.TrimSpace(hero.Title + " " + hero.Objective + " " + hero.BuyerQuestion)
	affirmative := reNegatedClause.ReplaceAllString(heroText, " ")
	if reIsolatedStillLife.MatchString(affirmative) || !reUsageSceneCue.MatchString(heroText) {
		issues = append(issues, "第 1 张主图必须是真实使用场景化的高点击电商海报（禁止纯白底/孤立商品静物），请在 objective 中写清真实使用环境与人物/物品交互。")
	}
	return issues
}

func validateV14MultiImageMetrics(
	plan planResponse,
	heroCount int,
	globalTextless bool,
	points []OzonSellingPoint,
	m *V14PlanMetrics,
) []string {
	var issues []string
	total := len(plan.Sections)
	if total >= 5 {
		if m.DetailCloseupCount > 2 {
			issues = append(issues, fmt.Sprintf("6 张附图中 detail_closeup 数量为 %d 张，超过上限 2 张（推荐 0–1 张）；请改为使用场景、痛点对比、尺寸参照或卖点信息图。", m.DetailCloseupCount))
		}
		if !globalTextless && m.TextlessAuxCount > 1 {
			issues = append(issues, fmt.Sprintf("无字附图数量为 %d 张，超过上限 1 张；请为其余附图补充精炼买家卖点文案。", m.TextlessAuxCount))
		}
		if m.DistinctAuxRoles < 3 {
			issues = append(issues, fmt.Sprintf("附图视觉角色仅 %d 类，至少需要 3 类不同的 shotRole（如 usage_scene / feature_benefit / spec_and_contents / state_or_comparison）。", m.DistinctAuxRoles))
		}
		if heroCount >= 3 && (plan.Sections[1].ShotRole == "detail_closeup" || plan.Sections[2].ShotRole == "detail_closeup") {
			issues = append(issues, "前 3 张黄金预览（Slot 2 核心痛点解决、Slot 3 真实尺寸参照或套装清单）不得配置为 detail_closeup，请将细节特写后移至 Slots 4–7。")
		}
	}
	m.HighPrioritySpCoverage = calcHighPriorityCoverage(plan.Sections, points)
	if total >= 5 && countHighPoints(points) >= 3 && !plan.InsufficientSourceFacts && m.HighPrioritySpCoverage < 0.8 {
		issues = append(issues, fmt.Sprintf("高优先级卖点覆盖率仅 %d%%，不得低于 80%%。", int(math.Round(m.HighPrioritySpCoverage*100))))
	}
	return issues
}
