package text

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"e-commercial-box/server/backend/internal/provider"
)

type anthropicAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func (a *anthropicAdapter) Generate(ctx context.Context, req provider.TextRequest) (provider.TextResponse, error) {
	payload, err := buildAnthropicPayload(req)
	if err != nil {
		return provider.TextResponse{}, err
	}
	endpoint := provider.NormalizeBaseURL(a.baseURL) + "/messages"
	headers := map[string]string{
		"x-api-key":         a.apiKey,
		"anthropic-version": "2023-06-01",
		"Accept":            "application/json",
	}
	if u, err := url.Parse(a.baseURL); err == nil && !strings.EqualFold(u.Hostname(), "api.anthropic.com") {
		headers["Authorization"] = "Bearer " + a.apiKey
	}
	bodyBytes, status, err := doJSONPost(ctx, a.client, endpoint, headers, payload)
	if err != nil {
		return provider.TextResponse{}, err
	}
	return parseAnthropicOutput(bodyBytes, status)
}

func buildAnthropicPayload(req provider.TextRequest) ([]byte, error) {
	sys := appendSchemaHint(req.SystemPrompt, req.SchemaJSON, req.StructuredOutputMode)
	parts := make([]map[string]any, 0, 1+len(req.Images))
	for _, img := range req.Images {
		part, err := anthropicImagePart(img)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	parts = append(parts, map[string]any{"type": "text", "text": req.UserPrompt})

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	body := map[string]any{
		"model":      req.Model,
		"max_tokens": maxTokens,
		"stream":     false,
		"messages": []map[string]any{
			{"role": "user", "content": parts},
		},
	}
	if sys != "" {
		body["system"] = sys
	}
	if len(req.SchemaJSON) > 0 && req.StructuredOutputMode != "prompt_json" && req.StructuredOutputMode != "json_object" {
		var schemaObj any
		if json.Unmarshal(req.SchemaJSON, &schemaObj) == nil {
			body["output_config"] = map[string]any{
				"format": map[string]any{"type": "json_schema", "schema": schemaObj},
			}
		}
	}
	return json.Marshal(body)
}

func anthropicImagePart(img provider.ImageInput) (map[string]any, error) {
	if mime, b64, err := img.ToInlineData(); err == nil {
		return map[string]any{
			"type": "image",
			"source": map[string]any{
				"type":       "base64",
				"media_type": mime,
				"data":       b64,
			},
		}, nil
	}
	if strings.TrimSpace(img.URL) != "" {
		return map[string]any{
			"type":   "image",
			"source": map[string]any{"type": "url", "url": img.URL},
		}, nil
	}
	return nil, fmt.Errorf("anthropic image input missing bytes/url")
}

func parseAnthropicOutput(raw []byte, status int) (provider.TextResponse, error) {
	data := raw
	if isSSEBody(string(raw)) {
		parsed, err := parseAnthropicSSE(string(raw))
		if err != nil {
			return provider.TextResponse{}, err
		}
		data = parsed
	}
	if provider.HasContentRefusal(data) {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeContentRefusal, status, "anthropic refused request", false)
	}
	var resp struct {
		Model      string `json:"model"`
		StopReason string `json:"stop_reason"`
		Error      *struct {
			Message string `json:"message"`
		} `json:"error"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "invalid anthropic JSON", false)
	}
	if resp.Error != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, resp.Error.Message, false)
	}
	if resp.StopReason != "" && resp.StopReason != "end_turn" && resp.StopReason != "stop_sequence" && resp.StopReason != "tool_use" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "anthropic incomplete stop_reason: "+resp.StopReason, false)
	}
	var out string
	for _, blk := range resp.Content {
		if blk.Type == "text" {
			out += blk.Text
		}
	}
	if strings.TrimSpace(out) == "" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "empty anthropic text", false)
	}
	var u provider.Usage
	if resp.Usage != nil {
		u = provider.Usage{PromptTokens: resp.Usage.InputTokens, CompletionTokens: resp.Usage.OutputTokens, TotalTokens: resp.Usage.InputTokens + resp.Usage.OutputTokens}
	}
	return provider.TextResponse{Text: out, Model: resp.Model, Usage: u, RawStatus: status}, nil
}
