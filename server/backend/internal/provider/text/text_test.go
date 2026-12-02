package text

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/provider"
)

type sampleResult struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestAllFourTextProtocolsAndVisionInput(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"},"count":{"type":"integer"}},"required":["name","count"],"additionalProperties":false}`)
	img := provider.ImageInput{Bytes: []byte{0x89, 0x50, 0x4E, 0x47}, MimeType: "image/png"}

	cases := []struct {
		name     string
		protocol domain.ProviderProtocol
		wantPath string
		wantHdr  string
		respBody string
	}{
		{
			name:     "openai_responses",
			protocol: domain.ProtocolOpenAIResponses,
			wantPath: "/v1/responses",
			wantHdr:  "Bearer sk-test",
			respBody: `{"status":"completed","model":"gpt-6-luna","output":[{"content":[{"type":"output_text","text":"{\"name\":\"mug\",\"count\":2}"}]}]}`,
		},
		{
			name:     "openai_chat",
			protocol: domain.ProtocolOpenAIChat,
			wantPath: "/v1/chat/completions",
			wantHdr:  "Bearer sk-test",
			respBody: `{"model":"gpt-6-luna","choices":[{"finish_reason":"stop","message":{"content":"` + "```json\\n{\\\"name\\\":\\\"mug\\\",\\\"count\\\":2}\\n```" + `"}}]}`,
		},
		{
			name:     "anthropic_messages",
			protocol: domain.ProtocolAnthropicMessages,
			wantPath: "/v1/messages",
			wantHdr:  "sk-test",
			respBody: `{"model":"claude-sonnet","stop_reason":"end_turn","content":[{"type":"text","text":"{\"name\":\"mug\",\"count\":2}"}]}`,
		},
		{
			name:     "gemini_native",
			protocol: domain.ProtocolGeminiNative,
			wantPath: "/v1beta/models/gemini-2.5-pro:generateContent",
			wantHdr:  "sk-test",
			respBody: `{"modelVersion":"gemini-2.5-pro","candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"name\":\"mug\",\"count\":2}"}]}}]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			var gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				b, _ := io.ReadAll(r.Body)
				gotBody = string(b)
				if tc.protocol == domain.ProtocolAnthropicMessages && r.Header.Get("x-api-key") != tc.wantHdr {
					t.Errorf("missing x-api-key")
				}
				if tc.protocol == domain.ProtocolGeminiNative && r.Header.Get("x-goog-api-key") != tc.wantHdr {
					t.Errorf("missing x-goog-api-key")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.respBody))
			}))
			defer srv.Close()

			adapter, err := NewAdapter(tc.protocol, srv.URL, "sk-test", srv.Client())
			if err != nil {
				t.Fatalf("NewAdapter: %v", err)
			}
			var out sampleResult
			model := "gpt-6-luna"
			if tc.protocol == domain.ProtocolGeminiNative {
				model = "gemini-2.5-pro"
			}
			resp, err := GenerateStructured(context.Background(), adapter, provider.TextRequest{
				Model:        model,
				SystemPrompt: "return json",
				UserPrompt:   "describe product",
				Images:       []provider.ImageInput{img},
				SchemaJSON:   schema,
			}, &out, nil)
			if err != nil {
				t.Fatalf("GenerateStructured failed: %v", err)
			}
			if gotPath != tc.wantPath {
				t.Fatalf("expected path %s, got %s", tc.wantPath, gotPath)
			}
			if !strings.Contains(gotBody, "iVBOR") {
				t.Fatalf("expected base64 image payload in request body: %s", gotBody)
			}
			if out.Name != "mug" || out.Count != 2 || resp.Model == "" {
				t.Fatalf("unexpected parsed result: %+v, resp=%+v", out, resp)
			}
		})
	}
}

func TestStructuredParseRetryAndRefusalNoRetry(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(`{"model":"gpt-6-luna","choices":[{"finish_reason":"stop","message":{"content":"not-json"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"model":"gpt-6-luna","choices":[{"finish_reason":"stop","message":{"content":"{\"name\":\"ok\",\"count\":3}"}}]}`))
	}))
	defer srv.Close()

	adapter, _ := NewAdapter(domain.ProtocolOpenAIChat, srv.URL, "sk", srv.Client())
	var out sampleResult
	_, err := GenerateStructured(context.Background(), adapter, provider.TextRequest{
		Model:           "gpt-6-luna",
		UserPrompt:      "hi",
		MaxParseRetries: 1,
	}, &out, nil)
	if err != nil {
		t.Fatalf("expected parse retry to succeed, got %v", err)
	}
	if calls.Load() != 2 || out.Name != "ok" || out.Count != 3 {
		t.Fatalf("unexpected calls=%d out=%+v", calls.Load(), out)
	}

	// Content refusal must NOT retry
	var refusalCalls atomic.Int32
	refSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refusalCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"content_filter","message":{"refusal":"blocked"}}]}`))
	}))
	defer refSrv.Close()
	refAdapter, _ := NewAdapter(domain.ProtocolOpenAIChat, refSrv.URL, "sk", refSrv.Client())
	_, err = GenerateStructured(context.Background(), refAdapter, provider.TextRequest{Model: "gpt-6-luna", UserPrompt: "hi"}, &out, nil)
	if !provider.IsContentRefusal(err) || refusalCalls.Load() != 1 {
		t.Fatalf("expected immediate content refusal with 1 call, got err=%v calls=%d", err, refusalCalls.Load())
	}
}

func TestResponsesSSEParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: response.created\ndata: {\"type\":\"response.created\"}\n\nevent: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"model\":\"gpt-6-luna\",\"output\":[{\"content\":[{\"type\":\"output_text\",\"text\":\"{\\\"name\\\":\\\"sse\\\",\\\"count\\\":1}\"}]}]}}\n\n"))
	}))
	defer srv.Close()
	adapter, _ := NewAdapter(domain.ProtocolOpenAIResponses, srv.URL, "sk", srv.Client())
	var out sampleResult
	_, err := GenerateStructured(context.Background(), adapter, provider.TextRequest{Model: "gpt-6-luna", UserPrompt: "hi"}, &out, nil)
	if err != nil || out.Name != "sse" {
		t.Fatalf("SSE parsing failed: err=%v out=%+v", err, out)
	}
}
