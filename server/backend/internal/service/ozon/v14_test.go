package ozon

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestV14UnitEngineAndTextlessDetection(t *testing.T) {
	if got := CanonicalOzonUnit("双"); got != "pair" {
		t.Fatalf("expected pair, got %q", got)
	}
	if got := CanonicalOzonUnit("пар"); got != "pair" {
		t.Fatalf("expected pair, got %q", got)
	}
	if got := CanonicalOzonUnit("卷"); got != "roll" {
		t.Fatalf("expected roll, got %q", got)
	}
	if got := CanonicalOzonUnit("把"); got != "piece" {
		t.Fatalf("expected piece, got %q", got)
	}
	if !AreOzonUnitsCompatible("пара", "双") || AreOzonUnitsCompatible("шт.", "双") ||
		!AreOzonUnitsCompatible("рул.", "卷") || !AreOzonUnitsCompatible("уп.", "盒") {
		t.Fatalf("unexpected unit compatibility result")
	}

	cases := []struct {
		val  int
		unit string
		lang string
		want string
	}{
		{1, "双", "ru-RU", "1 пара"},
		{2, "双", "ru-RU", "2 пары"},
		{4, "пар", "ru-RU", "4 пары"},
		{5, "双", "ru-RU", "5 пар"},
		{11, "пар", "ru-RU", "11 пар"},
		{21, "пар", "ru-RU", "21 пара"},
		{20, "卷", "ru-RU", "20 рул."},
		{50, "个", "ru-RU", "50 шт."},
		{3, "包", "ru-RU", "3 уп."},
		{10, "张", "ru-RU", "10 лист."},
		{2, "双", "en-US", "2 pairs"},
		{2, "双", "none", ""},
	}
	for _, tc := range cases {
		if got := FormatOzonQuantity(tc.val, tc.unit, tc.lang); got != tc.want {
			t.Fatalf("FormatOzonQuantity(%d,%q,%q)=%q want %q", tc.val, tc.unit, tc.lang, got, tc.want)
		}
	}

	if !IsOzonTextlessRequest("none", "") ||
		!IsOzonTextlessRequest("ru-RU", "请生成无字纯图") ||
		!IsOzonTextlessRequest("ru-RU", "Пожалуйста без текста") ||
		IsOzonTextlessRequest("ru-RU", "Focus on desktop scene") {
		t.Fatalf("IsOzonTextlessRequest check failed")
	}

	for _, okDim := range []string{"Размер бокса — 40 × 35 × 12 см", "Размер 20,5 × 15 см", "20 см × 30 см"} {
		if HasForbiddenTimesQuantity(okDim) {
			t.Fatalf("expected dimension %q to be allowed", okDim)
		}
	}
	for _, badPack := range []string{"Шарики ×6", "5 м × 2", "Набор (×4)", "Набор x10"} {
		if !HasForbiddenTimesQuantity(badPack) {
			t.Fatalf("expected ×N notation %q to be rejected", badPack)
		}
	}
}

func TestV14RuleVersionAndAnalysisSellingPointsFiltering(t *testing.T) {
	if OzonRuleVersion != 14 {
		t.Fatalf("expected OzonRuleVersion=14, got %d", OzonRuleVersion)
	}
	if !strings.Contains(string(analysisJSONSchema()), "sellingPoints") {
		t.Fatalf("expected analysisJSONSchema to contain sellingPoints")
	}
	if !strings.Contains(string(planJSONSchema()), "shotRole") {
		t.Fatalf("expected planJSONSchema to contain shotRole")
	}

	ctx := OzonContext{
		SourceAssetIDs: []string{"a1", "bad"},
		AnchorAssetID:  "a1",
		Product:        OzonProduct{Title: "Desk box"},
		ReferenceOverrides: []OzonReference{
			{AssetID: "bad", Role: "excluded", Reason: "wrong"},
		},
	}
	res, err := ValidateOzonAnalysis(OzonAnalysis{
		Identity: "Clear acrylic desk box",
		References: []OzonReference{
			{AssetID: "a1", Role: "same_product", Reason: "main"},
			{AssetID: "bad", Role: "excluded", Reason: "wrong"},
		},
		Facts: []OzonFact{
			{ID: "f1", Claim: "Transparent acrylic body", SourceID: "a1", Kind: "appearance", Scope: "product"},
			{ID: "f2", Claim: "Excluded claim", SourceID: "bad", Kind: "appearance", Scope: "product"},
		},
		SellingPoints: []OzonSellingPoint{
			{
				ID: "sp1", Category: "convenience_storage", BuyerNeed: "Find items fast",
				Feature: "Transparent acrylic body", Benefit: "Contents stay visible at a glance",
				Basis: "inferred", FactIDs: []string{"f1", "f2"}, ClaimBoundary: "No shatterproof claim", Priority: "high",
			},
			{
				ID: "sp_circular", Category: "material_craft", BuyerNeed: "Clear body",
				Feature: "Transparent acrylic body", Benefit: "Transparent acrylic body!",
				Basis: "direct", FactIDs: []string{"f1"}, ClaimBoundary: "None", Priority: "medium",
			},
			{
				ID: "sp_orphan", Category: "material_craft", BuyerNeed: "Need",
				Feature: "Feature", Benefit: "Benefit",
				Basis: "direct", FactIDs: []string{"f2"}, ClaimBoundary: "None", Priority: "low",
			},
		},
	}, ctx)
	if err != nil {
		t.Fatalf("ValidateOzonAnalysis failed: %v", err)
	}
	if len(res.SellingPoints) != 1 || res.SellingPoints[0].ID != "sp1" || len(res.SellingPoints[0].FactIDs) != 1 || res.SellingPoints[0].FactIDs[0] != "f1" {
		t.Fatalf("unexpected filtered sellingPoints: %+v", res.SellingPoints)
	}
}

func TestV14QuantityNormalizationAndCompositionPresentation(t *testing.T) {
	pack := &OzonComposition{
		Kind:    "multipack",
		Members: []OzonMember{{ID: "m1", Name: "Перчатки", Quantity: 3, Unit: "双"}},
	}
	if err := AssertOzonQuantityCopy("3 пары", nil, pack, nil, nil); err != nil {
		t.Fatalf("expected 3 пары to pass: %v", err)
	}
	if err := AssertOzonQuantityCopy("3 шт.", nil, pack, nil, nil); err == nil {
		t.Fatalf("expected 3 шт. to fail for pair multipack")
	}
	if err := AssertOzonQuantityCopy("×3", nil, pack, nil, nil); err == nil {
		t.Fatalf("expected ×3 to fail")
	}

	bundle := OzonComposition{
		Kind: "bundle",
		Members: []OzonMember{
			{ID: "maze", Name: "Лабиринт-бокс", Quantity: 1, Unit: "шт"},
			{ID: "ball", Name: "Игровой шарик", Quantity: 6, Unit: "шт"},
		},
	}
	prunedCopy, prunedBindings := NormalizeOzonPlanQuantityLabels(
		"Игрушка для кошек\nКомплект",
		[]QuantityCopyBinding{{MemberID: "maze", Text: "1 шт."}, {MemberID: "ball", Text: "6 шт."}},
		bundle,
		"ru-RU",
	)
	if len(prunedBindings) != 0 {
		t.Fatalf("expected stray bindings to be pruned, got %+v", prunedBindings)
	}
	if err := AssertOzonQuantityCopy(prunedCopy, nil, &bundle, []string{"maze", "ball"}, prunedBindings); err != nil {
		t.Fatalf("expected pruned copy to pass: %v", err)
	}

	keptCopy, keptBindings := NormalizeOzonPlanQuantityLabels(
		"Игровые шарики\nШарики — ×6",
		[]QuantityCopyBinding{{MemberID: "ball", Text: "Шарики — ×6"}, {MemberID: "maze", Text: "1 шт."}},
		bundle,
		"ru-RU",
	)
	if keptCopy != "Игровые шарики\nШарики — 6 шт." || len(keptBindings) != 1 || keptBindings[0].Text != "Шарики — 6 шт." {
		t.Fatalf("unexpected normalized output: copy=%q bindings=%+v", keptCopy, keptBindings)
	}

	// Bulk presentation coercion (>=20) & instructions
	mixed := &OzonComposition{
		Kind: "bundle",
		Members: []OzonMember{
			{ID: "handle", Name: "Липкий ролик", Quantity: 1, Unit: "шт"},
			{ID: "refills", Name: "Сменный блок", Quantity: 20, Unit: "卷"},
		},
	}
	ctx := OzonContext{
		Version: 14,
		Product: OzonProduct{Title: "Ролик + 20 рулонов", Composition: mixed},
		Analysis: &OzonAnalysis{
			Identity:   "Lint roller + 20 refills",
			References: []OzonReference{{AssetID: "a1", Role: "same_product", MemberIDs: []string{"handle", "refills"}}},
		},
	}
	disp, err := NormalizeAndValidateOzonDisplay(OzonDisplay{
		Mode: "complete",
		Members: []OzonDisplayMember{
			{MemberID: "handle", Quantity: 1},
			{MemberID: "refills", Quantity: 20, Presentation: "countable"},
		},
		Framing: "Roller in hand next to boxed stack of 20 refill rolls",
	}, ctx.Product, true, 14)
	if err != nil {
		t.Fatalf("NormalizeAndValidateOzonDisplay failed: %v", err)
	}
	if disp.Members[0].Presentation != "countable" || disp.Members[1].Presentation != "bulk" {
		t.Fatalf("expected countable + coerced bulk, got %+v", disp.Members)
	}
	instr := CompositionImageInstructions(ctx, disp, []string{"a1"}, "ru-RU", false)
	if !strings.Contains(instr, `"presentation":"bulk"`) || !strings.Contains(instr, "1 шт.") || !strings.Contains(instr, "20 рул.") || !strings.Contains(instr, "Do NOT scatter dozens") {
		t.Fatalf("unexpected composition instructions:\n%s", instr)
	}
	textlessInstr := CompositionImageInstructions(ctx, disp, []string{"a1"}, "none", true)
	if !strings.Contains(textlessInstr, "Textless mode: omit all quantity badges") {
		t.Fatalf("expected textless instruction:\n%s", textlessInstr)
	}
}

func TestV14PlanAndDirectionGuards(t *testing.T) {
	points := []OzonSellingPoint{
		{ID: "sp1", Category: "function_benefit", BuyerNeed: "N1", Feature: "F1", Benefit: "B1", Basis: "direct", FactIDs: []string{"f1"}, ClaimBoundary: "C1", Priority: "high"},
		{ID: "sp2", Category: "convenience_storage", BuyerNeed: "N2", Feature: "F2", Benefit: "B2", Basis: "direct", FactIDs: []string{"f1"}, ClaimBoundary: "C2", Priority: "high"},
		{ID: "sp3", Category: "spec_capacity", BuyerNeed: "N3", Feature: "F3", Benefit: "B3", Basis: "direct", FactIDs: []string{"f1"}, ClaimBoundary: "C3", Priority: "high"},
	}
	analysis := &OzonAnalysis{
		Identity:   "Organizer",
		References: []OzonReference{{AssetID: "a1", Role: "same_product"}},
		Facts:      []OzonFact{{ID: "f1", Claim: "3 compartments", SourceID: "a1", Kind: "appearance"}},
		SellingPoints: points,
	}
	mkSec := func(idx int, role string, spIDs []string, textless bool, obj string) planSection {
		c := "Copy"
		if textless {
			c = ""
		}
		return planSection{
			Kind: "HERO", Title: "S", Objective: obj, BuyerQuestion: "Q", Copy: c,
			ShotRole: role, SellingPointIDs: spIDs, TextlessScene: textless,
		}
	}
	validPlan := planResponse{
		SellingPoints: points,
		Sections: []planSection{
			mkSec(0, "hero_poster", []string{"sp1"}, false, "Nordic wooden desk with organizer holding pens in natural daylight"),
			mkSec(1, "usage_scene", []string{"sp2"}, false, "Real desk usage scene"),
			mkSec(2, "spec_and_contents", []string{"sp3"}, false, "Real desk usage scene"),
			mkSec(3, "feature_benefit", []string{"sp1", "sp2"}, false, "Real desk usage scene"),
			mkSec(4, "state_or_comparison", []string{"sp2"}, false, "Real desk usage scene"),
			mkSec(5, "usage_scene", nil, true, "Real desk usage scene"),
			mkSec(6, "detail_closeup", []string{"sp3"}, false, "Real desk usage scene"),
		},
	}
	if res := ValidateOzonV14Plan(validPlan, analysis, 7, 0, "ru-RU", ""); len(res.Issues) != 0 {
		t.Fatalf("expected valid V14 plan, got issues: %v", res.Issues)
	}

	// Reject Slot 2 detail_closeup, white still-life hero, and >1 textless aux
	badPlan := validPlan
	badPlan.Sections = append([]planSection(nil), validPlan.Sections...)
	badPlan.Sections[0].Objective = "白底静物展示外观"
	badPlan.Sections[1].ShotRole = "detail_closeup"
	badPlan.Sections[4].TextlessScene = true
	badPlan.Sections[4].Copy = ""
	badRes := ValidateOzonV14Plan(badPlan, analysis, 7, 0, "ru-RU", "")
	if len(badRes.Issues) < 3 {
		t.Fatalf("expected >=3 issues on bad plan, got %v", badRes.Issues)
	}

	// Direction guard: strip crop on non-detail_closeup, clear textBlocks on textlessScene, reject >3 hero blocks
	crop := &ReferenceCrop{AssetID: "a1", X: 0.1, Y: 0.1, Width: 0.5, Height: 0.5}
	art := directionResponse{
		Sections: []directionSection{
			{SectionIndex: 0, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "A"}, {Text: "B"}, {Text: "C"}, {Text: "D"}}},
			{SectionIndex: 1, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "Hidden"}}},
			{SectionIndex: 2, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "Spec"}}},
			{SectionIndex: 3, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "Benefit"}}},
			{SectionIndex: 4, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "State"}}},
			{SectionIndex: 5, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "ShouldClear"}}},
			{SectionIndex: 6, ReferenceCrop: crop, TextBlocks: []directionTextBlock{{Text: "Craft"}}},
		},
	}
	normArt, dirIssues := ValidateAndNormalizeOzonV14Direction(art, validPlan, false, "ru-RU", "")
	if normArt.Sections[0].ReferenceCrop != nil || normArt.Sections[1].ReferenceCrop != nil || normArt.Sections[6].ReferenceCrop == nil {
		t.Fatalf("unexpected referenceCrop normalization: %+v", normArt.Sections)
	}
	if len(normArt.Sections[5].TextBlocks) != 0 {
		t.Fatalf("expected textlessScene textBlocks cleared, got %+v", normArt.Sections[5].TextBlocks)
	}
	if len(dirIssues) == 0 || !strings.Contains(dirIssues[0], "3 块") {
		t.Fatalf("expected hero >3 textBlocks issue, got %v", dirIssues)
	}
}

func TestV14CompileRulesAndResolvedFactsInPrompt(t *testing.T) {
	compiled := CompileOzonRules(DefaultPromptTemplates(), true)
	if compiled.RuleVersion != 14 {
		t.Fatalf("expected RuleVersion=14, got %d", compiled.RuleVersion)
	}
	totalRunes := len([]rune(compiled.Grounding)) + len([]rune(compiled.Planning)) + len([]rune(compiled.Direction)) + len([]rune(compiled.Review))
	if totalRunes >= 16000 {
		t.Fatalf("expected compact V14 compiled rules <16000 runes, got %d", totalRunes)
	}
	// Verify admin custom composition override is respected
	customTpl := DefaultPromptTemplates()
	customTpl["composition"] = "CUSTOM_COMP_RULE"
	customCompiled := CompileOzonRules(customTpl, true)
	if !strings.Contains(customCompiled.Planning, "CUSTOM_COMP_RULE") {
		t.Fatalf("expected custom composition override in Planning")
	}

	// Verify resolveSectionFactClaims resolves real claims instead of raw IDs
	analysis := &OzonAnalysis{
		Facts: []OzonFact{{ID: "f1", Claim: "Матовая нержавеющая сталь 304"}},
	}
	claims := resolveSectionFactClaims(analysis, []string{"f1", "missing"})
	prompt := BuildOzonImagePrompt("Desk scene", []string{"Термос"}, 0, 5, "rules", claims, "Nordic", []string{"#FFF"}, "Sans")
	if !strings.Contains(prompt, "Матовая нержавеющая сталь 304") || strings.Contains(prompt, "- f1") {
		t.Fatalf("expected resolved fact claim in prompt, got:\n%s", prompt)
	}
	_ = json.Valid
}
