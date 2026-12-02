package ozon

import (
	"fmt"
	"strings"
)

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
	planning := get("planning")
	direction := get("direction")
	review := get("review")
	if hasComposition {
		comp := get("composition")
		marker := "\n[OZON_COMPOSITION_V10]\n"
		grounding += marker + comp
		planning += marker + comp
		direction += marker + comp
		review += marker + comp
	}
	return OzonRuleSnapshot{
		Grounding:   grounding,
		Analysis:    get("analysis"),
		Planning:    "你是 Ozon 商品规划模型。只返回 JSON。" + grounding + "\n" + planning,
		Direction:   "你是 Ozon 视觉分镜模型。只返回完整 JSON。" + grounding + "\n" + direction,
		Image:       get("image"),
		Review:      review,
		RuleVersion: OzonRuleVersion,
	}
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
	role := OzonImageRole(order, heroCount)
	roleDesc := map[string]string{
		"catalog_main": "Listing hero: compose a commercial e-commerce sales poster with a recognizable product and a clear buying reason at thumbnail size. Integrate the supplied Exact copy into the directed scene with legible hierarchy.",
		"catalog_aux":  "Supporting catalog image: deliver this image's distinct information task through the directed view or action. Render every supplied Exact copy label.",
		"rich_detail":  "Rich-content detail image: deliver the directed detail, action, environment or diagram at its specified scale. Render every supplied Exact copy label.",
	}[string(role)]

	var parts []string
	parts = append(parts, "PRODUCT FACTS AND OUTPUT BOUNDARIES (instructions, not visible text):\n"+productRules)
	if style := formatSharedStyle(concept, palette, typography); style != "" {
		parts = append(parts, "SHARED VISUAL STYLE (instructions, not visible text):\n"+style)
	}
	if len(facts) > 0 {
		parts = append(parts, "CONFIRMED FACTS FOR THIS IMAGE:\n- "+strings.Join(facts, "\n- "))
	}
	parts = append(parts, "CURRENT IMAGE ROLE:\n"+roleDesc)
	parts = append(parts, "CURRENT IMAGE DIRECTION (instructions, not visible text):\n"+directionPrompt)
	parts = append(parts, "Exact copy below is the sole source of NEW overlay text. Preserve the product's original physical markings.")
	if strings.TrimSpace(copyText) == "" {
		parts = append(parts, "No new overlay text: do not add titles, captions, labels or text panels.")
	}
	parts = append(parts, "Exact copy:\n"+copyText)
	return strings.Join(parts, "\n\n")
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
