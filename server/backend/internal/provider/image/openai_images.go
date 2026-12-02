package image

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

type openAIImagesAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func (a *openAIImagesAdapter) GenerateImage(ctx context.Context, req provider.ImageRequest) (provider.ImageResponse, error) {
	allRefs := collectImageInputs(req)
	size, err := Validate3x4(domain.ProtocolOpenAIImages, req.Model, req.Size, req.ExtraConfig, len(allRefs) > 0)
	if err != nil {
		return provider.ImageResponse{}, err
	}
	if req.BeforeSubmit != nil {
		if err := req.BeforeSubmit(); err != nil {
			return provider.ImageResponse{}, err
		}
	}

	var httpReq *http.Request
	if len(allRefs) > 0 {
		httpReq, err = a.buildMultipartEditRequest(ctx, req, size, allRefs)
	} else {
		httpReq, err = a.buildJSONGenerationRequest(ctx, req, size)
	}
	if err != nil {
		return provider.ImageResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)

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
	return extractOpenAIImageResult(raw, resp.StatusCode)
}

func (a *openAIImagesAdapter) buildJSONGenerationRequest(ctx context.Context, req provider.ImageRequest, size string) (*http.Request, error) {
	quality := req.Quality
	if quality == "" {
		quality = "auto"
	}
	body := map[string]any{
		"model":   req.Model,
		"prompt":  req.Prompt,
		"size":    size,
		"quality": quality,
		"n":       1,
	}
	if req.OutputFormat != "" {
		body["output_format"] = req.OutputFormat
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	endpoint := provider.NormalizeBaseURL(a.baseURL) + "/images/generations"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	return httpReq, nil
}

func (a *openAIImagesAdapter) buildMultipartEditRequest(ctx context.Context, req provider.ImageRequest, size string, refs []provider.ImageInput) (*http.Request, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", req.Model)
	_ = mw.WriteField("prompt", req.Prompt)
	_ = mw.WriteField("size", size)
	quality := req.Quality
	if quality == "" {
		quality = "auto"
	}
	_ = mw.WriteField("quality", quality)
	if req.OutputFormat != "" {
		_ = mw.WriteField("output_format", req.OutputFormat)
	}
	fieldName := "image"
	if len(refs) > 1 {
		fieldName = "image[]"
	}
	for i, ref := range refs {
		raw, mime, err := ref.ToRawBytes()
		if err != nil {
			return nil, fmt.Errorf("prepare reference %d: %w", i, err)
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="reference-%d.png"`, fieldName, i))
		h.Set("Content-Type", mime)
		part, err := mw.CreatePart(h)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(raw); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	endpoint := provider.NormalizeBaseURL(a.baseURL) + "/images/edits"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	return httpReq, nil
}

func collectImageInputs(req provider.ImageRequest) []provider.ImageInput {
	out := make([]provider.ImageInput, 0, 1+len(req.ReferenceImages))
	if req.BaseImage != nil {
		out = append(out, *req.BaseImage)
	}
	out = append(out, req.ReferenceImages...)
	return out
}

func extractOpenAIImageResult(raw []byte, status int) (provider.ImageResponse, error) {
	if provider.HasContentRefusal(raw) {
		return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeContentRefusal, status, "openai image refused request", false)
	}
	var payload struct {
		Data []struct {
			URL     string `json:"url"`
			B64JSON string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, "invalid openai image JSON", false)
	}
	if len(payload.Data) == 0 {
		return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, "openai image response missing data", false)
	}
	item := payload.Data[0]
	if strings.TrimSpace(item.B64JSON) != "" {
		return provider.ImageResponse{B64JSON: item.B64JSON, MimeType: "image/png", RawStatus: status}, nil
	}
	if strings.TrimSpace(item.URL) != "" {
		return provider.ImageResponse{URL: item.URL, RawStatus: status}, nil
	}
	return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, status, "openai image response empty", false)
}
