package provider

import (
	"net/url"
	"strings"
)

// ExtractJSONBlock strips optional markdown code fences and isolates the top-level JSON object or array.
func ExtractJSONBlock(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return trimmed
	}
	if start := strings.Index(trimmed, "```json"); start >= 0 {
		rest := trimmed[start+7:]
		if end := strings.Index(rest, "```"); end >= 0 {
			return strings.TrimSpace(rest[:end])
		}
	}
	if start := strings.Index(trimmed, "```"); start >= 0 {
		rest := trimmed[start+3:]
		if end := strings.Index(rest, "```"); end >= 0 {
			return strings.TrimSpace(rest[:end])
		}
	}
	first := strings.Index(trimmed, "{")
	last := strings.LastIndex(trimmed, "}")
	if first >= 0 && last > first {
		return strings.TrimSpace(trimmed[first : last+1])
	}
	return trimmed
}

// NormalizeBaseURL trims trailing slashes and ensures /v1 suffix unless an explicit version suffix is present.
func NormalizeBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed
	}
	p := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(p, "/v1") || strings.HasSuffix(p, "/v1beta") || strings.HasSuffix(p, "/v2") {
		return trimmed
	}
	return trimmed + "/v1"
}

// GeminiBaseURL converts a base URL into its /v1beta Gemini endpoint base.
func GeminiBaseURL(raw string) string {
	norm := NormalizeBaseURL(raw)
	if strings.HasSuffix(norm, "/v1") {
		return strings.TrimSuffix(norm, "/v1") + "/v1beta"
	}
	if strings.HasSuffix(norm, "/v1beta") {
		return norm
	}
	return strings.TrimRight(raw, "/") + "/v1beta"
}
