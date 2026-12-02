package text

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"e-commercial-box/server/backend/internal/provider"
)

type openAIResponsesAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func (a *openAIResponsesAdapter) Generate(ctx context.Context, req provider.TextRequest) (provider.TextResponse, error) {
	payload, err := buildResponsesPayload(req)
	if err != nil {
		return provider.TextResponse{}, err
	}
	endpoint := provider.NormalizeBaseURL(a.baseURL) + "/responses"
	bodyBytes, status, err := doJSONPost(ctx, a.client, endpoint, map[string]string{
		"Authorization": "Bearer " + a.apiKey,
		"Accept":        "application/json, text/event-stream",
	}, payload)
	if err != nil {
		return provider.TextResponse{}, err
	}
	return parseResponsesOutput(bodyBytes, status)
}

func buildResponsesPayload(req provider.TextRequest) ([]byte, error) {
	sys := appendSchemaHint(req.SystemPrompt, req.SchemaJSON, req.StructuredOutputMode)
	content := make([]map[string]any, 0, 1+len(req.Images))
	content = append(content, map[string]any{"type": "input_text", "text": req.UserPrompt})
	for _, img := range req.Images {
		url, err := img.ToDataURL()
		if err != nil {
			return nil, fmt.Errorf("responses image input: %w", err)
		}
		content = append(content, map[string]any{
			"type":      "input_image",
			"image_url": url,
			"detail":    "high",
		})
	}
	body := map[string]any{
		"model":        req.Model,
		"store":        false,
		"stream":       false,
		"instructions": sys,
		"input": []map[string]any{
			{"role": "user", "content": content},
		},
	}
	if req.MaxTokens > 0 {
		body["max_output_tokens"] = req.MaxTokens
	}
	if tf := buildResponsesTextFormat(req); tf != nil {
		body["text"] = map[string]any{"format": tf}
	}
	return json.Marshal(body)
}

func buildResponsesTextFormat(req provider.TextRequest) map[string]any {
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
		"type":   "json_schema",
		"name":   name,
		"strict": true,
		"schema": schemaObj,
	}
}

func parseResponsesOutput(raw []byte, status int) (provider.TextResponse, error) {
	data := raw
	if isSSEBody(string(raw)) {
		parsed, err := parseResponsesSSE(string(raw))
		if err != nil {
			return provider.TextResponse{}, err
		}
		data = parsed
	}
	if provider.HasContentRefusal(data) {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeContentRefusal, status, "upstream refused request", false)
	}
	var resp struct {
		Status string `json:"status"`
		Model  string `json:"model"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
		OutputText string `json:"output_text"`
		Output     []struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
		Usage *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
			TotalTokens  int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "invalid responses JSON", false)
	}
	if resp.Error != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, resp.Error.Message, false)
	}
	if resp.Status != "" && resp.Status != "completed" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, "incomplete response status: "+resp.Status, true)
	}
	text := extractResponsesText(resp.OutputText, resp.Output)
	if text == "" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "empty responses output", false)
	}
	var u provider.Usage
	if resp.Usage != nil {
		u = provider.Usage{PromptTokens: resp.Usage.InputTokens, CompletionTokens: resp.Usage.OutputTokens, TotalTokens: resp.Usage.TotalTokens}
	}
	return provider.TextResponse{Text: text, Model: resp.Model, Usage: u, RawStatus: status}, nil
}

func extractResponsesText(outputText string, output []struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}) string {
	var out string
	for _, item := range output {
		for _, part := range item.Content {
			if part.Type == "output_text" {
				out += part.Text
			}
		}
	}
	if out != "" {
		return out
	}
	return outputText
}

func doJSONPost(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, classifyTransportErr(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, classifyTransportErr(ctx, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := provider.ClassifyHTTPStatus(resp.StatusCode, string(raw))
		return nil, resp.StatusCode, provider.NewUpstreamError(code, resp.StatusCode, truncateMsg(string(raw), 500), false)
	}
	return raw, resp.StatusCode, nil
}

func classifyTransportErr(ctx context.Context, err error) error {
	if ctx.Err() != nil || provider.IsUncertainTimeout(err) {
		return &provider.UpstreamError{
			Code:      provider.CodeRequestTimeout,
			Message:   "upstream text request timed out",
			Uncertain: true,
			Err:       err,
		}
	}
	return &provider.UpstreamError{
		Code:      provider.CodeUpstreamError,
		Message:   "upstream transport error",
		Uncertain: false,
		Err:       err,
	}
}
