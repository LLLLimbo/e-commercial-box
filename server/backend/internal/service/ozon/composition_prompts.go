package ozon

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var reAttachedRefOrder = regexp.MustCompile(`(?m)^ACTUAL ATTACHED REFERENCE ORDER:.*$`)

type refIdentityEntry struct {
	AssetID   string   `json:"assetId"`
	MemberIDs []string `json:"memberIds"`
	Locator   string   `json:"locator"`
}

type attachedRefOrderEntry struct {
	ReferenceIndex int      `json:"referenceIndex"`
	AssetID        string   `json:"assetId"`
	Role           string   `json:"role,omitempty"`
	MemberIDs      []string `json:"memberIds,omitempty"`
	Cropped        bool     `json:"cropped,omitempty"`
}

// CompositionImageInstructions builds the V14 member-level composition and presentation instructions.
func CompositionImageInstructions(
	ctx OzonContext,
	display OzonDisplay,
	referenceIDs []string,
	language string,
	textless bool,
) string {
	if ctx.Product.Composition == nil {
		return ""
	}
	comp := ctx.Product.Composition
	refIDs := buildRefIdentities(ctx, referenceIDs)
	compJSON, _ := json.Marshal(comp)
	dispJSON, _ := json.Marshal(display)
	refsJSON, _ := json.Marshal(refIDs)

	if ctx.Version < 14 {
		return fmt.Sprintf(
			"CONFIRMED SALE COMPOSITION (not overlay text): %s\nCURRENT DISPLAY CONTRACT (not overlay text): %s\nREFERENCE IDENTITIES: %s\nShow exactly the directed members and physical quantities in their original units. Do not convert pairs, boxes or sets into inferred internal counts.",
			compJSON, dispJSON, refsJSON,
		)
	}

	lang := strings.TrimSpace(language)
	if lang == "" {
		lang = "ru-RU"
	}
	isTextless := textless || strings.EqualFold(lang, "none")
	guidance := buildMemberGuidanceLines(comp, display, lang)
	copyRule := "Quantity badges must be standalone visual blocks in the exact target-language unit (never ×N and never attached via dash to dimensions like A4 or 5 м)."
	if isTextless {
		copyRule = "Textless mode: omit all quantity badges, numbers, and overlay labels."
	}
	return strings.Join([]string{
		fmt.Sprintf("CONFIRMED SALE COMPOSITION (not overlay text): %s", compJSON),
		fmt.Sprintf("CURRENT DISPLAY CONTRACT (not overlay text): %s", dispJSON),
		fmt.Sprintf("REFERENCE IDENTITIES: %s", refsJSON),
		"MEMBER PRESENTATION RULES:\n" + guidance,
		fmt.Sprintf("Preserve each member's true shape, color, and original unit (never convert pairs/boxes/rolls into piece counts; never blend adjacent members). %s A partial or cropped view shows the same physical product (continue adjoining geometry past the frame edge, never cap a crop into a detached part). Neutral props are not included.", copyRule),
	}, "\n")
}

func buildRefIdentities(ctx OzonContext, referenceIDs []string) []refIdentityEntry {
	byID := make(map[string]OzonReference)
	if ctx.Analysis != nil {
		for _, r := range ctx.Analysis.References {
			byID[r.AssetID] = r
		}
	}
	out := make([]refIdentityEntry, 0, len(referenceIDs))
	for _, id := range referenceIDs {
		r := byID[id]
		mids := r.MemberIDs
		if mids == nil {
			mids = []string{}
		}
		out = append(out, refIdentityEntry{AssetID: id, MemberIDs: mids, Locator: r.Locator})
	}
	return out
}

func buildMemberGuidanceLines(comp *OzonComposition, display OzonDisplay, lang string) string {
	byID := make(map[string]OzonMember, len(comp.Members))
	for _, m := range comp.Members {
		byID[m.ID] = m
	}
	lines := make([]string, 0, len(display.Members))
	for _, dm := range display.Members {
		mem, ok := byID[dm.MemberID]
		pres := dm.Presentation
		if pres == "" {
			pres = DefaultMemberPresentation(dm.Quantity)
		}
		label := fmt.Sprintf("%d", dm.Quantity)
		name := dm.MemberID
		if ok {
			name = mem.Name
			if formatted := FormatOzonQuantity(dm.Quantity, mem.Unit, lang); formatted != "" {
				label = formatted
			} else {
				label = ""
			}
		}
		labelPart := ""
		if label != "" {
			labelPart = fmt.Sprintf(" (%s)", label)
		}
		lines = append(lines, fmt.Sprintf("- %s%s [%s]: %s", name, labelPart, pres, memberRuleText(pres)))
	}
	return strings.Join(lines, "\n")
}

func memberRuleText(pres string) string {
	switch pres {
	case "bulk":
		return "bulk: show full intact pack/stack/roll bundle PLUS 1-2 extracted hero units in use/foreground; Do NOT scatter dozens of separate items."
	case "grouped":
		return "grouped: arrange in a neat stack, fan, or clean group with natural volume inside the scene."
	default:
		return "countable: show every single unit clearly inside the frame and individually countable (in hero scene, representative unit(s) in use + remaining units clearly arranged nearby)."
	}
}

// CompositionReferencePrompt prepends or updates ACTUAL ATTACHED REFERENCE ORDER for composition requests.
func CompositionReferencePrompt(
	prompt string,
	ctx OzonContext,
	referenceIDs []string,
	view *OzonReferenceSelection,
	editBaseAssetID string,
) string {
	if ctx.Product.Composition == nil {
		return prompt
	}
	byID := make(map[string]OzonReference)
	if ctx.Analysis != nil {
		for _, r := range ctx.Analysis.References {
			byID[r.AssetID] = r
		}
	}
	offset := 0
	var attached []attachedRefOrderEntry
	if editBaseAssetID != "" {
		offset = 1
		attached = append(attached, attachedRefOrderEntry{ReferenceIndex: 0, AssetID: editBaseAssetID, Role: "edit_base"})
	}
	if view != nil && view.Version == 2 && len(view.Views) > 0 {
		for i, v := range view.Views {
			attached = append(attached, attachedRefOrderEntry{
				ReferenceIndex: i + offset, AssetID: v.AssetID, MemberIDs: v.MemberIDs, Cropped: v.Crop != nil,
			})
		}
	} else {
		for i, id := range referenceIDs {
			attached = append(attached, attachedRefOrderEntry{
				ReferenceIndex: i + offset, AssetID: id, MemberIDs: byID[id].MemberIDs, Cropped: false,
			})
		}
	}
	lineBytes, _ := json.Marshal(attached)
	line := "ACTUAL ATTACHED REFERENCE ORDER: " + string(lineBytes)
	if reAttachedRefOrder.MatchString(prompt) {
		return reAttachedRefOrder.ReplaceAllString(prompt, line)
	}
	return line + "\n\n" + prompt
}
