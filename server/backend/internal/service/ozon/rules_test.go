package ozon

import (
	"image/color"
	"testing"
)

func TestResolveSaleQuantityPriorityAndUnknown(t *testing.T) {
	// 1. Unknown never defaults to 1
	if q := ResolveSaleQuantity(OzonProduct{Title: "Фен для волос"}); q != nil {
		t.Fatalf("expected nil for unknown quantity, got %+v", q)
	}
	// 2. Priority: saleQuantity > attributes > title
	q := ResolveSaleQuantity(OzonProduct{
		Title:        "Набор кистей 3 шт",
		Attributes:   "Количество: 4 шт",
		SaleQuantity: "5",
	})
	if q == nil || q.Value != 5 || q.SourceID != "input:saleQuantity" {
		t.Fatalf("expected saleQuantity=5 priority, got %+v", q)
	}
	// 3. Attributes > title
	q2 := ResolveSaleQuantity(OzonProduct{
		Title:      "Кисти 3 шт",
		Attributes: "В упаковке: 4 шт.",
	})
	if q2 == nil || q2.Value != 4 || q2.SourceID != "input:attributes" {
		t.Fatalf("expected attributes=4 priority, got %+v", q2)
	}
	// 4. Conflicting quantities in attributes must return nil (never guess)
	if q3 := ResolveSaleQuantity(OzonProduct{Title: "Кисти 3 шт", Attributes: "2 шт или 4 шт"}); q3 != nil {
		t.Fatalf("expected nil on conflicting attributes, got %+v", q3)
	}
}

func TestAssertOzonQuantityCopyAndDisplayRules(t *testing.T) {
	q := &SaleQuantity{Text: "5 шт.", Value: 5, Unit: "шт"}
	if err := AssertOzonQuantityCopy("Набор 5 шт.", q, nil, nil, nil); err != nil {
		t.Fatalf("expected matching copy to pass: %v", err)
	}
	if err := AssertOzonQuantityCopy("Набор 6 шт.", q, nil, nil, nil); err == nil {
		t.Fatalf("expected mismatched copy 6 vs 5 to fail")
	}
	if err := AssertOzonQuantityCopy("Набор 1 шт.", nil, nil, nil, nil); err == nil {
		t.Fatalf("expected quantity copy when quantity is unknown to fail")
	}

	// Bundle display validation: hero must be complete
	prod := OzonProduct{
		Composition: &OzonComposition{
			Kind: "bundle",
			Members: []OzonMember{
				{ID: "m1", Name: "Чашка", Quantity: 2, Unit: "шт."},
				{ID: "m2", Name: "Блюдце", Quantity: 2, Unit: "шт."},
			},
		},
	}
	badHero := OzonDisplay{Mode: "members", Members: []OzonDisplayMember{{MemberID: "m1", Quantity: 2}}, Framing: "close"}
	if err := ValidateOzonDisplay(badHero, prod, true); err == nil {
		t.Fatalf("expected non-complete hero display to fail")
	}
	goodHero := OzonDisplay{
		Mode:    "complete",
		Members: []OzonDisplayMember{{MemberID: "m1", Quantity: 2}, {MemberID: "m2", Quantity: 2}},
		Framing: "full set",
	}
	if err := ValidateOzonDisplay(goodHero, prod, true); err != nil {
		t.Fatalf("expected valid complete hero display: %v", err)
	}
}

func TestFreezeOzonMemberReferencesAndResolveBytes(t *testing.T) {
	norm1, _ := NormalizeImage(makeTestPNG(300, 400, color.RGBA{R: 255, A: 255}), 1600)
	norm2, _ := NormalizeImage(makeTestPNG(300, 400, color.RGBA{B: 255, A: 255}), 1600)
	sources := map[string]NormalizedImage{"a1": norm1, "a2": norm2}
	refs := []OzonReference{
		{AssetID: "a1", Role: "same_product", MemberIDs: []string{"m1"}},
		{AssetID: "a2", Role: "bundle_member", MemberIDs: []string{"m2"}},
	}
	sel, err := FreezeOzonMemberReferences(
		[]string{"m1", "m2"},
		[]MemberReferenceCrop{{MemberID: "m1", Crop: ReferenceCrop{AssetID: "a1", X: 0, Y: 0, Width: 0.5, Height: 0.5}}},
		refs,
		[]string{"a1", "a2"},
		sources,
		"prompt-v1",
		false,
	)
	if err != nil || sel == nil || sel.Version != 2 || len(sel.Views) != 2 {
		t.Fatalf("FreezeOzonMemberReferences failed: sel=%+v err=%v", sel, err)
	}
	imgs, activeView, err := ResolveOzonReferenceBytes(sel, []string{"a1", "a2"}, sources, "prompt-v1", true)
	if err != nil || activeView == nil || len(imgs) != 2 {
		t.Fatalf("ResolveOzonReferenceBytes failed: len=%d err=%v", len(imgs), err)
	}
}

func TestSelectHeroRecompositionMinTwoDifferences(t *testing.T) {
	order := []HeroImageOrder{
		{AssetID: "r1", ImageKey: "R1", Role: "product_reference"},
		{AssetID: "h1", ImageKey: "H1", Role: "current_hero"},
	}
	plan := HeroRecompositionPlan{
		ObservedFrames: []HeroObservedFrame{
			{ImageKey: "H1", Frame: HeroFrame{Subject: "isolated_product", Viewpoint: "frontal", Scale: "whole_product", Action: "static", Layout: "header", Setting: "seamless_studio"}},
		},
		ReferenceAnchors: []HeroAnchor{{ImageKey: "R1", Detail: "matte handle"}},
		Candidates: []HeroCandidate{
			{
				Scene: "same", Camera: "same", ProductPlacement: "same", Lighting: "soft", Typography: "top",
				Shot: HeroShot{
					Frame:             HeroFrame{Subject: "isolated_product", Viewpoint: "frontal", Scale: "whole_product", Action: "static", Layout: "header", Setting: "support_surface"},
					Composition:       "same frontal",
					Fidelity:          "matte handle",
					EvidenceImageKeys: []string{"R1"},
				},
			},
			{
				Scene: "kitchen counter", Camera: "oblique 3/4", ProductPlacement: "in hand", Lighting: "warm daylight", Typography: "side column",
				Shot: HeroShot{
					Frame:             HeroFrame{Subject: "person_and_product", Viewpoint: "oblique", Scale: "use_relationship", Action: "active_use", Layout: "side_column", Setting: "indoor_space"},
					Composition:       "hand holding in kitchen",
					Fidelity:          "matte handle",
					EvidenceImageKeys: []string{"R1"},
				},
			},
		},
	}
	chosen, err := SelectHeroRecomposition(plan, order, "Exact title")
	if err != nil {
		t.Fatalf("SelectHeroRecomposition failed: %v", err)
	}
	if chosen.MinContrast < 2 || chosen.Candidate.Shot.Frame.Layout != "side_column" {
		t.Fatalf("expected varied candidate with minContrast>=2, got %+v", chosen)
	}
}
