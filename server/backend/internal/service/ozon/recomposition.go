package ozon

import (
	"errors"
	"sort"
	"strings"
)

var ErrRecomposeDirectionInvalid = errors.New("模型没有返回符合原图和批准文案的主图拍法，未提交图片请求")
var ErrRecomposeCopyInvalid = errors.New("模型返回的画面文案与批准提示词不一致，未提交图片请求")

// HeroFrame captures the six structural visual dimensions for hero recomposition contrast checks.
type HeroFrame struct {
	Subject   string `json:"subject"`
	Viewpoint string `json:"viewpoint"`
	Scale     string `json:"scale"`
	Action    string `json:"action"`
	Layout    string `json:"layout"`
	Setting   string `json:"setting"`
}

// HeroAnchor links an R-prefixed source imageKey to its verified visual detail.
type HeroAnchor struct {
	ImageKey string `json:"imageKey"`
	Detail   string `json:"detail"`
}

// HeroShot defines the structured shot plan for one candidate recomposition.
type HeroShot struct {
	Frame             HeroFrame `json:"frame"`
	Composition       string    `json:"composition"`
	Fidelity          string    `json:"fidelity"`
	EvidenceImageKeys []string  `json:"evidenceImageKeys"`
}

// HeroCandidate is a full candidate hero recomposition returned by the planning LLM.
type HeroCandidate struct {
	Scene                string   `json:"scene"`
	Camera               string   `json:"camera"`
	ProductPlacement     string   `json:"productPlacement"`
	Lighting             string   `json:"lighting"`
	Typography           string   `json:"typography"`
	PreservedConstraints string   `json:"preservedConstraints"`
	Shot                 HeroShot `json:"shot"`
}

// HeroObservedFrame records the observed HeroFrame of a reference or prior hero image.
type HeroObservedFrame struct {
	ImageKey string    `json:"imageKey"`
	Frame    HeroFrame `json:"frame"`
}

// HeroRecompositionPlan is the structured output schema from hero recomposition planning.
type HeroRecompositionPlan struct {
	ObservedFrames       []HeroObservedFrame `json:"observedFrames"`
	ReferenceAnchors     []HeroAnchor        `json:"referenceAnchors"`
	Candidates           []HeroCandidate     `json:"candidates"`
	ApprovedOverlayLines []string            `json:"approvedOverlayLines,omitempty"`
}

// HeroImageOrder describes an image in the comparison sequence passed to hero recomposition.
type HeroImageOrder struct {
	AssetID      string
	ImageKey     string
	Role         string
	PlannedFrame *HeroFrame
}

// HeroRecompositionResult is the chosen candidate with resolved asset IDs.
type HeroRecompositionResult struct {
	Candidate        HeroCandidate
	EvidenceAssetIDs []string
	MinContrast      int
}

func compositionContrast(next, prev HeroFrame) int {
	subject := next.Subject != prev.Subject
	layout := next.Layout != prev.Layout
	camera := next.Viewpoint != prev.Viewpoint || next.Scale != prev.Scale
	action := next.Action != prev.Action
	setting := next.Setting != prev.Setting
	if !((subject || layout) && (camera || action || setting)) {
		return 0
	}
	count := 0
	for _, b := range []bool{subject, layout, camera, action, setting} {
		if b {
			count++
		}
	}
	return count
}

// SelectHeroRecomposition picks the candidate with >=2 substantial differences across observed prior frames.
func SelectHeroRecomposition(plan HeroRecompositionPlan, imageOrder []HeroImageOrder, exactCopy string) (HeroRecompositionResult, error) {
	sourceIDs, anchors, obs := indexRecompInputs(plan, imageOrder)
	grounded := filterGroundedCandidates(plan.Candidates, anchors, strings.TrimSpace(exactCopy) != "")
	if len(grounded) == 0 {
		return HeroRecompositionResult{}, ErrRecomposeDirectionInvalid
	}

	type scored struct {
		cand  HeroCandidate
		min   int
		total int
	}
	var varied []scored
	for _, c := range grounded {
		minDiff, totalDiff, compared := scoreCandidateContrast(c.Shot.Frame, imageOrder, obs)
		if compared > 0 && minDiff >= 2 {
			varied = append(varied, scored{cand: c, min: minDiff, total: totalDiff})
		}
	}
	if len(varied) > 0 {
		sort.SliceStable(varied, func(i, j int) bool {
			if varied[i].min != varied[j].min {
				return varied[i].min > varied[j].min
			}
			return varied[i].total > varied[j].total
		})
		return buildHeroResult(varied[0].cand, sourceIDs, varied[0].min), nil
	}
	return buildHeroResult(grounded[0], sourceIDs, 0), nil
}

func indexRecompInputs(plan HeroRecompositionPlan, order []HeroImageOrder) (map[string]string, map[string]string, map[string]HeroFrame) {
	sourceIDs := make(map[string]string)
	for _, img := range order {
		if img.Role == "product_reference" {
			sourceIDs[img.ImageKey] = img.AssetID
		}
	}
	anchors := make(map[string]string)
	for _, a := range plan.ReferenceAnchors {
		if _, ok := sourceIDs[a.ImageKey]; ok && strings.TrimSpace(a.Detail) != "" {
			anchors[a.ImageKey] = a.Detail
		}
	}
	obs := make(map[string]HeroFrame, len(plan.ObservedFrames))
	for _, o := range plan.ObservedFrames {
		obs[o.ImageKey] = o.Frame
	}
	return sourceIDs, anchors, obs
}

func filterGroundedCandidates(candidates []HeroCandidate, anchors map[string]string, hasCopy bool) []HeroCandidate {
	var out []HeroCandidate
	for _, c := range candidates {
		if (c.Shot.Frame.Layout != "none") == hasCopy && len(c.Shot.EvidenceImageKeys) > 0 && allKeysExist(c.Shot.EvidenceImageKeys, anchors) {
			out = append(out, c)
		}
	}
	return out
}

func scoreCandidateContrast(frame HeroFrame, order []HeroImageOrder, obs map[string]HeroFrame) (int, int, int) {
	minDiff, totalDiff, compared := 99, 0, 0
	for _, img := range order {
		prev, ok := obs[img.ImageKey]
		if !ok && img.PlannedFrame != nil {
			prev = *img.PlannedFrame
			ok = true
		}
		if !ok {
			continue
		}
		compared++
		d := compositionContrast(frame, prev)
		totalDiff += d
		if d < minDiff {
			minDiff = d
		}
	}
	if compared == 0 {
		return 0, 0, 0
	}
	return minDiff, totalDiff, compared
}

func buildHeroResult(c HeroCandidate, sourceIDs map[string]string, minContrast int) HeroRecompositionResult {
	assetIDs := make([]string, 0, len(c.Shot.EvidenceImageKeys))
	for _, k := range c.Shot.EvidenceImageKeys {
		assetIDs = append(assetIDs, sourceIDs[k])
	}
	return HeroRecompositionResult{Candidate: c, EvidenceAssetIDs: assetIDs, MinContrast: minContrast}
}

func allKeysExist(keys []string, m map[string]string) bool {
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}
