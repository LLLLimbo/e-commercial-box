package ozon

import "e-commercial-box/server/backend/internal/domain"

const OzonRuleVersion = 14

// OzonMember describes one physical SKU member inside a multipack or bundle.
type OzonMember struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Unit     string `json:"unit"`
}

// OzonComposition defines multipack (1 member) or bundle (>=2 members) sale structure.
type OzonComposition struct {
	Kind    string       `json:"kind"` // "multipack" | "bundle"
	Members []OzonMember `json:"members"`
}

// OzonProduct holds seller-supplied product facts for single-product Ozon generation.
type OzonProduct struct {
	Title        string           `json:"title"`
	Attributes   string           `json:"attributes"`
	SaleQuantity string           `json:"saleQuantity"`
	Composition  *OzonComposition `json:"composition,omitempty"`
}

// SaleQuantity is the resolved, source-bound sale quantity (nil if unknown).
type SaleQuantity struct {
	Text       string `json:"text"`
	Value      int    `json:"value"`
	Unit       string `json:"unit"`
	SourceID   string `json:"sourceId"`
	SourceText string `json:"sourceText"`
}

// OzonReference maps an uploaded reference asset to its semantic role and optional member bindings.
type OzonReference struct {
	AssetID          string   `json:"assetId"`
	Role             string   `json:"role"` // same_product|detail|angle|evidence|variant|excluded|bundle_member
	Reason           string   `json:"reason"`
	VariantConfirmed bool     `json:"variantConfirmed"`
	MemberIDs        []string `json:"memberIds,omitempty"`
	Locator          string   `json:"locator,omitempty"`
}

// OzonFact is a source-grounded factual claim extracted during analysis.
type OzonFact struct {
	ID       string `json:"id"`
	Claim    string `json:"claim"`
	SourceID string `json:"sourceId"`
	Kind     string `json:"kind"`  // appearance|specification|material|performance|certification|quantity|contents|usage
	Scope    string `json:"scope"` // product|variant|member
	MemberID string `json:"memberId,omitempty"`
}

// OzonSellingPoint captures one buyer-need-driven selling point bound to source facts.
type OzonSellingPoint struct {
	ID            string   `json:"id"`
	Category      string   `json:"category"` // function_benefit|material_craft|spec_capacity|usage_scene|convenience_storage|bundle_value
	BuyerNeed     string   `json:"buyerNeed"`
	Feature       string   `json:"feature"`
	Benefit       string   `json:"benefit"`
	Basis         string   `json:"basis"` // direct|inferred
	FactIDs       []string `json:"factIds"`
	ClaimBoundary string   `json:"claimBoundary"`
	Priority      string   `json:"priority"` // high|medium|low
}

// OzonAnalysis is the validated product recognition result.
type OzonAnalysis struct {
	Identity      string             `json:"identity"`
	References    []OzonReference    `json:"references"`
	Facts         []OzonFact         `json:"facts"`
	SellingPoints []OzonSellingPoint `json:"sellingPoints,omitempty"`
}

// OzonDisplayMember specifies one member, visible count, and V14 presentation in a section.
type OzonDisplayMember struct {
	MemberID     string `json:"memberId"`
	Quantity     int    `json:"quantity"`
	Presentation string `json:"presentation,omitempty"` // countable|grouped|bulk
}

// OzonDisplay defines which composition members appear in a planned section.
type OzonDisplay struct {
	Mode    string              `json:"mode"` // complete|members|detail
	Members []OzonDisplayMember `json:"members"`
	Framing string              `json:"framing"`
}

// QuantityCopyBinding links a member ID to the exact quantity phrase in copy/textBlocks.
type QuantityCopyBinding struct {
	MemberID string `json:"memberId"`
	Text     string `json:"text"`
}

// ReferenceCrop holds [0..1] normalized coordinates on an original reference image.
type ReferenceCrop struct {
	AssetID string  `json:"assetId"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
}

// MemberReferenceCrop pairs a composition member ID with its crop window.
type MemberReferenceCrop struct {
	MemberID string        `json:"memberId"`
	Crop     ReferenceCrop `json:"crop"`
}

// OzonReferenceView freezes a single-product reference crop and its SHA-256 hashes.
type OzonReferenceView struct {
	Crop                   ReferenceCrop `json:"crop"`
	Kind                   string        `json:"kind,omitempty"`
	IncludeSelectedContext bool          `json:"includeSelectedContext,omitempty"`
	SourceHash             string        `json:"sourceHash"`
	PromptHash             string        `json:"promptHash"`
}

// OzonMemberViewItem freezes one reference view item for a composition member.
type OzonMemberViewItem struct {
	AssetID    string         `json:"assetId"`
	MemberIDs  []string       `json:"memberIds"`
	Crop       *ReferenceCrop `json:"crop"`
	SourceHash string         `json:"sourceHash"`
}

// OzonReferenceSelection represents either a single-product OzonReferenceView or v2 member views.
type OzonReferenceSelection struct {
	Version    int                  `json:"version,omitempty"`
	PromptHash string               `json:"promptHash"`
	Single     *OzonReferenceView   `json:"single,omitempty"`
	Views      []OzonMemberViewItem `json:"views,omitempty"`
}

// HistoryStoryboard stores a prior complete storyboard summary for creative avoidance.
type HistoryStoryboard struct {
	RunID    string               `json:"runId"`
	Concept  string               `json:"concept"`
	Sections []HistorySectionItem `json:"sections"`
}

// HistorySectionItem summarizes one section of a prior storyboard.
type HistorySectionItem struct {
	Expression string `json:"expression"`
	Prompt     string `json:"prompt"`
}

// OzonRuleSnapshot stores frozen prompt rules at run creation time (server-internal only).
type OzonRuleSnapshot struct {
	Grounding   string `json:"grounding"`
	Analysis    string `json:"analysis,omitempty"`
	Planning    string `json:"planning"`
	Direction   string `json:"direction"`
	Image       string `json:"image"`
	Review      string `json:"review"`
	RuleVersion int    `json:"ruleVersion"`
}

// OzonContext bundles all frozen Ozon product, reference, rule, and history context for a run.
type OzonContext struct {
	Version            int                 `json:"version"`
	Product            OzonProduct         `json:"product"`
	AnchorAssetID      string              `json:"anchorAssetId"`
	IdentityHash       string              `json:"identityHash"`
	VariationID        string              `json:"variationId"`
	SourceAssetIDs     []string            `json:"sourceAssetIds"`
	Quantity           *SaleQuantity       `json:"quantity"`
	ReferenceOverrides []OzonReference     `json:"referenceOverrides"`
	Rules              *OzonRuleSnapshot   `json:"rules,omitempty"`
	History            []HistoryStoryboard `json:"history"`
	Analysis           *OzonAnalysis       `json:"analysis,omitempty"`
}

// OzonImageRole returns catalog_main, catalog_aux, or rich_detail for a 0-based section index.
func OzonImageRole(index, heroCount int) domain.ImageRole {
	if index >= heroCount {
		return domain.ImageRoleRichDetail
	}
	if index == 0 {
		return domain.ImageRoleCatalogMain
	}
	return domain.ImageRoleCatalogAux
}
