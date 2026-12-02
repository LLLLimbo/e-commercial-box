package text

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"e-commercial-box/server/backend/internal/provider"
)

type openAIChatAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func (a *openAIChatAdapter) Generate(ctx context.Context, req provider.TextRequest) (provider.TextResponse, error) {
	payload, err := buildChatPayload(req)
	if err != nil {
		return provider.TextResponse{}, err
	}
	endpoint := provider.NormalizeBaseURL(a.baseURL) + "/chat/completions"
	bodyBytes, status, err := doJSONPost(ctx, a.client, endpoint, map[string]string{
		"Authorization": "Bearer " + a.apiKey,
		"Accept":        "application/json",
	}, payload)
	if err != nil {
		return provider.TextResponse{}, err
	}
	return parseChatOutput(bodyBytes, status)
}

func buildChatPayload(req provider.TextRequest) ([]byte, error) {
	sys := appendSchemaHint(req.SystemPrompt, req.SchemaJSON, req.StructuredOutputMode)
	userParts := make([]map[string]any, 0, 1+len(req.Images))
	userParts = append(userParts, map[string]any{"type": "text", "text": req.UserPrompt})
	for _, img := range req.Images {
		url, err := img.ToDataURL()
		if err != nil {
			return nil, fmt.Errorf("chat image input: %w", err)
		}
		userParts = append(userParts, map[string]any{
			"type": "image_url",
			"image_url": map[string]any{
				"url":    url,
				"detail": "high",
			},
		})
	}
	msgs := make([]map[string]any, 0, 2)
	if sys != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": sys})
	}
	msgs = append(msgs, map[string]any{"role": "user", "content": userParts})

	body := map[string]any{
		"model":    req.Model,
		"messages": msgs,
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if rf := buildChatResponseFormat(req); rf != nil {
		body["response_format"] = rf
	}
	return json.Marshal(body)
}

func buildChatResponseFormat(req provider.TextRequest) map[string]any {
	if len(req.SchemaJSON) == 0 || req.StructuredOutputMode == "prompt_json" {
		return nil
	}
	if req.StructuredOutputMode == "json_object" {
		return map[string]any{"type": "json_object"}
	}
	name := req.SchemaName
	if name == "" {
		name = "ozon_structured_output"
	}
	schemaObj, err := toOpenAIStrictSchema(req.SchemaJSON)
	if err != nil {
		return map[string]any{"type": "json_object"}
	}
	return map[string]any{
		"type": "json_schema",
		"json_schema": map[string]any{
			"name":   name,
			"strict": true,
			"schema": schemaObj,
		},
	}
}

func parseChatOutput(raw []byte, status int) (provider.TextResponse, error) {
	if isSSEBody(string(raw)) {
		text, _, model, usage, err := parseChatSSE(string(raw))
		if err != nil {
			return provider.TextResponse{}, err
		}
		if text == "" {
			return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "empty chat stream text", false)
		}
		return provider.TextResponse{Text: text, Model: model, Usage: usage, RawStatus: status}, nil
	}
	if provider.HasContentRefusal(raw) {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeContentRefusal, status, "upstream refused request", false)
	}
	var resp struct {
		Model string `json:"model"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content any `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "invalid chat JSON", false)
	}
	if resp.Error != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, resp.Error.Message, false)
	}
	if len(resp.Choices) == 0 {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "chat response missing choices", false)
	}
	if resp.Choices[0].FinishReason == "length" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "chat response truncated by length", false)
	}
	text := extractChatContent(resp.Choices[0].Message.Content)
	if text == "" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "empty chat message content", false)
	}
	var u provider.Usage
	if resp.Usage != nil {
		u = provider.Usage{PromptTokens: resp.Usage.PromptTokens, CompletionTokens: resp.Usage.CompletionTokens, TotalTokens: resp.Usage.TotalTokens}
	}
	return provider.TextResponse{Text: text, Model: resp.Model, Usage: u, RawStatus: status}, nil
}

func extractChatContent(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	arr, ok := v.([]any)
	if !ok {
		return ""
	}
	var out string
	for _, item := range arr {
		m, _ := item.(map[string]any)
		if t, _ := m["text"].(string); t != "" {
			out += t
		}
	}
	return out
}
