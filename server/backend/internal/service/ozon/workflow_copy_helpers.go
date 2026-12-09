package ozon

import "strings"

func assembleConfirmedPrompt(
	run *RunRow,
	proj *ProjectRow,
	sec SectionRow,
	internal *InternalPromptRow,
	sbPrompt string,
	editableCopy string,
	prodRules string,
	isTextless bool,
) (string, *OzonReferenceSelection, map[string]any) {
	factClaims, concept, palette, typography := extractConfirmedContext(run, sec.OrderIndex)
	var copyLines []string
	if strings.TrimSpace(editableCopy) != "" {
		copyLines = []string{editableCopy}
	}
	dispatched := BuildOzonImagePrompt(sbPrompt, copyLines, sec.OrderIndex, proj.HeroCount, prodRules, factClaims, concept, palette, typography)
	var refView *OzonReferenceSelection
	var recompMeta map[string]any
	if internal != nil {
		refView = internal.ReferenceView
		recompMeta = internal.RecompositionMeta
	}
	ozCtx := run.Checkpoint.Ozon
	if ozCtx != nil && ozCtx.Product.Composition != nil && sec.DisplaySpec != nil {
		instr := CompositionImageInstructions(*ozCtx, *sec.DisplaySpec, sec.ReferenceAssetIDs, "ru-RU", isTextless)
		dispatched = InjectCompositionInstructions(dispatched, instr)
		dispatched = CompositionReferencePrompt(dispatched, *ozCtx, sec.ReferenceAssetIDs, refView, "")
	}
	return dispatched, refView, recompMeta
}

func buildConfirmedStoryboardPrompt(sec SectionRow, internal *InternalPromptRow, overrideNote string) string {
	sbPrompt := sec.Objective
	if internal != nil && internal.StoryboardPrompt != "" {
		sbPrompt = internal.StoryboardPrompt
	}
	if note := strings.TrimSpace(overrideNote); note != "" {
		sbPrompt += "\nUser override note: " + note
	}
	return sbPrompt
}

func extractConfirmedContext(run *RunRow, orderIdx int) (facts []string, concept string, palette []string, typography string) {
	if run.Checkpoint.Ozon != nil && run.Checkpoint.Plan != nil && orderIdx >= 0 && orderIdx < len(run.Checkpoint.Plan.Sections) {
		facts = resolveSectionFactClaims(run.Checkpoint.Ozon.Analysis, run.Checkpoint.Plan.Sections[orderIdx].FactIDs)
	}
	if run.Checkpoint.ArtDirection != nil {
		concept = run.Checkpoint.ArtDirection.Concept
		palette = run.Checkpoint.ArtDirection.Palette
		typography = run.Checkpoint.ArtDirection.Typography
	}
	return facts, concept, palette, typography
}

func extractTextBlockStrings(blocks []directionTextBlock) []string {
	out := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if strings.TrimSpace(b.Text) != "" {
			out = append(out, b.Text)
		}
	}
	return out
}
