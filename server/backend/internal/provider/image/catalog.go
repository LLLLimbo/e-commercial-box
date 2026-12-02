package image

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed evolink_catalog.json
var evolinkCatalogRaw []byte

type catalogEntry struct {
	Models     []string `json:"models"`
	Required   []string `json:"required"`
	Properties struct {
		Size *struct {
			Enum    []string `json:"enum"`
			Ratios  []string `json:"ratios"`
			Default string   `json:"default"`
		} `json:"size"`
		ImageURLs *struct {
			MaxItems int `json:"maxItems"`
			MinItems int `json:"minItems"`
		} `json:"image_urls"`
	} `json:"properties"`
}

var evolinkCatalog []catalogEntry

func init() {
	_ = json.Unmarshal(evolinkCatalogRaw, &evolinkCatalog)
}

func findCatalogEntry(model string) *catalogEntry {
	for i := range evolinkCatalog {
		for _, m := range evolinkCatalog[i].Models {
			if strings.EqualFold(m, model) {
				return &evolinkCatalog[i]
			}
		}
	}
	return nil
}

func catalogSupports3x4(entry *catalogEntry) bool {
	if entry == nil || entry.Properties.Size == nil {
		return false
	}
	for _, r := range entry.Properties.Size.Ratios {
		if r == "3:4" {
			return true
		}
	}
	for _, e := range entry.Properties.Size.Enum {
		if e == "3:4" {
			return true
		}
		if ok, isDims := IsExact3x4Size(e); isDims && ok {
			return true
		}
	}
	return false
}
