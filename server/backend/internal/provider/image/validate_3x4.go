package image

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

var gptImage2Re = regexp.MustCompile(`(?i)(?:^|/)gpt-image-2(?:[.-]|$)`)

// IsExact3x4Size checks whether a "WxH" size string satisfies width*4 == height*3.
func IsExact3x4Size(size string) (bool, bool) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(size)), "x")
	if len(parts) != 2 {
		return false, false
	}
	w, errW := strconv.Atoi(parts[0])
	h, errH := strconv.Atoi(parts[1])
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return false, true
	}
	return w*4 == h*3, true
}

// Validate3x4 enforces exact 3:4 support before dispatching an upstream image request.
func Validate3x4(protocol domain.ProviderProtocol, model, requestedSize string, extra map[string]any, hasRefs bool) (string, error) {
	size := strings.TrimSpace(requestedSize)
	if size != "" && size != "auto" && size != "3:4" {
		ok, isDims := IsExact3x4Size(size)
		if !isDims || !ok {
			return "", provider.NewUpstreamError(provider.CodeRatioUnsupported, 400, "Ozon image size must be exact 3:4", false)
		}
	}

	switch protocol {
	case domain.ProtocolGeminiNative, domain.ProtocolGeminiProxy:
		return "3:4", nil
	case domain.ProtocolOpenAIImages:
		return validateOpenAI3x4(model, size, extra)
	case domain.ProtocolEvolinkTasks:
		return validateEvolink3x4(model, size, extra, hasRefs)
	default:
		return "", provider.NewUpstreamError(provider.CodeRatioUnsupported, 400, fmt.Sprintf("unsupported image protocol %q", protocol), false)
	}
}

func validateOpenAI3x4(model, size string, extra map[string]any) (string, error) {
	allowCustom, _ := extra["allow_3x4"].(bool)
	if gptImage2Re.MatchString(model) || allowCustom {
		if size == "" || size == "auto" || size == "3:4" {
			return "1152x1536", nil
		}
		return size, nil
	}
	if size != "" && size != "auto" && size != "3:4" {
		return size, nil
	}
	return "", provider.NewUpstreamError(provider.CodeRatioUnsupported, 400, fmt.Sprintf("model %q is not confirmed to support exact 3:4", model), false)
}

func validateEvolink3x4(model, size string, extra map[string]any, hasRefs bool) (string, error) {
	entry := findCatalogEntry(model)
	if entry == nil {
		if allow, _ := extra["allow_3x4"].(bool); allow {
			if size == "" || size == "auto" {
				return "3:4", nil
			}
			return size, nil
		}
		return "", provider.NewUpstreamError(provider.CodeRatioUnsupported, 400, fmt.Sprintf("evolink model %q has no verified 3:4 contract", model), false)
	}
	if hasRefs && entry.Properties.ImageURLs == nil {
		return "", provider.NewUpstreamError(provider.CodeRatioUnsupported, 400, fmt.Sprintf("evolink model %q does not support reference images", model), false)
	}
	if !catalogSupports3x4(entry) {
		return "", provider.NewUpstreamError(provider.CodeRatioUnsupported, 400, fmt.Sprintf("evolink model %q does not support 3:4 aspect ratio", model), false)
	}
	if size == "" || size == "auto" {
		return "3:4", nil
	}
	return size, nil
}
