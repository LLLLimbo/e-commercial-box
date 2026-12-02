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

type geminiNativeAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func (a *geminiNativeAdapter) Generate(ctx context.Context, req provider.TextRequest) (provider.TextResponse, error) {
	payload, err := buildGeminiPayload(req)
	if err != nil {
		return provider.TextResponse{}, err
	}
	model := strings.TrimPrefix(req.Model, "models/")
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", provider.GeminiBaseURL(a.baseURL), url.PathEscape(model))
	headers := map[string]string{
		"x-goog-api-key": a.apiKey,
		"Accept":         "application/json",
	}
	if u, err := url.Parse(a.baseURL); err == nil && !strings.EqualFold(u.Hostname(), "generativelanguage.googleapis.com") {
		headers["Authorization"] = "Bearer " + a.apiKey
	}
	bodyBytes, status, err := doJSONPost(ctx, a.client, endpoint, headers, payload)
	if err != nil {
		return provider.TextResponse{}, err
	}
	return parseGeminiOutput(bodyBytes, status)
}

func buildGeminiPayload(req provider.TextRequest) ([]byte, error) {
	sys := appendSchemaHint(req.SystemPrompt, req.SchemaJSON, req.StructuredOutputMode)
	parts := make([]map[string]any, 0, 1+len(req.Images))
	parts = append(parts, map[string]any{"text": req.UserPrompt})
	for _, img := range req.Images {
		part, err := geminiImagePart(img)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	genCfg := map[string]any{}
	if req.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = req.MaxTokens
	}
	if len(req.SchemaJSON) > 0 && req.StructuredOutputMode != "prompt_json" {
		genCfg["responseMimeType"] = "application/json"
		if req.StructuredOutputMode != "json_object" {
			var schemaObj any
			if json.Unmarshal(req.SchemaJSON, &schemaObj) == nil {
				genCfg["responseJsonSchema"] = schemaObj
			}
		}
	}
	body := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": parts},
		},
	}
	if sys != "" {
		body["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": sys}},
		}
	}
	if len(genCfg) > 0 {
		body["generationConfig"] = genCfg
	}
	return json.Marshal(body)
}

func geminiImagePart(img provider.ImageInput) (map[string]any, error) {
	if mime, b64, err := img.ToInlineData(); err == nil {
		return map[string]any{
			"inlineData": map[string]any{"mimeType": mime, "data": b64},
		}, nil
	}
	if strings.TrimSpace(img.URL) != "" {
		return map[string]any{
			"fileData": map[string]any{"mimeType": "image/png", "fileUri": img.URL},
		}, nil
	}
	return nil, fmt.Errorf("gemini image input missing bytes/url")
}

func parseGeminiOutput(raw []byte, status int) (provider.TextResponse, error) {
	if provider.HasContentRefusal(raw) {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeContentRefusal, status, "gemini refused request", false)
	}
	var resp struct {
		ModelVersion string `json:"modelVersion"`
		Error        *struct {
			Message string `json:"message"`
		} `json:"error"`
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata *struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "invalid gemini JSON", false)
	}
	if resp.Error != nil {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, resp.Error.Message, false)
	}
	if len(resp.Candidates) == 0 || resp.Candidates[0].FinishReason != "STOP" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "incomplete or blocked gemini output", false)
	}
	var out string
	for _, p := range resp.Candidates[0].Content.Parts {
		if !p.Thought {
			out += p.Text
		}
	}
	if strings.TrimSpace(out) == "" {
		return provider.TextResponse{}, provider.NewUpstreamError(provider.CodeSchemaRejected, status, "empty gemini output", false)
	}
	var u provider.Usage
	if resp.UsageMetadata != nil {
		u = provider.Usage{
			PromptTokens:     resp.UsageMetadata.PromptTokenCount,
			CompletionTokens: resp.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      resp.UsageMetadata.TotalTokenCount,
		}
	}
	return provider.TextResponse{Text: out, Model: resp.ModelVersion, Usage: u, RawStatus: status}, nil
}
