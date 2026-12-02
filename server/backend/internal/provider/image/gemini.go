package image

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

type geminiImageAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
	native  bool
}

func (a *geminiImageAdapter) GenerateImage(ctx context.Context, req provider.ImageRequest) (provider.ImageResponse, error) {
	proto := domain.ProtocolGeminiProxy
	if a.native {
		proto = domain.ProtocolGeminiNative
	}
	if _, err := Validate3x4(proto, req.Model, req.Size, req.ExtraConfig, len(req.ReferenceImages) > 0 || req.BaseImage != nil); err != nil {
		return provider.ImageResponse{}, err
	}
	if req.BeforeSubmit != nil {
		if err := req.BeforeSubmit(); err != nil {
			return provider.ImageResponse{}, err
		}
	}

	payload, err := buildGeminiImagePayload(req)
	if err != nil {
		return provider.ImageResponse{}, err
	}
	endpoint := a.endpointURL(req.Model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return provider.ImageResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", a.apiKey)
	if !a.native {
		httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return provider.ImageResponse{}, classifyTransportErr(ctx, err, nil)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return provider.ImageResponse{}, classifyTransportErr(ctx, err, nil)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := provider.ClassifyHTTPStatus(resp.StatusCode, string(raw))
		return provider.ImageResponse{}, provider.NewUpstreamError(code, resp.StatusCode, string(raw), false)
	}
	return extractGeminiImage(raw, resp.StatusCode)
}

func (a *geminiImageAdapter) endpointURL(model string) string {
	cleanModel := strings.TrimPrefix(model, "models/")
	path := fmt.Sprintf("/models/%s:generateContent", url.PathEscape(cleanModel))
	if a.native {
		return provider.GeminiBaseURL(a.baseURL) + path
	}
	base := strings.TrimRight(strings.TrimSpace(a.baseURL), "/")
	switch {
	case strings.HasSuffix(base, "/google/v1beta") || strings.HasSuffix(base, "/google/v1"):
		return base + path
	case strings.HasSuffix(base, "/google"):
		return base + "/v1beta" + path
	case strings.HasSuffix(base, "/v1") || strings.HasSuffix(base, "/v1beta"):
		idx := strings.LastIndex(base, "/v1")
		return base[:idx] + "/google/v1beta" + path
	default:
		return base + "/google/v1beta" + path
	}
}

func buildGeminiImagePayload(req provider.ImageRequest) ([]byte, error) {
	parts := make([]map[string]any, 0, 2+len(req.ReferenceImages))
	parts = append(parts, map[string]any{"text": req.Prompt})
	if req.BaseImage != nil {
		mime, b64, err := req.BaseImage.ToInlineData()
		if err != nil {
			return nil, err
		}
		parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": mime, "data": b64}})
	}
	for _, ref := range req.ReferenceImages {
		mime, b64, err := ref.ToInlineData()
		if err != nil {
			return nil, err
		}
		parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": mime, "data": b64}})
	}
	body := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": parts},
		},
		"generationConfig": map[string]any{
			"responseModalities": []string{"TEXT", "IMAGE"},
			"candidateCount":     1,
			"imageConfig": map[string]any{
				"aspectRatio": "3:4",
			},
		},
	}
	return json.Marshal(body)
}

func extractGeminiImage(raw []byte, status int) (provider.ImageResponse, error) {
	if provider.HasContentRefusal(raw) {
		return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeContentRefusal, status, "gemini image refused request", false)
	}
	var payload struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
					FileData *struct {
						MimeType string `json:"mimeType"`
						FileURI  string `json:"fileUri"`
					} `json:"fileData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, "invalid gemini image JSON", false)
	}
	for _, c := range payload.Candidates {
		for _, p := range c.Content.Parts {
			if p.InlineData != nil && p.InlineData.Data != "" {
				return provider.ImageResponse{B64JSON: p.InlineData.Data, MimeType: p.InlineData.MimeType, RawStatus: status}, nil
			}
			if p.FileData != nil && p.FileData.FileURI != "" {
				return provider.ImageResponse{URL: p.FileData.FileURI, MimeType: p.FileData.MimeType, RawStatus: status}, nil
			}
		}
	}
	return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, "gemini response contained no image", false)
}
