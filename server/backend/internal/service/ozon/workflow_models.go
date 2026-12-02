package ozon

import "encoding/json"

type analysisResponse struct {
	Name          string       `json:"name"`
	Description   string       `json:"description"`
	Category      string       `json:"category"`
	Uncertainties []string     `json:"uncertainties"`
	OzonAnalysis  OzonAnalysis `json:"ozonAnalysis"`
}

type planSection struct {
	Kind                string                `json:"kind"`
	Title               string                `json:"title"`
	Objective           string                `json:"objective"`
	BuyerQuestion       string                `json:"buyerQuestion"`
	Copy                string                `json:"copy"`
	FactIDs             []string              `json:"factIds"`
	ReferenceAssetIDs   []string              `json:"referenceAssetIds"`
	VariantOverview     bool                  `json:"variantOverview"`
	Display             *OzonDisplay          `json:"display,omitempty"`
	QuantityCopyBindings []QuantityCopyBinding `json:"quantityCopyBindings,omitempty"`
}

type planResponse struct {
	ProductName   string            `json:"productName"`
	Category      string            `json:"category"`
	Facts         []string          `json:"facts"`
	MissingFields []MissingFieldDTO `json:"missingFields"`
	Sections      []planSection     `json:"sections"`
}

type directionTextBlock struct {
	Text string `json:"text"`
	Role string `json:"role"`
}

type directionSection struct {
	SectionIndex         int                   `json:"sectionIndex"`
	Expression           string                `json:"expression"`
	Prompt               string                `json:"prompt"`
	TextBlocks           []directionTextBlock  `json:"textBlocks"`
	ReferenceCrop        *ReferenceCrop        `json:"referenceCrop,omitempty"`
	MemberReferenceCrops []MemberReferenceCrop `json:"memberReferenceCrops,omitempty"`
	QuantityCopyBindings []QuantityCopyBinding `json:"quantityCopyBindings,omitempty"`
}

type directionResponse struct {
	Concept              string             `json:"concept"`
	Palette              []string           `json:"palette"`
	Typography           string             `json:"typography"`
	ProductReferenceCrop *ReferenceCrop     `json:"productReferenceCrop,omitempty"`
	Sections             []directionSection `json:"sections"`
}

func analysisJSONSchema() json.RawMessage {
	return json.RawMessage(`{
		"type":"object",
		"properties":{
			"name":{"type":"string"},
			"description":{"type":"string"},
			"category":{"type":"string"},
			"uncertainties":{"type":"array","items":{"type":"string"}},
			"ozonAnalysis":{
				"type":"object",
				"properties":{
					"identity":{"type":"string"},
					"references":{"type":"array","items":{"type":"object","properties":{"assetId":{"type":"string"},"role":{"type":"string","enum":["same_product","detail","angle","evidence","variant","excluded","bundle_member"]},"reason":{"type":"string"},"memberIds":{"type":"array","items":{"type":"string"}},"locator":{"type":"string"}},"required":["assetId","role","reason"]}},
					"facts":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"claim":{"type":"string"},"sourceId":{"type":"string"},"kind":{"type":"string","enum":["appearance","specification","material","performance","certification","quantity","contents","usage"]},"scope":{"type":"string","enum":["product","variant","member"]},"memberId":{"type":"string"}},"required":["id","claim","sourceId","kind"]}}
				},
				"required":["identity","references","facts"]
			}
		},
		"required":["name","category","uncertainties","ozonAnalysis"]
	}`)
}

func planJSONSchema() json.RawMessage {
	return json.RawMessage(`{
		"type":"object",
		"properties":{
			"productName":{"type":"string"},
			"category":{"type":"string"},
			"facts":{"type":"array","items":{"type":"string"}},
			"missingFields":{"type":"array","items":{"type":"object","properties":{"field":{"type":"string"},"question":{"type":"string"},"blocking":{"type":"boolean"}},"required":["field","question","blocking"]}},
			"sections":{"type":"array","items":{"type":"object","properties":{
				"kind":{"type":"string","enum":["HERO","DETAIL"]},
				"title":{"type":"string"},
				"objective":{"type":"string"},
				"buyerQuestion":{"type":"string"},
				"copy":{"type":"string"},
				"factIds":{"type":"array","items":{"type":"string"}},
				"referenceAssetIds":{"type":"array","items":{"type":"string"}},
				"variantOverview":{"type":"boolean"},
				"display":{"type":"object","properties":{
					"mode":{"type":"string","enum":["complete","members","detail"]},
					"framing":{"type":"string"},
					"members":{"type":"array","items":{"type":"object","properties":{"memberId":{"type":"string"},"quantity":{"type":"integer"}},"required":["memberId","quantity"]}}
				},"required":["mode","members","framing"]},
				"quantityCopyBindings":{"type":"array","items":{"type":"object","properties":{"memberId":{"type":"string"},"text":{"type":"string"}},"required":["memberId","text"]}}
			},"required":["kind","title","objective","buyerQuestion","copy"]}}
		},
		"required":["productName","category","sections"]
	}`)
}

func directionJSONSchema() json.RawMessage {
	cropSchema := `{"type":"object","properties":{"assetId":{"type":"string"},"x":{"type":"number"},"y":{"type":"number"},"width":{"type":"number"},"height":{"type":"number"}},"required":["assetId","x","y","width","height"]}`
	return json.RawMessage(`{
		"type":"object",
		"properties":{
			"concept":{"type":"string"},
			"palette":{"type":"array","items":{"type":"string"}},
			"typography":{"type":"string"},
			"productReferenceCrop":` + cropSchema + `,
			"sections":{"type":"array","items":{"type":"object","properties":{
				"sectionIndex":{"type":"integer"},
				"expression":{"type":"string"},
				"prompt":{"type":"string"},
				"textBlocks":{"type":"array","items":{"type":"object","properties":{"text":{"type":"string"},"role":{"type":"string"}},"required":["text"]}},
				"referenceCrop":` + cropSchema + `,
				"memberReferenceCrops":{"type":"array","items":{"type":"object","properties":{"memberId":{"type":"string"},"crop":` + cropSchema + `},"required":["memberId","crop"]}},
				"quantityCopyBindings":{"type":"array","items":{"type":"object","properties":{"memberId":{"type":"string"},"text":{"type":"string"}},"required":["memberId","text"]}}
			},"required":["sectionIndex","expression","prompt","textBlocks"]}}
		},
		"required":["concept","palette","typography","sections"]
	}`)
}
