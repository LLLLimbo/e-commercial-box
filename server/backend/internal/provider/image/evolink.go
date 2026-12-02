package image

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

const defaultEvolinkUploadURL = "https://files-api.evolink.ai/api/v1/files/upload/base64"

type evolinkAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func (a *evolinkAdapter) GenerateImage(ctx context.Context, req provider.ImageRequest) (provider.ImageResponse, error) {
	task := req.UpstreamTask
	if task == nil {
		refs := collectImageInputs(req)
		size, err := Validate3x4(domain.ProtocolEvolinkTasks, req.Model, req.Size, req.ExtraConfig, len(refs) > 0)
		if err != nil {
			return provider.ImageResponse{}, err
		}
		submitted, err := a.submitTask(ctx, req, size, refs)
		if err != nil {
			return provider.ImageResponse{}, err
		}
		task = submitted
	}
	if task.Protocol != string(domain.ProtocolEvolinkTasks) || task.ID == "" || task.Status == "failed" {
		return provider.ImageResponse{}, provider.NewUpstreamError(provider.CodeUpstreamError, 0, "invalid or failed evolink upstream task", false)
	}
	return a.pollTask(ctx, req, task)
}

func (a *evolinkAdapter) submitTask(ctx context.Context, req provider.ImageRequest, size string, refs []provider.ImageInput) (*provider.UpstreamTask, error) {
	imageURLs := make([]string, 0, len(refs))
	for _, ref := range refs {
		u, err := a.uploadReference(ctx, ref, req.ExtraConfig)
		if err != nil {
			return nil, err
		}
		imageURLs = append(imageURLs, u)
	}
	if req.BeforeSubmit != nil {
		if err := req.BeforeSubmit(); err != nil {
			return nil, err
		}
	}
	body := buildEvolinkSubmitBody(req, size, imageURLs)
	raw, status, err := a.doJSON(ctx, http.MethodPost, provider.NormalizeBaseURL(a.baseURL)+"/images/generations", body, nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &res); err != nil || strings.TrimSpace(res.ID) == "" {
		return nil, &provider.UpstreamError{
			Code:       provider.CodeRequestTimeout,
			HTTPStatus: status,
			Message:    "evolink submit returned no task id; outcome uncertain",
			Uncertain:  true,
		}
	}
	task := &provider.UpstreamTask{Protocol: string(domain.ProtocolEvolinkTasks), ID: res.ID, Status: "pending"}
	if req.OnUpstreamTask != nil {
		if err := req.OnUpstreamTask(*task); err != nil {
			return nil, err
		}
	}
	return task, nil
}

func buildEvolinkSubmitBody(req provider.ImageRequest, size string, imageURLs []string) map[string]any {
	body := map[string]any{
		"model":  req.Model,
		"prompt": req.Prompt,
		"size":   size,
		"n":      1,
	}
	if req.Quality != "" && req.Quality != "auto" {
		body["quality"] = req.Quality
	}
	if req.OutputFormat != "" {
		body["output_format"] = req.OutputFormat
	}
	if len(imageURLs) > 0 {
		body["image_urls"] = imageURLs
	}
	return body
}

func (a *evolinkAdapter) uploadReference(ctx context.Context, ref provider.ImageInput, extra map[string]any) (string, error) {
	if strings.HasPrefix(strings.ToLower(ref.URL), "http") {
		return ref.URL, nil
	}
	dataURL, err := ref.ToDataURL()
	if err != nil {
		return "", err
	}
	uploadURL := defaultEvolinkUploadURL
	if custom, _ := extra["upload_url"].(string); strings.TrimSpace(custom) != "" {
		uploadURL = custom
	}
	raw, _, err := a.doJSON(ctx, http.MethodPost, uploadURL, map[string]any{"base64_data": dataURL}, nil)
	if err != nil {
		return "", err
	}
	var out struct {
		Success bool `json:"success"`
		Data    struct {
			FileURL string `json:"file_url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || !out.Success || out.Data.FileURL == "" {
		return "", provider.NewUpstreamError(provider.CodeUpstreamError, 0, "evolink reference upload failed", false)
	}
	return out.Data.FileURL, nil
}
