package ozon

import (
	"fmt"
	"strings"
)

const ozonCompositionMarker = "[OZON_COMPOSITION_V10]"

// CompileOzonRules builds a server-internal OzonRuleSnapshot from the 7 template texts.
func CompileOzonRules(templates map[string]string, hasComposition bool) OzonRuleSnapshot {
	defaults := DefaultPromptTemplates()
	get := func(k string) string {
		if v := strings.TrimSpace(templates[k]); v != "" {
			return v
		}
		return defaults[k]
	}
	grounding := get("grounding")
	analysis := get("analysis")
	planning := get("planning")
	direction := get("direction")
	review := get("review")
	if hasComposition {
		comp := strings.TrimSpace(templates["composition"])
		useV14Stages := comp == "" || comp == strings.TrimSpace(defaults["composition"])
		if useV14Stages {
			grounding = appendCompStage(grounding, defaultCompositionV14["grounding"])
			analysis = analysis + "\n" + defaultCompositionV14["analysis"]
			planning = appendCompStage(planning, defaultCompositionV14["planning"])
			direction = appendCompStage(direction, defaultCompositionV14["direction"])
			review = appendCompStage(review, defaultCompositionV14["review"])
		} else {
			grounding = appendCompStage(grounding, comp)
			planning = appendCompStage(planning, comp)
			direction = appendCompStage(direction, comp)
			review = appendCompStage(review, comp)
		}
	}
	return OzonRuleSnapshot{
		Grounding:   grounding,
		Analysis:    analysis,
		Planning:    "你是 Ozon 商品规划模型。只返回 JSON。" + grounding + "\n" + planning,
		Direction:   "你是 Ozon 视觉分镜模型。只返回完整 JSON。" + grounding + "\n" + direction,
		Image:       get("image"),
		Review:      review,
		RuleVersion: OzonRuleVersion,
	}
}

func appendCompStage(base, comp string) string {
	if strings.Contains(base, ozonCompositionMarker) {
		return base
	}
	return base + "\n" + ozonCompositionMarker + "\n" + comp
}

// OzonImageProductRules appends the authoritative sale quantity boundary to image rules.
func OzonImageProductRules(imageRule, quantityText string) string {
	if strings.TrimSpace(imageRule) == "" {
		imageRule = defaultImageRule
	}
	if strings.TrimSpace(quantityText) == "" {
		quantityText = "未知，不加入任何数量承诺"
	}
	return imageRule + "\n本次售卖数量：" + quantityText + "。"
}

var v14RoleDirections = map[string]string{
	"catalog_main": "Listing hero (commercial e-commerce sales poster): stage the product in an authentic European/Nordic natural-daylight usage scene with strong subject-to-background tonal separation and shallow depth of field (never a plain white/isolated studio cutout). Place the headline, at most 1 key differentiator tag, and standalone quantity badge in the top/top-left UI safe zone, keeping the top-right heart zone and bottom 15% (especially bottom-left) clear. Keep the product in the mid-lower 55%-68% focal area with low text density and ample whitespace. Empty Exact copy requires a text-free photograph.",
	"catalog_aux":  "Supporting catalog image: execute this card's specific buyer-value role (usage scene, pain-point payoff, everyday scale reference, state comparison, or craft detail) with clean European/Nordic lighting, ample whitespace, and zero Chinese props/outlets. Render every supplied Exact copy label in crisp sans-serif Cyrillic with comma decimals; empty Exact copy requires a pure text-free scene.",
	"rich_detail":  "Rich-content detail image: deliver the directed buyer-value scene, parameter table, or key craft view cleanly in the set's unified visual style, low text density, and European/Nordic daylight context. Render every supplied Exact copy label; empty Exact copy requires a pure text-free image.",
}

// BuildOzonImagePrompt assembles the final server-internal image prompt (NEVER exposed to clients).
func BuildOzonImagePrompt(
	directionPrompt string,
	textBlocks []string,
	order int,
	heroCount int,
	productRules string,
	facts []string,
	concept string,
	palette []string,
	typography string,
) string {
	copyText := strings.Join(textBlocks, "\n")
	role := string(OzonImageRole(order, heroCount))
	roleDesc := v14RoleDirections[role]

	var parts []string
	parts = append(parts, "PRODUCT FACTS AND OUTPUT BOUNDARIES (instructions, not visible text):\n"+productRules)
	if style := formatSharedStyle(concept, palette, typography); style != "" {
		parts = append(parts, "SHARED VISUAL STYLE (instructions, not visible text):\n"+style)
	}
	if len(facts) > 0 {
		parts = append(parts, "CONFIRMED FACTS FOR THIS IMAGE (source evidence, not overlay copy or additional views):\n- "+strings.Join(facts, "\n- "))
	}
	parts = append(parts, "CURRENT IMAGE ROLE:\n"+roleDesc)
	if role == "catalog_main" {
		parts = append(parts, "Use the product references for identity, proportions, physical markings and supported use. Stage the hero as the new photograph specified below, including the directed framing, silhouette or action, light and space for the supplied text. Keep the physical product and confirmed sale composition recognizable. Honor explicit user choices of view, styling and text-free output.")
	}
	parts = append(parts, "Render one 3:4 scene at the directed viewpoint and scale. Apply its boundaries to the OUTPUT frame: keep required details whole and excluded regions outside. Preserve the visible product's distinguishing proportions and connections when cropping or showing contact; evidence does not require every fact to face the camera. For a wide room or clothing view, establish the requested surrounding frame before placing the product at a natural scale. Shared style supplies color, type and photographic quality; the current image direction determines scene and framing.")
	parts = append(parts, "CURRENT IMAGE DIRECTION (instructions, not visible text):\n"+directionPrompt)
	parts = append(parts, "Exact copy below is the sole source of NEW overlay text. Preserve the product's original physical markings.")
	if strings.TrimSpace(copyText) == "" {
		parts = append(parts, "No new overlay text: do not add titles, captions, labels or text panels.")
	}
	parts = append(parts, "Exact copy:\n"+copyText)
	return strings.Join(parts, "\n\n")
}

// InjectCompositionInstructions inserts composition guidance before CURRENT IMAGE DIRECTION.
func InjectCompositionInstructions(prompt, instructions string) string {
	if strings.TrimSpace(instructions) == "" {
		return prompt
	}
	const marker = "CURRENT IMAGE DIRECTION (instructions, not visible text):"
	if strings.Contains(prompt, marker) {
		return strings.Replace(prompt, marker, instructions+"\n\n"+marker, 1)
	}
	return instructions + "\n\n" + prompt
}

func formatSharedStyle(concept string, palette []string, typography string) string {
	var lines []string
	if strings.TrimSpace(concept) != "" {
		lines = append(lines, "Concept: "+concept)
	}
	if len(palette) > 0 {
		lines = append(lines, "Palette: "+strings.Join(palette, ", "))
	}
	if strings.TrimSpace(typography) != "" {
		lines = append(lines, "Typography: "+typography)
	}
	return strings.Join(lines, "\n")
}

// AppendOzonScopedEdit wraps a user repaint instruction for scoped editing while preserving identity.
func AppendOzonScopedEdit(basePrompt, instruction, identity, quantityText string) string {
	if strings.TrimSpace(quantityText) == "" {
		quantityText = "未知，不标注数量"
	}
	return fmt.Sprintf(
		"%s\n\n本次仅修改当前独立3:4图片。保持商品身份：%s；售卖数量：%s。\n\nSCOPED IMAGE EDIT (instructions only, never visible text):\nUse attached image 0 as editing canvas. Apply requested correction while preserving unaffected framing, product structure, counts, and other overlay copy:\n%s\n\n已确认原提示词上下文：\n%s",
		defaultImageRule, identity, quantityText, instruction, basePrompt,
	)
}
