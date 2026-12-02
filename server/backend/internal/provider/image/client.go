package image

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

// Adapter calls an upstream image generation/edit endpoint using one protocol.
type Adapter interface {
	GenerateImage(ctx context.Context, req provider.ImageRequest) (provider.ImageResponse, error)
}

// NewAdapter constructs a protocol-specific image adapter.
func NewAdapter(protocol domain.ProviderProtocol, baseURL, apiKey string, client *http.Client) (Adapter, error) {
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second}
	}
	switch protocol {
	case domain.ProtocolGeminiNative:
		return &geminiImageAdapter{baseURL: baseURL, apiKey: apiKey, client: client, native: true}, nil
	case domain.ProtocolGeminiProxy:
		return &geminiImageAdapter{baseURL: baseURL, apiKey: apiKey, client: client, native: false}, nil
	case domain.ProtocolOpenAIImages:
		return &openAIImagesAdapter{baseURL: baseURL, apiKey: apiKey, client: client}, nil
	case domain.ProtocolEvolinkTasks:
		return &evolinkAdapter{baseURL: baseURL, apiKey: apiKey, client: client}, nil
	default:
		return nil, fmt.Errorf("unsupported image protocol %q", protocol)
	}
}

// MaterializeBytes ensures ImageResponse has decoded image bytes, downloading URL if needed.
func MaterializeBytes(ctx context.Context, client *http.Client, resp provider.ImageResponse) ([]byte, string, error) {
	if len(resp.Bytes) > 0 {
		mime := resp.MimeType
		if mime == "" {
			mime = "image/png"
		}
		return resp.Bytes, mime, nil
	}
	if strings.TrimSpace(resp.B64JSON) != "" {
		raw, err := base64.StdEncoding.DecodeString(resp.B64JSON)
		if err != nil {
			return nil, "", fmt.Errorf("decode image b64Json: %w", err)
		}
		mime := resp.MimeType
		if mime == "" {
			mime = "image/png"
		}
		return raw, mime, nil
	}
	if strings.TrimSpace(resp.URL) != "" {
		if client == nil {
			client = &http.Client{Timeout: 60 * time.Second}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, resp.URL, nil)
		if err != nil {
			return nil, "", fmt.Errorf("build download request: %w", err)
		}
		httpResp, err := client.Do(req)
		if err != nil {
			return nil, "", fmt.Errorf("download generated image: %w", err)
		}
		defer func() { _ = httpResp.Body.Close() }()
		if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
			return nil, "", fmt.Errorf("download generated image failed with status %d", httpResp.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(httpResp.Body, 32*1024*1024))
		if err != nil {
			return nil, "", fmt.Errorf("read generated image body: %w", err)
		}
		mime := httpResp.Header.Get("Content-Type")
		if mime == "" {
			mime = "image/png"
		}
		return raw, mime, nil
	}
	return nil, "", fmt.Errorf("image response contains neither bytes nor url")
}

func classifyTransportErr(ctx context.Context, err error, task *provider.UpstreamTask) error {
	if ctx.Err() != nil || provider.IsUncertainTimeout(err) {
		return &provider.UpstreamError{
			Code:      provider.CodeRequestTimeout,
			Message:   "upstream image request timed out",
			Uncertain: true,
			Task:      task,
			Err:       err,
		}
	}
	return &provider.UpstreamError{
		Code:      provider.CodeUpstreamError,
		Message:   "upstream image transport error",
		Uncertain: task != nil,
		Task:      task,
		Err:       err,
	}
}
