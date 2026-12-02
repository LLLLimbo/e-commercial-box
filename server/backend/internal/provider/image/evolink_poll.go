package image

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/provider"
)

type evolinkTaskStatus struct {
	ID         string   `json:"id"`
	Status     string   `json:"status"`
	Results    []string `json:"results"`
	ResultData []struct {
		URL string `json:"url"`
	} `json:"result_data"`
}

func (a *evolinkAdapter) pollTask(ctx context.Context, req provider.ImageRequest, task *provider.UpstreamTask) (provider.ImageResponse, error) {
	interval := req.PollInterval
	if interval <= 0 {
		interval = 1500 * time.Millisecond
	}
	endpoint := provider.NormalizeBaseURL(a.baseURL) + "/tasks/" + url.PathEscape(task.ID)
	for {
		raw, status, err := a.doJSON(ctx, http.MethodGet, endpoint, nil, task)
		if err != nil {
			return provider.ImageResponse{}, err
		}
		var res evolinkTaskStatus
		if err := json.Unmarshal(raw, &res); err != nil || res.ID != task.ID {
			return provider.ImageResponse{}, &provider.UpstreamError{
				Code: provider.CodeResultQueryFailed, Message: "evolink poll returned invalid payload", Uncertain: true, Task: task,
			}
		}
		if res.Status == "failed" {
			task.Status = "failed"
			notifyTaskUpdate(req.OnUpstreamTask, *task)
			return provider.ImageResponse{}, &provider.UpstreamError{
				Code: provider.CodeUpstreamError, HTTPStatus: status, Message: "evolink upstream task failed", Task: task,
			}
		}
		if res.Status == "completed" {
			return finishEvolinkCompleted(req.OnUpstreamTask, task, res, status)
		}
		select {
		case <-ctx.Done():
			return provider.ImageResponse{}, classifyTransportErr(ctx, ctx.Err(), task)
		case <-time.After(interval):
		}
	}
}

func finishEvolinkCompleted(cb func(provider.UpstreamTask) error, task *provider.UpstreamTask, res evolinkTaskStatus, status int) (provider.ImageResponse, error) {
	imgURL := extractEvolinkURL(res.Results, res.ResultData)
	if imgURL == "" {
		return provider.ImageResponse{}, &provider.UpstreamError{
			Code: provider.CodeResultQueryFailed, Message: "evolink completed without result url", Uncertain: true, Task: task,
		}
	}
	task.Status = "completed"
	notifyTaskUpdate(cb, *task)
	return provider.ImageResponse{URL: imgURL, UpstreamTask: task, RawStatus: status}, nil
}

func notifyTaskUpdate(cb func(provider.UpstreamTask) error, task provider.UpstreamTask) {
	if cb != nil {
		_ = cb(task)
	}
}

func extractEvolinkURL(results []string, data []struct {
	URL string `json:"url"`
}) string {
	if len(results) > 0 && strings.HasPrefix(strings.ToLower(results[0]), "http") {
		return results[0]
	}
	if len(data) > 0 && strings.HasPrefix(strings.ToLower(data[0].URL), "http") {
		return data[0].URL
	}
	return ""
}

func (a *evolinkAdapter) doJSON(ctx context.Context, method, endpoint string, body any, task *provider.UpstreamTask) ([]byte, int, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		r = bytes.NewReader(b)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, r)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, 0, classifyTransportErr(ctx, err, task)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, classifyTransportErr(ctx, err, task)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := provider.ClassifyHTTPStatus(resp.StatusCode, string(raw))
		return nil, resp.StatusCode, &provider.UpstreamError{
			Code: code, HTTPStatus: resp.StatusCode, Message: string(raw), Uncertain: task != nil, Task: task,
		}
	}
	return raw, resp.StatusCode, nil
}
