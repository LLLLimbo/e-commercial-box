package provider

import "encoding/json"

// HasContentRefusal inspects JSON payloads from OpenAI/Anthropic/Gemini for moderation refusal signals.
func HasContentRefusal(raw []byte) bool {
	var p map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &p) != nil {
		return false
	}
	if strVal(p["stop_reason"]) == "refusal" {
		return true
	}
	if pf, ok := p["promptFeedback"].(map[string]any); ok && isRefusalReason(strVal(pf["blockReason"])) {
		return true
	}
	return hasGeminiRefusal(p["candidates"]) || hasOpenAIChatRefusal(p["choices"]) || hasResponsesRefusal(p["output"])
}

func isRefusalReason(r string) bool {
	switch r {
	case "SAFETY", "PROHIBITED_CONTENT", "BLOCKLIST", "IMAGE_SAFETY", "RECITATION":
		return true
	default:
		return false
	}
}

func hasGeminiRefusal(v any) bool {
	cands, _ := v.([]any)
	for _, c := range cands {
		m, _ := c.(map[string]any)
		if isRefusalReason(strVal(m["finishReason"])) {
			return true
		}
	}
	return false
}

func hasOpenAIChatRefusal(v any) bool {
	choices, _ := v.([]any)
	for _, ch := range choices {
		m, _ := ch.(map[string]any)
		if strVal(m["finish_reason"]) == "content_filter" {
			return true
		}
		if msg, ok := m["message"].(map[string]any); ok && strVal(msg["refusal"]) != "" {
			return true
		}
	}
	return false
}

func hasResponsesRefusal(v any) bool {
	items, _ := v.([]any)
	for _, item := range items {
		m, _ := item.(map[string]any)
		if strVal(m["type"]) == "refusal" {
			return true
		}
		parts, _ := m["content"].([]any)
		for _, part := range parts {
			pm, _ := part.(map[string]any)
			if strVal(pm["type"]) == "refusal" {
				return true
			}
		}
	}
	return false
}

func strVal(v any) string {
	s, _ := v.(string)
	return s
}
