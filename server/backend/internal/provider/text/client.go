package text

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

// Adapter calls an upstream LLM vision/text endpoint using one protocol.
type Adapter interface {
	Generate(ctx context.Context, req provider.TextRequest) (provider.TextResponse, error)
}

// NewAdapter constructs a protocol-specific text/vision adapter.
func NewAdapter(protocol domain.ProviderProtocol, baseURL, apiKey string, client *http.Client) (Adapter, error) {
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second}
	}
	switch protocol {
	case domain.ProtocolOpenAIResponses:
		return &openAIResponsesAdapter{baseURL: baseURL, apiKey: apiKey, client: client}, nil
	case domain.ProtocolOpenAIChat:
		return &openAIChatAdapter{baseURL: baseURL, apiKey: apiKey, client: client}, nil
	case domain.ProtocolAnthropicMessages:
		return &anthropicAdapter{baseURL: baseURL, apiKey: apiKey, client: client}, nil
	case domain.ProtocolGeminiNative:
		return &geminiNativeAdapter{baseURL: baseURL, apiKey: apiKey, client: client}, nil
	default:
		return nil, fmt.Errorf("unsupported text protocol %q", protocol)
	}
}

// GenerateStructured calls adapter.Generate, extracts JSON into dst, and retries parse failures up to MaxParseRetries.
func GenerateStructured(
	ctx context.Context,
	adapter Adapter,
	req provider.TextRequest,
	dst any,
	validate func() error,
) (provider.TextResponse, error) {
	if adapter == nil {
		return provider.TextResponse{}, fmt.Errorf("nil text adapter")
	}
	retries := req.MaxParseRetries
	if retries <= 0 {
		retries = 1
	}
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		callCtx, cancel := withOptionalTimeout(ctx, req.Timeout)
		resp, err := adapter.Generate(callCtx, req)
		cancel()
		if err != nil {
			if shouldRetryParseError(err) && attempt < retries {
				lastErr = err
				continue
			}
			return provider.TextResponse{}, err
		}
		extracted := provider.ExtractJSONBlock(resp.Text)
		if err := json.Unmarshal([]byte(extracted), dst); err != nil {
			lastErr = provider.NewUpstreamError(provider.CodeSchemaRejected, resp.RawStatus, "failed to parse structured JSON: "+err.Error(), false)
			if attempt < retries {
				req.UserPrompt = appendRepairHint(req.UserPrompt, err.Error())
				continue
			}
			return provider.TextResponse{}, lastErr
		}
		if validate != nil {
			if err := validate(); err != nil {
				lastErr = provider.NewUpstreamError(provider.CodeSchemaRejected, resp.RawStatus, "schema validation failed: "+err.Error(), false)
				if attempt < retries {
					req.UserPrompt = appendRepairHint(req.UserPrompt, err.Error())
					continue
				}
				return provider.TextResponse{}, lastErr
			}
		}
		resp.RawJSON = json.RawMessage(extracted)
		return resp, nil
	}
	return provider.TextResponse{}, lastErr
}

func shouldRetryParseError(err error) bool {
	var ue *provider.UpstreamError
	return errors.As(err, &ue) && ue.Code == provider.CodeSchemaRejected
}

func appendRepairHint(prompt, reason string) string {
	return prompt + "\n\n[PREVIOUS OUTPUT INVALID: " + truncateMsg(reason, 200) + ". Return ONLY valid JSON strictly matching the schema.]"
}

func appendSchemaHint(sys string, schema json.RawMessage, mode string) string {
	if len(schema) == 0 || (mode != "prompt_json" && mode != "json_object") {
		return sys
	}
	hint := "Return only valid JSON matching this JSON Schema: " + string(schema)
	if strings.TrimSpace(sys) == "" {
		return hint
	}
	return sys + "\n" + hint
}

func withOptionalTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}

func truncateMsg(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
