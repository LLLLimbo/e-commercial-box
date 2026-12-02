package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	CodeContentRefusal      = "CONTENT_MODERATION_REFUSAL"
	CodeRatioUnsupported    = "OZON_RATIO_UNSUPPORTED"
	CodeEndpointUnavailable = "IMAGE_ENDPOINT_UNAVAILABLE"
	CodeRequestTimeout      = "PROVIDER_TIMEOUT"
	CodeTaskPending         = "IMAGE_TASK_PENDING"
	CodeResultQueryFailed   = "IMAGE_RESULT_QUERY_FAILED"
	CodeSchemaRejected      = "PROVIDER_SCHEMA_REJECTED"
	CodeRateLimited         = "PROVIDER_RATE_LIMIT"
	CodeAuthError           = "PROVIDER_AUTH_ERROR"
	CodeUpstreamError       = "PROVIDER_HTTP_ERROR"
)

// UpstreamError captures structured provider failure classification for router failover & circuit breaking.
type UpstreamError struct {
	Code       string
	HTTPStatus int
	Message    string
	Uncertain  bool
	Task       *UpstreamTask
	Err        error
}

func (e *UpstreamError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Code + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Code + ": " + e.Message
}

func (e *UpstreamError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewUpstreamError builds an UpstreamError with explicit code and HTTP status.
func NewUpstreamError(code string, status int, msg string, uncertain bool) *UpstreamError {
	return &UpstreamError{
		Code:       code,
		HTTPStatus: status,
		Message:    msg,
		Uncertain:  uncertain,
	}
}

// IsContentRefusal reports whether err represents an explicit upstream safety/moderation refusal.
func IsContentRefusal(err error) bool {
	var ue *UpstreamError
	return errors.As(err, &ue) && ue.Code == CodeContentRefusal
}

// IsUncertainTimeout reports whether err indicates an uncertain outcome after dispatch (must not switch provider).
func IsUncertainTimeout(err error) bool {
	var ue *UpstreamError
	if errors.As(err, &ue) {
		return ue.Uncertain
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// IsFailoverEligible reports whether an error is safe to fail over to another provider channel.
// Uncertain timeouts are NEVER eligible for switching providers to prevent double billing.
func IsFailoverEligible(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if IsUncertainTimeout(err) {
		return false
	}
	var ue *UpstreamError
	if !errors.As(err, &ue) {
		return true
	}
	if ue.Code == CodeContentRefusal || ue.Code == CodeRateLimited || ue.Code == CodeEndpointUnavailable || ue.Code == CodeAuthError {
		return true
	}
	if ue.HTTPStatus == http.StatusTooManyRequests || ue.HTTPStatus >= http.StatusInternalServerError {
		return true
	}
	return false
}

// ImageInput carries either raw bytes, a data URL, or an HTTP(S) URL for multimodal/reference inputs.
type ImageInput struct {
	Bytes    []byte
	MimeType string
	URL      string
	DataURL  string
}

// UpstreamTask tracks an asynchronous upstream image generation job (e.g. evolink_tasks).
type UpstreamTask struct {
	Protocol string `json:"protocol"`
	ID       string `json:"id"`
	Status   string `json:"status"`
}

// TextRequest encapsulates a multimodal text/JSON-schema request across all text protocols.
type TextRequest struct {
	Model                string
	SystemPrompt         string
	UserPrompt           string
	Images               []ImageInput
	SchemaJSON           json.RawMessage
	SchemaName           string
	StructuredOutputMode string // json_schema | json_object | prompt_json
	MaxTokens            int
	Timeout              time.Duration
	MaxParseRetries      int
	ExtraConfig          map[string]any
}

// Usage captures normalized token usage metrics.
type Usage struct {
	PromptTokens     int `json:"promptTokens,omitempty"`
	CompletionTokens int `json:"completionTokens,omitempty"`
	TotalTokens      int `json:"totalTokens,omitempty"`
}

// TextResponse holds raw text and parsed JSON output from a text provider.
type TextResponse struct {
	Text      string
	RawJSON   json.RawMessage
	Model     string
	Usage     Usage
	RawStatus int
}

// ImageRequest encapsulates a 3:4 image generation or edit call.
type ImageRequest struct {
	Model           string
	Prompt          string
	AspectRatio     string // must be "3:4"
	Size            string // e.g. "1152x1536" or "3:4" or "auto"
	Quality         string // e.g. "medium", "high", "auto"
	OutputFormat    string // "png"
	ReferenceImages []ImageInput
	BaseImage       *ImageInput
	Timeout         time.Duration
	PollInterval    time.Duration
	ExtraConfig     map[string]any
	UpstreamTask    *UpstreamTask
	OnUpstreamTask  func(UpstreamTask) error
	BeforeSubmit    func() error
}

// ImageResponse returns generated image URL or decoded bytes.
type ImageResponse struct {
	URL          string
	B64JSON      string
	Bytes        []byte
	MimeType     string
	UpstreamTask *UpstreamTask
	RawStatus    int
}

// ClassifyHTTPStatus maps upstream HTTP status codes to normalized error codes.
func ClassifyHTTPStatus(status int, body string) string {
	lower := strings.ToLower(body)
	if strings.Contains(lower, "content_policy_violation") || strings.Contains(lower, "moderation_blocked") ||
		strings.Contains(lower, "safety_blocked") || strings.Contains(lower, "prohibited_content") {
		return CodeContentRefusal
	}
	switch {
	case status == http.StatusTooManyRequests:
		return CodeRateLimited
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return CodeAuthError
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed:
		return CodeEndpointUnavailable
	default:
		return CodeUpstreamError
	}
}
