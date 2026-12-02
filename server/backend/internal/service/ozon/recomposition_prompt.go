package ozon

import (
	"fmt"
	"regexp"
	"strings"
)

var reExactCopyMarker = regexp.MustCompile(`(?im)^Exact copy:[\t ]*(?:\r?\n)?`)

// HeroExactCopy extracts the Exact copy block from a server-assembled prompt.
func HeroExactCopy(approvedPrompt string) (string, bool) {
	locs := reExactCopyMarker.FindAllStringIndex(approvedPrompt, -1)
	if len(locs) > 0 {
		last := locs[len(locs)-1]
		return approvedPrompt[last[1]:], true
	}
	return "", false
}

// VerifiedFreeformHeroCopy confirms all extracted overlay lines appear sequentially in approvedPrompt.
func VerifiedFreeformHeroCopy(approvedPrompt string, lines []string) (string, error) {
	pos := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			return "", ErrRecomposeCopyInvalid
		}
		idx := strings.Index(approvedPrompt[pos:], line)
		if idx < 0 {
			return "", ErrRecomposeCopyInvalid
		}
		pos += idx + len(line)
	}
	return strings.Join(lines, "\n"), nil
}

// BuildRecomposedHeroPrompt constructs the full server-internal prompt for a recomposed hero image.
func BuildRecomposedHeroPrompt(
	res HeroRecompositionResult,
	exactCopy string,
	originalConstraint string,
	recomposeConstraint string,
	ctx OzonContext,
	facts []string,
) string {
	c := res.Candidate
	dir := strings.Join([]string{
		"Create one fresh 3:4 Ozon catalog_main image. Use attached originals to establish product identity and support the intended use. Execute the specified new viewpoint, subject arrangement and text hierarchy.",
		"Compose the complete photograph to this spatial plan before placing type: " + c.Shot.Composition,
		"Scene and background: " + c.Scene,
		"Camera viewpoint and framing: " + c.Camera,
		"Product placement and relationships: " + c.ProductPlacement,
		"Source-verified visible features and contact: " + c.Shot.Fidelity,
		"Lighting and color: " + c.Lighting,
		"Typography and hierarchy: " + c.Typography,
		fmt.Sprintf("Constraints: %s | original=%s | recompose=%s", c.PreservedConstraints, originalConstraint, recomposeConstraint),
	}, "\n")
	var imageRule string
	if ctx.Rules != nil {
		imageRule = ctx.Rules.Image
	}
	qtyText := ""
	if ctx.Quantity != nil {
		qtyText = ctx.Quantity.Text
	}
	productRules := OzonImageProductRules(imageRule, qtyText)
	return BuildOzonImagePrompt(dir, []string{exactCopy}, 0, 1, productRules, facts, "", nil, "")
}
